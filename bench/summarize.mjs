// bench/summarize.mjs — gom 30 file kết quả k6 thô thành report.md/report.html.
//
// Đọc cặp file `bench/results/<topic>-<mode>-run<N>.json` (export summary của
// k6) và `<...>-meta.json` (do bench/run.sh ghi — xem hàm ghi ở cuối run.sh
// để biết chính xác các khoá) cho 10 cấu hình × 3 lần chạy, lấy MEDIAN từng
// chỉ số theo cấu hình rồi in ra bảng.
//
// Chạy: `node bench/summarize.mjs` (mặc định đọc bench/results, ghi bench/).
// Có thể trỏ sang thư mục khác để test bằng fixture, không đụng dữ liệu thật:
//   node bench/summarize.mjs <thư-mục-input> <thư-mục-output>
//   hoặc qua biến môi trường BENCH_RESULTS_DIR / BENCH_REPORT_DIR.
import { readdirSync, readFileSync, writeFileSync, existsSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = dirname(fileURLToPath(import.meta.url))
const REPO_ROOT = join(__dirname, '..')

const RESULTS_DIR = process.argv[2] || process.env.BENCH_RESULTS_DIR || join(REPO_ROOT, 'bench/results')
const REPORT_DIR = process.argv[3] || process.env.BENCH_REPORT_DIR || join(REPO_ROOT, 'bench')

// Nhãn hiển thị. Thứ tự Object.entries() ở đây cũng là thứ tự hiển thị trong
// report — cố ý khớp thứ tự 5 chủ đề trong spec mục 6.
const LABELS = {
  '01-index': ['Chủ đề #1 — DB Index', { basic: 'Không index', opt: 'Có index' }],
  '02-protocol': ['Chủ đề #2 — Protocol', { http: 'HTTP/JSON', grpc: 'gRPC/protobuf' }],
  '03-session-cache': ['Chủ đề #3 — Session cache', { basic: 'Auth query Mongo', opt: 'Auth qua Redis' }],
  '04-query-cache': ['Chủ đề #4 — Query cache', { basic: 'Đọc Mongo', opt: 'Cache Redis' }],
  '05-voucher': ['Chủ đề #5 — Deal hot 500 voucher', { basic: 'Đọc rồi $inc', slot: 'Slot atomic' }],
}
const EXPECTED_RUNS = 3
// Ba container mà bench/lib/resources.sh lấy số liệu cgroup. Thứ tự ở đây là
// thứ tự cột trong bảng tài nguyên.
const RES_SERVICES = ['api', 'mongo', 'redis']

// ── tiện ích số học / định dạng ─────────────────────────────────────────────
function median(xs) {
  const s = xs.filter((v) => v != null && Number.isFinite(v)).sort((a, b) => a - b)
  if (s.length === 0) return null
  return s.length % 2 ? s[(s.length - 1) / 2] : (s[s.length / 2 - 1] + s[s.length / 2]) / 2
}

// Định dạng theo chuẩn Việt (dấu phẩy thập phân, dấu chấm phân nhóm nghìn),
// làm tròn nhất quán theo số thập phân truyền vào cho từng loại chỉ số.
function fmt(x, decimals = 2) {
  if (x == null || !Number.isFinite(x)) return '—'
  return x.toLocaleString('vi-VN', { minimumFractionDigits: decimals, maximumFractionDigits: decimals })
}
const fmtMs = (x) => fmt(x, 2)
const fmtInt = (x) => fmt(x, 0)
const fmtPct = (x, decimals = 2) => (x == null || !Number.isFinite(x) ? '—' : `${fmt(x, decimals)}%`)

// ── đọc bench/results/*.json, gom theo (topic, mode) ────────────────────────
// Tên file khớp `<topic>-<mode>-run<N>.json`. mode bắt buộc là MỘT từ (\w+,
// không chứa dấu gạch ngang) — đúng như run.sh sinh ra (basic/opt/http/grpc/
// slot) — nên `-meta.json` không bao giờ vô tình khớp regex này: sau
// `run<N>` phải là `.json` ngay, còn file meta có thêm `-meta` xen giữa.
const FILE_RE = /^(.+)-(\w+)-run(\d+)\.json$/

function safeReadJson(path) {
  try {
    return { ok: true, data: JSON.parse(readFileSync(path, 'utf8')) }
  } catch (err) {
    return { ok: false, error: err.message }
  }
}

function listResultFiles(dir) {
  if (!existsSync(dir)) return []
  return readdirSync(dir).filter((f) => FILE_RE.test(f))
}

// runs: Map<"topic|mode", Array<entry>> — entry chứa mọi chỉ số của một lần
// chạy (xem literal `entry = {...}` bên dưới để biết chi tiết từng field).
const runs = new Map()
const warnings = [] // ghi chú cấp toàn cục để in ra cuối, không làm hỏng luồng chính

for (const f of listResultFiles(RESULTS_DIR)) {
  const m = f.match(FILE_RE)
  const [, topic, mode, runStr] = m
  const run = Number(runStr)
  const key = `${topic}|${mode}`

  const resultPath = join(RESULTS_DIR, f)
  const resultRead = safeReadJson(resultPath)
  if (!resultRead.ok) {
    warnings.push(`Bỏ qua ${f}: JSON không đọc được (${resultRead.error}).`)
    continue
  }

  const s = resultRead.data.metrics ?? {}
  // gRPC dùng grpc_req_duration/grpc_reqs; HTTP dùng http_req_duration/
  // http_reqs và có thêm http_req_failed (gRPC không có metric tương đương —
  // suy ra error rate từ tỉ lệ fail của `checks` thay thế).
  const isGrpc = s.grpc_req_duration != null
  const dur = s.http_req_duration ?? s.grpc_req_duration ?? {}
  // k6's grpc module (xem thực tế bench/results/02-protocol-grpc-run1.json)
  // KHÔNG xuất `grpc_reqs` — chỉ có `iterations`. run.sh tự nó cũng fallback
  // ba nấc y hệt (http_reqs || grpc_reqs || iterations) ở đoạn in nhanh cuối
  // file — dùng lại đúng thứ tự đó để RPS của nhánh gRPC không rơi vào "—".
  const reqs = s.http_reqs ?? s.grpc_reqs ?? s.iterations ?? {}
  const checks = s.checks ?? null

  let errorRatePct = null
  if (s.http_req_failed?.value != null) {
    errorRatePct = s.http_req_failed.value * 100
  } else if (checks != null && (checks.passes ?? 0) + (checks.fails ?? 0) > 0) {
    errorRatePct = (checks.fails / (checks.passes + checks.fails)) * 100
  }

  const metaPath = join(RESULTS_DIR, `${topic}-${mode}-run${run}-meta.json`)
  let metaOk = false
  let meta = null
  let metaError = null
  if (existsSync(metaPath)) {
    const metaRead = safeReadJson(metaPath)
    if (metaRead.ok) {
      metaOk = true
      meta = metaRead.data
    } else {
      metaError = metaRead.error
      warnings.push(`Meta hỏng cho ${topic}-${mode}-run${run}: ${metaError} — chỉ số phụ của lần chạy này bị bỏ qua, latency/RPS vẫn tính.`)
    }
  } else {
    warnings.push(`Thiếu ${topic}-${mode}-run${run}-meta.json — chỉ số phụ của lần chạy này bị bỏ qua.`)
  }

  // cache hit ratio (chủ đề #4): tính từ delta hits/misses trong meta, KHÔNG
  // phải từ số key sống sót (productCacheKeys chỉ là proxy đếm thiếu miss).
  let cacheHitRatioPct = null
  if (metaOk && meta.queryCacheHits != null && meta.queryCacheMisses != null) {
    const total = meta.queryCacheHits + meta.queryCacheMisses
    if (total > 0) cacheHitRatioPct = (meta.queryCacheHits / total) * 100
  }

  const entry = {
    run,
    isGrpc,
    p50: dur['p(50)'] ?? dur.med ?? null,
    p95: dur['p(95)'] ?? null,
    p99: dur['p(99)'] ?? null,
    rps: reqs.rate ?? null,
    errorRatePct,
    bytesMiB: s.data_received?.count != null ? s.data_received.count / 2 ** 20 : null,
    metaOk,
    metaError,
    mongoQueryDelta: metaOk ? meta.mongoQueryDelta ?? null : null,
    voucherClaims: metaOk ? meta.voucherClaims ?? null : null,
    cacheHitRatioPct,
    checksWarning: metaOk ? meta.checksWarning === true : false,
    checksPassRate: metaOk ? meta.checksPassRate ?? null : null,
    // resources chỉ có ở các lần chạy từ khi bench/lib/resources.sh ra đời.
    // Kết quả cũ hơn thiếu khoá này — để null và báo rõ trong report, KHÔNG
    // được lấp bằng 0 (0 giây CPU là một khẳng định sai, không phải 'thiếu').
    resources: metaOk ? meta.resources ?? null : null,
  }

  if (!runs.has(key)) runs.set(key, [])
  runs.get(key).push(entry)
}

// ── median hoá theo cấu hình ─────────────────────────────────────────────
function summarizeConfig(topic, mode) {
  const list = (runs.get(`${topic}|${mode}`) ?? []).sort((a, b) => a.run - b.run)
  const n = list.length
  const pick = (field) => median(list.map((r) => r[field]))
  // Median từng (service, chỉ số) độc lập — cùng cách xử lý như p95/RPS.
  const resPick = (svc, field) => median(list.map((r) => r.resources?.[svc]?.[field] ?? null))
  const resources = Object.fromEntries(
    RES_SERVICES.map((svc) => [svc, {
      cpuSeconds: resPick(svc, 'cpuSeconds'),
      memPeakMib: resPick(svc, 'memPeakMib'),
      memPeakAnonMib: resPick(svc, 'memPeakAnonMib'),
      memSamples: resPick(svc, 'memSamples'),
      // Chu kỳ lấy mẫu đọc TỪ DỮ LIỆU chứ không hằng số hoá lại ở đây — nếu
      // bench/lib/resources.sh đổi chu kỳ, ghi chú trong report phải đổi theo,
      // và kết quả cũ vẫn được mô tả bằng đúng chu kỳ lúc chúng được đo.
      memSampleIntervalSeconds: resPick(svc, 'memSampleIntervalSeconds'),
    }]),
  )
  const hasResources = RES_SERVICES.some(
    (svc) => resources[svc].cpuSeconds != null || resources[svc].memPeakAnonMib != null,
  )

  const warnedRuns = list.filter((r) => r.checksWarning).map((r) => r.run)
  const metaMissingRuns = list.filter((r) => !r.metaOk).map((r) => r.run)
  return {
    topic, mode, n, runNumbers: list.map((r) => r.run),
    isGrpc: list.some((r) => r.isGrpc),
    p50: pick('p50'), p95: pick('p95'), p99: pick('p99'),
    rps: pick('rps'), errorRatePct: pick('errorRatePct'), bytesMiB: pick('bytesMiB'),
    mongoQueryDelta: pick('mongoQueryDelta'), voucherClaims: pick('voucherClaims'),
    cacheHitRatioPct: pick('cacheHitRatioPct'),
    resources, hasResources,
    warnedRuns, metaMissingRuns,
    incomplete: n < EXPECTED_RUNS,
  }
}

const rows = []
for (const [topic, [, modeLabels]] of Object.entries(LABELS)) {
  for (const mode of Object.keys(modeLabels)) {
    rows.push(summarizeConfig(topic, mode))
  }
}

// ── đọc giới hạn container thật từ docker-compose.yml (sự thật kiểm chứng
// được, không suy đoán). Không có file / không đọc được thì bỏ trống ô đó.
function readContainerLimits() {
  const path = join(REPO_ROOT, 'docker-compose.yml')
  const out = { mongo: {}, redis: {}, api: {} }
  if (!existsSync(path)) return out
  try {
    const text = readFileSync(path, 'utf8')
    let currentService = null
    for (const line of text.split('\n')) {
      const svc = line.match(/^  (mongo|redis|api):\s*$/)
      if (svc) { currentService = svc[1]; continue }
      if (currentService && /^\S/.test(line)) currentService = null // ra khỏi block service
      const cpus = line.match(/^\s{4}cpus:\s*(\S+)/)
      const mem = line.match(/^\s{4}mem_limit:\s*(\S+)/)
      if (currentService && cpus) out[currentService].cpus = cpus[1]
      if (currentService && mem) out[currentService].mem = mem[1]
    }
  } catch { /* giữ nguyên out rỗng nếu parse lỗi — không làm hỏng report */ }
  return out
}
const limits = readContainerLimits()
const limitsLine = (svc) =>
  limits[svc]?.cpus || limits[svc]?.mem
    ? `\`${svc}\` ${limits[svc].cpus ?? '?'} cpu / ${limits[svc].mem ?? '?'}`
    : `\`${svc}\` _(không đọc được từ docker-compose.yml)_`

// ── Markdown ─────────────────────────────────────────────────────────────
let md = `# Kết quả benchmark — ecom-perf

_Sinh tự động bởi \`bench/summarize.mjs\` — không chỉnh sửa tay phần bảng biểu bên dưới, chạy lại script thay vì sửa trực tiếp._

## Môi trường đo

Giới hạn container (đọc từ \`docker-compose.yml\`): ${limitsLine('api')} · ${limitsLine('mongo')} · ${limitsLine('redis')} · k6 chạy trên host.

> ⚠️ **TODO (điền tay):** model CPU, dung lượng RAM, phiên bản Docker Desktop của máy đo — spec mục 8 yêu cầu ghi kèm các thông tin này, nhưng script không có cách nào tự xác định đáng tin cậy nên để trống.

Mỗi cấu hình dự kiến chạy ${EXPECTED_RUNS} lần, bảng dưới lấy **median**. Warm-up 30s/100 VUs trước mỗi lần, kết quả warm-up bị bỏ (spec mục 8).

`

function warnBadge(r) {
  const bits = []
  if (r.incomplete) bits.push(`⚠️ chỉ ${r.n}/${EXPECTED_RUNS} lần chạy`)
  if (r.warnedRuns.length) bits.push(`🚨 checksWarning ở lần chạy ${r.warnedRuns.join(', ')} — số liệu KHÔNG đáng tin`)
  if (r.metaMissingRuns.length) bits.push(`⚠️ thiếu/hỏng meta ở lần chạy ${r.metaMissingRuns.join(', ')}`)
  return bits.length ? ` ${bits.map((b) => `**[${b}]**`).join(' ')}` : ''
}

for (const [topic, [title, modeLabels]] of Object.entries(LABELS)) {
  const rs = rows.filter((r) => r.topic === topic)
  if (rs.every((r) => r.n === 0)) {
    md += `## ${title}\n\n_Không có dữ liệu cho chủ đề này trong \`${RESULTS_DIR}\`._\n\n`
    continue
  }

  md += `## ${title}\n\n`
  md += `| Chế độ | p50 (ms) | p95 (ms) | p99 (ms) | RPS | Lỗi (%) | Ghi chú |\n`
  md += `|---|---:|---:|---:|---:|---:|---|\n`
  for (const r of rs) {
    const label = modeLabels[r.mode] ?? r.mode
    if (r.n === 0) {
      md += `| ${label} | — | — | — | — | — | **[⚠️ KHÔNG CÓ DỮ LIỆU]** |\n`
      continue
    }
    md += `| ${label} | ${fmtMs(r.p50)} | ${fmtMs(r.p95)} | ${fmtMs(r.p99)} | ${fmtInt(r.rps)} | ${fmtPct(r.errorRatePct)} |${warnBadge(r)} |\n`
  }
  md += `\n`

  // ── Tài nguyên: CPU/RAM thật của từng nhánh ────────────────────────────────
  // Đặt ngay dưới bảng latency vì nó trả lời đúng câu hỏi kế tiếp: nhanh hơn
  // thì ĐỔI BẰNG gì. So sánh CPU giữa hai nhánh chỉ hợp lệ vì cả hai chạy đúng
  // 20.000 iteration (xem sharedIterations trong bench/k6/lib/options.js) —
  // cùng khối lượng công việc. Chuyển sang fixed-duration là cột này mất nghĩa.
  const resHeader = `| Chế độ | ${RES_SERVICES.map((svc) => `\`${svc}\``).join(' | ')} |\n|---|${RES_SERVICES.map(() => '---:').join('|')}|\n`
  const resRows = (field, decimals) =>
    rs.map((r) => `| ${modeLabels[r.mode] ?? r.mode} | ${RES_SERVICES.map((svc) => (r.n && r.hasResources ? fmt(r.resources[svc][field], decimals) : '—')).join(' | ')} |\n`).join('')

  if (rs.some((r) => r.hasResources)) {
    md += `**CPU tiêu tốn trong lần chạy (giây)** — delta \`cpu.stat/usage_usec\` của cgroup. Hai nhánh chạy cùng 20.000 iteration nên so sánh trực tiếp được:\n\n`
    md += resHeader + resRows('cpuSeconds', 2) + `\n`

    md += `**RAM đỉnh quan sát được (MiB)** — \`anon\` trong \`memory.stat\`, tức bộ nhớ của tiến trình, KHÔNG tính page cache:\n\n`
    md += resHeader + resRows('memPeakAnonMib', 1) + `\n`

    const interval = median(rs.flatMap((r) => RES_SERVICES.map((svc) => r.resources[svc].memSampleIntervalSeconds)))
    const samples = median(rs.flatMap((r) => RES_SERVICES.map((svc) => r.resources[svc].memSamples)))
    md += `> **Đọc cột RAM như một cận dưới.** \`memory.peak\` là read-only trong Docker Desktop nên không reset được giữa các lần chạy, và \`mongo\`/\`redis\` cố ý không bao giờ được restart — nên đỉnh ở đây lấy từ việc lấy mẫu \`memory.current\` ${interval != null ? `mỗi ${fmt(interval, 1)} s` : `theo chu kỳ không được ghi lại trong dữ liệu này`} (median ${fmtInt(samples)} mẫu mỗi lần chạy), tức là đỉnh **quan sát được**, không phải đỉnh thật. Con số tổng gồm cả page cache nằm ở khoá \`memPeakMib\` trong \`-meta.json\`; với \`mongo\` nó bị page cache chi phối và gần như đứng yên giữa các cấu hình, nên không dùng để so sánh.\n\n`
  } else {
    md += `_Chưa có số liệu CPU/RAM cho chủ đề này — các lần chạy hiện có được đo trước khi \`bench/lib/resources.sh\` tồn tại. Chạy lại \`bench/run.sh\` để bổ sung._\n\n`
  }

  // Chỉ số phụ đặc thù từng chủ đề (spec mục 6).
  if (topic === '02-protocol') {
    md += `**Dữ liệu nhận (bytes received)** — thước đo trực tiếp độ nén của protobuf so với JSON:\n\n`
    md += `| Chế độ | Dữ liệu nhận (MiB) |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtMs(r.bytesMiB) : '—'} |\n`
    md += `\n`
  }
  if (topic === '03-session-cache' || topic === '04-query-cache') {
    md += `**Delta \`opcounters.query\` trên Mongo** trong lần chạy (spec mục 6):\n\n`
    md += `| Chế độ | Query Mongo phát sinh |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtInt(r.mongoQueryDelta) : '—'} |\n`
    md += `\n`
  }
  if (topic === '04-query-cache') {
    md += `**Cache hit ratio** — tính từ delta \`keyspace_hits\`/\`keyspace_misses\` của Redis (không phải số key còn sống):\n\n`
    md += `| Chế độ | Hit ratio |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtPct(r.cacheHitRatioPct, 1) : '—'} |\n`
    md += `\n`
  }
  if (topic === '05-voucher') {
    md += `### Số voucher phát ra trên hạn mức 500 — chỉ số quyết định của chủ đề này\n\n`
    md += `| Chế độ | Voucher phát ra (median) | So với hạn mức 500 |\n|---|---:|---|\n`
    for (const r of rs) {
      const label = modeLabels[r.mode]
      if (!r.n || r.voucherClaims == null) { md += `| ${label} | — | — |\n`; continue }
      const claims = Math.round(r.voucherClaims)
      const cmp = claims === 500 ? 'đúng 500' : claims > 500 ? `vượt hạn mức +${claims - 500}` : `thiếu ${500 - claims}`
      md += `| ${label} | ${fmtInt(r.voucherClaims)} | ${cmp} |\n`
    }
    md += `\n`
  }
}

if (warnings.length) {
  md += `## Cảnh báo khi đọc dữ liệu thô\n\n`
  for (const w of warnings) md += `- ${w}\n`
  md += `\n`
}

md += `## Phân tích thủ công

> **TODO — điền tay, không sinh tự động.** Xem Task 7 Step 4: bằng chứng \`explain()\` chủ đề #1, ghi chú thắng/thua chủ đề #2, ghi chú hit ratio chủ đề #4, hai sai lệch so với đề (mục 7 của spec), kết luận từng chủ đề.
`

writeFileSync(join(REPORT_DIR, 'report.md'), md)
console.log(md)

// ── HTML ─────────────────────────────────────────────────────────────────
const chartData = Object.entries(LABELS)
  .map(([topic, [title, modeLabels]]) => {
    const rs = rows.filter((r) => r.topic === topic && r.n > 0 && r.p95 != null)
    if (rs.length === 0) return null
    return {
      title,
      bars: rows.filter((r) => r.topic === topic).map((r) => ({
        label: modeLabels[r.mode] ?? r.mode,
        p95: r.p95, rps: r.rps, n: r.n, incomplete: r.incomplete, warned: r.warnedRuns.length > 0,
      })),
    }
  })
  .filter(Boolean)

const esc = (s) => String(s).replace(/[&<>]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;' }[c]))

const html = `<title>ecom-perf · Kết quả benchmark</title>
<style>
:root { --bg:#fff; --fg:#16181d; --muted:#5b6270; --line:#e3e6ec; --a:#3b6ef5; --b:#12a594; --warn:#b5530f; --warnbg:#fef2e2; }
@media (prefers-color-scheme: dark) { :root:not([data-theme=light]) {
  --bg:#101216; --fg:#e8eaef; --muted:#9aa2b1; --line:#262b34; --a:#7aa2ff; --b:#3ddbc4; --warn:#ffb765; --warnbg:#2b1f10; } }
:root[data-theme=dark] { --bg:#101216; --fg:#e8eaef; --muted:#9aa2b1; --line:#262b34; --a:#7aa2ff; --b:#3ddbc4; --warn:#ffb765; --warnbg:#2b1f10; }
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
.gap { color:var(--muted); font-size:.85rem; font-style:italic; margin:.5rem 0; }
.badge { display:inline-block; background:var(--warnbg); color:var(--warn); border-radius:3px; padding:.05rem .4rem; font-size:.75rem; margin-left:.5rem; }
</style>
<main>
<h1>ecom-perf · Kết quả benchmark</h1>
<p class="sub">Median của tối đa ${EXPECTED_RUNS} lần chạy mỗi cấu hình. Nguồn: <code>${esc(RESULTS_DIR)}</code>.</p>
${chartData.map((c) => {
  const withP95 = c.bars.filter((b) => b.p95 != null)
  const max = withP95.length ? Math.max(...withP95.map((b) => b.p95)) : 0
  return `<section><h2>${esc(c.title)}</h2>
${c.bars.map((b, i) => {
  if (b.n === 0 || b.p95 == null) {
    return `<div class="row"><span class="name">${esc(b.label)}</span><span class="gap">không có dữ liệu</span><span></span></div>`
  }
  const badges = [b.incomplete ? `<span class="badge">${b.n}/${EXPECTED_RUNS} lần</span>` : '', b.warned ? '<span class="badge">checksWarning</span>' : ''].join('')
  return `<div class="row">
  <span class="name">${esc(b.label)}${badges}</span>
  <span class="track"><span class="fill" style="width:${max > 0 ? (b.p95 / max * 100).toFixed(1) : 0}%;background:var(--${i % 2 === 0 ? 'a' : 'b'})"></span></span>
  <span class="val">${b.p95.toFixed(1)} ms</span>
</div>`
}).join('\n')}
<p class="legend">Thanh biểu diễn p95 — ngắn hơn là tốt hơn. RPS: ${c.bars.filter((b) => b.n > 0).map((b) => `${esc(b.label)} ${b.rps != null ? Math.round(b.rps).toLocaleString('vi-VN') : '—'}`).join(' · ')}</p>
</section>`
}).join('\n')}
</main>`

writeFileSync(join(REPORT_DIR, 'report.html'), html)
console.log(`\nĐã ghi ${join(REPORT_DIR, 'report.md')} và ${join(REPORT_DIR, 'report.html')}`)
if (warnings.length) console.log(`\n(${warnings.length} cảnh báo khi đọc dữ liệu thô — xem mục "Cảnh báo" trong report.md)`)
