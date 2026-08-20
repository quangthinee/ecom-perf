# Storefront cho khách (guest) — Design

**Ngày:** 2026-08-20
**Bối cảnh:** bổ sung deliverable còn thiếu của Bài 4 — *"User vào (guest, ko cần tạo tk) có thể đặt hàng: chọn sp vào giỏ, điền thông tin giao hàng & nhấn đặt hàng. Cho phép user filter theo danh mục sản phẩm."*

## 1. Vì sao có tài liệu này

Spec gốc (`2026-08-17-ecom-perf-design.md`) mô tả phần này là "**Website (API):** guest … đặt hàng", nên dễ hiểu thành "có endpoint là xong". Các endpoint đó đã chạy được từ lâu (`POST /api/cart`, `POST /api/cart/{id}/items`, `POST /api/orders`, `GET /api/products?categoryId=`) nhưng **không có web app nào cho khách** — repo mới chỉ có `admin-web`. Đây là tài liệu cho phần web app đó.

Hệ quả phụ đáng ghi nhận: vì không có gì đặt hàng (seed không tạo đơn, không script k6 nào gọi `/api/cart` hay `/api/orders`), collection `orders` luôn rỗng, và mọi biểu đồ đơn hàng trên trang Tổng quan của admin đều trống. Storefront này là thứ đầu tiên trong repo thực sự sinh ra đơn hàng.

## 2. Cấu trúc

App riêng ở `web/` — Vite + React, chỉ `react` + `react-dom`, cổng **5174**, proxy `/api` → `localhost:18080`. Thêm target `make web`. Không đưa vào `docker-compose.yml`, giống `admin-web`.

Bộ token màu sáng/tối **copy** sang `web/src/styles.css` chứ không tách thành package dùng chung: hai app build độc lập, dựng npm workspace cho đúng hai app là cái giá không đáng so với việc lặp ~40 dòng CSS custom property.

## 3. Thay đổi backend

| Việc | Chi tiết |
|---|---|
| `GET /api/products/{id}` | `Catalog.ProductByID` (repo → service → handler), 404 khi không thấy |
| `GET /api/products?q=` | thêm `Q` vào `ProductQuery`, lọc `$regex` case-insensitive |
| `GET /api/products/count` | endpoint mới, trả `{"total": n}` theo `categoryId`/`q` |
| `ProductCacheKey` | phải gồm `q` |

### 3.1 Tìm kiếm dùng `$regex`, KHÔNG thêm index vào `products`

`EnsureBaseIndexes` cố tình để `products` không có index nào (`client.go` ghi rõ lý do), còn `bench/lib/mongo.sh` tạo/xoá đúng `categoryId_1` **theo tên**. Thêm một text index vào chính collection mà chủ đề #1 đang đo là làm lệch điều kiện đo đã công bố trong `bench/report.md`.

COLLSCAN trên 15.000 document là vài ms — chấp nhận được cho trang demo này. Nếu về sau cần search thật, đó là một quyết định riêng và phải đo lại riêng.

**Đã cân nhắc và loại:** text index trên `name` (nhanh hơn, nhưng đụng collection đang đo); prefix-anchored regex + index thường (chỉ khớp đầu chuỗi, vô dụng với tên seed dạng `Sản phẩm 000123`).

### 3.2 Đếm tổng bằng endpoint riêng, không sửa `GET /api/products`

Chủ đề #2 so sánh **bytes received** giữa JSON và protobuf (3.343,45 MiB vs 1.869,24 MiB). `GET /api/products` hiện trả về **mảng trần**; bọc lại thành `{items, total}` sẽ đổi payload và làm con số so sánh đó mất giá trị.

Endpoint đếm riêng giữ nguyên bề mặt đang đo mà storefront vẫn hiện được "Trang 1 / 750". Chỉ gọi khi đổi bộ lọc, không gọi mỗi lần lật trang.

**Đã cân nhắc và loại:** bỏ tổng, tắt nút "Sau" khi trả về ít hơn `limit` (rẻ hơn nhưng mất số trang).

### 3.3 `q` phải nằm trong cache key

Key hiện tại là `products:cat=%s:offset=%d:limit=%d`. Thiếu `q`, một request tìm kiếm sẽ ghi đè cache của listing thường và ngược lại — **lỗi correctness, không phải vấn đề tối ưu**.

Đổi format key làm key space của chủ đề #4 đổi tên nhưng không đổi hành vi (bench không gửi `q`), nên hit ratio đã đo vẫn còn giá trị.

## 4. Giỏ hàng nằm ở client

API có `POST /api/cart` và `POST /api/cart/{id}/items` nhưng **không có `GET /api/cart/{id}`**. Giữ giỏ ở server thì người dùng F5 một cái là không đọc lại được giỏ của chính mình.

Nên: giỏ ở `localStorage`. Lúc bấm đặt hàng mới gọi `POST /cart` → `POST /items` (từng món) → `POST /orders`. Giỏ sống qua reload, ít round-trip hơn, và **giá tiền do server tính lại** lúc đặt — client chỉ lưu giá để hiển thị.

**Đã cân nhắc và loại:** tạo giỏ server ngay từ lần "Thêm" đầu tiên (đúng ý đồ API hơn, nhưng vỡ khi reload vì không có route đọc giỏ).

## 5. Màn hình

- **Danh sách** — lưới card; chip lọc danh mục; ô tìm kiếm có debounce; phân trang. Sản phẩm seed không có ảnh nên card dùng khối placeholder sinh từ SKU.
- **Chi tiết** — tên, SKU, giá, danh mục, nút thêm vào giỏ.
- **Giỏ** — panel trượt: sửa số lượng, xoá, tổng tiền.
- **Checkout** — form tên / điện thoại / địa chỉ → màn xác nhận kèm mã đơn.

Không có voucher trong luồng này: `POST /api/wallet/vouchers` cần `userId`, mà đây là luồng guest không tài khoản.

## 6. Kiểm chứng

- Test Go cho từng endpoint mới, viết trước khi implement.
- Frontend chưa có hạ tầng test: xác minh bằng cách chạy thật luồng guest checkout đầu-cuối, rồi mở tab Đơn hàng của admin xem đơn hiện ra.
