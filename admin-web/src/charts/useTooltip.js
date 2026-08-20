import { useState } from 'react'

// useTooltip giữ nội dung và vị trí của tooltip theo toạ độ TƯƠNG ĐỐI so với
// thẻ chứa biểu đồ (thẻ đó phải có position: relative). Dùng toạ độ tương đối
// chứ không phải clientX/clientY để tooltip không trôi khi trang cuộn.
export function useTooltip() {
  const [tip, setTip] = useState(null)

  function show(e, content) {
    const box = e.currentTarget.closest('.chart-box')
    if (!box) return
    const r = box.getBoundingClientRect()
    setTip({ x: e.clientX - r.left, y: e.clientY - r.top, content })
  }

  return { tip, show, hide: () => setTip(null) }
}
