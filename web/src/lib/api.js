async function req(path, init) {
  const res = await fetch(path, init)
  if (!res.ok) {
    // Handler trả {"error": "..."} cho mọi lỗi; nếu body không phải JSON thì
    // rơi về statusText để người dùng vẫn nhận được một câu có nghĩa.
    let msg = res.statusText
    try {
      msg = (await res.json()).error ?? msg
    } catch {
      // giữ statusText
    }
    throw new Error(msg)
  }
  return res.status === 204 ? null : res.json()
}

const json = (body) => ({
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
})

export const listCategories = () => req('/api/categories')

export const getProduct = (id) => req(`/api/products/${id}`)

// Tra cứu mã giảm để xem trước mức giảm. Chỉ đọc — gõ thử một mã sai không làm
// hụt hạn mức của mã nào cả.
export const getVoucher = (code) => req(`/api/vouchers/${encodeURIComponent(code)}`)

function productParams({ categoryId, q }) {
  const p = new URLSearchParams()
  if (categoryId) p.set('categoryId', categoryId)
  if (q) p.set('q', q)
  return p
}

export function listProducts({ categoryId, q, offset, limit }) {
  const p = productParams({ categoryId, q })
  p.set('offset', offset)
  p.set('limit', limit)
  return req(`/api/products?${p}`)
}

// Tổng số đi đường riêng vì GET /api/products cố tình trả mảng trần — chủ đề
// #2 đo bytes received trên chính endpoint đó, bọc thêm {items, total} là làm
// hỏng phép so sánh JSON vs protobuf.
export async function countProducts({ categoryId, q }) {
  const { total } = await req(`/api/products/count?${productParams({ categoryId, q })}`)
  return total
}

// placeOrder dựng giỏ ở phía server ngay lúc đặt, không phải từ lần "Thêm" đầu
// tiên: API không có GET /api/cart/{id} nên giỏ giữ ở server sẽ mất sau khi
// người dùng F5. Giá tiền do server tính lại từ productId — client chỉ gửi số
// lượng, không gửi giá.
export async function placeOrder({ items, shipping, voucherCode }) {
  const cart = await req('/api/cart', { method: 'POST' })
  for (const it of items) {
    await req(`/api/cart/${cart.id}/items`, json({ productId: it.id, qty: it.qty }))
  }
  // Mức giảm do server tính lại từ code, client không gửi số tiền giảm lên —
  // và suất voucher chỉ bị tiêu ở đúng bước này, không phải lúc bấm "Áp dụng".
  return req('/api/orders', json({ cartId: cart.id, shipping, voucherCode }))
}
