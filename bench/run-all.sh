#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
source bench/lib/mongo.sh

RUNS="${RUNS:-3}"
MIN_VALID_SESSIONS="${MIN_VALID_SESSIONS:-10000}"

CONFIGS=(
  "01-index basic"        "01-index opt"
  "02-protocol http"      "02-protocol grpc"
  "03-session-cache basic" "03-session-cache opt"
  "04-query-cache basic"   "04-query-cache opt"
  "05-voucher basic"       "05-voucher slot"
)

# ── GUARD: sessions chưa hết hạn trước khi bắt đầu ───────────────────────────
# Session seed có TTL 24h và đã từng hết hạn giữa chừng dự án này, làm mọi
# request có auth (chủ đề #3/#4/#5) trả 401 hàng loạt trong khi script vẫn
# "chạy xong" bình thường. Script này KHÔNG được tự seed lại — xoá/ghi dữ
# liệu là quyết định của người vận hành, không phải của orchestrator — nên
# nếu thiếu session hợp lệ, dừng lại và yêu cầu người vận hành tự chạy seed.
echo "Kiểm tra session còn hạn trước khi bắt đầu…"
VALID_SESSIONS="$(mongo_eval 'db.sessions.countDocuments({expiresAt: {$gt: new Date()}})' | tr -d '\r')"
if ! [[ "$VALID_SESSIONS" =~ ^[0-9]+$ ]] || [ "$VALID_SESSIONS" -lt "$MIN_VALID_SESSIONS" ]; then
  echo "LỖI: chỉ còn $VALID_SESSIONS session còn hạn (cần tối thiểu $MIN_VALID_SESSIONS)." >&2
  echo "      Chủ đề #3/#4/#5 đều gửi token — với ngần này session hợp lệ, phần lớn request" >&2
  echo "      xác thực sẽ trả 401 và số đo ra sẽ là rác." >&2
  echo "      Hãy tự chạy: go run ./cmd/seed   (script này KHÔNG tự seed)." >&2
  exit 1
fi
echo "   $VALID_SESSIONS session còn hạn — đủ điều kiện chạy."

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
