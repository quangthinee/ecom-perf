// StatTile: một con số headline. Bốn ô này là hàng KPI — dùng ô số thay vì biểu
// đồ cột bốn cột, vì bốn đại lượng khác đơn vị nhau đặt chung một trục thì trục
// đó vô nghĩa.
export default function StatTile({ label, value, hint }) {
  return (
    <div className="tile">
      <p className="tile-label">{label}</p>
      <p className="tile-value">{value}</p>
      {hint && <p className="tile-hint">{hint}</p>}
    </div>
  )
}
