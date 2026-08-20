import { useCallback, useEffect, useState } from 'react'

const KEY = 'ecom-perf.cart'

function read() {
  try {
    const raw = JSON.parse(localStorage.getItem(KEY) ?? '[]')
    return Array.isArray(raw) ? raw : []
  } catch {
    // localStorage hỏng hoặc chứa rác từ phiên bản trước — bắt đầu lại bằng
    // giỏ rỗng còn hơn để cả trang không render được.
    return []
  }
}

// Giỏ nằm ở localStorage chứ không ở server: API không có route đọc giỏ, nên
// giữ ở server thì người dùng F5 một cái là mất. Giá lưu ở đây chỉ để hiển
// thị; lúc đặt hàng server tự tính lại từ productId.
export function useCart() {
  const [items, setItems] = useState(read)

  useEffect(() => {
    localStorage.setItem(KEY, JSON.stringify(items))
  }, [items])

  const add = useCallback((product, qty = 1) => {
    setItems((cur) => {
      const found = cur.find((i) => i.id === product.id)
      if (found) {
        return cur.map((i) => (i.id === product.id ? { ...i, qty: i.qty + qty } : i))
      }
      return [...cur, { id: product.id, name: product.name, sku: product.sku, price: product.price, qty }]
    })
  }, [])

  const setQty = useCallback((id, qty) => {
    setItems((cur) =>
      qty <= 0 ? cur.filter((i) => i.id !== id) : cur.map((i) => (i.id === id ? { ...i, qty } : i)),
    )
  }, [])

  const remove = useCallback((id) => setItems((cur) => cur.filter((i) => i.id !== id)), [])
  const clear = useCallback(() => setItems([]), [])

  const count = items.reduce((n, i) => n + i.qty, 0)
  const total = items.reduce((n, i) => n + i.price * i.qty, 0)

  return { items, add, setQty, remove, clear, count, total }
}
