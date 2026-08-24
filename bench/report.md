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

## Chủ đề #1 — DB Index · cửa sổ đo dài

_Cùng hệ thống, cùng mức tải, nhưng đo trong 60 giây thay vì 2–5 giây._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Không index | 2.603,41 | 4.382,89 | 4.190,68 – 6.596,07 | 5.587,90 | 354 | 0,00% | |
| Có index | 104,34 | 209,09 | 206,16 – 212,81 | 304,45 | 8.323 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Không index | 9,16 | 125,14 | 0,75 |
| Có index | 119,88 | 103,31 | 1,04 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Không index | 95,4 | 508,4 | 7,1 |
| Có index | 167,1 | 523,2 | 6,8 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 304 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

## Chủ đề #2 — Protocol · cửa sổ đo dài

_Cùng hệ thống, cùng mức tải, nhưng đo trong 60 giây thay vì 2–5 giây._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| HTTP/JSON | 1.294,67 | 3.085,50 | 3.071,56 – 6.728,52 | 4.694,37 | 375 | 0,00% | |
| gRPC/protobuf | 1.014,98 | 3.031,95 | 2.771,50 – 3.339,14 | 4.501,20 | 416 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| HTTP/JSON | 121,61 | 25,42 | 0,77 |
| gRPC/protobuf | 121,73 | 28,62 | 0,87 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| HTTP/JSON | 411,8 | 516,5 | 5,9 |
| gRPC/protobuf | 625,7 | 522,8 | 6,0 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 309 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Dữ liệu nhận (bytes received)** — thước đo trực tiếp độ nén của protobuf so với JSON:

| Chế độ | Dữ liệu nhận (MiB) |
|---|---:|
| HTTP/JSON | 3.822,90 |
| gRPC/protobuf | 2.367,76 |

## Chủ đề #3 — Session cache · cửa sổ đo dài

_Cùng hệ thống, cùng mức tải, nhưng đo trong 60 giây thay vì 2–5 giây._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Auth query Mongo | 170,04 | 256,40 | 238,99 – 261,13 | 298,40 | 6.102 | 0,00% | |
| Auth qua Redis | 104,39 | 228,75 | 222,15 – 232,97 | 311,30 | 8.365 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Auth query Mongo | 119,70 | 112,68 | 0,85 |
| Auth qua Redis | 120,05 | 98,05 | 9,03 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Auth query Mongo | 153,7 | 516,5 | 5,6 |
| Auth qua Redis | 207,0 | 515,4 | 6,9 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 301 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Auth query Mongo | 1.100.523 |
| Auth qua Redis | 504.853 |

## Chủ đề #4 — Query cache · cửa sổ đo dài

_Cùng hệ thống, cùng mức tải, nhưng đo trong 60 giây thay vì 2–5 giây._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Đọc Mongo | 205,35 | 508,09 | 504,62 – 509,09 | 672,37 | 3.811 | 0,00% | |
| Cache Redis | 112,19 | 297,73 | 283,54 – 299,33 | 335,70 | 7.301 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc Mongo | 120,27 | 53,98 | 4,86 |
| Cache Redis | 120,23 | 6,57 | 12,32 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc Mongo | 201,6 | 518,3 | 6,8 |
| Cache Redis | 117,8 | 489,9 | 14,4 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 305 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Đọc Mongo | 231.480 |
| Cache Redis | 2.531 |

**Cache hit ratio** — tính từ delta `keyspace_hits`/`keyspace_misses` của Redis (không phải số key còn sống):

| Chế độ | Hit ratio |
|---|---:|
| Đọc Mongo | 99,6% |
| Cache Redis | 99,8% |

## Chủ đề #5 — Deal hot 500 voucher · cửa sổ đo dài

_Cùng hệ thống, cùng mức tải, nhưng đo trong 60 giây thay vì 2–5 giây._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Đọc rồi $inc | 16,09 | 70,01 | 69,45 – 70,80 | 83,78 | 19.009 | 99,95% | |
| Slot atomic | 29,13 | 92,39 | 92,30 – 93,63 | 107,01 | 11.398 | 99,93% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc rồi $inc | 119,95 | 92,27 | 13,92 |
| Slot atomic | 100,77 | 120,29 | 9,45 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc rồi $inc | 86,1 | 485,4 | 12,2 |
| Slot atomic | 90,9 | 487,5 | 11,5 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 303 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

### Số voucher phát ra trên hạn mức 500 — chỉ số quyết định của chủ đề này

| Chế độ | Voucher phát ra (median) | So với hạn mức 500 |
|---|---:|---|
| Đọc rồi $inc | 568 | vượt hạn mức +68 |
| Slot atomic | 500 | đúng 500 |

## Chủ đề #1 — DB Index · mô hình mở

_Nhịp request đến cố định, không phụ thuộc server có kịp hay không — chỉ số quyết định là số iteration bị bỏ rơi._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Không index | 11.095,54 | 12.190,85 | 12.090,51 – 12.895,58 | 12.704,07 | 356 | 0,00% | |
| Có index | 0,41 | 1,00 | 0,99 – 1,02 | 1,72 | 1.500 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Không index | 10,62 | 142,88 | 0,83 |
| Có index | 21,64 | 16,36 | 0,63 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Không index | 359,9 | 391,8 | 7,1 |
| Có index | 18,2 | 384,1 | 6,6 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 307 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Iteration bị bỏ rơi** — số request k6 đáng lẽ phải gửi theo nhịp đã định nhưng hệ thống không tiêu hoá kịp. Đây là chỉ số quyết định của mô hình mở: ở mô hình đóng nó luôn bằng 0 theo định nghĩa, nên mọi quá tải đều bị giấu vào độ trễ.

| Chế độ | Iteration bị bỏ rơi |
|---|---:|
| Không index | 64.605 |
| Có index | — |

## Chủ đề #2 — Protocol · mô hình mở

_Nhịp request đến cố định, không phụ thuộc server có kịp hay không — chỉ số quyết định là số iteration bị bỏ rơi._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| HTTP/JSON | 4,97 | 19,83 | 12,04 – 22,18 | 38,14 | 400 | 0,00% | |
| gRPC/protobuf | 3,64 | 6,13 | 6,13 – 6,34 | 8,08 | 400 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| HTTP/JSON | 92,34 | 17,30 | 0,69 |
| gRPC/protobuf | 73,37 | 17,81 | 0,70 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| HTTP/JSON | 59,8 | 385,2 | 6,6 |
| gRPC/protobuf | 89,1 | 385,7 | 6,4 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 306 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Dữ liệu nhận (bytes received)** — thước đo trực tiếp độ nén của protobuf so với JSON:

| Chế độ | Dữ liệu nhận (MiB) |
|---|---:|
| HTTP/JSON | 4.012,14 |
| gRPC/protobuf | 2.243,15 |

**Iteration bị bỏ rơi** — số request k6 đáng lẽ phải gửi theo nhịp đã định nhưng hệ thống không tiêu hoá kịp. Đây là chỉ số quyết định của mô hình mở: ở mô hình đóng nó luôn bằng 0 theo định nghĩa, nên mọi quá tải đều bị giấu vào độ trễ.

| Chế độ | Iteration bị bỏ rơi |
|---|---:|
| HTTP/JSON | — |
| gRPC/protobuf | — |

## Chủ đề #3 — Session cache · mô hình mở

_Nhịp request đến cố định, không phụ thuộc server có kịp hay không — chỉ số quyết định là số iteration bị bỏ rơi._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Auth query Mongo | 731,47 | 881,36 | 865,73 – 895,48 | 960,52 | 5.177 | 0,00% | |
| Auth qua Redis | 0,54 | 3,35 | 2,64 – 6,02 | 27,89 | 6.991 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Auth query Mongo | 119,44 | 117,07 | 0,92 |
| Auth qua Redis | 99,38 | 67,58 | 10,46 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Auth query Mongo | 460,7 | 393,6 | 6,3 |
| Auth qua Redis | 84,6 | 390,4 | 7,5 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 306 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Auth query Mongo | 939.685 |
| Auth qua Redis | 420.424 |

**Iteration bị bỏ rơi** — số request k6 đáng lẽ phải gửi theo nhịp đã định nhưng hệ thống không tiêu hoá kịp. Đây là chỉ số quyết định của mô hình mở: ở mô hình đóng nó luôn bằng 0 theo định nghĩa, nên mọi quá tải đều bị giấu vào độ trễ.

| Chế độ | Iteration bị bỏ rơi |
|---|---:|
| Auth query Mongo | 106.778 |
| Auth qua Redis | 511 |

## Chủ đề #4 — Query cache · mô hình mở

_Nhịp request đến cố định, không phụ thuộc server có kịp hay không — chỉ số quyết định là số iteration bị bỏ rơi._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Đọc Mongo | 1.187,39 | 1.625,20 | 1.619,90 – 1.694,87 | 2.102,34 | 3.110 | 0,00% | |
| Cache Redis | 0,48 | 0,94 | 0,92 – 0,94 | 2,72 | 5.000 | 0,00% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc Mongo | 122,21 | 54,35 | 4,70 |
| Cache Redis | 83,00 | 6,32 | 14,83 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc Mongo | 536,3 | 387,7 | 7,8 |
| Cache Redis | 40,1 | 384,8 | 12,9 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 307 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Delta `opcounters.query` trên Mongo** trong lần chạy (spec mục 6):

| Chế độ | Query Mongo phát sinh |
|---|---:|
| Đọc Mongo | 197.812 |
| Cache Redis | 649 |

**Cache hit ratio** — tính từ delta `keyspace_hits`/`keyspace_misses` của Redis (không phải số key còn sống):

| Chế độ | Hit ratio |
|---|---:|
| Đọc Mongo | 97,9% |
| Cache Redis | 99,9% |

**Iteration bị bỏ rơi** — số request k6 đáng lẽ phải gửi theo nhịp đã định nhưng hệ thống không tiêu hoá kịp. Đây là chỉ số quyết định của mô hình mở: ở mô hình đóng nó luôn bằng 0 theo định nghĩa, nên mọi quá tải đều bị giấu vào độ trễ.

| Chế độ | Iteration bị bỏ rơi |
|---|---:|
| Đọc Mongo | 110.209 |
| Cache Redis | — |

## Chủ đề #5 — Deal hot 500 voucher · mô hình mở

_Nhịp request đến cố định, không phụ thuộc server có kịp hay không — chỉ số quyết định là số iteration bị bỏ rơi._

| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |
|---|---:|---:|---:|---:|---:|---:|---|
| Đọc rồi $inc | 0,33 | 1,14 | 1,10 – 1,15 | 7,40 | 6.998 | 99,88% | |
| Slot atomic | 0,53 | 174,33 | 129,74 – 183,14 | 358,65 | 6.891 | 99,88% | |

**CPU tiêu tốn trong lần chạy (giây)** — delta `cpu.stat/usage_usec` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc rồi $inc | 57,31 | 31,92 | 10,66 |
| Slot atomic | 83,06 | 74,62 | 10,92 |

**RAM đỉnh quan sát được (MiB)** — `anon` trong `memory.stat`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:

| Chế độ | `api` | `mongo` | `redis` |
|---|---:|---:|---:|
| Đọc rồi $inc | 57,3 | 386,1 | 11,2 |
| Slot atomic | 218,9 | 392,0 | 10,9 |

> **Đọc cột RAM như một cận dưới.** `memory.peak` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và `mongo`/`redis` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu `memory.current` mỗi 0,2 s (median 306 mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá `memPeakMib` trong `-meta.json`; với `mongo` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.

**Iteration bị bỏ rơi** — số request k6 đáng lẽ phải gửi theo nhịp đã định nhưng hệ thống không tiêu hoá kịp. Đây là chỉ số quyết định của mô hình mở: ở mô hình đóng nó luôn bằng 0 theo định nghĩa, nên mọi quá tải đều bị giấu vào độ trễ.

| Chế độ | Iteration bị bỏ rơi |
|---|---:|
| Đọc rồi $inc | 105 |
| Slot atomic | 6.517 |

### Số voucher phát ra trên hạn mức 500 — chỉ số quyết định của chủ đề này

| Chế độ | Voucher phát ra (median) | So với hạn mức 500 |
|---|---:|---|
| Đọc rồi $inc | 502 | vượt hạn mức +2 |
| Slot atomic | 500 | đúng 500 |

## Phân tích thủ công

> **TODO — điền tay, không sinh tự động.** Xem Task 7 Step 4: bằng chứng `explain()` chủ đề #1, ghi chú thắng/thua chủ đề #2, ghi chú hit ratio chủ đề #4, hai sai lệch so với đề (mục 7 của spec), kết luận từng chủ đề.
