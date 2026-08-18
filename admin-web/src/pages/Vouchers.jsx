import { useState } from 'react'
import { createVoucher } from '../api'

export default function Vouchers() {
  const [form, setForm] = useState({ code: '', percent: 10, quantity: 100 })
  const [result, setResult] = useState(null)
  const [err, setErr] = useState(null)

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  async function submit(e) {
    e.preventDefault()
    setErr(null); setResult(null)
    try {
      setResult(await createVoucher(form))
    } catch (e2) {
      setErr(e2)
    }
  }

  return (
    <form onSubmit={submit} className="card">
      <label>Mã giảm giá
        <input value={form.code} onChange={set('code')} placeholder="SALE50" required />
      </label>
      <label>Phần trăm giảm
        <input type="number" min="1" max="100" value={form.percent} onChange={set('percent')} required />
      </label>
      <label>Số lượng giới hạn
        <input type="number" min="1" value={form.quantity} onChange={set('quantity')} required />
      </label>
      <button type="submit">Tạo mã</button>

      {result && <p className="ok">Đã tạo {result.code} — {result.availableCount} suất.</p>}
      {err && <p className="err">Lỗi: {String(err.message ?? err)}</p>}
    </form>
  )
}
