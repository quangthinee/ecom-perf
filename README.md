# ecom-perf

Hệ e-commerce tối giản dựng riêng để **đo hiệu năng**: mỗi tính năng nghiệp vụ ở đây tồn tại để làm nền cho một phép so sánh **Cơ bản vs Cải tiến** trên năm chủ đề tối ưu.

Stack: **Go + MongoDB + Redis**, admin SPA **React**, benchmark bằng **k6**, tất cả chạy trên `docker-compose` có giới hạn CPU/RAM để số đo có ý nghĩa.

## Năm chủ đề & kết quả

Mỗi cấu hình chạy 3 lần, 20.000 iteration/lần; bảng dưới lấy median. Số đầy đủ, cách đo và phần phân tích nằm ở **[`bench/report.md`](bench/report.md)**.

| # | Chủ đề | Cơ bản | Cải tiến | Kết quả chính |
|---|---|---|---|---|
| 1 | DB Index | không index `products.categoryId` | có index | p95 **3.514 → 192 ms**, RPS 355 → 8.640 |
| 2 | Protocol | HTTP/JSON | gRPC/protobuf | dữ liệu nhận **3.343 → 1.869 MiB**, p95 gần như không đổi |
| 3 | Server-side cache | auth query Mongo mỗi request | cache session ở Redis | query Mongo **60.002 → 22.002**, RPS 6.188 → 8.084 |
| 4 | Queried data cache | đọc thẳng Mongo | cache theo `offset;limit` ở Redis | query Mongo **22.003 → 2.607**, p95 480 → 279 ms |
| 5 | Deal hot 500 voucher | check rồi `$inc` | 500 slot pre-allocate + allocate atomic | phát ra **671 → đúng 500** voucher |

Chủ đề #5 là chủ đề duy nhất mà bản "Cải tiến" **chậm hơn** mà vẫn thắng: đúng hạn mức mới là chỉ số quyết định, không phải RPS.

## Kiến trúc

**Một binary, hai listener.** Cùng một tầng `service` được expose qua HTTP `:8080` và gRPC `:9090`, nên chủ đề #2 so sánh đúng nghĩa "chỉ khác protocol" — cùng query Mongo, cùng struct, cùng tiến trình.

**Chuyển Cơ bản ↔ Cải tiến bằng feature flag**, không phải bằng hai nhánh git — chỉ cần lệch một chi tiết giữa hai nhánh là số liệu mất giá trị so sánh:

| Biến môi trường | Giá trị | Chủ đề |
|---|---|---|
| `OPT_SESSION_CACHE` | `0` \| `1` | #3 |
| `OPT_QUERY_CACHE` | `0` \| `1` | #4 |
| `OPT_VOUCHER` | `basic` \| `slot` | #5 |

Chủ đề #1 **không** dùng flag: script bench gọi thẳng `createIndex`/`dropIndex` trên Mongo, vì một collection không thể vừa có vừa không có index trên cùng một field.

```
cmd/server/       1 binary, 2 listener (HTTP + gRPC)
cmd/seed/         seed dữ liệu
internal/
  config/         đọc feature flag từ env
  domain/         Product, Category, Order, Cart, Voucher, VoucherSlot, User, Session
  repo/           Mongo repositories (+ stats.go: aggregation cho trang Tổng quan)
  cache/          Redis: session cache + query cache
  service/        business logic — dùng chung cho HTTP & gRPC
  transport/      http/ (chi router, auth middleware) và grpc/
admin-web/        React SPA (Vite), không phụ thuộc thư viện ngoài react
bench/            k6 script, runner, và báo cáo kết quả
docs/superpowers/ spec thiết kế và kế hoạch triển khai
```

## Chạy thử

Cần: Docker, Go 1.24+, Node 20+, và [k6](https://k6.io) nếu muốn chạy benchmark.

```bash
make up      # dựng mongo + redis + api (docker compose, có giới hạn CPU/RAM)
make seed    # 200 danh mục · 15.000 sản phẩm · 20.000 user+session · voucher DEALHOT90 500 suất
make admin   # admin SPA ở http://localhost:5173 (proxy /api sang localhost:18080)
make web     # storefront cho khách ở http://localhost:5174
```

API nghe ở `localhost:18080` (HTTP) và `localhost:19090` (gRPC); Mongo `37017`, Redis `16379` — cổng lệch chuẩn để không đụng các stack khác trên cùng máy.

Chạy với một cấu hình "Cải tiến" cụ thể:

```bash
OPT_QUERY_CACHE=1 OPT_VOUCHER=slot make up
```

## Admin

SPA ở `admin-web/`, năm tab:

- **Tổng quan** — dashboard: hàng chỉ số (sản phẩm / danh mục / đơn hàng / doanh thu), số đơn và doanh thu 14 ngày, tỉ lệ trạng thái đơn, danh mục nhiều sản phẩm nhất, tiến độ nhận voucher. Toàn bộ lấy từ `GET /api/admin/stats`.
- **Sản phẩm** — listing có phân trang + lọc theo danh mục
- **Danh mục** · **Đơn hàng** — listing
- **Mã giảm giá** — tạo voucher có số lượng giới hạn

Biểu đồ vẽ bằng SVG/CSS viết tay trong `admin-web/src/charts/`, không thêm thư viện chart nào — SPA này cố ý giữ đúng hai dependency `react` + `react-dom`.

Hai điều đáng lưu ý khi đọc dashboard trên dữ liệu thật:

- **Đơn hàng chỉ đến từ storefront.** `make seed` không seed đơn, và không script k6 nào gọi `/api/cart` hay `/api/orders` — bench chỉ đọc sản phẩm và nhận voucher. Trên một máy vừa dựng lên, các ô liên quan tới đơn hàng đều rỗng cho tới khi có người đặt hàng thật qua `make web`.
- **Ứng dụng hiện chỉ ghi trạng thái `pending`**, nên biểu đồ tỉ lệ trạng thái gần như luôn là một khối duy nhất.
- Tiến độ voucher lấy **hạn mức từ số slot đã pre-allocate**, không phải `đã nhận + còn lại`. Ở chế độ Cơ bản của chủ đề #5, `availableCount` không giảm kịp khi race xảy ra, nên tổng đó là một con số không có thật — dashboard hiển thị số thô để chính hiện tượng đó nhìn thấy được.

## Website cho khách

SPA ở `web/`, khách vào mua không cần tài khoản:

- **Danh sách** — lưới sản phẩm, tìm theo tên, lọc theo danh mục (dropdown có ô lọc riêng vì có tới 200 danh mục), phân trang.
- **Chi tiết** — mở bằng URL riêng `#/p/{id}`, nên nút Back của trình duyệt hoạt động đúng.
- **Giỏ hàng** — panel trượt, giữ ở `localStorage`. API không có `GET /api/cart/{id}`, nên giữ giỏ ở server sẽ mất sạch sau khi khách F5.
- **Đặt hàng** — điền tên / điện thoại / địa chỉ, nhập mã giảm giá nếu có, xác nhận đơn kèm mã đơn.

Sản phẩm seed không có ảnh, nên mỗi card hiện một glyph mã vạch sinh từ chính chữ số trong SKU — bịa ảnh giả thì vừa không thật vừa nặng. Giá tiền **luôn do server tính lại** từ `productId`; client không gửi giá lên.

### Mã giảm giá ở khâu đặt hàng

`POST /api/orders` nhận thêm `voucherCode`. Server trừ một suất bằng một update có điều kiện `{code, availableCount > 0}` — atomic ở mức document, nên không bao giờ phát vượt hạn mức (có test 50 request đồng thời trên hạn mức 5 để chứng minh).

> Đây là **đường ghi thứ hai** vào `availableCount`, tách hẳn khỏi luồng *nhận mã* (`POST /api/wallet/vouchers`) mà chủ đề #5 đo. Script bench không đặt hàng nên không đụng vào đường này và các số đã công bố vẫn giữ nguyên giá trị — nhưng nếu bạn vừa chạy bench vừa đặt hàng bằng tay thì `availableCount` sẽ phản ánh cả hai nguồn.

Ô nhập mã chỉ **tra cứu** (`GET /api/vouchers/{code}`) khi bấm "Áp dụng"; suất chỉ bị tiêu ở bước đặt hàng. Nếu tiêu ngay lúc áp dụng, một người mở trang thanh toán rồi bỏ đi sẽ giữ mất một suất.

## Benchmark

```bash
make bench-smoke              # kiểm tra nhanh đường đi trước khi đo thật
make bench                    # chạy toàn bộ 10 cấu hình × 3 lần (~28 phút)
make bench-one TOPIC=01-index MODE=opt RUN=1
make report                   # tổng hợp bench/results/*.json → bench/report.md + report.html
```

`bench/run-all.sh` tự dừng nếu số session còn hạn không đủ (session seed có TTL 24h — từng hết hạn giữa chừng và làm mọi request có auth trả 401 trong khi script vẫn "chạy xong" bình thường). Script **không** tự seed lại: xoá/ghi dữ liệu là quyết định của người vận hành.

> `make report` **ghi đè toàn bộ** `bench/report.md`, kể cả mục "Phân tích thủ công" ở cuối. Sao lưu trước khi sinh lại.

### CPU/RAM của từng cấu hình

Mỗi lần chạy còn ghi lại tài nguyên thật mà `api`/`mongo`/`redis` tiêu tốn, đọc thẳng từ cgroup v2 của container (`bench/lib/resources.sh`) và lưu vào khoá `resources` trong `-meta.json`:

- **CPU** — hiệu số `cpu.stat/usage_usec` quanh đúng lần đo. Chính xác tuyệt đối, và so sánh được giữa hai nhánh vì cả hai chạy cùng 20.000 iteration; nếu đổi sang đo theo thời gian cố định thì cột này mất ý nghĩa.
- **RAM** — lấy mẫu `memory.current` mỗi 0,2 s trong lúc đo. Phải lấy mẫu chứ không đọc `memory.peak`, vì `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, mà `mongo`/`redis` thì cố ý không bao giờ được restart. Vì vậy đây là đỉnh **quan sát được** — một cận dưới, không phải đỉnh thật.

Báo cáo hiển thị `memPeakAnonMib` (bộ nhớ tiến trình) chứ không phải tổng, vì tổng của `mongo` bị page cache chi phối và gần như đứng yên giữa các cấu hình.

## Test

```bash
make test    # go test ./... -count=1 -p 1
```

Test tích hợp cần Mongo và Redis đang chạy (`make infra`); nếu không kết nối được, chúng tự `t.Skip` chứ không fail. Mỗi package test dùng một DB riêng theo PID để `go test ./...` chạy song song mà không giẫm chân nhau.

## Tài liệu

- [`docs/superpowers/specs/2026-08-17-ecom-perf-design.md`](docs/superpowers/specs/2026-08-17-ecom-perf-design.md) — thiết kế và các quyết định kiến trúc
- [`bench/report.md`](bench/report.md) — kết quả đo đầy đủ + phân tích
