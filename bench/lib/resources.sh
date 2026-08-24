#!/usr/bin/env bash
# Đo tài nguyên thật (CPU/RAM) mà mỗi cấu hình benchmark tiêu tốn, đọc thẳng
# từ cgroup v2 của từng container. Source file này, không chạy trực tiếp.
#
# NGUYÊN TẮC BAO TRÙM: đây là chỉ số PHỤ. Không có lỗi nào ở đây được phép làm
# hỏng một lần đo latency đã chạy xong — mọi hàm dưới đây luôn trả về 0 và phát
# ra chuỗi rỗng khi không đọc được, để run.sh ghi `null` vào meta thay vì dừng.
#
# CPU đo bằng HIỆU SỐ, không lấy mẫu: cpu.stat/usage_usec là bộ đếm tích luỹ,
# nên (sau - trước) quanh lần chạy thật cho ra đúng số CPU-micro-giây mà cấu
# hình đó tiêu tốn. Chính xác tuyệt đối, chi phí ~0 (6 lần exec mỗi run). Con
# số này chỉ so sánh được giữa hai nhánh vì bench chạy fixed-iteration — hai
# nhánh làm CÙNG khối lượng công việc. Nếu sau này đổi sang fixed-duration thì
# cột CPU mất ý nghĩa so sánh và phải chuyển sang CPU-giây trên mỗi request.
#
# RAM thì buộc phải lấy mẫu. Lý do: memory.peak là read-only trong Docker
# Desktop (đã thử ghi: "cannot create /sys/fs/cgroup/memory.peak: Read-only
# file system") nên không reset được giữa các lần chạy. Container `api` không
# sao vì run.sh force-recreate nó mỗi lần, nhưng `mongo`/`redis` sống xuyên
# suốt — theo đúng chủ ý của run.sh, không bao giờ được restart — nên
# memory.peak của chúng là đỉnh tích luỹ từ lúc khởi động, vô nghĩa từ lần
# chạy thứ hai. Vì vậy: lấy mẫu memory.current trong đúng khoảng đo.
#
# Chu kỳ 0,2s chứ không phải 1s. Lý do đo được: cửa sổ đo thật của chủ đề #1
# chỉ dài 2,3 giây (20.000 iteration ở ~8.800 rps) — ở chu kỳ 1s ta chỉ được
# 5 mẫu, quá thô để tin vào con số "đỉnh". 0,2s cho ~12 mẫu trên cùng cửa sổ
# đó mà vẫn chỉ tốn 5 lần đọc /sys mỗi giây trong container. Ngay cả vậy,
# "đỉnh" ở đây vẫn là đỉnh QUAN SÁT ĐƯỢC, không phải đỉnh thật — memPeakMib
# nên đọc như một cận dưới, và memSamples đi kèm trong meta để người đọc
# biết nó dựa trên bao nhiêu mẫu.

RESOURCE_SERVICES=(api mongo redis)
MEM_SAMPLE_FILE=/tmp/bench-mem.out
MEM_SAMPLE_FLAG=/tmp/bench-sampling
# Chốt chặn cứng: nếu vì lý do nào đó cờ dừng không xoá được (container bị
# giết giữa chừng, run.sh bị SIGKILL), vòng lặp vẫn tự chết sau 30 phút thay
# vì sống mãi trong container và làm nhiễu MỌI lần đo về sau.
MEM_SAMPLE_MAX_SECONDS=1800
MEM_SAMPLE_INTERVAL=0.2

# Vòng lặp chạy BÊN TRONG container, ghi ra file trong container, không stream
# qua pipe về host. Cố ý: đã xác nhận rằng kill tiến trình `docker exec` phía
# host KHÔNG giết tiến trình bên trong container (thử nghiệm để lại đúng 3 tiến
# trình sống sót) — nên cơ chế dừng phải là một tín hiệu bên trong container
# (xoá $MEM_SAMPLE_FLAG), chứ không phải kill phía host.
read -r -d '' MEM_SAMPLER_SH <<'SH' || true
rm -f /tmp/bench-sampling /tmp/bench-mem.out
: > /tmp/bench-mem.out
touch /tmp/bench-sampling
timeout __MAX_SECONDS__ sh -c '
while [ -f /tmp/bench-sampling ]; do
  cur=$(cat /sys/fs/cgroup/memory.current 2>/dev/null)
  anon=$(grep -m1 "^anon " /sys/fs/cgroup/memory.stat 2>/dev/null | cut -d" " -f2)
  echo "${cur:-0} ${anon:-0}" >> /tmp/bench-mem.out
  sleep __INTERVAL__
done
'
SH
# Heredoc trên bị trích dẫn ('SH') để bash không đụng vào $cur/$anon bên trong —
# nên hai hằng số phải được thay bằng tay ở đây. Không có bước này thì
# MEM_SAMPLE_INTERVAL/MEM_SAMPLE_MAX_SECONDS chỉ là trang trí: sửa chúng sẽ
# không đổi được hành vi thật của vòng lặp.
MEM_SAMPLER_SH="${MEM_SAMPLER_SH//__INTERVAL__/$MEM_SAMPLE_INTERVAL}"
MEM_SAMPLER_SH="${MEM_SAMPLER_SH//__MAX_SECONDS__/$MEM_SAMPLE_MAX_SECONDS}"

cpu_snapshot() {
  # $1 = file đích. Mỗi dòng: "<service> <usage_usec>" (usec rỗng nếu đọc hỏng).
  local target="$1" svc v
  : > "$target"
  for svc in "${RESOURCE_SERVICES[@]}"; do
    v="$(docker compose exec -T "$svc" cat /sys/fs/cgroup/cpu.stat 2>/dev/null \
         | tr -d '\r' | awk '$1=="usage_usec"{print $2}')" || v=""
    printf '%s %s\n' "$svc" "$v" >> "$target"
  done
  return 0
}

mem_sampler_start() {
  local svc
  # BENCH_NO_SAMPLER=1 tắt hẳn việc lấy mẫu RAM. Tồn tại để đo được chính chi
  # phí của sampler: chạy cùng một cấu hình có và không có nó rồi so, thay vì
  # suy đoán xem 5 lần đọc /sys mỗi giây trong container có làm lệch kết quả
  # hay không. Cột CPU vẫn đo bình thường (nó chỉ là hai lần đọc, không lấy mẫu).
  if [ "${BENCH_NO_SAMPLER:-0}" = 1 ]; then
    return 0
  fi
  for svc in "${RESOURCE_SERVICES[@]}"; do
    docker compose exec -T -d "$svc" sh -c "$MEM_SAMPLER_SH" >/dev/null 2>&1 || true
  done
  return 0
}

mem_sampler_stop() {
  local svc
  for svc in "${RESOURCE_SERVICES[@]}"; do
    docker compose exec -T "$svc" rm -f "$MEM_SAMPLE_FLAG" >/dev/null 2>&1 || true
  done
  return 0
}

mem_collect() {
  # $1 = thư mục đích. Ghi "$1/<service>.mem", mỗi dòng "<current> <anon>" (bytes).
  local dir="$1" svc
  for svc in "${RESOURCE_SERVICES[@]}"; do
    : > "$dir/$svc.mem"
    docker compose exec -T "$svc" cat "$MEM_SAMPLE_FILE" 2>/dev/null \
      | tr -d '\r' > "$dir/$svc.mem" || true
  done
  return 0
}

resources_json() {
  # $1 = file cpu trước, $2 = file cpu sau, $3 = thư mục chứa *.mem.
  # In ra thân của object JSON "resources" (KHÔNG kèm khoá bao ngoài), thụt lề
  # 4 space để nhúng thẳng vào heredoc meta trong run.sh.
  RES_CPU_BEFORE="$1" RES_CPU_AFTER="$2" RES_MEM_DIR="$3" \
  RES_SERVICES="${RESOURCE_SERVICES[*]}" RES_MEM_INTERVAL="$MEM_SAMPLE_INTERVAL" \
  python3 - <<'PY' || true
import os

MIB = 1024 * 1024

def cpu_table(path):
    out = {}
    try:
        for line in open(path):
            parts = line.split()
            if len(parts) == 2 and parts[1].isdigit():
                out[parts[0]] = int(parts[1])
    except OSError:
        pass
    return out

# Chu kỳ lấy mẫu được nhúng thẳng vào JSON nên phải là số — một giá trị lạ ở
# đây sẽ sinh ra meta hỏng cho lần chạy đó, mà meta hỏng thì summarize.mjs bỏ
# luôn cả chỉ số phụ. Ép về float, hỏng thì ghi null.
try:
    interval = f'{float(os.environ["RES_MEM_INTERVAL"]):g}'
except (KeyError, ValueError):
    interval = "null"

before = cpu_table(os.environ["RES_CPU_BEFORE"])
after = cpu_table(os.environ["RES_CPU_AFTER"])
mem_dir = os.environ["RES_MEM_DIR"]

def num(x, nd):
    return "null" if x is None else f"{x:.{nd}f}"

blocks = []
for svc in os.environ["RES_SERVICES"].split():
    # CPU: chỉ nhận khi có ĐỦ cả hai mốc và hiệu không âm. Hiệu âm nghĩa là
    # container đã bị tạo lại giữa hai mốc (bộ đếm về 0) — số đó vô nghĩa,
    # thà để null còn hơn in ra một con số sai trông có vẻ hợp lệ.
    cpu_s = None
    if svc in before and svc in after:
        delta = after[svc] - before[svc]
        if delta >= 0:
            cpu_s = delta / 1_000_000

    cur, anon = [], []
    try:
        for line in open(os.path.join(mem_dir, f"{svc}.mem")):
            parts = line.split()
            if len(parts) == 2 and parts[0].isdigit() and parts[1].isdigit():
                cur.append(int(parts[0]))
                anon.append(int(parts[1]))
    except OSError:
        pass

    peak = max(cur) / MIB if cur else None
    avg = (sum(cur) / len(cur)) / MIB if cur else None
    peak_anon = max(anon) / MIB if anon else None

    blocks.append(
        f'    "{svc}": {{"cpuSeconds": {num(cpu_s, 3)}, '
        f'"memPeakMib": {num(peak, 1)}, "memAvgMib": {num(avg, 1)}, '
        f'"memPeakAnonMib": {num(peak_anon, 1)}, "memSamples": {len(cur)}, '
        f'"memSampleIntervalSeconds": {interval}}}'
    )

print(",\n".join(blocks))
PY
  return 0
}
