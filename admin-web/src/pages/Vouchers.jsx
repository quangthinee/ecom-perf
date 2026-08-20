import { useEffect, useState } from 'react'
import { createVoucher, listVouchers } from '../api'

export default function Vouchers() {
  const [form, setForm] = useState({ code: '', percent: 10, quantity: 100 })
  const [rows, setRows] = useState([])
  const [result, setResult] = useState(null)
  const [err, setErr] = useState(null)
  const [listErr, setListErr] = useState(null)

  function load() {
    setListErr(null)
    listVouchers().then(setRows).catch(setListErr)
  }

  useEffect(load, [])

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  async function submit(e) {
    e.preventDefault()
    setErr(null); setResult(null)
    try {
      setResult(await createVoucher(form))
      // Tải lại danh sách ngay: tạo mã xong mà bảng phía trên không đổi thì
      // người dùng không có cách nào biết mã đã vào hệ thống hay chưa.
      load()
    } catch (e2) {
      setErr(e2)
    }
  }

  return (
    <section>
      {listErr && (
        <p className="err">
          Không tải được danh sách mã: {String(listErr.message ?? listErr)}{' '}
          <button type="button" className="retry" onClick={load}>Thử lại</button>
        </p>
      )}

      {rows.length === 0 && !listErr ? (
        <p className="empty">Chưa có mã giảm giá nào. Tạo mã đầu tiên bên dưới.</p>
      ) : (
        <table>
          <thead>
            <tr>
              <th>Mã</th>
              <th className="num">Giảm</th>
              <th className="num">Đã nhận</th>
              <th className="num">Hạn mức</th>
              <th className="num">availableCount</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((v) => {
              // claimed > quantity là race condition của chế độ Cơ bản (chủ đề
              // #5) hiện ra thành số — đánh dấu để nó không trôi qua mắt.
              const over = v.quantity > 0 && v.claimed > v.quantity
              return (
                <tr key={v.id}>
                  <td className="mono">{v.code}</td>
                  <td className="num">{v.discountPercent}%</td>
                  <td className="num">
                    {v.claimed.toLocaleString('vi-VN')}
                    {over && <span className="over"> vượt hạn mức</span>}
                  </td>
                  <td className="num">{v.quantity.toLocaleString('vi-VN')}</td>
                  <td className="num">{v.available.toLocaleString('vi-VN')}</td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}

      {rows.length > 0 && (
        <p className="caption">
          <b>Đã nhận</b> đếm số lượt nhận mã (<span className="mono">user_vouchers</span>).{' '}
          <b>Hạn mức</b> là số slot tạo sẵn lúc tạo mã — không bao giờ đổi.{' '}
          <b>availableCount</b> là bộ đếm thô trong document voucher, bị trừ bởi cả lượt
          nhận mã ở chế độ Cơ bản lẫn lượt dùng mã khi đặt hàng. Ba cột này đếm ba thứ
          khác nhau, nên chúng lệch nhau là bình thường.
        </p>
      )}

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
    </section>
  )
}
