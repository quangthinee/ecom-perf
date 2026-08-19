# Kết quả benchmark — ecom-perf

> ⚠️ **File này chứa phần phân tích viết tay.** `make report` / `node bench/summarize.mjs` sẽ **ghi đè toàn bộ**, xoá mất mục "Phân tích" ở cuối và thay thông tin máy đo bằng placeholder. Muốn sinh lại bảng số, hãy sao lưu file này trước.
>
> Phần bảng biểu sinh tự động bởi `bench/summarize.mjs`; phần phân tích viết tay.

## Môi trường đo

Giới hạn container (đọc từ `docker-compose.yml`): `api` 2 cpu / 1g · `mongo` 2 cpu / 2g · `redis` 1 cpu / 512m · k6 chạy trên host.

**Máy đo:** Apple M4 Pro · 12 nhân · 24 GB RAM · macOS Darwin 25.5.0
**Công cụ:** Docker 28.0.4 / Compose v2.34.0-desktop.1 · k6 v2.2.0 · Go 1.24.5 · MongoDB 8 · Redis 7

k6 chạy trên host, ngoài compose, nên không tranh CPU với các container đã bị giới hạn. Toàn bộ 30 lần chạy hoàn tất trong 28 phút, 30/30 file kết quả khớp đủ cặp `.json` + `-meta.json`, không lần chạy nào bị gắn cảnh báo `checksWarning`.

Mỗi cấu hình chạy 3 lần, bảng dưới lấy **median của từng chỉ số một cách độc lập** (nên p95 và RPS trong cùng một hàng có thể đến từ hai lần chạy khác nhau — thông lệ chuẩn, nêu ra để minh bạch). Warm-up 30s/100 VUs trước mỗi lần, kết quả warm-up bị bỏ (spec mục 8).

**Độ dài cửa sổ đo.** Đề cố định 20.000 iteration chứ không cố định thời gian, nên cửa sổ đo dài rất khác nhau: `01-index`/không-index **56 s**, `02-protocol` **48–52 s**, còn lại **2,2–5,2 s**. Năm trong mười cấu hình được đo trong khoảng thời gian *ngắn hơn* pha warm-up 30 giây đứng trước nó. Hợp lệ theo spec (đề cố định số iteration), nhưng là ngữ cảnh quan trọng khi đọc p99 và RPS.

**Độ phân tán giữa các lần chạy.** Median che mất biến động. Trường hợp lệch nhất là `01-index-basic`: p95 của ba lần là 4.408,87 / 3.513,99 / 3.501,33 ms — lần đầu cao hơn 25%, và vẫn đạt 100% check. Các cấu hình khác bám sát nhau hơn nhiều.

## Chủ đề #1 — DB Index

| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---|
| Không index | 2.708,63 | 3.513,99 | 4.002,65 | 355 | 0,00% | |
| Có index | 103,38 | 191,79 | 245,71 | 8.640 | 0,00% | |

## Chủ đề #2 — Protocol

| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---|
| HTTP/JSON | 1.201,19 | 3.201,97 | 4.517,77 | 386 | 0,00% | |
| gRPC/protobuf | 978,65 | 3.182,08 | 4.658,17 | 420 | 0,00% | |

**Dữ liệu nhận (bytes received)** — thước đo trực tiếp độ nén của protobuf so với JSON:

| Chế độ | Dữ liệu nhận (MiB) |
|---|---:|
| HTTP/JSON | 3.343,45 |
| gRPC/protobuf | 1.869,24 |

## Chủ đề #3 — Session cache

| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---|
| Auth query Mongo | 157,44 | 213,73 | 269,06 | 6.188 | 0,00% | |
| Auth qua Redis | 104,36 | 205,46 | 293,36 | 8.084 | 0,00% | |

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Auth query Mongo | 60.002 |
| Auth qua Redis | 22.002 |

## Chủ đề #4 — Query cache

| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---|
| Đọc Mongo | 209,03 | 480,44 | 596,31 | 3.856 | 0,00% | |
| Cache Redis | 120,52 | 279,20 | 417,33 | 6.539 | 0,00% | |

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Đọc Mongo | 22.003 |
| Cache Redis | 2.607 |

**Cache hit ratio** — tính từ delta `keyspace_hits`/`keyspace_misses` của Redis (không phải số key còn sống):

| Chế độ | Hit ratio |
|---|---:|
| Đọc Mongo | 95,0% |
| Cache Redis | 96,0% |

## Chủ đề #5 — Deal hot 500 voucher

| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---|
| Đọc rồi $inc | 62,84 | 97,40 | 110,96 | 8.998 | 96,65% | |
| Slot atomic | 82,39 | 112,47 | 464,47 | 6.198 | 97,50% | |

### Số voucher phát ra trên hạn mức 500 — chỉ số quyết định của chủ đề này

| Chế độ | Voucher phát ra (median) | So với hạn mức 500 |
|---|---:|---|
| Đọc rồi $inc | 671 | vượt hạn mức +171 |
| Slot atomic | 500 | đúng 500 |

## Phân tích thủ công

### Chủ đề #1 — Index: thắng lớn, nhưng không phải vì lý do đề bài giả định

p95 giảm **18,3 lần** (3.514 ms → 192 ms), RPS tăng **24,3 lần** (355 → 8.640). Đây là chênh lệch lớn nhất trong cả năm chủ đề.

Nhưng `explain()` cho thấy cơ chế **không phải** "COLLSCAN → IXSCAN" như đề bài mô tả:

| Nhánh | Winning plan | docs examined | keys examined | nReturned |
|---|---|---:|---:|---:|
| Không index | `LIMIT → FETCH → IXSCAN(_id_)` | 3.801 | 3.801 | 20 |
| Có index | `SORT → FETCH → IXSCAN(categoryId_1)` | 75 | 75 | 20 |

**Không nhánh nào quét toàn bộ collection.** Vì truy vấn sắp xếp theo `_id` và index `_id_` luôn tồn tại, MongoDB đi dọc `_id_` theo đúng thứ tự — sort được miễn phí — rồi lọc dần và dừng sớm khi đủ 20 kết quả, chạm 3.801 document. Khi có `categoryId_1`, Mongo đổi chiến lược: lấy đúng 75 document khớp, nhưng khi đó **phải SORT** vì index này không cung cấp thứ tự `_id`.

Lợi ích thật vì vậy là: đổi từ *quét `_id_` dừng sớm không giới hạn* sang *quét `categoryId_1` có giới hạn* — chạm ít hơn **50,7 lần** số document. Và SORT chỉ xuất hiện ở nhánh **cải tiến**, không phải cả hai.

Bằng chứng đầy đủ trong `bench/results/01-explain-basic.json` và `01-explain-opt.json` (đo trên một danh mục cụ thể; 3.801 dao động theo danh mục được bốc, kỳ vọng lý thuyết ≈ 20/75 × 15.000 ≈ 4.000 nên mẫu này mang tính đại diện).

*Lưu ý đọc số:* pool kết nối Mongo giới hạn 200 trong khi tải là 1000 VU, nên p95 chứa phần đáng kể là thời gian xếp hàng chờ kết nối. Điều này **khuếch đại** khác biệt thật chứ không che giấu nó — nhánh chậm giữ kết nối lâu hơn nên hàng đợi dài hơn.

### Chủ đề #2 — Protocol: gRPC thắng ở băng thông, hoà ở độ trễ

| | HTTP/JSON | gRPC/protobuf | Chênh |
|---|---:|---:|---|
| p95 | 3.201,97 ms | 3.182,08 ms | −0,6% (trong sai số) |
| RPS | 386,43 | 419,95 | +8,7% |
| **Dữ liệu nhận** | **3.343,45 MiB** | **1.869,24 MiB** | **−44,1%** |

Kết luận trung thực: ở phép đo này **lợi thế của gRPC gần như hoàn toàn nằm ở kích thước payload, không phải tốc độ.** Với 500 VU bắn vào container giới hạn 2 CPU, cả hai nhánh đều nghẽn ở phía server; chi phí encode/decode và framing của protocol bị lấn át bởi thời gian chờ CPU. Trong môi trường mạng thật — đặc biệt qua Internet hoặc giữa các datacenter — việc giảm 44% byte truyền mới chuyển hoá thành độ trễ.

**Một điều chỉnh quan trọng về phép đo này.** Ở lần đo sơ bộ, chênh lệch byte là 48% (175.002 vs 90.872 bytes). Con số đó **sai** vì JSON chở thêm field `createdAt` mà schema protobuf không khai — 39 bytes × 1.000 item = 22,3% payload JSON. Đã thêm `created_at` vào proto để hai nhánh chở đúng cùng lượng thông tin; con số đúng là **44,1%**. Bài học: khi so sánh hai cách mã hoá, phải kiểm rằng chúng đang mã hoá *cùng một thứ*.

### Chủ đề #3 — Session cache: giảm tải Mongo rõ, giảm độ trễ đuôi thì không

| | Auth qua Mongo | Auth qua Redis | Chênh |
|---|---:|---:|---|
| p50 | 157,44 ms | 104,36 ms | −33,7% |
| p95 | 213,73 ms | 205,46 ms | −3,9% |
| RPS | 6.188 | 8.084 | **+30,6%** |
| **Query Mongo** | **60.002** | **22.002** | **−63,3%** |

Con số 60.002 khớp chính xác lý thuyết: 20.000 request × 3 query (2 cho auth + 1 cho listing). Bật cache còn 22.002 — đúng 20.000 listing cộng **1.000 lần miss × 2 query = 2.000 query** (1.000 VU, mỗi VU miss đúng một lần rồi hit mãi). Số miss 1.000 được ghi trực tiếp trong `-meta.json` của cả ba lần chạy.

Điểm đáng chú ý: **p95 gần như không đổi trong khi RPS tăng 31%.** Cache xoá được 2/3 tải khỏi Mongo, nâng thông lượng rõ rệt, nhưng độ trễ đuôi ở 1000 VU bị chi phối bởi hàng đợi kết nối chứ không phải chi phí từng query. Nói cách khác: cache giúp *hệ thống phục vụ được nhiều hơn*, không giúp *request chậm nhất nhanh hơn*.

**Một phép đo đã bị loại bỏ.** Trong quá trình dựng, có một lần đo cho kết quả "giảm 62% query" bằng cách dùng **một token lặp lại 20 lần**. Kịch bản đó không phản ánh benchmark thật và con số không được dùng. Nghiêm trọng hơn, script ban đầu dùng token **khác nhau cho mỗi iteration** (20.000 token cho đúng 20.000 iteration), khiến cache miss 100% và chủ đề #3 đo *ngược* thứ nó định đo. Đã sửa thành mỗi VU giữ một token — mô hình đúng của "1000 người dùng đồng thời, mỗi người ~20 request", vốn chính là lý do session cache tồn tại.

### Chủ đề #4 — Query cache: hiệu quả nhất về giảm tải DB

| | Đọc Mongo | Cache Redis | Chênh |
|---|---:|---:|---|
| p50 | 209,03 ms | 120,52 ms | −42,3% |
| p95 | 480,44 ms | 279,20 ms | **−41,9%** |
| RPS | 3.856 | 6.539 | **+69,6%** |
| **Query Mongo** | **22.003** | **2.607** | **−88,2%** |

Đây là chủ đề duy nhất mà cache cải thiện **cả** độ trễ đuôi lẫn thông lượng một cách rõ rệt, vì nó loại bỏ chính công việc nặng nhất: truy vấn trả về 100 document thay vì 20.

**Bảng hit ratio ở trên (95,0% vs 96,0%) không phải hit ratio của query cache.** Nó lấy từ `INFO stats` **toàn cục** của Redis, mà session cache bật ở *cả hai* nhánh theo đúng spec. Nhưng tách được chính xác: nhánh Cơ bản chính là baseline thuần của session cache — 19.000 hit / 1.000 miss, giống hệt cả ba lần chạy. Nhánh Cải tiến có 38.369 hit tổng, nên query cache đóng góp **19.369 hit / 631 miss, tức hit ratio riêng là 97,0%** (ba lần: 96,8% / 97,0% / 98,2%). Session chiếm 49,5% tổng hit — thiểu số, không phải phần lớn. Con số 97,0% bám khá sát dự đoán ~99,5% ở spec mục 6, và cao hơn con số 96,0% mà bảng toàn cục hiển thị.

Hai điểm nữa cần nêu rõ:
- Không gian key chỉ khoảng 200 (mỗi danh mục một key, `offset`/`limit` cố định theo đúng ví dụ của đề). Đây là kịch bản lý tưởng hoá; traffic thật với nhiều tổ hợp phân trang sẽ cho hit ratio thấp hơn nhiều.
- Khoảng cách còn lại so với trần lý thuyết **không phải** do TTL 60 giây: cửa sổ đo của nhánh này chỉ **3,1 giây**, không key nào kịp hết hạn. Nguyên nhân thật là khởi động lạnh — `run.sh` gọi `redis_flush` ngay trước khi đo, nên 1.000 VU cùng lúc dội vào một không gian 200 key hoàn toàn rỗng. Số miss đo được (631 / 605 / 365) nằm trên sàn 200 key đúng như kỳ vọng của hiện tượng đua nhau nạp cache, chứ không phải hết hạn.
- `InvalidateProducts` tồn tại và có test, nhưng **không có caller trong production** vì admin không có endpoint sửa/tạo sản phẩm. Không có lần invalidation nào chạy trong lúc đo. Điều này ổn với phạm vi đề bài, nhưng cần nói ra thay vì để người đọc suy đoán.

### Chủ đề #5 — Deal hot: bản nhanh hơn là bản sai

| | Đọc rồi `$inc` | Slot atomic |
|---|---:|---:|
| p95 | 97,40 ms | 112,47 ms |
| RPS | 8.998 | 6.198 |
| **Voucher phát ra** | **671** | **500** |
| **So với hạn mức 500** | **vượt +171 (+34%)** | **đúng 500** |

**Đây là kết quả quan trọng nhất của cả bài tập.** Bản Cơ bản có p95 thấp hơn 15,5% (97,40 so với 112,47 ms) và RPS cao hơn 45% — và phát thừa 171 voucher giảm 90%. Bản Cải tiến chậm hơn và đúng tuyệt đối, ở mọi lần chạy.

Nguyên nhân là một lỗ hổng TOCTOU kinh điển: `claimBasic` đọc `availableCount > 0` rồi mới `$inc` ở một thao tác riêng. Giữa hai bước có một khoảng trống, và dưới 500 VU đồng thời nhiều goroutine cùng đọc được "còn hàng" rồi cùng trừ. Bản slot dùng `findOneAndUpdate` trên một slot còn trống — atomic ở mức document, nên số lần thành công không bao giờ vượt số slot đã tạo sẵn, bất kể mức đồng thời.

Trong test đơn vị với hạn mức 50 và 1000 goroutine, chênh lệch còn kịch tính hơn: bản Cơ bản phát ra 667–1000 voucher còn bản Cải tiến phát ra đúng 50, nhất quán qua chín lần chạy được ghi nhận.

**Ba điều phải nói rõ để không hiểu sai bảng số:**

1. **Tỉ lệ "lỗi" ~97% ở cả hai nhánh không phải lỗi.** Đó là `http_req_failed` đếm mọi phản hồi không phải 2xx. Sau khi voucher được nhận hết, khoảng 19.300–19.500 request còn lại đúng ra *phải* nhận `410 Gone` hoặc `409 Conflict`. Toàn bộ 30 lần chạy đều đạt 100% check hợp lệ, không lần nào bị gắn `checksWarning`.

2. **Nhánh Cải tiến đang bị thiệt trong phép đo.** `findOneAndUpdate` sắp xếp theo `slotIndex` trong khi index có sẵn là `{voucherId, userId}`, nên mỗi lần claim phải SORT nhỏ trên các slot còn trống. Độ trễ của nhánh slot **không** phải đặc tính cố hữu của phương pháp; mở rộng index thành `{voucherId, userId, slotIndex}` sẽ xoá phần này.

3. **RPS tổng bị chi phối bởi đường "hết hàng", không phải đường tranh chấp.** Khoảng 19.300–19.500 trong 20.000 iteration chạy sau khi voucher đã hết; ở đó bản Cơ bản tốn 1 thao tác Mongo còn bản slot tốn 2. Muốn so sánh chi phí thật của việc cấp phát, phải tách riêng cửa sổ 500 request đầu.

4. **p99 của nhánh slot (464 ms) gấp 4,1 lần p95 của chính nó (112 ms)** — con số bất thường nhất trong cả báo cáo, ổn định qua cả ba lần chạy (460 / 465 / 464 ms). Nhánh Cơ bản không có vách này (p95 97, p99 111). Lời giải thích nằm ngay trong cấu trúc phép đo và nó **củng cố** hai điểm trên: khoảng 500 lần claim có tranh chấp chiếm đúng 2,5% của 20.000 iteration, tức rơi trọn vào dải p97,5–p100. p99 vì vậy nằm *trong* cửa sổ tranh chấp còn p95 nằm ở cửa sổ đã hết hàng. Đây là chi phí thật của cấp phát atomic dưới tranh chấp, chỉ lộ ra ở đuôi phân phối.

---

## Hai sai lệch so với đề bài

**1. Đề viết "`$upsert` của MongoDB" — operator này không tồn tại.**
Thứ gần nhất là *option* `upsert: true`, thường đi cùng `$setOnInsert`. Quan trọng hơn: `upsert: true` kèm unique index `{voucherId, userId}` chỉ chặn được việc **cùng một user nhận hai lần**; nó **không** chặn được việc phát vượt trần 500, vì mỗi user là một key khác nhau nên upsert luôn thành công. Giải pháp áp dụng bám vế còn lại của đề ("tạo sẵn 500 slot voucher trong database"): slot pre-allocate + `findOneAndUpdate` atomic để chặn trần, **cộng thêm** unique index để chống nhận trùng.

**2. Dataset 15.000 sản phẩm nhỏ hơn ngưỡng khiến COLLSCAN thành nút thắt.**
Với truy vấn sắp xếp theo `_id`, MongoDB không bao giờ chọn COLLSCAN — nó dùng index `_id_` sẵn có. Chênh lệch đo được vẫn rất lớn (18,3×) nên không cần chạy thêm biến thể 150.000 sản phẩm, nhưng cơ chế khác với điều đề bài mô tả, và mục chủ đề #1 ở trên đã trình bày đúng cơ chế thật.

---

## Kết luận từng chủ đề — khi nào đáng làm

| # | Chủ đề | Kết quả | Đáng làm khi |
|---|---|---|---|
| 1 | DB Index | p95 −94,5%, RPS ×24,3 | **Luôn luôn.** Chi phí gần bằng 0, lợi ích lớn nhất trong cả năm. Đây là thứ cần làm trước khi nghĩ đến cache. |
| 2 | gRPC | byte −44,1%, độ trễ ngang nhau | Khi **băng thông** là ràng buộc: giao tiếp giữa service qua mạng, client di động, payload lớn. Nếu nghẽn ở CPU server thì đổi protocol không giúp gì. |
| 3 | Session cache | query Mongo −63,3%, RPS +30,6%, p95 −3,9% | Khi DB là nút thắt và một user gửi nhiều request. Lưu ý nó nâng **thông lượng** chứ không rút ngắn độ trễ đuôi. |
| 4 | Query cache | query Mongo −88,2%, RPS +69,6%, p95 −41,9% | Khi có tập truy vấn nóng lặp lại. Hiệu quả nhất **sau khi đã đánh index đúng** — nhưng đổi lại là dữ liệu cũ trong TTL và gánh nặng invalidation. |
| 5 | Cấp phát atomic | p95 cao hơn 15,5%, nhưng **đúng** | **Luôn luôn, khi có hạn mức.** Đây không phải đánh đổi hiệu năng mà là đánh đổi giữa nhanh-và-sai với chậm-và-đúng. Phát thừa 171 voucher giảm 90% tốn kém hơn nhiều so với 15 ms p95. |

**Bài học chung rút ra từ năm phép đo:** ba trong số đó (#1, #3, #4) cho thấy nút thắt thật nằm ở **số lượng công việc đẩy xuống database**, không phải ở tầng ứng dụng. Chủ đề #2 cho thấy một tối ưu có thể thắng rõ ràng ở một chiều (băng thông) mà hoàn toàn không đổi ở chiều khác (độ trễ), tuỳ vào chỗ đang nghẽn. Và chủ đề #5 cho thấy chỉ số quan trọng nhất đôi khi không phải hiệu năng.
