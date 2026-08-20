import { useCallback, useState } from 'react'

// useMeasure trả về chiều rộng thực của phần tử. Biểu đồ cột vẽ bằng pixel thật
// thay vì để viewBox co giãn: nếu để SVG scale, chữ trên trục cũng scale theo và
// mỗi thẻ có độ rộng khác nhau sẽ hiện cỡ chữ khác nhau.
export function useMeasure() {
  const [width, setWidth] = useState(0)

  const ref = useCallback((node) => {
    if (!node) return
    const ro = new ResizeObserver(([entry]) => setWidth(entry.contentRect.width))
    ro.observe(node)
    return () => ro.disconnect()
  }, [])

  return [ref, width]
}
