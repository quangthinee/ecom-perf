import Tooltip from './Tooltip'
import { useTooltip } from './useTooltip'

// BarChart: thanh ngang so sánh độ lớn giữa các hạng mục KHÔNG có thứ tự tự
// nhiên (danh mục sản phẩm). Mọi thanh dùng chung một màu — tô đậm dần theo giá
// trị sẽ mã hoá độ dài thêm một lần nữa bằng màu, tốn kênh màu mà không thêm
// thông tin gì.
export default function BarChart({ rows, caption, format, emptyText }) {
  const { tip, show, hide } = useTooltip()
  const max = Math.max(...rows.map((r) => r.value), 0)

  return (
    <div className="chart-box">
      <p className="chart-caption">{caption}</p>
      {rows.length === 0 ? (
        <p className="empty">{emptyText}</p>
      ) : (
        <ul className="bars">
          {rows.map((r) => (
            <li
              key={r.key}
              onMouseMove={(e) => show(e, `${r.key} · ${format(r.value)}`)}
              onMouseLeave={hide}
            >
              <span className="bar-name" title={r.key}>{r.key}</span>
              <span className="bar-track">
                <span
                  className="bar-fill"
                  style={{ width: max ? `${Math.max(2, (r.value / max) * 100)}%` : 0 }}
                />
              </span>
              <span className="bar-value">{format(r.value)}</span>
            </li>
          ))}
        </ul>
      )}
      <Tooltip tip={tip} />
    </div>
  )
}
