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
const BASE_LABELS = {
  '01-index': ['Chủ đề #1 — DB Index', { basic: 'Không index', opt: 'Có index' }],
  '02-protocol': ['Chủ đề #2 — Protocol', { http: 'HTTP/JSON', grpc: 'gRPC/protobuf' }],
  '03-session-cache': ['Chủ đề #3 — Session cache', { basic: 'Auth query Mongo', opt: 'Auth qua Redis' }],
  '04-query-cache': ['Chủ đề #4 — Query cache', { basic: 'Đọc Mongo', opt: 'Cache Redis' }],
  '05-voucher': ['Chủ đề #5 — Deal hot 500 voucher', { basic: 'Đọc rồi $inc', slot: 'Slot atomic' }],
}

// Hồ sơ đo. 'spec' là bộ 20.000-iteration theo đúng đề bài — nguồn của mọi con
// số đã công bố. 'long' và 'open' là phép đo BỔ SUNG trên cùng hệ thống, tên
// file mang thêm hậu tố nên chúng nằm ở khoá topic riêng và không bao giờ trộn
// median với bộ 'spec'.
const PROFILES = [
  { key: 'spec', suffix: '', title: '', blurb: '' },
  { key: 'long', suffix: '-long', title: ' · cửa sổ đo dài', blurb: 'Cùng hệ thống, cùng mức tải, nhưng đo trong 60 giây thay vì 2–5 giây.' },
  { key: 'open', suffix: '-open', title: ' · mô hình mở', blurb: 'Nhịp request đến cố định, không phụ thuộc server có kịp hay không — chỉ số quyết định là số iteration bị bỏ rơi.' },
]

// Thứ tự hồ sơ ở VÒNG NGOÀI: báo cáo đọc theo nhóm phép đo (cả 5 chủ đề ở hồ sơ
// spec, rồi cả 5 ở hồ sơ dài...), không phải xen kẽ ba hồ sơ trong mỗi chủ đề.
const LABELS = {}
for (const prof of PROFILES) {
  for (const [topic, [title, modes]] of Object.entries(BASE_LABELS)) {
    LABELS[topic + prof.suffix] = [title + prof.title, modes, topic, prof]
  }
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
  // Các lần chạy của phép quét bão hoà (hồ sơ 'sweep') dùng số VU làm số thứ tự
  // lần chạy, nên chúng khớp FILE_RE và sẽ bị gom thành median như một cấu hình
  // bình thường — một median trộn 100 VU với 2.000 VU thì vô nghĩa. Chúng được
  // đọc riêng qua sweep-<topic>.json do bench/sweep.sh tổng hợp.
  return readdirSync(dir).filter((f) => FILE_RE.test(f) && !/-sweep-/.test(f))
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
    // Ở mô hình mở, đây là chỉ số quyết định: số request k6 ĐÁNG LẼ phải gửi
    // theo nhịp đã định nhưng không gửi được vì hệ thống không tiêu hoá kịp.
    // Ở mô hình đóng nó luôn bằng 0 theo định nghĩa.
    dropped: s.dropped_iterations?.count ?? null,
  }

  if (!runs.has(key)) runs.set(key, [])
  runs.get(key).push(entry)
}

// ── median hoá theo cấu hình ─────────────────────────────────────────────
function summarizeConfig(topic, mode) {
  const [, , baseTopic, profile] = LABELS[topic] ?? [null, null, topic, PROFILES[0]]
  const list = (runs.get(`${topic}|${mode}`) ?? []).sort((a, b) => a.run - b.run)
  const n = list.length
  const pick = (field) => median(list.map((r) => r[field]))
  // A4 — độ phân tán. Median một mình che mất biến động giữa các lần chạy, mà
  // cửa sổ đo của phần lớn cấu hình chỉ dài vài giây nên biến động là có thật:
  // không có min–max thì không ai biết một khác biệt 5% là tín hiệu hay nhiễu.
  const spread = (field) => {
    const xs = list.map((r) => r[field]).filter((v) => v != null && Number.isFinite(v))
    return xs.length ? { min: Math.min(...xs), max: Math.max(...xs) } : { min: null, max: null }
  }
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
    topic, baseTopic, profile, mode, n, runNumbers: list.map((r) => r.run),
    isGrpc: list.some((r) => r.isGrpc),
    p50: pick('p50'), p95: pick('p95'), p99: pick('p99'),
    p95Spread: spread('p95'), rpsSpread: spread('rps'),
    rps: pick('rps'), errorRatePct: pick('errorRatePct'), bytesMiB: pick('bytesMiB'),
    mongoQueryDelta: pick('mongoQueryDelta'), voucherClaims: pick('voucherClaims'),
    cacheHitRatioPct: pick('cacheHitRatioPct'),
    resources, hasResources,
    dropped: pick('dropped'),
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

for (const [topic, [title, modeLabels, baseTopic, prof]] of Object.entries(LABELS)) {
  const rs = rows.filter((r) => r.topic === topic)
  if (rs.every((r) => r.n === 0)) {
    // Hồ sơ bổ sung chưa chạy thì im lặng bỏ qua — in "không có dữ liệu" cho
    // mười mục chưa từng được yêu cầu chạy chỉ làm loãng báo cáo. Còn một chủ
    // đề theo đề bài mà trống thì vẫn phải kêu lên.
    if (prof.key === 'spec') {
      md += `## ${title}\n\n_Không có dữ liệu cho chủ đề này trong \`${RESULTS_DIR}\`._\n\n`
    }
    continue
  }

  md += `## ${title}\n\n`
  if (prof.blurb) md += `_${prof.blurb}_\n\n`
  md += `| Chế độ | p50 (ms) | p95 (ms) | p95 thấp–cao | p99 (ms) | RPS | Lỗi (%) | Ghi chú |\n`
  md += `|---|---:|---:|---:|---:|---:|---:|---|\n`
  for (const r of rs) {
    const label = modeLabels[r.mode] ?? r.mode
    if (r.n === 0) {
      md += `| ${label} | — | — | — | — | — | — | **[⚠️ KHÔNG CÓ DỮ LIỆU]** |\n`
      continue
    }
    const sp = r.p95Spread.min == null ? '—'
      : r.n === 1 ? `1 lần chạy`
      : `${fmtMs(r.p95Spread.min)} – ${fmtMs(r.p95Spread.max)}`
    md += `| ${label} | ${fmtMs(r.p50)} | ${fmtMs(r.p95)} | ${sp} | ${fmtMs(r.p99)} | ${fmtInt(r.rps)} | ${fmtPct(r.errorRatePct)} |${warnBadge(r)} |\n`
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
  if (baseTopic === '02-protocol') {
    md += `**Dữ liệu nhận (bytes received)** — thước đo trực tiếp độ nén của protobuf so với JSON:\n\n`
    md += `| Chế độ | Dữ liệu nhận (MiB) |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtMs(r.bytesMiB) : '—'} |\n`
    md += `\n`
  }
  if (baseTopic === '03-session-cache' || baseTopic === '04-query-cache') {
    md += `**Delta \`opcounters.query\` trên Mongo** trong lần chạy (spec mục 6):\n\n`
    md += `| Chế độ | Query Mongo phát sinh |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtInt(r.mongoQueryDelta) : '—'} |\n`
    md += `\n`
  }
  if (baseTopic === '04-query-cache') {
    md += `**Cache hit ratio** — tính từ delta \`keyspace_hits\`/\`keyspace_misses\` của Redis (không phải số key còn sống):\n\n`
    md += `| Chế độ | Hit ratio |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtPct(r.cacheHitRatioPct, 1) : '—'} |\n`
    md += `\n`
  }
  if (prof.key === 'open') {
    md += `**Iteration bị bỏ rơi** — số request k6 đáng lẽ phải gửi theo nhịp đã định nhưng hệ thống không tiêu hoá kịp. Đây là chỉ số quyết định của mô hình mở: ở mô hình đóng nó luôn bằng 0 theo định nghĩa, nên mọi quá tải đều bị giấu vào độ trễ.\n\n`
    md += `| Chế độ | Iteration bị bỏ rơi |\n|---|---:|\n`
    for (const r of rs) md += `| ${modeLabels[r.mode]} | ${r.n ? fmtInt(r.dropped) : '—'} |\n`
    md += `\n`
  }
  if (baseTopic === '05-voucher') {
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
// Biểu đồ vẽ bằng SVG sinh tại chỗ, KHÔNG thư viện ngoài: report.html phải mở
// được bằng file:// trên một máy không có mạng.
//
// Màu lấy từ hai slot đầu của bảng màu categorical đã kiểm định — slot 1 (xanh)
// luôn là nhánh Cơ bản, slot 2 (cam) luôn là nhánh Cải tiến, giữ nguyên qua MỌI
// biểu đồ: màu đi theo thực thể chứ không theo thứ hạng, nên đọc một biểu đồ là
// đọc được tất cả. Đã chạy validator ở cả hai chế độ: sáu kiểm tra đều PASS kể
// cả all-pairs (ΔE mù màu 24,7 sáng / 26,8 tối, ngưỡng là 8).

const VB_W = 620
const PLOT_H = 168
const PAD = { top: 24, right: 10, bottom: 30, left: 56 }
const VB_H = PAD.top + PLOT_H + PAD.bottom
const PLOT_W = VB_W - PAD.left - PAD.right
const BAR_MAX = 24 // cột không bao giờ lấp đầy ô của nó — phần thừa là khoảng thở
const SURFACE_GAP = 2 // khe hở MÀU NỀN giữa hai cột kề nhau, không phải viền

const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))

// Trục y dừng ở một số tròn. Bước 1,5/2,5/3 có mặt vì thiếu chúng thì một giá
// trị 2,6 bị làm tròn lên 5 và cột chỉ còn nửa chiều cao đáng ra phải có.
function tickDecimals(ticks) {
  const step = ticks.length > 1 ? ticks[1] - ticks[0] : 0
  if (!(step > 0)) return 0
  if (step >= 1) return Number.isInteger(step) ? 0 : 1
  return step >= 0.1 ? 1 : 2
}

function niceScale(max, n = 4) {
  if (!(max > 0) || !Number.isFinite(max)) return { max: 1, ticks: [0, 0.25, 0.5, 0.75, 1] }
  const pow = 10 ** Math.floor(Math.log10(max))
  const top = pow * [1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10].find((s) => s * pow >= max - 1e-9)
  return { max: top, ticks: Array.from({ length: n + 1 }, (_, i) => (top * i) / n) }
}

// Đầu-dữ-liệu bo 4px, chân vuông ở đường cơ sở: cột mọc lên từ baseline nên chỉ
// đầu trên mới là "đầu dữ liệu".
function barPath(x, y, w, h) {
  const r = Math.max(0, Math.min(4, w / 2, h))
  return `M${x} ${y + h}L${x} ${y + r}Q${x} ${y} ${x + r} ${y}L${x + w - r} ${y}Q${x + w} ${y} ${x + w} ${y + r}L${x + w} ${y + h}Z`
}

function axisAndGrid(scale) {
  const dec = tickDecimals(scale.ticks)
  const fmtTick = (t) => fmt(t, dec)
  const y = (v) => PAD.top + PLOT_H - (v / scale.max) * PLOT_H
  const grid = scale.ticks
    .map((t) => `<line class="grid" x1="${PAD.left}" x2="${PAD.left + PLOT_W}" y1="${y(t).toFixed(1)}" y2="${y(t).toFixed(1)}"/>`)
    .join('')
  const labels = scale.ticks
    .map((t) => `<text class="tick" x="${PAD.left - 8}" y="${(y(t) + 3.5).toFixed(1)}" text-anchor="end">${esc(fmtTick(t))}</text>`)
    .join('')
  const base = `<line class="axis" x1="${PAD.left}" x2="${PAD.left + PLOT_W}" y1="${PAD.top + PLOT_H}" y2="${PAD.top + PLOT_H}"/>`
  return grid + base + labels
}

// Cột nhóm: mỗi ô là một hạng mục, trong ô là các series cạnh nhau.
// labelIdx = chỉ số hạng mục DUY NHẤT được gắn nhãn trực tiếp. Cố ý chỉ một:
// gắn số lên mọi cột thì không ai đọc, còn mọi giá trị vẫn lấy được ở tooltip
// và ở bảng dữ liệu kèm theo mỗi biểu đồ.
function groupedColumns({ categories, seriesLabels, unit, decimals, labelIdx = null }) {
  const all = categories.flatMap((c) => c.values).filter((v) => v != null && Number.isFinite(v))
  const scale = niceScale(all.length ? Math.max(...all) : 0)
  const y = (v) => PAD.top + PLOT_H - (v / scale.max) * PLOT_H
  const band = PLOT_W / categories.length
  const nS = seriesLabels.length
  const barW = Math.min(BAR_MAX, (band * 0.62 - SURFACE_GAP * (nS - 1)) / nS)
  const groupW = barW * nS + SURFACE_GAP * (nS - 1)

  // Nhãn trực tiếp chỉ được vẽ khi CHẮC CHẮN không đè lên nhau. Hai cột kề nhau
  // cách tâm nhau đúng barW+2px, mà một nhãn như "3.180,5" rộng gấp đôi chừng
  // đó — nên với giá trị gần nhau, hai nhãn sẽ chồng lên nhau thành một mớ ký
  // tự không đọc được (đã thấy đúng hiện tượng này ở chủ đề #2 và #3). Ước
  // lượng bề rộng trước; nếu không đủ chỗ thì chỉ gắn nhãn cho cột lớn hơn và
  // để tooltip + bảng dữ liệu mang phần còn lại.
  const textW = (t) => t.length * 6.3
  let marks = ''
  categories.forEach((cat, ci) => {
    const x0 = PAD.left + band * ci + (band - groupW) / 2
    let labelled = null
    if (ci === labelIdx) {
      const finite = cat.values.map((v, i) => [v, i]).filter(([v]) => v != null && Number.isFinite(v))
      const widest = finite.reduce((acc, [v]) => Math.max(acc, textW(fmt(v, decimals))), 0)
      labelled = widest <= barW + SURFACE_GAP
        ? 'all'
        : finite.length
          ? finite.reduce((a, b) => (b[0] > a[0] ? b : a))[1]
          : null
    }
    cat.values.forEach((v, si) => {
      if (v == null || !Number.isFinite(v)) return
      const x = x0 + si * (barW + SURFACE_GAP)
      const h = Math.max(1, PAD.top + PLOT_H - y(v))
      const tip = `${seriesLabels[si]} · ${cat.label}: ${fmt(v, decimals)}${unit}`
      marks += `<path class="bar s${si + 1}" d="${barPath(x, y(v), barW, h)}" data-tip="${esc(tip)}"><title>${esc(tip)}</title></path>`
      if (labelled === 'all' || labelled === si) {
        marks += `<text class="vlabel" x="${(x + barW / 2).toFixed(1)}" y="${(y(v) - 7).toFixed(1)}" text-anchor="middle">${esc(fmt(v, decimals))}</text>`
      }
    })
  })

  const xlabels = categories
    .map((c, ci) => `<text class="tick" x="${(PAD.left + band * ci + band / 2).toFixed(1)}" y="${PAD.top + PLOT_H + 19}" text-anchor="middle">${esc(c.label)}</text>`)
    .join('')

  return `<svg viewBox="0 0 ${VB_W} ${VB_H}" role="img" preserveAspectRatio="xMidYMid meet">
${axisAndGrid(scale)}${marks}${xlabels}</svg>`
}

// Biểu đồ nhỏ cho small multiples. PHẢI có hình học riêng: nhồi viewBox 620px
// vào một ô rộng 11rem thì mọi chữ co lại còn ~3px và không đọc được nữa (đã
// thấy đúng vậy khi dùng chung groupedColumns).
const MINI = { w: 210, h: 156, left: 38, right: 8, top: 22, bottom: 20 }
function miniColumns({ values, seriesLabels, unit, decimals, panelLabel }) {
  const finite = values.filter((v) => v != null && Number.isFinite(v))
  const scale = niceScale(finite.length ? Math.max(...finite) : 0, 2)
  const plotW = MINI.w - MINI.left - MINI.right
  const plotH = MINI.h - MINI.top - MINI.bottom
  const y = (v) => MINI.top + plotH - (v / scale.max) * plotH
  const barW = Math.min(BAR_MAX, (plotW * 0.5 - SURFACE_GAP) / values.length)
  const groupW = barW * values.length + SURFACE_GAP * (values.length - 1)
  const x0 = MINI.left + (plotW - groupW) / 2

  const grid = scale.ticks
    .map((t) => `<line class="grid" x1="${MINI.left}" x2="${MINI.left + plotW}" y1="${y(t).toFixed(1)}" y2="${y(t).toFixed(1)}"/>`)
    .join('')
  const dec = tickDecimals(scale.ticks)
  const ticks = scale.ticks
    .map((t) => `<text class="tick" x="${MINI.left - 6}" y="${(y(t) + 3.5).toFixed(1)}" text-anchor="end">${esc(fmt(t, dec))}</text>`)
    .join('')
  const base = `<line class="axis" x1="${MINI.left}" x2="${MINI.left + plotW}" y1="${MINI.top + plotH}" y2="${MINI.top + plotH}"/>`

  let marks = ''
  values.forEach((v, si) => {
    if (v == null || !Number.isFinite(v)) return
    const x = x0 + si * (barW + SURFACE_GAP)
    const h = Math.max(1, MINI.top + plotH - y(v))
    const tip = `${seriesLabels[si]} · ${panelLabel}: ${fmt(v, decimals)}${unit}`
    marks += `<path class="bar s${si + 1}" d="${barPath(x, y(v), barW, h)}" data-tip="${esc(tip)}"><title>${esc(tip)}</title></path>`
    marks += `<text class="vlabel" x="${(x + barW / 2).toFixed(1)}" y="${(y(v) - 6).toFixed(1)}" text-anchor="middle">${esc(fmt(v, decimals))}</text>`
  })

  return `<svg viewBox="0 0 ${MINI.w} ${MINI.h}" role="img" preserveAspectRatio="xMidYMid meet">${grid}${base}${ticks}${marks}</svg>`
}

// Đường cong bão hoà (A3). Hai series, nhãn đặt ở cuối đường chứ không rải khắp.
function lineChart({ xs, series, unit, decimals, xTitle }) {
  const all = series.flatMap((s) => s.values).filter((v) => v != null && Number.isFinite(v))
  const scale = niceScale(all.length ? Math.max(...all) : 0)
  const y = (v) => PAD.top + PLOT_H - (v / scale.max) * PLOT_H
  const RIGHT = 58 // chừa chỗ cho nhãn cuối đường, không để nó tràn ra ngoài
  const w = PLOT_W - RIGHT
  const x = (i) => PAD.left + (xs.length > 1 ? (w * i) / (xs.length - 1) : w / 2)

  let marks = ''
  series.forEach((s, si) => {
    const pts = s.values.map((v, i) => (v == null ? null : [x(i), y(v)])).filter(Boolean)
    if (!pts.length) return
    marks += `<polyline class="line s${si + 1}" points="${pts.map(([a, b]) => `${a.toFixed(1)},${b.toFixed(1)}`).join(' ')}"/>`
    s.values.forEach((v, i) => {
      if (v == null) return
      const tip = `${s.label} · ${xs[i]} VU: ${fmt(v, decimals)}${unit}`
      // Vòng 2px màu nền quanh mỗi điểm để nó không biến mất ở chỗ hai đường cắt nhau.
      marks += `<circle class="dot s${si + 1}" cx="${x(i).toFixed(1)}" cy="${y(v).toFixed(1)}" r="4.5" data-tip="${esc(tip)}"><title>${esc(tip)}</title></circle>`
    })
    const last = s.values.map((v, i) => [v, i]).filter(([v]) => v != null).pop()
    if (last) {
      marks += `<text class="endlabel" x="${(x(last[1]) + 9).toFixed(1)}" y="${(y(last[0]) + 3.5).toFixed(1)}">${esc(s.label)}</text>`
    }
  })

  const xlabels = xs
    .map((v, i) => `<text class="tick" x="${x(i).toFixed(1)}" y="${PAD.top + PLOT_H + 19}" text-anchor="middle">${esc(String(v))}</text>`)
    .join('')

  return `<svg viewBox="0 0 ${VB_W} ${VB_H}" role="img" preserveAspectRatio="xMidYMid meet">
${axisAndGrid(scale)}${marks}${xlabels}
<text class="axistitle" x="${PAD.left + w / 2}" y="${VB_H - 2}" text-anchor="middle">${esc(xTitle)}</text></svg>`
}

function legend(labels) {
  return `<div class="legend">${labels
    .map((l, i) => `<span class="key"><i class="sw s${i + 1}"></i>${esc(l)}</span>`)
    .join('')}</div>`
}

// Mỗi biểu đồ đi kèm một bảng tương đương — tooltip không bao giờ là đường duy
// nhất để đọc được một con số.
function tableView(headers, rows) {
  return `<details class="tv"><summary>Xem dạng bảng</summary><div class="tw"><table>
<thead><tr>${headers.map((h, i) => `<th${i ? ' class="num"' : ''}>${esc(h)}</th>`).join('')}</tr></thead>
<tbody>${rows.map((r) => `<tr>${r.map((c, i) => `<td${i ? ' class="num"' : ''}>${esc(c)}</td>`).join('')}</tr>`).join('')}</tbody>
</table></div></details>`
}

function figure(title, note, chart, legendLabels, table) {
  return `<figure class="fig">
<figcaption>${esc(title)}${note ? `<span class="note">${esc(note)}</span>` : ''}</figcaption>
${legendLabels ? legend(legendLabels) : ''}${chart}${table}
</figure>`
}

// ── dữ liệu quét bão hoà (A3), nếu có ───────────────────────────────────────
function readSweeps(dir) {
  const out = new Map()
  if (!existsSync(dir)) return out
  for (const f of readdirSync(dir).filter((n) => /^sweep-.+\.json$/.test(n))) {
    const r = safeReadJson(join(dir, f))
    if (!r.ok || !Array.isArray(r.data?.points)) {
      warnings.push(`Bỏ qua ${f}: không đọc được dữ liệu quét bão hoà.`)
      continue
    }
    out.set(r.data.topic, r.data)
  }
  return out
}
const sweeps = readSweeps(RESULTS_DIR)

// ── dựng từng section ───────────────────────────────────────────────────────
const RES_LABEL = { api: 'api (Go)', mongo: 'mongo', redis: 'redis' }

function statRow(rs, baseTopic, modeLabels, prof) {
  const [a, b] = rs
  if (!a?.n || !b?.n) return ''
  const tiles = []
  const delta = (x, yv) => (x != null && yv != null && x !== 0 ? ((yv - x) / x) * 100 : null)
  const d95 = delta(a.p95, b.p95)
  const dRps = delta(a.rps, b.rps)
  if (prof?.key === 'open') {
    tiles.push({ label: 'Iteration bị bỏ rơi', value: `${fmtInt(b.dropped)} vs ${fmtInt(a.dropped)}`, delta: null })
  }
  tiles.push({ label: `p95 · ${modeLabels[b.mode]}`, value: `${fmt(b.p95, 1)} ms`, delta: d95, goodWhenDown: true, ratio: a.p95 / b.p95 })
  tiles.push({ label: `RPS · ${modeLabels[b.mode]}`, value: fmtInt(b.rps), delta: dRps, goodWhenDown: false, ratio: b.rps / a.rps })
  if (baseTopic === '05-voucher' && b.voucherClaims != null && a.voucherClaims != null) {
    tiles.push({ label: 'Voucher phát ra / 500', value: `${fmtInt(b.voucherClaims)} vs ${fmtInt(a.voucherClaims)}`, delta: null })
  } else if ((baseTopic === '03-session-cache' || baseTopic === '04-query-cache') && b.mongoQueryDelta != null) {
    // Ít query hơn là TỐT — thiếu goodWhenDown thì ô này bị tô đỏ đúng lúc đáng
    // lẽ phải xanh, tức là biểu đồ nói ngược lại kết luận của báo cáo.
    tiles.push({ label: 'Query Mongo', value: `${fmtInt(b.mongoQueryDelta)} vs ${fmtInt(a.mongoQueryDelta)}`, delta: delta(a.mongoQueryDelta, b.mongoQueryDelta), goodWhenDown: true })
  } else if (baseTopic === '02-protocol' && b.bytesMiB != null) {
    tiles.push({ label: 'Dữ liệu nhận', value: `${fmt(b.bytesMiB, 0)} MiB`, delta: delta(a.bytesMiB, b.bytesMiB), goodWhenDown: true })
  }
  return `<div class="tiles">${tiles
    .map((t) => {
      let d = ''
      if (t.delta != null && Number.isFinite(t.delta)) {
        const good = t.goodWhenDown ? t.delta < 0 : t.delta > 0
        // Quá 200% thì phần trăm hết đọc được ("+2.230,7%"); bội số nói đúng
        // cùng một sự thật mà đọc được ngay ("×24,3").
        const big = Math.abs(t.delta) >= 200 && t.ratio != null && Number.isFinite(t.ratio)
        const txt = big ? `×${fmt(t.ratio, 1)}` : `${t.delta > 0 ? '+' : ''}${fmt(t.delta, 1)}%`
        d = `<span class="d ${good ? 'up' : 'down'}">${txt} so với ${esc(modeLabels[a.mode])}</span>`
      }
      return `<div class="tile"><span class="tl">${esc(t.label)}</span><b class="tv2">${esc(t.value)}</b>${d}</div>`
    })
    .join('')}</div>`
}

const sections = Object.entries(LABELS)
  .map(([topic, [title, modeLabels, baseTopic, prof]]) => {
    const rs = rows.filter((r) => r.topic === topic)
    if (rs.every((r) => r.n === 0)) return ''
    const labels = rs.map((r) => modeLabels[r.mode] ?? r.mode)

    let body = prof.blurb ? `<p class="blurb">${esc(prof.blurb)}</p>` : ''
    body += statRow(rs, baseTopic, modeLabels, prof)

    // 1. Độ trễ — cùng đơn vị, cùng bậc độ lớn nên dùng chung một trục.
    body += figure(
      'Độ trễ theo percentile (ms)',
      'thấp hơn là tốt hơn',
      groupedColumns({
        categories: [
          { label: 'p50', values: rs.map((r) => r.p50) },
          { label: 'p95', values: rs.map((r) => r.p95) },
          { label: 'p99', values: rs.map((r) => r.p99) },
        ],
        seriesLabels: labels,
        unit: ' ms',
        decimals: 1,
        labelIdx: 1, // chỉ p95 — chỉ số được nhắc xuyên suốt báo cáo
      }),
      labels,
      tableView(
        ['Chế độ', 'p50 (ms)', 'p95 (ms)', 'p95 thấp–cao', 'p99 (ms)', 'RPS', 'Lỗi'],
        rs.map((r) => [
          modeLabels[r.mode] ?? r.mode,
          fmtMs(r.p50), fmtMs(r.p95),
          r.p95Spread?.min == null ? '—' : r.n === 1 ? '1 lần chạy' : `${fmtMs(r.p95Spread.min)} – ${fmtMs(r.p95Spread.max)}`,
          fmtMs(r.p99), fmtInt(r.rps), fmtPct(r.errorRatePct),
        ]),
      ),
    )

    // 2. CPU — small multiples, MỘT TRỤC RIÊNG mỗi container. Dùng chung trục thì
    // redis (~0,06 s) biến mất hoàn toàn cạnh mongo (~4,4 s), và cái mất đi lại
    // đúng là thứ cần đọc: mỗi container tốn thêm bao nhiêu so với chính nó.
    if (rs.some((r) => r.hasResources)) {
      const panels = RES_SERVICES.map((svc) => {
        const vals = rs.map((r) => (r.hasResources ? r.resources[svc].cpuSeconds : null))
        return `<div class="panel"><span class="ptitle">${esc(RES_LABEL[svc])}</span>${miniColumns({
          values: vals, seriesLabels: labels, unit: ' s', decimals: 2, panelLabel: RES_LABEL[svc],
        })}</div>`
      }).join('')
      body += figure(
        'CPU tiêu tốn trong lần chạy (giây)',
        'mỗi container một trục riêng · hai nhánh cùng 20.000 iteration nên so trực tiếp được',
        `<div class="panels">${panels}</div>`,
        labels,
        tableView(
          ['Chế độ', ...RES_SERVICES.map((s) => `CPU ${s} (s)`), ...RES_SERVICES.map((s) => `RAM ${s} (MiB)`)],
          rs.map((r) => [
            modeLabels[r.mode] ?? r.mode,
            ...RES_SERVICES.map((s) => (r.hasResources ? fmt(r.resources[s].cpuSeconds, 2) : '—')),
            ...RES_SERVICES.map((s) => (r.hasResources ? fmt(r.resources[s].memPeakAnonMib, 1) : '—')),
          ]),
        ),
      )
    }

    // 3. Đường cong bão hoà (A3) — chỉ hiện với chủ đề đã chạy quét.
    const sw = prof.key === 'spec' ? sweeps.get(baseTopic) : null
    if (sw) {
      const xs = [...new Set(sw.points.map((p) => p.vus))].sort((a, b) => a - b)
      const modes = [...new Set(sw.points.map((p) => p.mode))]
      const series = modes.map((m) => ({
        label: modeLabels[m] ?? m,
        values: xs.map((v) => sw.points.find((p) => p.mode === m && p.vus === v)?.p95 ?? null),
      }))
      body += figure(
        'Đường cong bão hoà — p95 theo mức tải (ms)',
        'điểm gãy của đường nói nhiều hơn bất kỳ con số đơn lẻ nào',
        lineChart({ xs, series, unit: ' ms', decimals: 0, xTitle: 'VU đồng thời' }),
        series.map((s) => s.label),
        tableView(
          ['VU', ...series.map((s) => `p95 · ${s.label} (ms)`), ...series.map((s) => `RPS · ${s.label}`)],
          xs.map((v, i) => [
            String(v),
            ...series.map((s) => fmtMs(s.values[i])),
            ...modes.map((m) => fmtInt(sw.points.find((p) => p.mode === m && p.vus === v)?.rps ?? null)),
          ]),
        ),
      )
    }

    return `<section><h2>${esc(title)}</h2>${body}</section>`
  })
  .filter(Boolean)
  .join('\n')

const html = `<title>ecom-perf · Kết quả benchmark</title>
<style>
:root {
  color-scheme: light;
  --page:#f9f9f7; --surface-1:#fcfcfb;
  --text-primary:#0b0b0b; --text-secondary:#52514e; --muted:#898781;
  --grid:#e1e0d9; --axis:#c3c2b7; --border:rgba(11,11,11,0.10);
  --series-1:#2a78d6; --series-2:#eb6834; --good:#006300; --bad:#d03b3b;
}
@media (prefers-color-scheme: dark) { :root:not([data-theme=light]) {
  color-scheme: dark;
  --page:#0d0d0d; --surface-1:#1a1a19;
  --text-primary:#ffffff; --text-secondary:#c3c2b7; --muted:#898781;
  --grid:#2c2c2a; --axis:#383835; --border:rgba(255,255,255,0.10);
  --series-1:#3987e5; --series-2:#d95926; --good:#0ca30c; --bad:#e66767;
} }
:root[data-theme=dark] {
  color-scheme: dark;
  --page:#0d0d0d; --surface-1:#1a1a19;
  --text-primary:#ffffff; --text-secondary:#c3c2b7; --muted:#898781;
  --grid:#2c2c2a; --axis:#383835; --border:rgba(255,255,255,0.10);
  --series-1:#3987e5; --series-2:#d95926; --good:#0ca30c; --bad:#e66767;
}
* { box-sizing:border-box; }
body { background:var(--page); color:var(--text-primary); margin:0; padding:2.5rem 1.25rem 4rem;
  font:16px/1.6 system-ui,-apple-system,"Segoe UI",sans-serif; }
main { max-width:47rem; margin:0 auto; }
h1 { font-size:1.5rem; margin:0 0 .25rem; letter-spacing:-.01em; }
p.sub { color:var(--text-secondary); margin:0 0 2rem; font-size:.9rem; }
section { background:var(--surface-1); border:1px solid var(--border); border-radius:10px;
  padding:1.5rem; margin-bottom:1.5rem; }
h2 { font-size:1.05rem; margin:0 0 1.25rem; }
.blurb { color:var(--text-secondary); font-size:.85rem; margin:-.75rem 0 1.25rem; }
.tiles { display:flex; flex-wrap:wrap; gap:.75rem; margin-bottom:1.75rem; }
.tile { flex:1 1 9rem; border:1px solid var(--border); border-radius:8px; padding:.7rem .85rem; }
.tl { display:block; color:var(--text-secondary); font-size:.78rem; }
.tv2 { display:block; font-size:1.5rem; font-weight:600; letter-spacing:-.02em; margin:.1rem 0 .15rem; }
.d { font-size:.75rem; color:var(--text-secondary); }
.d.up { color:var(--good); } .d.down { color:var(--bad); }
.fig { margin:0 0 1.75rem; }
figcaption { font-size:.85rem; font-weight:600; margin-bottom:.5rem; }
figcaption .note { display:block; font-weight:400; color:var(--muted); font-size:.78rem; }
.legend { display:flex; flex-wrap:wrap; gap:1rem; margin:.35rem 0 .5rem; }
.key { display:inline-flex; align-items:center; gap:.4rem; font-size:.8rem; color:var(--text-secondary); }
.sw { width:11px; height:11px; border-radius:3px; display:inline-block; }
.sw.s1 { background:var(--series-1); } .sw.s2 { background:var(--series-2); }
svg { display:block; width:100%; height:auto; max-width:620px; overflow:visible; }
.grid { stroke:var(--grid); stroke-width:1; }
.axis { stroke:var(--axis); stroke-width:1; }
.tick { fill:var(--muted); font-size:11px; font-variant-numeric:tabular-nums; }
.axistitle { fill:var(--muted); font-size:11px; }
.vlabel { fill:var(--text-secondary); font-size:11.5px; font-weight:600; font-variant-numeric:tabular-nums; }
.endlabel { fill:var(--text-secondary); font-size:11px; }
.bar.s1 { fill:var(--series-1); } .bar.s2 { fill:var(--series-2); }
.line { fill:none; stroke-width:2; stroke-linejoin:round; stroke-linecap:round; }
.line.s1 { stroke:var(--series-1); } .line.s2 { stroke:var(--series-2); }
.dot { stroke:var(--surface-1); stroke-width:2; }
.dot.s1 { fill:var(--series-1); } .dot.s2 { fill:var(--series-2); }
.bar, .dot { cursor:default; }
.panels { display:flex; flex-wrap:wrap; gap:1rem; }
.panel { flex:1 1 11rem; min-width:10rem; }
.panel svg { max-width:none; }
.ptitle { display:block; font-size:.78rem; color:var(--text-secondary); margin-bottom:.15rem; }
.tv { margin-top:.5rem; }
.tv summary { cursor:pointer; font-size:.78rem; color:var(--text-secondary); }
.tw { overflow-x:auto; }
table { border-collapse:collapse; width:100%; font-size:.8rem; margin-top:.5rem; }
th, td { text-align:left; padding:.35rem .6rem; border-bottom:1px solid var(--border); white-space:nowrap; }
th { color:var(--text-secondary); font-weight:600; }
td.num, th.num { text-align:right; font-variant-numeric:tabular-nums; }
#tip { position:fixed; pointer-events:none; opacity:0; transition:opacity .1s;
  background:var(--text-primary); color:var(--surface-1); font-size:.75rem;
  padding:.28rem .5rem; border-radius:5px; white-space:nowrap; z-index:9; }
.warn { color:var(--bad); font-size:.8rem; }
</style>
<main>
<h1>ecom-perf · Kết quả benchmark</h1>
<p class="sub">Median của tối đa ${EXPECTED_RUNS} lần chạy mỗi cấu hình. Nguồn: <code>${esc(RESULTS_DIR)}</code>.</p>
${sections || '<section><p class="warn">Không có dữ liệu trong thư mục kết quả.</p></section>'}
</main>
<div id="tip"></div>
<script>
// Tooltip bổ sung cho nhãn trực tiếp và bảng dữ liệu, không thay thế chúng —
// mọi con số đều đọc được mà không cần trỏ chuột.
(function () {
  var tip = document.getElementById('tip')
  function show(e) {
    var t = e.target.getAttribute && e.target.getAttribute('data-tip')
    if (!t) return
    tip.textContent = t
    tip.style.opacity = '1'
    var pad = 12
    var x = Math.min(e.clientX + pad, window.innerWidth - tip.offsetWidth - 4)
    tip.style.left = Math.max(4, x) + 'px'
    tip.style.top = Math.max(4, e.clientY - tip.offsetHeight - 8) + 'px'
  }
  document.addEventListener('mousemove', function (e) {
    if (e.target.hasAttribute && e.target.hasAttribute('data-tip')) show(e)
    else tip.style.opacity = '0'
  })
})()
</script>`

writeFileSync(join(REPORT_DIR, 'report.html'), html)
console.log(`\nĐã ghi ${join(REPORT_DIR, 'report.md')} và ${join(REPORT_DIR, 'report.html')}`)
if (warnings.length) console.log(`\n(${warnings.length} cảnh báo khi đọc dữ liệu thô — xem mục "Cảnh báo" trong report.md)`)
