#!/usr/bin/env bash
set -Eeuo pipefail
# -E (errtrace) bắt buộc phải có: không có nó, bash KHÔNG kế thừa trap ERR
# vào trong function — mà gần như toàn bộ phần thao tác Mongo/Redis (mọi hàm
# nguồn từ bench/lib/mongo.sh, cộng redis_keyspace_stat() dưới đây) chạy bên
# trong function. Thiếu -E, một lỗi tạm thời ở đó vẫn dừng script đúng (nhờ
# -e) nhưng không in "DỪNG ở dòng N" — lại tái tạo đúng vấn đề "màn hình
# đứng im" mà Important 4 tồn tại để sửa.
trap 'echo "DỪNG ở dòng $LINENO" >&2' ERR

TOPIC="${1:?dùng: run.sh <topic> <mode> <run-number>}"
MODE="${2:?}"
RUN="${3:?}"
[[ "$RUN" =~ ^[0-9]+$ ]] || { echo "LỖI: run-number phải là số nguyên dương, nhận '$RUN'" >&2; exit 1; }

cd "$(dirname "$0")/.."
source bench/lib/mongo.sh
source bench/lib/resources.sh

redis_keyspace_stat() {
  # $1 = hits|misses. Dùng cho chỉ số "cache hit ratio" thật của chủ đề #4 —
  # đếm sống-sót của key products:* chỉ là proxy và đếm THIẾU miss mỗi khi
  # một lần chạy sống lâu hơn QueryTTL (60s) và key bị tạo lại giữa chừng.
  local stat
  stat="$(docker compose exec -T redis redis-cli INFO stats | grep -F "keyspace_$1:" | tr -d '\r' | cut -d: -f2)"
  echo "${stat:-0}"
}

RESULTS="bench/results"
mkdir -p "$RESULTS"

# ── Hồ sơ đo (A1/A2/A3) ─────────────────────────────────────────────────────
# 'spec' là bộ 20.000-iteration theo đúng đề bài và là MẶC ĐỊNH — không đặt
# BENCH_PROFILE thì script chạy y hệt như trước, cùng tên file, cùng kết quả.
# Ba hồ sơ còn lại ghi ra bộ tên file RIÊNG (có hậu tố hồ sơ) để không bao giờ
# bị gom median chung với bộ 'spec': chúng đo những thứ khác nhau.
#   long  — cùng tải, đo trong 60s thay vì 2–5s
#   open  — nhịp request đến cố định (constant-arrival-rate)
#   sweep — một điểm trên đường cong bão hoà, xem bench/sweep.sh
BENCH_PROFILE="${BENCH_PROFILE:-spec}"
case "$BENCH_PROFILE" in
  spec|long|open|sweep) ;;
  *) echo "LỖI: BENCH_PROFILE='$BENCH_PROFILE' không hợp lệ (spec|long|open|sweep)." >&2; exit 1 ;;
esac
[ "$BENCH_PROFILE" = sweep ] && [ -z "${SWEEP_VUS:-}" ] && {
  echo "LỖI: hồ sơ sweep cần SWEEP_VUS. Dùng bench/sweep.sh thay vì gọi trực tiếp." >&2; exit 1; }
PROFILE_TAG=""
[ "$BENCH_PROFILE" = spec ] || PROFILE_TAG="-$BENCH_PROFILE"

# k6 KHÔNG nạp biến môi trường của shell vào __ENV — đã kiểm chứng: cùng một
# script, `BENCH_PROFILE=open k6 inspect` trả về shared-iterations còn
# `k6 inspect -e BENCH_PROFILE=open` trả về constant-arrival-rate. Phải truyền
# tường minh bằng -e, nếu không mọi hồ sơ đo sẽ âm thầm chạy về mặc định và ta
# thu được ba bộ số giống hệt nhau mà tưởng là ba phép đo khác nhau.
K6_ENV=(-e "BENCH_PROFILE=$BENCH_PROFILE")
for v in SWEEP_VUS SWEEP_DURATION OPEN_RATE OPEN_DURATION OPEN_MAX_VUS LONG_DURATION; do
  [ -n "${!v:-}" ] && K6_ENV+=(-e "$v=${!v}")
done

# Nơi chứa số liệu CPU/RAM thô của riêng lần chạy này (mốc cpu trước/sau +
# chuỗi mẫu RAM của từng container). Bị xoá sạch ở trap EXIT.
RES_DIR="$(mktemp -d)"
SAMPLER_ON=0
OUT="$RESULTS/$TOPIC$PROFILE_TAG-$MODE-run$RUN"

# Xoá sạch mọi tàn dư của ĐÚNG bộ tên file này (kể cả file .part dở dang) từ
# một lần thử trước — nếu không, một lần chạy bị ngắt giữa chừng trước đó có
# thể để sót file trông như kết quả hợp lệ khi retry.
rm -f "$OUT.json" "$OUT-meta.json" "$OUT.log" "$OUT.json.part" "$OUT-meta.json.part"

# Kết quả đo được xuất ra "$OUT.json.part"/"$OUT-meta.json.part" và CHỈ được
# mv sang tên cuối cùng ("$OUT.json"/"$OUT-meta.json") ở bước cuối cùng, sau
# khi mọi chỉ số phụ đã thu xong. Điều này đảm bảo: một k6 bị ngắt giữa chừng
# (đã xác nhận: vẫn ghi ra JSON hợp lệ về cú pháp chứa dữ liệu bộ phận, exit
# 105) hoặc bất kỳ bước nào sau đó thất bại (redis hiccup, count_claims lỗi,
# JSON hỏng...) đều KHÔNG BAO GIỜ để lại "$OUT.json" mà thiếu "-meta.json" —
# đúng lỗ hổng khiến Task 7 không phân biệt được kết quả tốt với kết quả dở
# dang. Trap EXIT dọn các file .part còn sót lại trên mọi đường thoát (thành
# công thì chúng đã bị mv đi và không còn tồn tại nữa).
cleanup() {
  rm -f "$OUT.json.part" "$OUT-meta.json.part"
  # Dừng sampler RAM trên MỌI đường thoát. Đã xác nhận: giết tiến trình
  # `docker exec` phía host KHÔNG giết vòng lặp bên trong container — cơ
  # chế dừng duy nhất là xoá file cờ bên trong. Thiếu bước này, một lần
  # chạy bị Ctrl-C (hoặc một guard fail sau khi sampler đã bật) để lại
  # vòng lặp sống tới hết 30 phút timeout và làm nhiễu mọi lần đo sau.
  [ "$SAMPLER_ON" = 1 ] && mem_sampler_stop
  rm -rf "$RES_DIR"
}
trap cleanup EXIT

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

echo "══ $TOPIC / $MODE / lần $RUN ══${BENCH_PROFILE:+   [hồ sơ: $BENCH_PROFILE]}"
echo "   session_cache=$SESSION_CACHE query_cache=$QUERY_CACHE voucher=$VOUCHER index=$INDEX"

# ── 2. Dựng lại api với đúng flag ────────────────────────────────────────────
# CHỈ được force-recreate "api". Không bao giờ down/stop/restart mongo hay
# redis — chúng thuộc phạm vi chia sẻ và việc khởi động lại có thể phá dữ
# liệu seed hoặc ảnh hưởng việc khác đang chạy song song.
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

# ── 3b. GUARD: api có thực sự khởi động với đúng flag mình vừa yêu cầu? ──────
# force-recreate có thể "thành công" (container healthy) trong khi build cũ,
# biến môi trường bị cache, hoặc container khác đang trả lời cổng — mà vẫn
# không chạy đúng flag đã yêu cầu. Healthy KHÔNG chứng minh đúng cấu hình.
# cmd/server/main.go log rõ cấu hình thật lúc khởi động (chủ đề #3/#4/#5) —
# đọc lại log của CHÍNH container vừa recreate và đối chiếu, thay vì tin
# suông vào biến môi trường mình vừa gửi đi.
API_LOGS="$(docker compose logs api --no-color 2>/dev/null || true)"

if [ "$SESSION_CACHE" = "1" ]; then
  EXPECT_S3="chủ đề #3: BẬT session cache"
else
  EXPECT_S3="chủ đề #3: TẮT session cache"
fi
if [ "$QUERY_CACHE" = "1" ]; then
  EXPECT_S4="chủ đề #4: BẬT query cache"
else
  EXPECT_S4="chủ đề #4: TẮT query cache"
fi
EXPECT_S5="chủ đề #5: chế độ voucher = $VOUCHER"

assert_log() {
  local label="$1" expect="$2" count
  # Yêu cầu ĐÚNG MỘT dòng khớp, không phải "ít nhất một". Hôm nay việc này
  # đúng là nhờ force-recreate luôn xoá log của container cũ (đúng theo cấu
  # trúc), nhưng grep -q "có tồn tại" chỉ đúng theo may rủi đó — nếu log bị
  # gộp từ nhiều lần khởi động vì lý do nào khác, "ít nhất một" vẫn pass dù
  # dòng khớp thuộc về một lần khởi động sai. Đếm chính xác biến giả định đó
  # thành một khẳng định kiểm chứng được.
  count="$(grep -cF -- "$expect" <<<"$API_LOGS" || true)"
  if [ "$count" -ne 1 ]; then
    echo "LỖI: log api có $count dòng khớp cấu hình mong đợi cho $label (cần đúng 1)" >&2
    echo "      kỳ vọng một dòng chứa: '$expect'" >&2
    echo "      --- log api hiện tại ---" >&2
    tail -n 20 <<<"$API_LOGS" >&2
    echo "DỪNG — không đo, vì arm này có thể đang chạy sai cấu hình một cách âm thầm." >&2
    exit 1
  fi
}
assert_log "chủ đề #3 (session cache)" "$EXPECT_S3"
assert_log "chủ đề #4 (query cache)"   "$EXPECT_S4"
assert_log "chủ đề #5 (voucher mode)"  "$EXPECT_S5"
echo "   cấu hình api đã xác nhận khớp qua log (chủ đề #3/#4/#5)"

# ── 4. Đặt trạng thái index và dọn state ────────────────────────────────────
if [ "$INDEX" = on ]; then index_on >/dev/null; else index_off >/dev/null; fi

# ── 4b. GUARD: index_state thật sự phản ánh $INDEX ───────────────────────────
# index_on/index_off tự echo "BẬT"/"TẮT" nhưng đó chỉ là lời hứa của lệnh vừa
# gửi, không phải bằng chứng. Đọc lại index_state() — hỏi thẳng Mongo — và
# đối chiếu với những gì chủ đề này đòi hỏi trước khi đo.
ACTUAL_INDEX="$(index_state | tr -d '\r')"
if [ "$ACTUAL_INDEX" != "$INDEX" ]; then
  echo "LỖI: index_state() báo '$ACTUAL_INDEX' nhưng cấu hình $TOPIC-$MODE yêu cầu '$INDEX'." >&2
  echo "DỪNG — không đo, vì nhánh index có thể đang đo nhầm trạng thái." >&2
  exit 1
fi

redis_flush
[ "$TOPIC" = 05-voucher ] && reset_vouchers >/dev/null

# ── 5. Warm-up, kết quả bị bỏ ───────────────────────────────────────────────
echo "   warm-up 30s…"
k6 run --quiet --vus 100 --duration 30s "$SCRIPT" >/dev/null 2>&1 || true

# Warm-up của chủ đề #5 đã tiêu mất voucher — phải reset lại lần nữa, nếu
# không lần đo thật sẽ chạy trên một voucher đã hết suất từ trước và cho ra
# một kết quả nhanh, không lỗi, không đo được gì.
[ "$TOPIC" = 05-voucher ] && reset_vouchers >/dev/null
redis_flush

# ── 6. Đo mốc trước ─────────────────────────────────────────────────────────
# Sampler RAM bật TRƯỚC mọi thứ khác trong mục này: ba lệnh exec lúc khởi
# động có tốn một chút CPU của container, và chúng phải nằm NGOÀI cửa sổ đo
# CPU. Chi phí lấy mẫu mỗi giây thì nằm trong cửa sổ — không tránh được,
# nhưng mỗi mẫu chỉ là hai lần đọc file trong /sys cộng một `sleep`.
mem_sampler_start
SAMPLER_ON=1

Q_BEFORE=$(opcounters_query)
HITS_BEFORE=$(redis_keyspace_stat hits)
MISSES_BEFORE=$(redis_keyspace_stat misses)

# Mốc CPU chụp CUỐI CÙNG trong mục này, và chụp ĐẦU TIÊN ở mục 8 — cố ý,
# để cửa sổ (trước, sau) chỉ bao đúng phần k6 chạy thật. opcounters_query()
# và redis_keyspace_stat() ở trên tự chúng khởi động mongosh/redis-cli bên
# trong container; nằm ngoài cửa sổ thì chi phí đó không bị tính thành
# "CPU mà cấu hình này tiêu tốn".
cpu_snapshot "$RES_DIR/cpu-before"

# ── 7. Chạy thật — xuất ra .part, KHÔNG PHẢI tên cuối cùng ──────────────────
set +e
k6 run "${K6_ENV[@]}" --summary-export="$OUT.json.part" "$SCRIPT" >"$OUT.log" 2>&1
K6_EXIT=$?
set -e
if [ "$K6_EXIT" -ne 0 ]; then
  echo "LỖI: k6 kết thúc với exit code $K6_EXIT khi đo $TOPIC/$MODE/lần $RUN." >&2
  echo "      Đã xác nhận: k6 bị ngắt giữa chừng vẫn ghi ra JSON hợp lệ cú pháp" >&2
  echo "      nhưng chứa dữ liệu bộ phận — nên KHÔNG ghi kết quả (file .part sẽ bị" >&2
  echo "      dọn khi thoát, không bao giờ có tên cuối cùng)." >&2
  echo "      --- 20 dòng cuối $OUT.log ───" >&2
  tail -n 20 "$OUT.log" >&2
  exit 1
fi

# ── 8. Thu chỉ số phụ ───────────────────────────────────────────────────────
# CPU trước tiên (xem ghi chú đối xứng ở mục 6), rồi mới dừng sampler và
# kéo chuỗi mẫu RAM về.
cpu_snapshot "$RES_DIR/cpu-after"
mem_sampler_stop
SAMPLER_ON=0
mem_collect "$RES_DIR"

Q_AFTER=$(opcounters_query)
HITS_AFTER=$(redis_keyspace_stat hits)
MISSES_AFTER=$(redis_keyspace_stat misses)
CLAIMS=$(count_claims)
CACHE_KEYS=$(docker compose exec -T redis redis-cli EVAL "return #redis.call('keys','products:*')" 0 | tr -d '\r')

# ── 8b. GUARD: đọc "checks" trong summary JSON, không chỉ tin exit code ─────
# k6 chỉ fail exit code khi có khối "thresholds" — các script chủ đề không
# có khối đó — nên một lần chạy có 401 hàng loạt (session hết hạn), 500 hàng
# loạt (index/cache sai), hay response bị cắt vẫn có thể thoát 0 và trông
# giống một lần đo thành công. Đọc trực tiếp metrics.checks trong JSON export
# và cảnh báo lớn tiếng nếu tỉ lệ pass dưới ngưỡng an toàn.
CHECKS_THRESHOLD=0.99
if ! read -r CHECKS_PASSES CHECKS_FAILS CHECKS_RATE < <(python3 - "$OUT.json.part" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))['metrics']
c = m.get('checks') or {}
passes = c.get('passes', 0)
fails = c.get('fails', 0)
total = passes + fails
rate = (passes / total) if total else 0.0
print(passes, fails, f"{rate:.6f}")
PY
); then
  echo "LỖI: không đọc được metrics.checks từ $OUT.json.part — không thể xác nhận độ tin cậy của lần chạy này." >&2
  exit 1
fi
CHECKS_TOTAL=$((CHECKS_PASSES + CHECKS_FAILS))
CHECKS_WARNING=false
if [ "$(python3 -c "print(1 if float('$CHECKS_RATE') < $CHECKS_THRESHOLD else 0)")" = "1" ]; then
  CHECKS_WARNING=true
  echo "   !!! CẢNH BÁO: checks pass rate = $(python3 -c "print(f'{float(\"$CHECKS_RATE\")*100:.2f}')")% (< $(python3 -c "print(f'{$CHECKS_THRESHOLD*100:.0f}')")%, $CHECKS_FAILS/$CHECKS_TOTAL check fail) — xem $OUT.log, kết quả lần chạy này KHÔNG đáng tin." >&2
fi

cat > "$OUT-meta.json.part" <<EOF
{
  "topic": "$TOPIC",
  "profile": "$BENCH_PROFILE",
  "mode": "$MODE",
  "run": $RUN,
  "sessionCache": $SESSION_CACHE,
  "queryCache": $QUERY_CACHE,
  "voucherMode": "$VOUCHER",
  "indexState": "$ACTUAL_INDEX",
  "mongoQueryDelta": $((Q_AFTER - Q_BEFORE)),
  "voucherClaims": $CLAIMS,
  "productCacheKeys": $CACHE_KEYS,
  "queryCacheHits": $((HITS_AFTER - HITS_BEFORE)),
  "queryCacheMisses": $((MISSES_AFTER - MISSES_BEFORE)),
  "checksPasses": $CHECKS_PASSES,
  "checksFails": $CHECKS_FAILS,
  "checksTotal": $CHECKS_TOTAL,
  "checksPassRate": $CHECKS_RATE,
  "checksThreshold": $CHECKS_THRESHOLD,
  "checksWarning": $CHECKS_WARNING,
  "resources": {
$(resources_json "$RES_DIR/cpu-before" "$RES_DIR/cpu-after" "$RES_DIR")
  }
}
EOF

# ── 9. CHỈ khi mọi bước trên đã xong: đưa file vào tên cuối cùng ────────────
# Thứ tự CỐ Ý: mv meta TRƯỚC, mv json SAU. Hai lệnh mv này atomic riêng lẻ
# nhưng không atomic cùng nhau — nếu tiến trình bị giết giữa hai lệnh
# (SIGKILL, mất điện), trạng thái còn lại phải là "-meta.json mồ côi", VÌ
# glob/regex của Task 7 chỉ khớp *.json và bỏ qua *-meta.json mồ côi; nếu để
# ngược lại, "$OUT.json" mồ côi (không có -meta.json) chính là lỗ hổng
# Critical 1 tồn tại để chặn. ĐỪNG đổi lại thứ tự này.
mv "$OUT-meta.json.part" "$OUT-meta.json"
mv "$OUT.json.part" "$OUT.json"

echo "   → $OUT.json"
# Chỉ để hiển thị cho người vận hành xem nhanh — không phải nguồn số liệu
# chính thức (đó là $OUT.json) nên dùng .get() ở khắp nơi: bản k6 này không
# mặc định xuất p(99) trong summaryTrendStats, thiếu field ở đây không được
# phép làm run.sh thoát khác 0 sau khi đã đo và ghi meta thành công.
python3 - "$OUT.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))['metrics']
d = m.get('http_req_duration') or m.get('grpc_req_duration') or {}
rate = m.get('http_reqs') or m.get('grpc_reqs') or m.get('iterations') or {}
p95 = d.get('p(95)')
p99 = d.get('p(99)')
p95s = f"{p95:.2f}ms" if p95 is not None else "n/a"
p99s = f"{p99:.2f}ms" if p99 is not None else "n/a"
print(f"   p95={p95s}  p99={p99s}  rps={rate.get('rate', 0):.0f}")
PY

# Cùng tinh thần phòng thủ như khối trên: chỉ để người vận hành liếc nhanh, và
# resources có thể toàn null nếu cgroup đọc hỏng — không được phép làm run.sh
# thoát khác 0 sau khi đã đo và ghi meta thành công.
python3 - "$OUT-meta.json" <<'PY'
import json, sys
r = json.load(open(sys.argv[1])).get('resources') or {}
bits = []
for svc in ('api', 'mongo', 'redis'):
    d = r.get(svc) or {}
    cpu, mem, n = d.get('cpuSeconds'), d.get('memPeakMib'), d.get('memSamples') or 0
    bits.append(f"{svc} {cpu:.1f}s/{mem:.0f}MiB" if cpu is not None and mem is not None else f"{svc} n/a")
    if n == 0:
        bits[-1] += "(0 mẫu!)"
print("   cpu · ram đỉnh: " + "   ".join(bits))
PY
