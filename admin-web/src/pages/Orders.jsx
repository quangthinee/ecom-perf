import { useEffect, useState } from 'react'
import { listOrders } from '../api'

export default function Orders() {
  const [orders, setOrders] = useState([])
  const [err, setErr] = useState(null)

  function load() {
    setErr(null)
    listOrders().then(setOrders).catch(setErr)
  }

  useEffect(load, [])

  return (
    <section>
      {err && (
        <p className="err">
          Lỗi: {String(err.message ?? err)}{' '}
          <button type="button" className="retry" onClick={load}>Thử lại</button>
        </p>
      )}
      {orders.length === 0 ? (
        <p>Chưa có đơn hàng nào.</p>
      ) : (
        <table>
          <thead>
            <tr><th>Mã đơn</th><th>Người nhận</th><th>Số món</th><th className="num">Tổng</th><th>Trạng thái</th></tr>
          </thead>
          <tbody>
            {orders.map((o) => (
              <tr key={o.id}>
                <td className="mono">{o.id.slice(-8)}</td>
                <td>{o.shipping?.name ?? '—'}</td>
                <td>{o.items?.length ?? 0}</td>
                <td className="num">{o.total.toLocaleString('vi-VN')} ₫</td>
                <td>{o.status}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
