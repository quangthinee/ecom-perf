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
  local label="$1" expect="$2"
  if ! grep -qF -- "$expect" <<<"$API_LOGS"; then
    echo "LỖI: log api KHÔNG khớp cấu hình mong đợi cho $label" >&2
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
Q_BEFORE=$(opcounters_query)

# ── 7. Chạy thật ────────────────────────────────────────────────────────────
k6 run --summary-export="$OUT.json" "$SCRIPT" >"$OUT.log" 2>&1

# ── 8. Thu chỉ số phụ ───────────────────────────────────────────────────────
Q_AFTER=$(opcounters_query)
CLAIMS=$(count_claims)
CACHE_KEYS=$(docker compose exec -T redis redis-cli EVAL "return #redis.call('keys','products:*')" 0 | tr -d '\r')

# ── 8b. GUARD: đọc "checks" trong summary JSON, không chỉ tin exit code ─────
# k6 chỉ fail exit code khi có khối "thresholds" — các script chủ đề không
# có khối đó — nên một lần chạy có 401 hàng loạt (session hết hạn), 500 hàng
# loạt (index/cache sai), hay response bị cắt vẫn có thể thoát 0 và trông
# giống một lần đo thành công. Đọc trực tiếp metrics.checks trong JSON export
# và cảnh báo lớn tiếng nếu tỉ lệ pass dưới ngưỡng an toàn.
CHECKS_THRESHOLD=0.99
if ! read -r CHECKS_PASSES CHECKS_FAILS CHECKS_RATE < <(python3 - "$OUT.json" <<'PY'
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
  echo "LỖI: không đọc được metrics.checks từ $OUT.json — không thể xác nhận độ tin cậy của lần chạy này." >&2
  exit 1
fi
CHECKS_TOTAL=$((CHECKS_PASSES + CHECKS_FAILS))
CHECKS_WARNING=false
if [ "$(python3 -c "print(1 if float('$CHECKS_RATE') < $CHECKS_THRESHOLD else 0)")" = "1" ]; then
  CHECKS_WARNING=true
  echo "   !!! CẢNH BÁO: checks pass rate = $(python3 -c "print(f'{float(\"$CHECKS_RATE\")*100:.2f}')")% (< $(python3 -c "print(f'{$CHECKS_THRESHOLD*100:.0f}')")%, $CHECKS_FAILS/$CHECKS_TOTAL check fail) — xem $OUT.log, kết quả lần chạy này KHÔNG đáng tin." >&2
fi

cat > "$OUT-meta.json" <<EOF
{
  "topic": "$TOPIC",
  "mode": "$MODE",
  "run": $RUN,
  "sessionCache": $SESSION_CACHE,
  "queryCache": $QUERY_CACHE,
  "voucherMode": "$VOUCHER",
  "indexState": "$ACTUAL_INDEX",
  "mongoQueryDelta": $((Q_AFTER - Q_BEFORE)),
  "voucherClaims": $CLAIMS,
  "productCacheKeys": $CACHE_KEYS,
  "checksPasses": $CHECKS_PASSES,
  "checksFails": $CHECKS_FAILS,
  "checksTotal": $CHECKS_TOTAL,
  "checksPassRate": $CHECKS_RATE,
  "checksThreshold": $CHECKS_THRESHOLD,
  "checksWarning": $CHECKS_WARNING
}
EOF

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
