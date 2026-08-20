async function get(path) {
  const res = await fetch(path)
  if (!res.ok) throw new Error(`${res.status} ${await res.text()}`)
  return res.json()
}

export const getStats = () => get('/api/admin/stats')

export const listCategories = () => get('/api/admin/categories')

export const listOrders = () => get('/api/admin/orders?limit=50')

export const listVouchers = () => get('/api/admin/vouchers')

export const listProducts = ({ categoryId = '', offset = 0, limit = 20 }) => {
  const q = new URLSearchParams({ offset, limit })
  if (categoryId) q.set('categoryId', categoryId)
  return get(`/api/admin/products?${q}`)
}

export async function createVoucher({ code, percent, quantity }) {
  const res = await fetch('/api/admin/vouchers', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ code, percent: Number(percent), quantity: Number(quantity) }),
  })
  if (!res.ok) throw new Error((await res.json()).error ?? res.statusText)
  return res.json()
}
