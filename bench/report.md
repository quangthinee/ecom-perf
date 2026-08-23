# Kết quả benchmark — ecom-perf

_Sinh tự động bởi `bench/summarize.mjs` — không chỉnh sửa tay phần bảng biểu bên dưới, chạy lại script thay vì sửa trực tiếp._

## Môi trường đo

Giới hạn container (đọc từ `docker-compose.yml`): `api` 2 cpu / 1g · `mongo` 2 cpu / 2g · `redis` 1 cpu / 512m · k6 chạy trên host.

> ⚠️ **TODO (điền tay):** model CPU, dung lượng RAM, phiên bản Docker Desktop của máy đo — spec mục 8 yêu cầu ghi kèm các thông tin này, nhưng script không có cách nào tự xác định đáng tin cậy nên để trống.

Mỗi cấu hình dự kiến chạy 3 lần, bảng dưới lấy **median**. Warm-up 30s/100 VUs trước mỗi lần, kết quả warm-up bị bỏ (spec mục 8).

## Chủ đề #1 — DB Index

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Không index | 2.698,67 | 3.701,17 | 3.577,01 – 4.694,43 | 4.704,65 | 355 | 0,00% | |
| Có index | 110,29 | 200,05 | 190,28 – 206,07 | 260,98 | 7.846 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Không index | 8,81 | 112,99 | 0,67 |
| Có index | 5,17 | 4,87 | 0,06 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Không index | 93,5 | 482,8 | 6,2 |
| Có index | 132,0 | 482,8 | 5,7 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 102 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

## Chủ đề #2 — Protocol

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| HTTP/JSON | 1.276,63 | 3.402,81 | 3.106,06 – 3.469,90 | 4.991,72 | 371 | 0,00% | |
| gRPC/protobuf | 1.085,43 | 3.177,33 | 2.777,22 – 3.370,38 | 4.867,93 | 416 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| HTTP/JSON | 107,65 | 22,90 | 0,71 |
| gRPC/protobuf | 96,11 | 24,68 | 0,76 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| HTTP/JSON | 376,7 | 499,2 | 5,5 |
| gRPC/protobuf | 519,2 | 495,2 | 5,1 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 256 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Dữ liệu nhận (bytes received)** — thước đo trực tiếp độ nén của protobuf so với JSON:

| Chế độ | Dữ liệu nhận (MiB) |
|---|---:|
| HTTP/JSON | 3.343,45 |
| gRPC/protobuf | 1.869,24 |

## Chủ đề #3 — Session cache

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Auth query Mongo | 181,96 | 242,40 | 220,40 – 272,59 | 284,81 | 5.520 | 0,00% | |
| Auth qua Redis | 106,35 | 199,31 | 194,55 – 228,57 | 292,38 | 8.262 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Auth query Mongo | 7,30 | 7,34 | 0,07 |
| Auth qua Redis | 4,96 | 4,25 | 0,40 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Auth query Mongo | 116,9 | 499,0 | 5,1 |
| Auth qua Redis | 153,6 | 488,9 | 6,3 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 25 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Auth query Mongo | 60.003 |
| Auth qua Redis | 22.002 |

## Chủ đề #4 — Query cache

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Đọc Mongo | 260,65 | 499,84 | 493,03 – 572,20 | 649,50 | 3.540 | 0,00% | |
| Cache Redis | 128,66 | 307,10 | 291,10 – 331,58 | 519,15 | 5.800 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc Mongo | 11,41 | 6,00 | 0,52 |
| Cache Redis | 6,68 | 0,74 | 0,79 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc Mongo | 174,6 | 498,9 | 6,4 |
| Cache Redis | 137,7 | 541,9 | 13,7 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 34 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Đọc Mongo | 22.003 |
| Cache Redis | 2.460 |

**Cache hit ratio** — tính từ delta `keyspace_hits`/`keyspace_misses` của Redis (không phải số key còn sống):

| Chế độ | Hit ratio |
|---|---:|
| Đọc Mongo | 95,0% |
| Cache Redis | 96,4% |

## Chủ đề #5 — Deal hot 500 voucher

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Đọc rồi $inc | 58,95 | 101,81 | 90,89 – 145,22 | 127,66 | 8.945 | 96,87% | |
| Slot atomic | 87,12 | 138,38 | 126,39 – 156,91 | 443,80 | 5.730 | 97,50% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc rồi $inc | 4,52 | 4,38 | 0,57 |
| Slot atomic | 5,56 | 7,27 | 0,65 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc rồi $inc | 80,4 | 494,6 | 11,4 |
| Slot atomic | 84,4 | 500,3 | 11,3 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 23 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

### Số voucher phát ra trên hạn mức 500 — chỉ số quyết định của chủ đề này

| Chế độ | Voucher phát ra (median) | So với hạn mức 500 |
|---|---:|---|
| Đọc rồi $inc | 627 | vượt hạn mức +127 |
| Slot atomic | 500 | đúng 500 |

## Phân tích thủ công

> **TODO — điền tay, không sinh tự động.** Xem Task 7 Step 4: bằng chứng `explain()` chủ đề #1, ghi chú thắng/thua chủ đề #2, ghi chú hit ratio chủ đề #4, hai sai lệch so với đề (mục 7 của spec), kết luận từng chủ đề.
