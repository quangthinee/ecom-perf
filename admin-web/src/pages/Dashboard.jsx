import { useEffect, useState } from 'react'
import { getStats } from '../api'
import BarChart from '../charts/BarChart'
import ColumnChart from '../charts/ColumnChart'
import Meter from '../charts/Meter'
import StackedBar from '../charts/StackedBar'
import StatTile from '../charts/StatTile'
import TableView from '../charts/TableView'
import { formatCompact, formatDay, formatInt, formatVnd } from '../charts/format'

export default function Dashboard() {
  const [stats, setStats] = useState(null)
  const [err, setErr] = useState(null)

  function load() {
    setErr(null)
    getStats().then(setStats).catch(setErr)
  }

  useEffect(load, [])

  if (err) {
    return (
      <p className="err">
        Lỗi: {String(err.message ?? err)}{' '}
        <button type="button" className="retry" onClick={load}>Thử lại</button>
      </p>
    )
  }
  if (!stats) return <p className="empty">Đang tải…</p>

  const { totals, ordersDaily, ordersByStatus, topCategories, topVouchers } = stats

  return (
    <section className="dash">
      <div className="tiles">
        <StatTile label="Sản phẩm" value={formatInt(totals.products)} />
        <StatTile label="Danh mục" value={formatInt(totals.categories)} />
        <StatTile label="Đơn hàng" value={formatInt(totals.orders)} hint="toàn bộ lịch sử" />
        <StatTile
          label="Doanh thu"
          value={formatCompact(totals.revenue)}
          hint={formatVnd(totals.revenue)}
        />
      </div>

      <article className="card-chart wide">
        <h2>14 ngày qua</h2>
        {/* Số đơn và doanh thu là hai thang đo khác nhau nên tách thành hai biểu
            đồ dùng chung trục ngày, thay vì chồng lên một khung hai trục y —
            khi đó điểm giao nhau của hai đường chỉ là ngẫu nhiên của tỉ lệ. */}
        <ColumnChart
          caption="Số đơn mỗi ngày"
          data={ordersDaily.map((d) => ({
            date: d.date, value: d.orders, label: `${formatInt(d.orders)} đơn`,
          }))}
          format={formatInt}
        />
        <ColumnChart
          caption="Doanh thu mỗi ngày"
          data={ordersDaily.map((d) => ({
            date: d.date, value: d.revenue, label: formatVnd(d.revenue),
          }))}
          format={formatCompact}
        />
        <TableView
          headers={['Ngày', 'Số đơn', 'Doanh thu']}
          rows={ordersDaily.map((d) => [formatDay(d.date), formatInt(d.orders), formatVnd(d.revenue)])}
        />
      </article>

      <article className="card-chart">
        <h2>Trạng thái đơn</h2>
        <StackedBar
          caption="Tỉ lệ theo trạng thái"
          rows={ordersByStatus.map((s) => ({ key: s.status, value: s.count }))}
          emptyText="Chưa có đơn hàng nào."
        />
        <TableView
          headers={['Trạng thái', 'Số đơn']}
          rows={ordersByStatus.map((s) => [s.status, formatInt(s.count)])}
        />
      </article>

      <article className="card-chart">
        <h2>Danh mục nhiều sản phẩm nhất</h2>
        <BarChart
          caption="Số sản phẩm"
          rows={topCategories.map((c) => ({ key: c.name, value: c.products }))}
          format={formatInt}
          emptyText="Chưa có sản phẩm nào."
        />
        <TableView
          headers={['Danh mục', 'Số sản phẩm']}
          rows={topCategories.map((c) => [c.name, formatInt(c.products)])}
        />
      </article>

      <article className="card-chart">
        <h2>Voucher được nhận nhiều nhất</h2>
        <Meter
          caption="Đã nhận / tổng suất"
          rows={topVouchers}
          emptyText="Chưa có lượt nhận voucher nào."
        />
        <TableView
          headers={['Mã', 'Đã nhận', 'Hạn mức', 'availableCount']}
          rows={topVouchers.map((v) => [
            v.code, formatInt(v.claimed), formatInt(v.quantity), formatInt(v.available),
          ])}
        />
      </article>
    </section>
  )
}
