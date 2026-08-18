# Bài 4 — Optimization Practices: Design

**Ngày:** 2026-08-17
**Stack:** Go + MongoDB + Redis · Admin SPA React · Bench bằng k6 · Chạy trên docker-compose có giới hạn CPU

## 1. Mục tiêu

Dựng một hệ e-commerce tối giản, rồi chạy performance test so sánh **Cơ bản** vs **Cải tiến** trên 5 chủ đề tối ưu:

| # | Chủ đề | Cơ bản | Cải tiến | Tải bench |
|---|---|---|---|---|
| 1 | DB Index | không index `products.categoryId` | có index | 1000 CCR / 20k req |
| 2 | Protocol | HTTP/JSON | gRPC/protobuf | 500 CCR / 20k req |
| 3 | Server-side cache | auth query Mongo mỗi request | cache session user ở Redis | 1000 CCR / 20k req |
| 4 | Queried data cache | đọc Mongo | cache theo key `offset;limit` ở Redis | 1000 CCR / 20k req |
| 5 | Deal hot giới hạn | check `available_count` rồi `$inc` | 500 slot pre-allocate + allocate atomic | 500 CCR / 20k req |

Dữ liệu seed theo đề: **15.000 sản phẩm, 200 danh mục, 500 voucher giảm 90%**.

Tính năng nghiệp vụ tối thiểu (làm nền cho bench, không phải trọng tâm chấm điểm):

- **Admin:** listing sản phẩm & danh mục, xem danh sách đơn hàng, tạo mã giảm giá có số lượng giới hạn.
- **Website (API):** guest (không cần tài khoản) chọn sản phẩm vào giỏ, điền thông tin giao hàng, đặt hàng; filter sản phẩm theo danh mục.

## 2. Quyết định kiến trúc

### 2.1 Cơ chế chuyển Cơ bản ↔ Cải tiến

**Chọn: một binary + feature flag qua biến môi trường.**

```
OPT_SESSION_CACHE = 0 | 1
OPT_QUERY_CACHE   = 0 | 1
OPT_VOUCHER       = basic | slot
```

Chủ đề #1 không dùng flag ứng dụng — script bench gọi thẳng `createIndex` / `dropIndex` trên Mongo, vì một collection không thể đồng thời vừa có vừa không có index trên cùng một field.

Đã cân nhắc và loại:

- **Hai branch git riêng (baseline / optimized):** code mỗi nhánh sạch hơn, nhưng phải maintain song song; chỉ cần lệch một chi tiết là số liệu mất giá trị so sánh. Người chấm cũng phải checkout qua lại.
- **Hai bộ route sống song song (`/basic/...` vs `/opt/...`):** không cần restart, nhưng không áp dụng được cho chủ đề #1 nên phá vỡ tính nhất quán giữa 5 chủ đề.

### 2.2 Một binary, hai listener

Cùng một `service` layer được expose qua **HTTP :8080** và **gRPC :9090**. Nhờ vậy chủ đề #2 so sánh đúng nghĩa "chỉ khác protocol" — cùng query Mongo, cùng struct, cùng process.

### 2.3 Auth là middleware tuỳ chọn

Endpoint `GET /api/products` chấp nhận cả có và không có header `Authorization`. Có token thì mới chạy nhánh validate session. Nhờ vậy:

- Chủ đề #1 chạy **không token** → loại hoàn toàn biến auth khỏi phép đo index.
- Chủ đề #3 chạy **có token** trên cùng endpoint đó → chênh lệch đo được chỉ đến từ đường auth.

## 3. Cấu trúc repo

```
ecom-perf/
├── cmd/
│   ├── server/main.go        # 1 binary, 2 listener (HTTP + gRPC)
│   └── seed/main.go          # seed dữ liệu
├── internal/
│   ├── config/               # đọc feature flag từ env
│   ├── domain/               # Product, Category, Order, Cart, Voucher, VoucherSlot, User, Session
│   ├── repo/                 # Mongo repositories
│   ├── cache/                # Redis: session cache + query cache
│   ├── service/              # business logic — dùng chung cho HTTP & gRPC
│   ├── transport/http/       # chi router, auth middleware, handlers
│   └── transport/grpc/       # generated stubs + service impl
├── proto/catalog.proto
├── admin-web/                # React + Vite SPA
├── bench/
│   ├── k6/                   # 6 script (5 chủ đề; #2 có bản http và grpc)
│   ├── run.sh                # orchestrator: set mode → recreate → warmup → k6 → JSON
│   ├── results/              # raw JSON output
│   └── report.md
├── docker-compose.yml        # api(2 cpu) · mongo(2 cpu) · redis(1 cpu), có mem_limit
└── Makefile
```

k6 chạy **trên host, ngoài compose**, để không tranh CPU với các container đã bị giới hạn.

## 4. Data model (MongoDB)

| Collection | Số doc | Trường chính |
|---|---|---|
| `categories` | 200 | `name`, `slug` |
| `products` | 15.000 | `name`, `price`, `categoryId`, `sku`, `createdAt` (~75 sp/danh mục) |
| `users` | 20.000 | `email`, `passwordHash` — pool token cho #3 và #5 |
| `sessions` | theo user | `token`, `userId`, `expiresAt` |
| `carts` | runtime | `items[]`, `createdAt` (guest cart) |
| `orders` | runtime | `shipping{name,phone,address}`, `items[]`, `total`, `status` |
| `vouchers` | 1 | `code: DEALHOT90`, `discountPercent: 90`, `availableCount: 500` |
| `voucher_slots` | 500 | `voucherId`, `slotIndex`, `userId` (null = còn trống), `claimedAt` |
| `user_vouchers` | runtime | `userId`, `voucherId` — **thước đo oversell** |

### Index

Chỉ **`products.categoryId`** được bật/tắt theo mode bench. Mọi index còn lại luôn tồn tại ở cả hai chế độ, nếu không sẽ nhiễu phép đo:

- `categories.slug` unique
- `users.email` unique
- `sessions.token` unique
- `vouchers.code` unique
- `voucher_slots.{voucherId, userId}`
- `user_vouchers.{userId, voucherId}` unique

## 5. API surface

```
Guest    GET  /api/categories
         GET  /api/products?categoryId&offset&limit    ← endpoint chính của #1, #3, #4
         POST /api/cart
         POST /api/cart/:id/items
         POST /api/orders                              {cartId, shipping}
Auth     POST /api/auth/login → token
         POST /api/wallet/vouchers                     ← endpoint của #5
Admin    GET  /api/admin/products
         GET  /api/admin/categories
         GET  /api/admin/orders
         POST /api/admin/vouchers                      {code, percent, quantity}
gRPC     Catalog.ListProducts
         Catalog.ListCategories                        ← #2
```

Admin SPA (React + Vite) tiêu thụ các endpoint `/api/admin/*`.

Áp mã giảm giá vào đơn hàng nằm ngoài phạm vi đề bài: đề chỉ yêu cầu admin
*tạo* mã giảm giá số lượng có hạn và benchmark hành vi *nhận* mã đó vào ví
(chủ đề #5, `POST /api/wallet/vouchers`) — không có yêu cầu nào về việc dùng
voucher khi đặt hàng. Vì vậy `POST /api/orders` không nhận `voucherCode`.

## 6. Chi tiết 5 kịch bản bench

Biến "giữ cố định" là các flag phải giống hệt nhau giữa run Cơ bản và run Cải tiến của cùng một chủ đề — chỉ đúng một biến được thay đổi.

### #1 — DB Index

- **Endpoint:** `GET /api/products?categoryId=<random 1 trong 200>&limit=20&offset=0`, không gửi token.
- **Cơ bản:** không có index trên `products.categoryId` → COLLSCAN 15.000 doc mỗi request.
- **Cải tiến:** `db.products.createIndex({categoryId: 1})` → IXSCAN.
- **Giữ cố định:** `OPT_QUERY_CACHE=0` ở cả hai run (nếu bật, cache sẽ che mất khác biệt DB).
- **Tải:** 1000 VUs / 20.000 iterations.
- **Chỉ số:** p50 / p95 / p99, RPS, error rate, kèm output `explain()` của cả hai chiều để chứng minh COLLSCAN → IXSCAN.

### #2 — Protocol: HTTP vs gRPC

- **Endpoint:** `GET /api/products?limit=1000` so với `Catalog.ListProducts(limit: 1000)`.
- **Giữ cố định:** index ON, `OPT_QUERY_CACHE=0`, không auth. Cùng service, cùng query, cùng process.
- **Tải:** 500 VUs / 20.000 iterations. k6 dùng module `k6/net/grpc`; client `connect()` trong `setup()` để tái sử dụng connection.
- **Chỉ số:** p95, RPS, và **bytes received** — so sánh kích thước payload JSON vs protobuf, đây là nguồn lợi thế chính của gRPC ở payload 1000 phần tử.

### #3 — Server-side cache (session / auth)

- **Endpoint:** `GET /api/products?categoryId=...` **có** header `Authorization: Bearer <token>`, token random từ pool 20.000 user đã seed.
- **Cơ bản:** middleware auth query Mongo mỗi request — `sessions.findOne(token)` rồi `users.findOne(userId)` (2 query thừa trên mỗi request).
- **Cải tiến:** Redis `GET sess:<token>` trả JSON user; miss thì đọc Mongo rồi `SETEX 900`. Cache-aside.
- **Giữ cố định:** index ON, `OPT_QUERY_CACHE=0` ở cả hai run.
- **Tải:** 1000 VUs / 20.000 iterations.
- **Chỉ số:** p95, RPS, và **delta `db.serverStatus().opcounters.query`** đo trước/sau mỗi run, để định lượng số query Mongo tiết kiệm được.

### #4 — Queried data cache

- **Endpoint:** `GET /api/products?categoryId=...&offset=0&limit=100`.
- **Cơ bản:** query thẳng Mongo.
- **Cải tiến:** Redis cache-aside, key `products:cat=<id>:offset=0:limit=100`, TTL 60s. Invalidate bằng cách xoá key liên quan khi admin tạo/sửa sản phẩm.
- **Giữ cố định:** index ON, `OPT_SESSION_CACHE=1` ở cả hai run.
- **Tải:** 1000 VUs / 20.000 iterations.
- **Chỉ số:** p95, RPS, **cache hit ratio**.
- **Lưu ý phải ghi vào report:** không gian key chỉ có ~200 (mỗi danh mục một key) nên hit ratio sẽ xấp xỉ 99,5%. Đây là kịch bản lý tưởng hoá, không đại diện cho traffic thật với nhiều tổ hợp offset/limit.

### #5 — Deal hot giới hạn 500 voucher

- **Endpoint:** `POST /api/wallet/vouchers` body `{"code": "DEALHOT90"}`, có auth; mỗi iteration dùng một user khác nhau.
- **Cơ bản:** đọc voucher → kiểm tra `availableCount > 0` → `updateOne($inc: {availableCount: -1})` → insert `user_vouchers`. Giữa bước đọc và bước `$inc` có khoảng trống → nhiều request đồng thời cùng thấy `> 0` → **oversell**.
- **Cải tiến:** 500 doc `voucher_slots` được tạo sẵn. Mỗi lượt claim gọi:
  ```
  findOneAndUpdate(
    {voucherId: X, userId: null},
    {$set: {userId: U, claimedAt: now}},
    {sort: {slotIndex: 1}, returnDocument: "after"}
  )
  ```
  Thao tác này atomic ở mức document → không bao giờ vượt 500. Trả `null` nghĩa là hết suất.
- **Giữ cố định:** index ON, cache ON ở cả hai run.
- **Tải:** 500 VUs / 20.000 iterations.
- **Chỉ số:** p95, RPS, error rate, và quan trọng nhất — **`user_vouchers.countDocuments()` sau mỗi run**. Bản cơ bản sẽ ra số lớn hơn 500; bản cải tiến ra đúng 500.

> **Ở chủ đề này, chỉ số quyết định là tính đúng đắn chứ không phải tốc độ.** Report đặt hai con số cạnh nhau: bản cơ bản có thể nhanh hơn nhưng phát sai số lượng voucher, tức là nhanh một cách vô nghĩa.

## 7. Hai sai lệch so với đề, và cách xử lý

### 7.1 Đề viết "`$upsert` của MongoDB" — operator này không tồn tại

MongoDB không có operator `$upsert`; thứ gần nhất là **option** `upsert: true`, thường đi cùng `$setOnInsert`.

Quan trọng hơn: `upsert: true` kèm unique index `{voucherId, userId}` chỉ giải quyết được việc **cùng một user claim hai lần**. Nó **không** chặn được việc phát vượt trần 500, vì mỗi user là một key khác nhau nên upsert luôn thành công.

Giải pháp áp dụng bám đúng vế còn lại của đề ("tạo sẵn 500 slot voucher trong database"): **slot pre-allocate + `findOneAndUpdate` atomic** để chặn trần, **cộng thêm** unique index `{userId, voucherId}` để chống double-claim. Lý do sẽ được ghi trong report.

### 7.2 Dataset 15.000 sản phẩm là nhỏ so với tải 1000 CCR

COLLSCAN trên 15.000 doc chỉ mất vài mili giây. Ở 1000 CCR chênh lệch vẫn sẽ hiện rõ vì CPU của `mongod` bị dồn, nhưng nếu chạy thật mà delta quá nhỏ để kết luận, sẽ chạy thêm một biến thể **150.000 sản phẩm** và báo cáo cả hai: giữ nguyên số liệu 15k theo đúng đề, kèm số liệu mở rộng để làm rõ xu hướng.

## 8. Giao thức đo

Áp dụng cho mọi run, không có ngoại lệ:

1. Set biến môi trường theo mode, `docker compose up -d --force-recreate api`.
2. Chờ healthcheck pass.
3. Với chủ đề #1: `createIndex` hoặc `dropIndex` tương ứng.
4. `FLUSHALL` trên Redis.
5. Warm-up 30 giây với 100 VUs — **bỏ kết quả**.
6. Với #3 và #5: đọc `opcounters` / `countDocuments` làm mốc trước.
7. Chạy k6 thật, executor `shared-iterations`, xuất JSON vào `bench/results/`.
8. Đọc lại `opcounters` / `countDocuments` sau run.
9. Với #5: reset dữ liệu voucher về trạng thái ban đầu trước run tiếp theo.

**Mỗi cấu hình chạy 3 lần, lấy median** để loại nhiễu.

Report phải ghi kèm: model CPU, dung lượng RAM, phiên bản Docker Desktop, và giới hạn `cpus` / `mem_limit` của từng service. Không có các thông tin này thì kết quả không tái lập được.

## 9. Testing

Theo TDD — viết test trước khi viết implementation:

- **Voucher concurrency:** 1000 goroutine claim đồng thời. Bản `slot` phải cho đúng 500 claim thành công. Có một test **chứng minh** bản `basic` oversell (đây là hành vi được kỳ vọng của bản cơ bản, không phải bug cần sửa).
- **Filter theo danh mục:** trả đúng sản phẩm của danh mục, phân trang đúng.
- **Guest order flow:** tạo cart → thêm item → đặt hàng với thông tin giao hàng → order được lưu với tổng tiền đúng.
- **Cache layer:** cache-aside hit/miss, invalidation khi sản phẩm thay đổi.
- Repo test chạy trên Mongo của docker-compose.

## 10. Deliverable

- `bench/results/*.json` — raw output của k6.
- `bench/report.md` — bảng so sánh 5 chủ đề, kèm phân tích và các ghi chú ở mục 7.
- Một trang HTML biểu đồ so sánh p95 và RPS để nộp và trình bày.
