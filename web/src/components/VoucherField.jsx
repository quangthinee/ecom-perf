import { useState } from 'react'
import { getVoucher } from '../lib/api'

// VoucherField chỉ TRA CỨU mã khi bấm "Áp dụng" — suất voucher bị tiêu ở bước
// đặt hàng chứ không phải ở đây. Nếu tiêu ngay lúc áp dụng, một người mở trang
// thanh toán rồi bỏ đi sẽ giữ mất một suất của mã có số lượng giới hạn.
export default function VoucherField({ applied, onApply, onClear }) {
  const [code, setCode] = useState('')
  const [err, setErr] = useState(null)
  const [checking, setChecking] = useState(false)

  async function apply(e) {
    e.preventDefault()
    const trimmed = code.trim()
    if (!trimmed) return
    setErr(null)
    setChecking(true)
    try {
      const v = await getVoucher(trimmed)
      if (v.availableCount <= 0) {
        setErr(new Error('Mã này đã hết suất.'))
        return
      }
      onApply(v)
      setCode('')
    } catch (e2) {
      setErr(e2)
    } finally {
      setChecking(false)
    }
  }

  if (applied) {
    return (
      <div className="voucher applied">
        <p>
          <span className="mono">{applied.code}</span> · giảm {applied.discountPercent}%
        </p>
        <button type="button" className="link" onClick={onClear}>Bỏ mã</button>
      </div>
    )
  }

  return (
    <div className="voucher">
      <label htmlFor="voucher-code">Mã giảm giá</label>
      <div className="voucher-row">
        <input
          id="voucher-code"
          value={code}
          onChange={(e) => { setCode(e.target.value); setErr(null) }}
          onKeyDown={(e) => { if (e.key === 'Enter') apply(e) }}
          placeholder="Nhập mã nếu có"
          autoComplete="off"
        />
        {/* Không phải type=submit: form này đã có nút Đặt hàng, và Enter trong ô
            mã phải áp dụng mã chứ không được đặt luôn đơn. */}
        <button type="button" className="btn" onClick={apply} disabled={checking || !code.trim()}>
          {checking ? 'Đang kiểm tra…' : 'Áp dụng'}
        </button>
      </div>
      {err && <p className="err small">{String(err.message ?? err)}</p>}
    </div>
  )
}
