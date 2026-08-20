import { formatVnd } from '../lib/format'

export default function OrderDone({ order, onBack }) {
  return (
    <section className="done">
      <p className="eyebrow">Đã đặt hàng</p>
      <h1>Cảm ơn bạn, {order.shipping.name}.</h1>
      <p className="muted">Đơn đã được ghi nhận và đang chờ xử lý.</p>

      <dl className="specs">
        <dt>Mã đơn</dt><dd className="mono">{order.id}</dd>
        <dt>Số món</dt><dd className="mono">{order.items.length}</dd>
        {order.discount > 0 && (
          <>
            <dt>Mã giảm giá</dt>
            <dd><span className="mono">{order.voucherCode}</span> · −{formatVnd(order.discount)}</dd>
          </>
        )}
        <dt>Tổng tiền</dt><dd className="mono">{formatVnd(order.total)}</dd>
        <dt>Giao tới</dt><dd>{order.shipping.address}</dd>
      </dl>

      <button type="button" className="btn primary" onClick={onBack}>Tiếp tục mua</button>
    </section>
  )
}
