# ecom-perf — Benchmark Harness Implementation Plan (Plan 2/2)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Đo và so sánh Cơ bản vs Cải tiến trên 5 chủ đề tối ưu, cho ra `bench/report.md` và một trang biểu đồ HTML.

**Architecture:** k6 chạy trên host (ngoài docker-compose) bắn vào `api` container đã bị giới hạn CPU. Một script bash `bench/run.sh` điều phối: set env → recreate container → bật/tắt index → FLUSHALL → warm-up → chạy k6 → thu chỉ số phụ từ Mongo/Redis → lưu JSON. Mỗi cấu hình chạy 3 lần, lấy median.

**Tech Stack:** k6 (kèm module `k6/net/grpc`) · bash · `mongosh` và `redis-cli` qua `docker compose exec` · Node 24 để tổng hợp báo cáo

**Spec:** `docs/superpowers/specs/2026-08-17-ecom-perf-design.md`

**Prerequisite:** Plan 1 (`docs/superpowers/plans/2026-08-17-ecom-perf-app.md`) đã hoàn tất — app chạy được, `make seed` sinh xong `bench/data/categories.json` và `bench/data/tokens.json`.

## Global Constraints

- Máy chạy bench: **Apple M4 Pro, 12 core, 24 GB RAM**, macOS Darwin 25.5.0, Docker Desktop (compose v2.34). Con số này **phải** xuất hiện trong report — không có nó thì kết quả không tái lập được.
- Giới hạn container (đặt ở Plan 1): `api` 2 cpu / 1g · `mongo` 2 cpu / 2g · `redis` 1 cpu / 512m. k6 dùng phần còn lại.
- **Cổng host nằm ở dải riêng** vì máy này chạy sẵn stack `cxg-infra` chiếm 8080 và 6379: api HTTP `18080`, api gRPC `19090`, mongo `37017`, redis `16379`. Mọi `BASE_URL` mặc định là `http://localhost:18080`, `GRPC_ADDR` mặc định là `localhost:19090`. Cổng trong container giữ chuẩn nên `docker compose exec` vẫn dùng lệnh bình thường.
- Tải theo đúng đề: chủ đề #1, #3, #4 = **1000 VUs / 20.000 iterations**; chủ đề #2 và #5 = **500 VUs / 20.000 iterations**.
- Executor thống nhất: `shared-iterations`, `maxDuration: '15m'`. Dùng chung một executor cho HTTP lẫn gRPC là điều kiện để chủ đề #2 so sánh 1:1.
- Warm-up trước mỗi lần đo: 30 giây / 100 VUs, **kết quả bị bỏ**.
- Mỗi cấu hình chạy **3 lần**; report lấy **median**.
- Tên file kết quả: `bench/results/<topic>-<mode>-run<N>.json` (ví dụ `01-index-basic-run2.json`).
- Endpoint chuẩn giữa các chủ đề: chủ đề #1, #3, #4 đều gọi `GET /api/products?categoryId=...`, khác nhau ở header auth và ở flag — đúng như spec mục 6.

## File Structure

| File | Trách nhiệm |
|---|---|
| `bench/k6/lib/options.js` | định nghĩa executor dùng chung, tránh mỗi script tự chế một kiểu |
| `bench/k6/lib/data.js` | nạp `categories.json` / `tokens.json` qua `SharedArray` |
| `bench/k6/01-index.js` | chủ đề #1 |
| `bench/k6/02-protocol-http.js` | chủ đề #2, nhánh HTTP |
| `bench/k6/02-protocol-grpc.js` | chủ đề #2, nhánh gRPC |
| `bench/k6/03-session-cache.js` | chủ đề #3 |
| `bench/k6/04-query-cache.js` | chủ đề #4 |
| `bench/k6/05-voucher.js` | chủ đề #5 |
| `bench/lib/mongo.sh` | bật/tắt index, đọc `opcounters`, đếm claim, reset voucher |
| `bench/run.sh` | orchestrator một lần chạy |
| `bench/run-all.sh` | chạy toàn bộ 11 cấu hình × 3 lần |
| `bench/summarize.mjs` | gom JSON → bảng median → `report.md` + `report.html` |

---

## Task B1: Cài k6, thư viện dùng chung, smoke test

**Files:**
- Create: `bench/k6/lib/options.js`, `bench/k6/lib/data.js`, `bench/k6/00-smoke.js`
- Modify: `Makefile`

**Interfaces:**
- Produces:
  - `export function sharedIterations(vus, iterations)` → object `options` hợp lệ cho k6
  - `export const WARMUP` → options cho pha warm-up (30s / 100 VUs)
  - `export const categoryIds` → `SharedArray` 200 chuỗi hex
  - `export const tokens` → `SharedArray` 20.000 chuỗi
  - `export function pickCategory()` → một categoryId ngẫu nhiên
  - `export function uniqueToken()` → token **không trùng lặp** trong toàn bộ lần chạy, dựa trên `exec.scenario.iterationInTest`

`uniqueToken()` là bắt buộc cho chủ đề #5: mỗi iteration phải là một user khác nhau, nếu không kết quả oversell sẽ bị unique index che mất.

- [ ] **Step 1: Cài k6 và xác minh có module gRPC**

```bash
brew install k6
k6 version
```
Expected: in ra phiên bản ≥ v0.49 (mốc `k6/net/grpc` trở thành module chính thức).

- [ ] **Step 2: Viết `bench/k6/lib/options.js`**

```js
// Executor dùng chung cho MỌI chủ đề. Cùng một định nghĩa tải và cùng một cách
// tính p95 là điều kiện để các con số so sánh được với nhau — đặc biệt ở chủ
// đề #2, nơi HTTP và gRPC phải chịu đúng cùng một hình dạng tải.
export function sharedIterations(vus, iterations) {
  return {
    discardResponseBodies: false,
    scenarios: {
      main: {
        executor: 'shared-iterations',
        vus,
        iterations,
        maxDuration: '15m',
      },
    },
  }
}

export const WARMUP = {
  scenarios: {
    warmup: {
      executor: 'constant-vus',
      vus: 100,
      duration: '30s',
    },
  },
}
```

- [ ] **Step 3: Viết `bench/k6/lib/data.js`**

```js
import { SharedArray } from 'k6/data'
import exec from 'k6/execution'

// SharedArray nạp một lần cho toàn bộ VU thay vì mỗi VU một bản sao —
// với 20k token thì đây là khác biệt giữa vài MB và vài GB RAM.
export const categoryIds = new SharedArray('categoryIds', () =>
  JSON.parse(open('../../data/categories.json')),
)

export const tokens = new SharedArray('tokens', () =>
  JSON.parse(open('../../data/tokens.json')),
)

export function pickCategory() {
  return categoryIds[Math.floor(Math.random() * categoryIds.length)]
}

// Mỗi iteration trong toàn bộ lần chạy nhận một token KHÁC NHAU.
// iterationInTest là bộ đếm toàn cục, không phải theo VU, nên không đụng nhau.
export function uniqueToken() {
  return tokens[exec.scenario.iterationInTest % tokens.length]
}
```

- [ ] **Step 4: Viết `bench/k6/00-smoke.js`**

```js
import http from 'k6/http'
import { check } from 'k6'
import { pickCategory, uniqueToken } from './lib/data.js'

export const options = {
  scenarios: { smoke: { executor: 'shared-iterations', vus: 5, iterations: 20 } },
}

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(`${BASE}/api/products?categoryId=${pickCategory()}&limit=20`)
  check(res, {
    'status 200': (r) => r.status === 200,
    'trả về mảng': (r) => Array.isArray(r.json()),
  })

  const authed = http.get(`${BASE}/api/products?limit=5`, {
    headers: { Authorization: `Bearer ${uniqueToken()}` },
  })
  check(authed, { 'auth status 200': (r) => r.status === 200 })
}
```

- [ ] **Step 5: Chạy smoke test**

Run:
```bash
make up && sleep 15
make seed
k6 run bench/k6/00-smoke.js
```
Expected: `checks_succeeded 100.00%`, không có request lỗi. Nếu `auth status 200` fail thì `tokens.json` chưa khớp với dữ liệu trong DB — chạy lại `make seed`.

- [ ] **Step 6: Thêm target Makefile**

```makefile
.PHONY: bench-smoke
bench-smoke:
	k6 run bench/k6/00-smoke.js
```

- [ ] **Step 7: Commit**

```bash
git add bench/k6 Makefile
git commit -m "chore: cài k6, thư viện tải dùng chung và smoke test"
```

---

## Task B2: Chủ đề #1 — DB Index

**Files:**
- Create: `bench/k6/01-index.js`, `bench/lib/mongo.sh`

**Interfaces:**
- Consumes: `sharedIterations`, `pickCategory` (Task B1)
- Produces:
  - `bench/lib/mongo.sh` export các hàm bash: `mongo_eval <js>`, `index_on`, `index_off`, `index_state`, `explain_products <categoryId>`, `opcounters_query`, `count_claims`, `reset_vouchers`
  - Chỉ số phụ ghi kèm kết quả: output `explain()` ở cả hai chế độ

Chủ đề này **không gửi header auth** — theo spec mục 2.3, như vậy chi phí auth bị loại hoàn toàn khỏi phép đo index.

- [ ] **Step 1: Viết `bench/lib/mongo.sh`**

```bash
#!/usr/bin/env bash
# Các hàm thao tác trực tiếp với Mongo/Redis phục vụ đo đạc.
# Source file này, không chạy trực tiếp.

DB="${MONGO_DB:-ecom}"

mongo_eval() {
  docker compose exec -T mongo mongosh --quiet "$DB" --eval "$1"
}

index_on() {
  mongo_eval 'db.products.createIndex({categoryId: 1})' >/dev/null
  echo "index products.categoryId: BẬT"
}

index_off() {
  # dropIndex ném lỗi nếu index không tồn tại — nuốt lỗi để hàm idempotent.
  mongo_eval 'try { db.products.dropIndex("categoryId_1") } catch (e) {}' >/dev/null
  echo "index products.categoryId: TẮT"
}

index_state() {
  mongo_eval 'db.products.getIndexes().some(i => i.name === "categoryId_1") ? "on" : "off"'
}

explain_products() {
  mongo_eval "JSON.stringify(db.products.find({categoryId: ObjectId('$1')}).limit(20).explain('executionStats').executionStats)"
}

opcounters_query() {
  mongo_eval 'db.serverStatus().opcounters.query'
}

count_claims() {
  mongo_eval 'db.user_vouchers.countDocuments({})'
}

# reset_vouchers đưa dữ liệu voucher về đúng trạng thái đầu: 500 suất, 500 slot
# trống, không có claim nào. Bắt buộc gọi trước mỗi lần chạy chủ đề #5.
reset_vouchers() {
  mongo_eval '
    db.user_vouchers.deleteMany({});
    db.vouchers.updateOne({code: "DEALHOT90"}, {$set: {availableCount: 500}});
    db.voucher_slots.updateMany({}, {$set: {userId: null, claimedAt: null}});
    "reset xong: " + db.voucher_slots.countDocuments({userId: null}) + " slot trống";
  '
}

redis_flush() {
  docker compose exec -T redis redis-cli FLUSHALL >/dev/null
  echo "redis: đã FLUSHALL"
}
```

```bash
chmod +x bench/lib/mongo.sh
```

- [ ] **Step 2: Kiểm chứng các hàm hoạt động**

Run:
```bash
source bench/lib/mongo.sh
index_off && index_state
index_on  && index_state
reset_vouchers
opcounters_query
```
Expected: lần lượt in `off`, `on`, `reset xong: 500 slot trống`, và một số nguyên.

- [ ] **Step 3: Viết `bench/k6/01-index.js`**

```js
import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'
import { pickCategory } from './lib/data.js'

// Chủ đề #1: 1000 CCR / 20k request, lấy danh sách sản phẩm theo danh mục.
// KHÔNG gửi Authorization — auth là biến của chủ đề #3, phải loại khỏi đây.
export const options = sharedIterations(1000, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=20`,
    { tags: { topic: '01-index' } },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
```

- [ ] **Step 4: Chạy thử một lần ở mỗi chế độ**

Run:
```bash
source bench/lib/mongo.sh
mkdir -p bench/results

index_off
k6 run --summary-export=bench/results/tmp-basic.json bench/k6/01-index.js

index_on
k6 run --summary-export=bench/results/tmp-opt.json bench/k6/01-index.js

python3 -c "
import json
for m in ('basic','opt'):
    d = json.load(open(f'bench/results/tmp-{m}.json'))['metrics']['http_req_duration']
    print(m, 'p95 =', round(d['p(95)'],2), 'ms')
"
```
Expected: `p95` của `opt` **nhỏ hơn rõ rệt** so với `basic`. Nếu chênh lệch dưới 10%, dừng lại và xem mục "Xử lý khi delta quá nhỏ" ở cuối plan trước khi chạy tiếp.

- [ ] **Step 5: Lưu bằng chứng `explain()`**

Run:
```bash
source bench/lib/mongo.sh
CAT=$(python3 -c "import json;print(json.load(open('bench/data/categories.json'))[0])")

index_off
explain_products "$CAT" > bench/results/01-explain-basic.json

index_on
explain_products "$CAT" > bench/results/01-explain-opt.json

python3 -c "
import json
for m in ('basic','opt'):
    d = json.loads(open(f'bench/results/01-explain-{m}.json').read().strip().strip('\"').replace('\\\\\"','\"'))
    print(m, '| docs examined:', d['totalDocsExamined'], '| keys examined:', d['totalKeysExamined'])
"
```
Expected: `basic` có `totalDocsExamined: 15000` và `totalKeysExamined: 0` (COLLSCAN); `opt` có `totalDocsExamined: 20` và `totalKeysExamined: 20` (IXSCAN). **Đây là bằng chứng mạnh nhất của chủ đề #1** — giữ nguyên hai file này cho report.

- [ ] **Step 6: Dọn file tạm và commit**

```bash
rm -f bench/results/tmp-*.json
git add bench/k6/01-index.js bench/lib/mongo.sh
git commit -m "feat: bench chủ đề #1 (DB index) và helper thao tác Mongo"
```

---

## Task B3: Chủ đề #2 — HTTP vs gRPC

**Files:**
- Create: `bench/k6/02-protocol-http.js`, `bench/k6/02-protocol-grpc.js`

**Interfaces:**
- Consumes: `sharedIterations` (Task B1), `proto/catalog.proto` (Plan 1 Task 14)
- Produces: hai script cùng tải 500 VUs / 20.000 iterations, cùng `limit=1000`

Chỉ số quyết định của chủ đề này **không chỉ là latency mà còn là `data_received`** — kích thước payload protobuf so với JSON là nguồn lợi thế chính của gRPC ở 1000 phần tử.

Cả hai chạy với index **BẬT** và query cache **TẮT**, không auth: mọi biến khác bị khoá, chỉ còn protocol.

- [ ] **Step 1: Viết `bench/k6/02-protocol-http.js`**

```js
import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'

// Chủ đề #2 nhánh HTTP: 500 CCR / 20k request, limit=1000.
export const options = sharedIterations(500, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(`${BASE}/api/products?limit=1000`, {
    tags: { topic: '02-protocol', proto: 'http' },
  })
  check(res, {
    'status 200': (r) => r.status === 200,
    'đủ 1000 phần tử': (r) => r.json().length === 1000,
  })
}
```

- [ ] **Step 2: Viết `bench/k6/02-protocol-grpc.js`**

```js
import grpc from 'k6/net/grpc'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'

// Chủ đề #2 nhánh gRPC: cùng 500 CCR / 20k iterations, cùng limit=1000.
export const options = sharedIterations(500, 20000)

const ADDR = __ENV.GRPC_ADDR || 'localhost:19090'

const client = new grpc.Client()
client.load(['../../proto'], 'catalog.proto')

export default function () {
  // Mỗi VU mở connection ở iteration đầu rồi tái sử dụng — tương ứng với
  // keep-alive của HTTP, nếu không sẽ tính nhầm chi phí bắt tay vào gRPC.
  if (__ITER === 0) {
    client.connect(ADDR, { plaintext: true })
  }

  const res = client.invoke('catalog.Catalog/ListProducts', { limit: 1000 })
  check(res, {
    'status OK': (r) => r.status === grpc.StatusOK,
    'đủ 1000 phần tử': (r) => r.message.items.length === 1000,
  })
}
```

Lưu ý đường dẫn: `client.load(['../../proto'], 'catalog.proto')` là **tương đối với file script**, tức `bench/k6/../../proto` = `proto/`.

- [ ] **Step 3: Chạy thử cả hai nhánh**

Run:
```bash
source bench/lib/mongo.sh
index_on
OPT_QUERY_CACHE=0 docker compose up -d --force-recreate api && sleep 12

k6 run --summary-export=bench/results/tmp-http.json bench/k6/02-protocol-http.js
k6 run --summary-export=bench/results/tmp-grpc.json bench/k6/02-protocol-grpc.js

python3 -c "
import json
for m in ('http','grpc'):
    s = json.load(open(f'bench/results/tmp-{m}.json'))['metrics']
    dur = s.get('http_req_duration') or s.get('grpc_req_duration')
    print(f'{m:5} p95={dur[\"p(95)\"]:8.2f}ms  data_received={s[\"data_received\"][\"count\"]/2**20:8.1f} MiB')
"
```
Expected: `checks_succeeded 100%` ở cả hai; `data_received` của gRPC **nhỏ hơn đáng kể**. Nếu p95 của gRPC lại **cao hơn** HTTP, đó vẫn là kết quả hợp lệ — ghi vào report kèm giải thích (Go serialize JSON rất nhanh, và ở payload này chi phí framing HTTP/2 có thể lấn át lợi thế nén của protobuf).

- [ ] **Step 4: Dọn và commit**

```bash
rm -f bench/results/tmp-*.json
git add bench/k6/02-protocol-http.js bench/k6/02-protocol-grpc.js
git commit -m "feat: bench chủ đề #2 (HTTP vs gRPC, limit=1000)"
```

---

## Task B4: Chủ đề #3 và #4 — session cache và query cache

**Files:**
- Create: `bench/k6/03-session-cache.js`, `bench/k6/04-query-cache.js`

**Interfaces:**
- Consumes: `sharedIterations`, `pickCategory`, `uniqueToken` (Task B1), `opcounters_query` (Task B2)
- Produces: hai script 1000 VUs / 20.000 iterations

Khoá biến theo spec mục 6:

| | index | session cache | query cache | auth header |
|---|---|---|---|---|
| #3 basic | BẬT | TẮT | TẮT | có |
| #3 opt | BẬT | **BẬT** | TẮT | có |
| #4 basic | BẬT | BẬT | TẮT | có |
| #4 opt | BẬT | BẬT | **BẬT** | có |

- [ ] **Step 1: Viết `bench/k6/03-session-cache.js`**

```js
import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'
import { pickCategory, uniqueToken } from './lib/data.js'

// Chủ đề #3: cùng endpoint với chủ đề #1 nhưng CÓ gửi Authorization.
// Chênh lệch đo được chỉ đến từ đường xác thực: 2 query Mongo mỗi request
// (Cơ bản) so với một lần GET Redis (Cải tiến).
export const options = sharedIterations(1000, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=20`,
    {
      headers: { Authorization: `Bearer ${uniqueToken()}` },
      tags: { topic: '03-session-cache' },
    },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
```

- [ ] **Step 2: Viết `bench/k6/04-query-cache.js`**

```js
import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'
import { pickCategory, uniqueToken } from './lib/data.js'

// Chủ đề #4: offset/limit CỐ ĐỊNH (0/100) đúng như ví dụ trong đề
// "offset=0;limit=100", chỉ danh mục thay đổi. Không gian key vì vậy chỉ
// bằng số danh mục — điểm này phải được nêu rõ trong report.
export const options = sharedIterations(1000, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=100`,
    {
      headers: { Authorization: `Bearer ${uniqueToken()}` },
      tags: { topic: '04-query-cache' },
    },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
```

- [ ] **Step 3: Chạy thử chủ đề #3 hai chế độ, kèm đếm query Mongo**

Run:
```bash
source bench/lib/mongo.sh
index_on

for MODE in 0 1; do
  OPT_SESSION_CACHE=$MODE OPT_QUERY_CACHE=0 \
    docker compose up -d --force-recreate api >/dev/null && sleep 12
  redis_flush
  BEFORE=$(opcounters_query)
  k6 run --summary-export=bench/results/tmp-03-$MODE.json bench/k6/03-session-cache.js >/dev/null 2>&1
  AFTER=$(opcounters_query)
  echo "session_cache=$MODE → query Mongo tăng thêm: $((AFTER - BEFORE))"
done

python3 -c "
import json
for m in ('0','1'):
    d = json.load(open(f'bench/results/tmp-03-{m}.json'))['metrics']['http_req_duration']
    print('session_cache=' + m, 'p95 =', round(d['p(95)'],2), 'ms')
"
```
Expected: chế độ `0` tốn khoảng **3 × 20.000 = 60.000** query (2 cho auth + 1 cho listing); chế độ `1` chỉ khoảng **20.000 + số lần miss**. p95 của chế độ `1` thấp hơn.

- [ ] **Step 4: Chạy thử chủ đề #4 hai chế độ, kèm hit ratio**

Run:
```bash
source bench/lib/mongo.sh
index_on

for MODE in 0 1; do
  OPT_SESSION_CACHE=1 OPT_QUERY_CACHE=$MODE \
    docker compose up -d --force-recreate api >/dev/null && sleep 12
  redis_flush
  BEFORE=$(opcounters_query)
  k6 run --summary-export=bench/results/tmp-04-$MODE.json bench/k6/04-query-cache.js >/dev/null 2>&1
  AFTER=$(opcounters_query)
  KEYS=$(docker compose exec -T redis redis-cli --no-raw EVAL "return #redis.call('keys','products:*')" 0)
  echo "query_cache=$MODE → query Mongo tăng thêm: $((AFTER - BEFORE)), số key products: $KEYS"
done
```
Expected: chế độ `0` tốn khoảng 20.000 query và 0 key; chế độ `1` chỉ tốn khoảng **200 query** (một lần miss cho mỗi danh mục) và tạo đúng **200 key** — tức hit ratio ≈ 99%.

- [ ] **Step 5: Dọn và commit**

```bash
rm -f bench/results/tmp-*.json
git add bench/k6/03-session-cache.js bench/k6/04-query-cache.js
git commit -m "feat: bench chủ đề #3 (session cache) và #4 (query cache)"
```

---

## Task B5: Chủ đề #5 — deal hot 500 voucher

**Files:**
- Create: `bench/k6/05-voucher.js`

**Interfaces:**
- Consumes: `sharedIterations`, `uniqueToken` (Task B1), `reset_vouchers`, `count_claims` (Task B2)
- Produces: script 500 VUs / 20.000 iterations gọi `POST /api/wallet/vouchers`

**Chỉ số quyết định của chủ đề này là số voucher phát ra, không phải latency.** Script vì vậy coi cả `201`, `409` và `410` đều là phản hồi hợp lệ — chỉ `5xx` mới là lỗi. Nếu tính `410 Gone` là lỗi thì error rate sẽ vọt lên ~97% và che mất điều đang muốn đo.

- [ ] **Step 1: Viết `bench/k6/05-voucher.js`**

```js
import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'
import { uniqueToken } from './lib/data.js'

// Chủ đề #5: 500 CCR / 20k request, mỗi iteration là MỘT USER KHÁC NHAU.
// Nếu dùng lại token thì unique index user_vouchers sẽ chặn từ sớm và
// hiện tượng oversell của chế độ Cơ bản không bao giờ lộ ra.
export const options = sharedIterations(500, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.post(
    `${BASE}/api/wallet/vouchers`,
    JSON.stringify({ code: 'DEALHOT90' }),
    {
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${uniqueToken()}`,
      },
      tags: { topic: '05-voucher' },
    },
  )

  // 201 nhận được, 410 hết suất, 409 đã nhận rồi — cả ba đều là hành vi đúng.
  // Chỉ 5xx mới là hỏng.
  check(res, {
    'không lỗi server': (r) => r.status < 500,
    'status hợp lệ': (r) => [201, 409, 410].includes(r.status),
  })
}
```

- [ ] **Step 2: Chạy thử hai chế độ và so số voucher phát ra**

Run:
```bash
source bench/lib/mongo.sh
index_on

for MODE in basic slot; do
  OPT_SESSION_CACHE=1 OPT_QUERY_CACHE=1 OPT_VOUCHER=$MODE \
    docker compose up -d --force-recreate api >/dev/null && sleep 12
  redis_flush
  reset_vouchers >/dev/null
  k6 run --summary-export=bench/results/tmp-05-$MODE.json bench/k6/05-voucher.js >/dev/null 2>&1
  echo "voucher=$MODE → phát ra $(count_claims) voucher (hạn mức 500)"
done
```
Expected:
- `voucher=basic` → **lớn hơn 500** (thường vài nghìn). Đây là oversell.
- `voucher=slot` → **đúng 500**.

Nếu `basic` ra đúng 500, kiểm tra lại `claimBasic` có thực sự tách đọc và ghi thành hai thao tác không (Plan 1 Task 11), và Mongo có đang chịu đủ tải đồng thời không.

- [ ] **Step 3: Dọn và commit**

```bash
rm -f bench/results/tmp-*.json
git add bench/k6/05-voucher.js
git commit -m "feat: bench chủ đề #5 (deal hot 500 voucher, đo oversell)"
```

---

## Task B6: Orchestrator — `run.sh` và `run-all.sh`

**Files:**
- Create: `bench/run.sh`, `bench/run-all.sh`
- Modify: `Makefile`

**Interfaces:**
- Consumes: mọi script k6 (B1–B5), `bench/lib/mongo.sh` (B2)
- Produces:
  - `bench/run.sh <topic> <mode> <run-number>` — chạy đúng một cấu hình, ghi `bench/results/<topic>-<mode>-run<N>.json` và `<...>-meta.json`
  - `bench/run-all.sh` — 11 cấu hình × 3 lần = 33 lần chạy
  - `<...>-meta.json` chứa chỉ số phụ: `mongoQueryDelta`, `voucherClaims`, `productCacheKeys`, `indexState`

11 cấu hình: `01-index` × {basic, opt} · `02-protocol` × {http, grpc} · `03-session-cache` × {basic, opt} · `04-query-cache` × {basic, opt} · `05-voucher` × {basic, slot} — tổng 10; cộng một lần `00-smoke` để kiểm tra môi trường trước khi bắt đầu.

- [ ] **Step 1: Viết `bench/run.sh`**

```bash
#!/usr/bin/env bash
set -euo pipefail

TOPIC="${1:?dùng: run.sh <topic> <mode> <run-number>}"
MODE="${2:?}"
RUN="${3:?}"

cd "$(dirname "$0")/.."
source bench/lib/mongo.sh

RESULTS="bench/results"
mkdir -p "$RESULTS"
OUT="$RESULTS/$TOPIC-$MODE-run$RUN"

# ── 1. Cấu hình theo chủ đề: khoá mọi biến trừ đúng một biến đang đo ──────────
SESSION_CACHE=1
QUERY_CACHE=0
VOUCHER=basic
INDEX=on
SCRIPT="bench/k6/$TOPIC.js"

case "$TOPIC-$MODE" in
  01-index-basic)        SESSION_CACHE=0; QUERY_CACHE=0; INDEX=off ;;
  01-index-opt)          SESSION_CACHE=0; QUERY_CACHE=0; INDEX=on  ;;
  02-protocol-http)      SESSION_CACHE=0; QUERY_CACHE=0; SCRIPT="bench/k6/02-protocol-http.js" ;;
  02-protocol-grpc)      SESSION_CACHE=0; QUERY_CACHE=0; SCRIPT="bench/k6/02-protocol-grpc.js" ;;
  03-session-cache-basic) SESSION_CACHE=0; QUERY_CACHE=0 ;;
  03-session-cache-opt)   SESSION_CACHE=1; QUERY_CACHE=0 ;;
  04-query-cache-basic)   SESSION_CACHE=1; QUERY_CACHE=0 ;;
  04-query-cache-opt)     SESSION_CACHE=1; QUERY_CACHE=1 ;;
  05-voucher-basic)       SESSION_CACHE=1; QUERY_CACHE=1; VOUCHER=basic ;;
  05-voucher-slot)        SESSION_CACHE=1; QUERY_CACHE=1; VOUCHER=slot  ;;
  *) echo "cấu hình không hợp lệ: $TOPIC-$MODE" >&2; exit 1 ;;
esac

echo "══ $TOPIC / $MODE / lần $RUN ══"
echo "   session_cache=$SESSION_CACHE query_cache=$QUERY_CACHE voucher=$VOUCHER index=$INDEX"

# ── 2. Dựng lại api với đúng flag ────────────────────────────────────────────
OPT_SESSION_CACHE=$SESSION_CACHE OPT_QUERY_CACHE=$QUERY_CACHE OPT_VOUCHER=$VOUCHER \
  docker compose up -d --force-recreate api >/dev/null

# ── 3. Chờ healthcheck thật sự pass, không đoán bằng sleep ───────────────────
for i in $(seq 1 60); do
  if [ "$(docker compose ps --format json api | python3 -c 'import json,sys; print(json.load(sys.stdin)["Health"])' 2>/dev/null)" = "healthy" ]; then
    break
  fi
  sleep 1
  [ "$i" = 60 ] && { echo "api không healthy sau 60s" >&2; exit 1; }
done

# ── 4. Đặt trạng thái index và dọn state ────────────────────────────────────
if [ "$INDEX" = on ]; then index_on >/dev/null; else index_off >/dev/null; fi
redis_flush
[ "$TOPIC" = 05-voucher ] && reset_vouchers >/dev/null

# ── 5. Warm-up, kết quả bị bỏ ───────────────────────────────────────────────
echo "   warm-up 30s…"
k6 run --quiet --vus 100 --duration 30s "$SCRIPT" >/dev/null 2>&1 || true

# Warm-up của chủ đề #5 đã tiêu mất voucher — phải reset lại lần nữa.
[ "$TOPIC" = 05-voucher ] && reset_vouchers >/dev/null
redis_flush

# ── 6. Đo mốc trước ─────────────────────────────────────────────────────────
Q_BEFORE=$(opcounters_query)

# ── 7. Chạy thật ────────────────────────────────────────────────────────────
k6 run --summary-export="$OUT.json" "$SCRIPT" >"$OUT.log" 2>&1

# ── 8. Thu chỉ số phụ ───────────────────────────────────────────────────────
Q_AFTER=$(opcounters_query)
CLAIMS=$(count_claims)
CACHE_KEYS=$(docker compose exec -T redis redis-cli EVAL "return #redis.call('keys','products:*')" 0 | tr -d '\r')

cat > "$OUT-meta.json" <<EOF
{
  "topic": "$TOPIC",
  "mode": "$MODE",
  "run": $RUN,
  "sessionCache": $SESSION_CACHE,
  "queryCache": $QUERY_CACHE,
  "voucherMode": "$VOUCHER",
  "indexState": "$(index_state | tr -d '\r')",
  "mongoQueryDelta": $((Q_AFTER - Q_BEFORE)),
  "voucherClaims": $CLAIMS,
  "productCacheKeys": $CACHE_KEYS
}
EOF

echo "   → $OUT.json"
python3 - "$OUT.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))['metrics']
d = m.get('http_req_duration') or m.get('grpc_req_duration')
rate = m.get('http_reqs') or m.get('grpc_reqs') or {}
print(f"   p95={d['p(95)']:.2f}ms  p99={d['p(99)']:.2f}ms  rps={rate.get('rate',0):.0f}")
PY
```

```bash
chmod +x bench/run.sh
```

- [ ] **Step 2: Kiểm chứng `run.sh` chạy được một cấu hình**

Run: `./bench/run.sh 01-index basic 1`
Expected: in ra cấu hình, warm-up, rồi dòng `p95=… p99=… rps=…`. Sinh ra `bench/results/01-index-basic-run1.json`, `-meta.json`, `.log`.

Kiểm tra meta:
```bash
cat bench/results/01-index-basic-run1-meta.json
```
Expected: `"indexState": "off"`, `"mongoQueryDelta"` khoảng 20.000.

- [ ] **Step 3: Viết `bench/run-all.sh`**

```bash
#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

RUNS="${RUNS:-3}"

CONFIGS=(
  "01-index basic"        "01-index opt"
  "02-protocol http"      "02-protocol grpc"
  "03-session-cache basic" "03-session-cache opt"
  "04-query-cache basic"   "04-query-cache opt"
  "05-voucher basic"       "05-voucher slot"
)

echo "Kiểm tra môi trường trước khi bắt đầu…"
k6 run --quiet bench/k6/00-smoke.js >/dev/null || {
  echo "smoke test fail — kiểm tra app và dữ liệu seed trước khi bench" >&2
  exit 1
}

START=$SECONDS
for run in $(seq 1 "$RUNS"); do
  for cfg in "${CONFIGS[@]}"; do
    # shellcheck disable=SC2086
    ./bench/run.sh $cfg "$run"
  done
done

echo "Hoàn tất ${#CONFIGS[@]} cấu hình × $RUNS lần trong $(( (SECONDS-START)/60 )) phút."
```

```bash
chmod +x bench/run-all.sh
```

- [ ] **Step 4: Thêm target Makefile**

```makefile
.PHONY: bench bench-one
bench:
	./bench/run-all.sh
bench-one:
	./bench/run.sh $(TOPIC) $(MODE) 1
```

- [ ] **Step 5: Commit**

```bash
git add bench/run.sh bench/run-all.sh Makefile
git commit -m "feat: orchestrator bench, khoá biến theo từng chủ đề và thu chỉ số phụ"
```

---

## Task B7: Chạy toàn bộ và dựng báo cáo

**Files:**
- Create: `bench/summarize.mjs`, `bench/report.md`, `bench/report.html`

**Interfaces:**
- Consumes: `bench/results/*.json` và `*-meta.json` (Task B6)
- Produces:
  - `node bench/summarize.mjs` → in bảng median ra stdout, ghi `bench/report.md` và `bench/report.html`
  - Mỗi hàng: chủ đề · chế độ · p50 · p95 · p99 · RPS · error rate · chỉ số phụ

- [ ] **Step 1: Seed lại sạch rồi chạy toàn bộ bench**

Run:
```bash
make up && sleep 15
make seed
./bench/run-all.sh 2>&1 | tee bench/results/run-all.log
```
Expected: 30 lần chạy hoàn tất. Ước tính 45–90 phút. **Không dùng máy cho việc khác trong lúc này** — mọi tiến trình nặng đều làm nhiễu số đo.

- [ ] **Step 2: Viết `bench/summarize.mjs`**

```js
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const DIR = 'bench/results'

const LABELS = {
  '01-index':         ['Chủ đề #1 — DB Index',        { basic: 'Không index', opt: 'Có index' }],
  '02-protocol':      ['Chủ đề #2 — Protocol',        { http: 'HTTP/JSON', grpc: 'gRPC/protobuf' }],
  '03-session-cache': ['Chủ đề #3 — Session cache',   { basic: 'Auth query Mongo', opt: 'Auth qua Redis' }],
  '04-query-cache':   ['Chủ đề #4 — Query cache',     { basic: 'Đọc Mongo', opt: 'Cache Redis' }],
  '05-voucher':       ['Chủ đề #5 — Deal hot 500',    { basic: 'Đọc rồi $inc', slot: 'Slot atomic' }],
}

const median = (xs) => {
  const s = [...xs].sort((a, b) => a - b)
  return s.length % 2 ? s[(s.length - 1) / 2] : (s[s.length / 2 - 1] + s[s.length / 2]) / 2
}

// Gom mọi lần chạy theo (topic, mode).
const runs = new Map()
for (const f of readdirSync(DIR)) {
  const m = f.match(/^(.+)-(\w+)-run(\d+)\.json$/)
  if (!m) continue
  const [, topic, mode, run] = m

  const s = JSON.parse(readFileSync(join(DIR, f), 'utf8')).metrics
  const dur = s.http_req_duration ?? s.grpc_req_duration
  const reqs = s.http_reqs ?? s.grpc_reqs ?? {}
  const failed = s.http_req_failed?.value ?? 0

  let meta = {}
  try {
    meta = JSON.parse(readFileSync(join(DIR, `${topic}-${mode}-run${run}-meta.json`), 'utf8'))
  } catch { /* meta thiếu thì bỏ qua, không làm hỏng báo cáo */ }

  const key = `${topic}|${mode}`
  if (!runs.has(key)) runs.set(key, [])
  runs.get(key).push({
    p50: dur['p(50)'] ?? dur.med,
    p95: dur['p(95)'],
    p99: dur['p(99)'],
    rps: reqs.rate ?? 0,
    failed: failed * 100,
    bytes: (s.data_received?.count ?? 0) / 2 ** 20,
    mongoQueries: meta.mongoQueryDelta ?? null,
    claims: meta.voucherClaims ?? null,
    cacheKeys: meta.productCacheKeys ?? null,
  })
}

const rows = []
for (const [key, list] of [...runs].sort()) {
  const [topic, mode] = key.split('|')
  const pick = (f) => median(list.map((r) => r[f]).filter((v) => v != null))
  rows.push({
    topic, mode, n: list.length,
    p50: pick('p50'), p95: pick('p95'), p99: pick('p99'),
    rps: pick('rps'), failed: pick('failed'), bytes: pick('bytes'),
    mongoQueries: pick('mongoQueries'), claims: pick('claims'), cacheKeys: pick('cacheKeys'),
  })
}

const f2 = (x) => (Number.isFinite(x) ? x.toFixed(2) : '—')
const f0 = (x) => (Number.isFinite(x) ? Math.round(x).toLocaleString('vi-VN') : '—')

// ── Markdown ────────────────────────────────────────────────────────────────
let md = `# Kết quả benchmark — ecom-perf

Máy đo: **Apple M4 Pro · 12 core · 24 GB RAM** · macOS Darwin 25.5.0 · Docker Desktop (compose v2.34)
Giới hạn container: \`api\` 2 cpu / 1g · \`mongo\` 2 cpu / 2g · \`redis\` 1 cpu / 512m · k6 chạy trên host
Mỗi cấu hình chạy ${rows[0]?.n ?? 3} lần, bảng dưới lấy **median**. Warm-up 30s/100 VUs trước mỗi lần, kết quả warm-up bị bỏ.

`

for (const [topic, [title, modeLabels]] of Object.entries(LABELS)) {
  const rs = rows.filter((r) => r.topic === topic)
  if (rs.length === 0) continue

  md += `## ${title}\n\n`
  md += `| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) |\n`
  md += `|---|---:|---:|---:|---:|---:|\n`
  for (const r of rs) {
    md += `| ${modeLabels[r.mode] ?? r.mode} | ${f2(r.p50)} | ${f2(r.p95)} | ${f2(r.p99)} | ${f0(r.rps)} | ${f2(r.failed)} |\n`
  }

  const [a, b] = rs
  if (a && b && a.p95 > 0) {
    const speedup = a.p95 / b.p95
    md += `\n**p95 thay đổi ${speedup >= 1 ? 'giảm' : 'tăng'} ${f2(speedup >= 1 ? speedup : 1 / speedup)}×** `
    md += `(${f2(a.p95)} ms → ${f2(b.p95)} ms).\n`
  }

  // Chỉ số phụ đặc thù từng chủ đề.
  if (topic === '02-protocol') {
    md += `\n| Chế độ | Dữ liệu nhận (MiB) |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${f2(r.bytes)} |\n`
  }
  if (topic === '03-session-cache' || topic === '04-query-cache') {
    md += `\n| Chế độ | Query Mongo trong lần chạy |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${f0(r.mongoQueries)} |\n`
  }
  if (topic === '04-query-cache') {
    md += `\n| Chế độ | Số key \`products:*\` sau lần chạy |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${f0(r.cacheKeys)} |\n`
  }
  if (topic === '05-voucher') {
    md += `\n### Số voucher phát ra trên hạn mức 500\n\n`
    md += `| Chế độ | Voucher phát ra | Đúng hạn mức? |\n|---|---:|---|\n`
    for (const r of rs) {
      const ok = Math.round(r.claims) === 500
      md += `| ${modeLabels[r.mode]} | ${f0(r.claims)} | ${ok ? '✅ đúng 500' : '❌ vượt hạn mức'} |\n`
    }
    md += `\n> Đây là chỉ số quyết định của chủ đề này. Chế độ Cơ bản có thể nhanh hơn, `
    md += `nhưng phát sai số lượng voucher — tức là nhanh một cách vô nghĩa.\n`
  }
  md += `\n`
}

writeFileSync('bench/report.md', md)
console.log(md)

// ── HTML ────────────────────────────────────────────────────────────────────
const chartData = Object.entries(LABELS)
  .map(([topic, [title, modeLabels]]) => {
    const rs = rows.filter((r) => r.topic === topic)
    if (rs.length === 0) return null
    return { title, bars: rs.map((r) => ({ label: modeLabels[r.mode] ?? r.mode, p95: r.p95, rps: r.rps })) }
  })
  .filter(Boolean)

const html = `<title>ecom-perf · Kết quả benchmark</title>
<style>
:root { --bg:#fff; --fg:#16181d; --muted:#5b6270; --line:#e3e6ec; --a:#3b6ef5; --b:#12a594; }
@media (prefers-color-scheme: dark) { :root:not([data-theme=light]) {
  --bg:#101216; --fg:#e8eaef; --muted:#9aa2b1; --line:#262b34; --a:#7aa2ff; --b:#3ddbc4; } }
:root[data-theme=dark] { --bg:#101216; --fg:#e8eaef; --muted:#9aa2b1; --line:#262b34; --a:#7aa2ff; --b:#3ddbc4; }
body { background:var(--bg); color:var(--fg); font:16px/1.6 system-ui,sans-serif; margin:0; padding:2.5rem 1.25rem; }
main { max-width:56rem; margin:0 auto; }
h1 { font-size:1.5rem; margin:0 0 .25rem; }
p.sub { color:var(--muted); margin:0 0 2.5rem; font-size:.9rem; }
section { margin-bottom:2.5rem; padding-bottom:2rem; border-bottom:1px solid var(--line); }
h2 { font-size:1.05rem; margin:0 0 1rem; }
.row { display:grid; grid-template-columns:11rem 1fr 6rem; gap:.75rem; align-items:center; margin:.5rem 0; }
.name { color:var(--muted); font-size:.85rem; }
.track { background:var(--line); border-radius:3px; height:1.4rem; overflow:hidden; }
.fill { height:100%; border-radius:3px; }
.val { text-align:right; font-variant-numeric:tabular-nums; font-size:.85rem; }
.legend { color:var(--muted); font-size:.8rem; margin:.75rem 0 0; }
</style>
<main>
<h1>ecom-perf · Kết quả benchmark</h1>
<p class="sub">Apple M4 Pro · 12 core · 24 GB · api 2 cpu / mongo 2 cpu / redis 1 cpu · median của ${rows[0]?.n ?? 3} lần chạy</p>
${chartData.map((c) => {
  const max = Math.max(...c.bars.map((b) => b.p95))
  return `<section><h2>${c.title}</h2>
${c.bars.map((b, i) => `<div class="row">
  <span class="name">${b.label}</span>
  <span class="track"><span class="fill" style="width:${(b.p95 / max * 100).toFixed(1)}%;background:var(--${i === 0 ? 'a' : 'b'})"></span></span>
  <span class="val">${b.p95.toFixed(1)} ms</span>
</div>`).join('\n')}
<p class="legend">Thanh biểu diễn p95 — ngắn hơn là tốt hơn. RPS: ${c.bars.map((b) => `${b.label} ${Math.round(b.rps).toLocaleString('vi-VN')}`).join(' · ')}</p>
</section>`
}).join('\n')}
</main>`

writeFileSync('bench/report.html', html)
console.log('\nĐã ghi bench/report.md và bench/report.html')
```

- [ ] **Step 3: Sinh báo cáo**

Run: `node bench/summarize.mjs`
Expected: in bảng ra terminal, sinh `bench/report.md` và `bench/report.html`. Kiểm tra từng chủ đề có đủ hai hàng và không có ô `—` ở cột p95/RPS.

- [ ] **Step 4: Bổ sung phần phân tích thủ công vào `bench/report.md`**

Thêm vào cuối file, viết dựa trên **số liệu thực tế vừa đo** chứ không phải kỳ vọng:

1. **Bằng chứng chủ đề #1** — dán số `totalDocsExamined` từ `bench/results/01-explain-basic.json` (15.000) và `01-explain-opt.json` (20).
2. **Ghi chú chủ đề #2** — nếu gRPC thắng, chỉ ra `data_received` nhỏ hơn bao nhiêu lần. Nếu gRPC thua về latency, nói thẳng và giải thích: Go serialize JSON rất nhanh, ở payload này chi phí framing HTTP/2 có thể lấn át lợi thế nén của protobuf.
3. **Ghi chú chủ đề #4** — nêu rõ hit ratio ≈ 99% là do không gian key chỉ bằng số danh mục (offset/limit cố định theo đúng ví dụ của đề). Traffic thật với nhiều tổ hợp offset/limit sẽ cho hit ratio thấp hơn nhiều.
4. **Hai sai lệch so với đề** — chép nguyên mục 7 của spec: `$upsert` không phải operator của MongoDB, và dataset 15k là nhỏ.
5. **Kết luận từng chủ đề** — một câu mỗi chủ đề: tối ưu này đáng làm khi nào.

- [ ] **Step 5: Xuất báo cáo thành Artifact để nộp**

Dùng công cụ Artifact với `file_path: bench/report.html`, title lấy từ thẻ `<title>` sẵn có, favicon `📊`. Đưa link cho người dùng.

- [ ] **Step 6: Commit**

```bash
git add bench/summarize.mjs bench/report.md bench/report.html bench/results/01-explain-*.json
git commit -m "feat: tổng hợp kết quả bench thành report markdown và biểu đồ HTML"
```

---

## Xử lý khi delta quá nhỏ (chủ đề #1)

Nếu p95 giữa `01-index-basic` và `01-index-opt` chênh nhau **dưới 10%**, dataset 15.000 sản phẩm là quá nhỏ để COLLSCAN trở thành nút thắt. Theo spec mục 7.2, xử lý như sau — **không** thay số liệu 15k, mà bổ sung thêm:

- [ ] Chạy `PRODUCTS=150000 go run ./cmd/seed` (thêm biến env đọc `PRODUCTS` vào `cmd/seed/main.go`, ghi đè `spec.Products`).
- [ ] Chạy lại `./bench/run.sh 01-index basic 1` và `./bench/run.sh 01-index opt 1`, lưu kết quả với hậu tố `-150k`.
- [ ] Trong report, để **cả hai** bộ số cạnh nhau: 15k theo đúng đề, và 150k để làm rõ xu hướng. Nói rõ vì sao cần bộ thứ hai.
- [ ] Seed lại về 15.000 trước khi chạy các chủ đề còn lại.

## Self-Review

**Spec coverage:**

| Yêu cầu trong spec | Task |
|---|---|
| Chủ đề #1 bench + `explain()` hai chiều | B2 |
| Chủ đề #2 bench + đo bytes | B3 |
| Chủ đề #3 bench + delta `opcounters` | B4 |
| Chủ đề #4 bench + cache hit ratio | B4 |
| Chủ đề #5 bench + đếm voucher phát ra | B5 |
| Tải 1000/500 CCR, 20k iterations | B1 (`sharedIterations`), dùng ở B2–B5 |
| Executor thống nhất HTTP và gRPC | B1 |
| Giao thức đo 9 bước (spec mục 8) | B6 (`run.sh` bước 2–8) |
| Chạy 3 lần lấy median | B6 (`run-all.sh`), B7 (`summarize.mjs`) |
| Reset voucher giữa các lần chạy | B2 (`reset_vouchers`), gọi ở B6 — **hai lần**: trước warm-up và sau warm-up |
| Ghi cấu hình máy vào report | B7 (`summarize.mjs` in sẵn vào header) |
| Deliverable: raw JSON, report.md, biểu đồ HTML | B6, B7 |
| Xử lý dataset nhỏ (spec mục 7.2) | mục "Xử lý khi delta quá nhỏ" |
| Ghi chú `$upsert` (spec mục 7.1) | B7 Step 4 mục 4 |

**Type consistency đã đối chiếu:**
- Tên hàm bash trong `mongo.sh` (B2) khớp với chỗ gọi trong `run.sh` (B6): `index_on`, `index_off`, `index_state`, `opcounters_query`, `count_claims`, `reset_vouchers`, `redis_flush`.
- Tên file kết quả `<topic>-<mode>-run<N>.json` do `run.sh` sinh khớp regex `/^(.+)-(\w+)-run(\d+)\.json$/` trong `summarize.mjs`. Lưu ý `\w+` không khớp dấu gạch ngang nên `mode` phải là một từ đơn — `basic`/`opt`/`http`/`grpc`/`slot` đều thoả.
- `SCRIPT` mặc định `bench/k6/$TOPIC.js` đúng cho `01-index`, `03-session-cache`, `04-query-cache`, `05-voucher`; riêng `02-protocol` được ghi đè tường minh vì có hai file.
- Khoá `mongoQueryDelta`, `voucherClaims`, `productCacheKeys`, `indexState` trong `-meta.json` (B6) khớp với chỗ đọc trong `summarize.mjs` (B7).
