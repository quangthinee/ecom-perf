const vn = 'vi-VN'

export const formatInt = (n) => n.toLocaleString(vn)

export const formatVnd = (n) => `${n.toLocaleString(vn)} ₫`

// Dạng rút gọn cho ô thống kê và nhãn trục — chỗ nào cần con số đầy đủ (tooltip,
// bảng dữ liệu) thì dùng formatVnd/formatInt.
export function formatCompact(n) {
  const abs = Math.abs(n)
  if (abs >= 1e9) return `${trim(n / 1e9)} tỷ`
  if (abs >= 1e6) return `${trim(n / 1e6)} tr`
  if (abs >= 1e3) return `${trim(n / 1e3)} k`
  return formatInt(n)
}

const trim = (n) => Number(n.toFixed(1)).toLocaleString(vn)

// "2026-08-19" → "19/08". Cắt chuỗi thay vì new Date() để tránh việc trình duyệt
// diễn giải chuỗi ngày theo múi giờ địa phương và lùi mất một ngày — server đã
// gom nhóm theo UTC rồi, nhãn phải khớp đúng nhóm đó.
export function formatDay(iso) {
  const [, m, d] = iso.split('-')
  return `${d}/${m}`
}

// niceMax làm tròn trần của trục lên số "đẹp" gần nhất để nhãn trục đọc được,
// thay vì 4137.
//
// Dải bậc để dày (tới 7,5) chứ không chỉ 1/2/5: với đỉnh 2,6 triệu thì bậc thô
// nhảy thẳng lên 5 triệu, và mọi cột chỉ còn cao một nửa khung — biểu đồ trông
// như doanh thu đang lẹt đẹt trong khi thực ra nó chạm gần trần.
const STEPS = [1, 1.5, 2, 2.5, 3, 4, 5, 6, 7.5, 10]

export function niceMax(max) {
  if (max <= 0) return 1
  const pow = 10 ** Math.floor(Math.log10(max))
  const step = STEPS.find((s) => max <= s * pow) ?? 10
  return step * pow
}
