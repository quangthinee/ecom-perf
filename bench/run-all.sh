#!/usr/bin/env bash
set -Eeuo pipefail
# -E (errtrace): không có nó, trap ERR không kế thừa vào các hàm nguồn từ
# bench/lib/mongo.sh (mongo_eval, index_state, ...) mà guard session của
# script này gọi trực tiếp — thiếu -E, một lỗi Mongo tạm thời ở đó vẫn dừng
# đúng (nhờ -e) nhưng không in ra vị trí.
trap 'echo "DỪNG ở dòng $LINENO" >&2' ERR
cd "$(dirname "$0")/.."
source bench/lib/mongo.sh

RUNS="${RUNS:-3}"
MIN_VALID_SESSIONS="${MIN_VALID_SESSIONS:-10000}"
MIN_HEADROOM_SECONDS="${MIN_HEADROOM_SECONDS:-7200}"  # ~2 giờ

CONFIGS=(
  "01-index basic"        "01-index opt"
  "02-protocol http"      "02-protocol grpc"
  "03-session-cache basic" "03-session-cache opt"
  "04-query-cache basic"   "04-query-cache opt"
  "05-voucher basic"       "05-voucher slot"
)

# ── GUARD: đủ số lượng session còn hạn NGAY BÂY GIỜ ─────────────────────────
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

# ── GUARD: có đủ BIÊN AN TOÀN cho toàn bộ chuỗi, không chỉ đủ NGAY LÚC NÀY ──
# 20.000 session được seed cùng một khoảnh khắc, cùng TTL 24h — gần như TẤT
# CẢ sẽ hết hạn trong cùng một cửa sổ vài giây. Một chuỗi bắt đầu lúc 02:50
# sáng hôm sau sẽ thấy đủ 20.000 session hợp lệ, qua guard phía trên, rồi
# 401 hàng loạt từ lần chạy #1 — hỏng 18/30 lần chạy mà guard đếm số lượng
# không hề phát hiện ra. Đọc thẳng session hết hạn SỚM NHẤT (không lọc theo
# còn hạn hay không) và đòi hỏi nó còn cách hiện tại tối thiểu ~2 giờ — đủ
# biên an toàn cho một chuỗi 30 lần chạy thường mất 45-90 phút.
echo "Kiểm tra biên an toàn của session cho toàn bộ chuỗi…"
EARLIEST_EXPIRY_MS="$(mongo_eval 'var d = db.sessions.find().sort({expiresAt:1}).limit(1).toArray()[0]; d ? String(d.expiresAt.getTime()) : "0"' | tr -d '\r')"
if ! [[ "$EARLIEST_EXPIRY_MS" =~ ^[0-9]+$ ]]; then
  echo "LỖI: không đọc được expiresAt sớm nhất từ collection sessions." >&2
  exit 1
fi
NOW_MS=$(( $(date +%s) * 1000 ))
HEADROOM_SECONDS=$(( (EARLIEST_EXPIRY_MS - NOW_MS) / 1000 ))
if [ "$HEADROOM_SECONDS" -lt "$MIN_HEADROOM_SECONDS" ]; then
  echo "LỖI: session hết hạn SỚM NHẤT chỉ còn cách hiện tại $HEADROOM_SECONDS giây (~$((HEADROOM_SECONDS/60)) phút)." >&2
  echo "      Cần tối thiểu $MIN_HEADROOM_SECONDS giây (~2 giờ) để chuỗi 30 lần chạy" >&2
  echo "      (thường 45-90 phút) không bị 401 giữa chừng." >&2
  echo "      Hãy tự chạy: go run ./cmd/seed   (script này KHÔNG tự seed)." >&2
  exit 1
fi
echo "   session hết hạn sớm nhất còn cách $((HEADROOM_SECONDS/60)) phút — đủ biên an toàn."

# ── GUARD: môi trường thật sự sẵn sàng, không chỉ "k6 parse được script" ────
# 00-smoke.js giờ có khối thresholds (checks rate>0.99) nên một API chết,
# seed hỏng, hay token sai sẽ làm k6 thoát khác 0 thật sự — trước đây không
# có threshold nên smoke test chỉ bắt được lỗi parse script, đúng cùng lỗ
# hổng mà guard "checks" của run.sh tồn tại để sửa.
echo "Kiểm tra môi trường trước khi bắt đầu…"
k6 run --quiet bench/k6/00-smoke.js >/dev/null || {
  echo "smoke test fail — kiểm tra app và dữ liệu seed trước khi bench" >&2
  exit 1
}

TOTAL=$(( ${#CONFIGS[@]} * RUNS ))
N=0
START=$SECONDS
for run in $(seq 1 "$RUNS"); do
  for cfg in "${CONFIGS[@]}"; do
    N=$((N + 1))
    echo
    echo "[$N/$TOTAL] ${cfg// //} lần $run  $(date '+%H:%M:%S')"
    # shellcheck disable=SC2086
    ./bench/run.sh $cfg "$run"
  done
done

echo "Hoàn tất ${#CONFIGS[@]} cấu hình × $RUNS lần trong $(( (SECONDS-START)/60 )) phút."

# ── Tổng hợp cảnh báo checks (Guard c của run.sh) từ TOÀN BỘ kết quả ────────
# checksWarning chỉ in ra stderr một lần lúc lần chạy đó xảy ra — có thể 80
# phút trước khi chuỗi kết thúc — và được ghi vào -meta.json của đúng lần
# chạy đó. Nếu không quét lại, không có gì nhắc người vận hành xem lại nó
# trước khi dùng số liệu. Quét toàn bộ bench/results/*-meta.json, không chỉ
# các file vừa tạo trong lần gọi này.
WARNED=()
for f in bench/results/*-meta.json; do
  [ -e "$f" ] || continue
  if python3 -c "import json,sys
d = json.load(open(sys.argv[1]))
sys.exit(0 if d.get('checksWarning') is True else 1)" "$f" 2>/dev/null; then
    WARNED+=("$f")
  fi
done
if [ "${#WARNED[@]}" -gt 0 ]; then
  echo
  echo "!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!"
  echo "!!  CẢNH BÁO: ${#WARNED[@]} file kết quả có checksWarning=true (pass rate"
  echo "!!  dưới ngưỡng an toàn) — số liệu các lần chạy này KHÔNG đáng tin:"
  for f in "${WARNED[@]}"; do
    echo "!!    - $f"
  done
  echo "!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!"
  echo
fi
