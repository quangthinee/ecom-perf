import { useState } from 'react'
import VoucherField from '../components/VoucherField'
import { placeOrder } from '../lib/api'
import { formatVnd } from '../lib/format'

const EMPTY = { name: '', phone: '', address: '' }

// discountOf lặp lại đúng phép tính của server (chia nguyên, phần lẻ nghiêng về
// cửa hàng) để con số xem trước không lệch với số tiền thật một đồng.
const discountOf = (total, percent) => Math.floor((total * percent) / 100)

export default function Checkout({ cart, onBack, onPlaced }) {
  const [form, setForm] = useState(EMPTY)
  const [voucher, setVoucher] = useState(null)
  const [sending, setSending] = useState(false)
  const [err, setErr] = useState(null)

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  const discount = voucher ? discountOf(cart.total, voucher.discountPercent) : 0
  const payable = cart.total - discount

  async function submit(e) {
    e.preventDefault()
    setErr(null)
    setSending(true)
    try {
      const order = await placeOrder({
        items: cart.items,
        shipping: form,
        voucherCode: voucher?.code ?? '',
      })
      cart.clear()
      onPlaced(order)
    } catch (e2) {
      // Suất cuối có thể vừa bị người khác lấy mất giữa lúc xem và lúc đặt. Bỏ
      // mã ra khỏi form để lần bấm lại đặt được đơn ở giá gốc thay vì lỗi mãi.
      if (voucher) setVoucher(null)
      setErr(e2)
    } finally {
      setSending(false)
    }
  }

  if (cart.items.length === 0) {
    return (
      <>
        <button type="button" className="link back" onClick={onBack}>← Về danh sách</button>
        <p className="empty">Giỏ đang trống. Chọn một sản phẩm trước khi đặt hàng.</p>
      </>
    )
  }

  return (
    <>
      <button type="button" className="link back" onClick={onBack}>← Về danh sách</button>
      <h1>Thông tin giao hàng</h1>

      <div className="checkout">
        <form onSubmit={submit}>
          <label>Người nhận
            <input value={form.name} onChange={set('name')} required autoComplete="name" />
          </label>
          <label>Số điện thoại
            <input value={form.phone} onChange={set('phone')} required inputMode="tel" autoComplete="tel" />
          </label>
          <label>Địa chỉ
            <textarea value={form.address} onChange={set('address')} required rows="3" autoComplete="street-address" />
          </label>

          <VoucherField
            applied={voucher}
            onApply={setVoucher}
            onClear={() => setVoucher(null)}
          />

          <button type="submit" className="btn primary wide" disabled={sending}>
            {sending ? 'Đang đặt hàng…' : `Đặt hàng · ${formatVnd(payable)}`}
          </button>
          {err && <p className="err">Không đặt được hàng: {String(err.message ?? err)}</p>}
        </form>

        <aside className="summary">
          <h2>Đơn của bạn</h2>
          <ul>
            {cart.items.map((it) => (
              <li key={it.id}>
                <span>{it.name} <span className="mono muted">×{it.qty}</span></span>
                <span className="mono">{formatVnd(it.price * it.qty)}</span>
              </li>
            ))}
          </ul>

          <p className="line">
            <span>Tạm tính</span>
            <span className="mono">{formatVnd(cart.total)}</span>
          </p>
          {voucher && (
            <p className="line discount">
              <span>Giảm {voucher.discountPercent}% · <span className="mono">{voucher.code}</span></span>
              <span className="mono">−{formatVnd(discount)}</span>
            </p>
          )}
          <p className="total">
            <span>Tổng</span>
            <span className="mono">{formatVnd(payable)}</span>
          </p>
          <p className="muted small">Giá cuối do máy chủ tính lại khi đặt hàng.</p>
        </aside>
      </div>
    </>
  )
}
