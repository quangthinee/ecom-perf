import { useEffect, useState } from 'react'
import { listOrders } from '../api'

export default function Orders() {
  const [orders, setOrders] = useState([])
  const [err, setErr] = useState(null)

  useEffect(() => { listOrders().then(setOrders).catch(setErr) }, [])
  if (err) return <p className="err">Lỗi: {String(err.message ?? err)}</p>
  if (orders.length === 0) return <p>Chưa có đơn hàng nào.</p>

  return (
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
  )
}
