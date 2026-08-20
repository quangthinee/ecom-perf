import Tooltip from './Tooltip'
import { useTooltip } from './useTooltip'

// StackedBar: một thanh phần-trong-tổng. Dùng thanh xếp chồng thay vì biểu đồ
// tròn vì các trạng thái đơn hàng thường sát nhau về số lượng, mà hình quạt thì
// đúng là chỗ mắt người so sánh kém nhất.
//
// Chú thích (legend) luôn hiện kèm số thật: màu không bao giờ là kênh duy nhất
// mang thông tin, và ở nền sáng có hai slot màu dưới ngưỡng tương phản 3:1 nên
// bắt buộc phải có nhãn nhìn thấy được đi kèm.
export default function StackedBar({ rows, caption, emptyText }) {
  const { tip, show, hide } = useTooltip()
  const total = rows.reduce((s, r) => s + r.value, 0)
  const pct = (v) => (total ? Math.round((v / total) * 100) : 0)

  return (
    <div className="chart-box">
      <p className="chart-caption">{caption}</p>
      {total === 0 ? (
        <p className="empty">{emptyText}</p>
      ) : (
        <>
          <div className="stack" role="img" aria-label={caption}>
            {rows.map((r, i) => (
              <span
                key={r.key}
                className={`seg slot-${(i % 4) + 1}`}
                style={{ flexGrow: r.value }}
                onMouseMove={(e) => show(e, `${r.key} · ${r.value} đơn · ${pct(r.value)}%`)}
                onMouseLeave={hide}
              />
            ))}
          </div>
          <ul className="legend">
            {rows.map((r, i) => (
              <li key={r.key}>
                <span className={`swatch slot-${(i % 4) + 1}`} />
                {r.key}
                <span className="legend-value">{r.value} · {pct(r.value)}%</span>
              </li>
            ))}
          </ul>
        </>
      )}
      <Tooltip tip={tip} />
    </div>
  )
}
