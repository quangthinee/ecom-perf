#!/usr/bin/env bash
set -Eeuo pipefail
trap 'echo "DỪNG ở dòng $LINENO" >&2' ERR
cd "$(dirname "$0")/.."

# A3 — quét bão hoà. Mọi con số trong báo cáo hiện là MỘT ĐIỂM trên một đường
# cong mà không ai nhìn thấy: p95 ở đúng 1.000 VU, không biết đó là dưới ngưỡng,
# ngay điểm gãy, hay đã quá tải từ lâu. Script này chạy lại cùng một chủ đề ở
# nhiều mức tải để vẽ ra cả đường.
#
# Không tự dựng môi trường: mỗi điểm gọi thẳng bench/run.sh, nên toàn bộ guard
# của nó (log xác nhận đúng flag, đọc lại index_state, kiểm tra checks pass
# rate, ghi file .part rồi mới đổi tên) áp dụng nguyên vẹn cho từng điểm một.
# Số VU được dùng làm "số thứ tự lần chạy" để không phải sửa quy ước đặt tên.

TOPIC="${1:?dùng: sweep.sh <topic>   (ví dụ: sweep.sh 01-index)}"
VU_LEVELS="${VU_LEVELS:-100 250 500 1000 1500 2000}"
export SWEEP_DURATION="${SWEEP_DURATION:-30s}"
export BENCH_PROFILE=sweep

case "$TOPIC" in
  01-index|03-session-cache|04-query-cache) MODES="basic opt" ;;
  02-protocol)                              MODES="http grpc" ;;
  05-voucher)                               MODES="basic slot" ;;
  *) echo "chủ đề không hợp lệ: $TOPIC" >&2; exit 1 ;;
esac

echo "Quét bão hoà $TOPIC — mức tải: $VU_LEVELS (mỗi điểm $SWEEP_DURATION)"
START=$SECONDS
for mode in $MODES; do
  for vus in $VU_LEVELS; do
    # Bỏ qua điểm đã đo xong. Một lượt quét mất 15-20 phút và đã bị ngắt giữa
    # chừng nhiều lần trong dự án này; không có bước này thì mỗi lần chạy lại
    # là đo lại từ đầu.
    if [ -f "bench/results/$TOPIC-sweep-$mode-run$vus-meta.json" ]; then
      echo "── $TOPIC/$mode @ $vus VU — đã có, bỏ qua"
      continue
    fi
    echo
    echo "── $TOPIC/$mode @ $vus VU ──"
    SWEEP_VUS="$vus" bash bench/run.sh "$TOPIC" "$mode" "$vus"
  done
done

# ── Gom thành một file duy nhất cho summarize.mjs ───────────────────────────
# Ghi ra .part rồi mới đổi tên, cùng lý do như run.sh: một lần gom bị ngắt giữa
# chừng không được để lại file trông như dữ liệu hoàn chỉnh.
OUTJSON="bench/results/sweep-$TOPIC.json"
TOPIC="$TOPIC" MODES="$MODES" VU_LEVELS="$VU_LEVELS" python3 - "$OUTJSON.part" <<'PY'
import json, os, sys

topic = os.environ["TOPIC"]
points = []
missing = []
for mode in os.environ["MODES"].split():
    for vus in os.environ["VU_LEVELS"].split():
        path = f"bench/results/{topic}-sweep-{mode}-run{vus}.json"
        try:
            m = json.load(open(path))["metrics"]
        except (OSError, KeyError, ValueError):
            missing.append(path)
            continue
        d = m.get("http_req_duration") or m.get("grpc_req_duration") or {}
        reqs = m.get("http_reqs") or m.get("grpc_reqs") or m.get("iterations") or {}
        checks = m.get("checks") or {}
        total = checks.get("passes", 0) + checks.get("fails", 0)
        points.append({
            "mode": mode,
            "vus": int(vus),
            "p50": d.get("p(50)") or d.get("med"),
            "p95": d.get("p(95)"),
            "p99": d.get("p(99)"),
            "rps": reqs.get("rate"),
            "errorRatePct": (m.get("http_req_failed", {}).get("value", 0) * 100)
                            if "http_req_failed" in m
                            else ((checks.get("fails", 0) / total * 100) if total else None),
        })

json.dump({"topic": topic, "points": points}, open(sys.argv[1], "w"), ensure_ascii=False, indent=2)
if missing:
    print(f"   CẢNH BÁO: thiếu {len(missing)} điểm — {', '.join(missing)}", file=sys.stderr)
print(f"   gom được {len(points)} điểm")
PY
mv "$OUTJSON.part" "$OUTJSON"
echo
echo "→ $OUTJSON  (xong trong $(( (SECONDS-START)/60 )) phút)"
