import { formatDay, formatCompact, niceMax } from './format'
import { useMeasure } from './useMeasure'
import Tooltip from './Tooltip'
import { useTooltip } from './useTooltip'

const HEIGHT = 138
// bottom chừa đủ chỗ cho nhãn ngày — nếu tính thiếu, thẻ sẽ mọc thanh cuộn dọc
// tí hon riêng của nó thay vì hiện nhãn.
const PAD = { top: 10, right: 4, bottom: 24, left: 48 }
const MAX_BAR = 24

// columnPath vẽ cột bo 4px ở ĐẦU DỮ LIỆU (mép trên) và vuông ở chân trục.
function columnPath(x, y, w, h, r) {
  const rr = Math.min(r, w / 2, h)
  return [
    `M${x},${y + h}`,
    `L${x},${y + rr}`,
    `Q${x},${y} ${x + rr},${y}`,
    `L${x + w - rr},${y}`,
    `Q${x + w},${y} ${x + w},${y + rr}`,
    `L${x + w},${y + h}`,
    'Z',
  ].join(' ')
}

export default function ColumnChart({ data, caption, format = formatCompact }) {
  const [ref, width] = useMeasure()
  const { tip, show, hide } = useTooltip()

  const values = data.map((d) => d.value)
  const empty = values.every((v) => v === 0)
  const max = niceMax(Math.max(...values, 0))
  const plotW = Math.max(0, width - PAD.left - PAD.right)
  const plotH = HEIGHT - PAD.top - PAD.bottom
  const band = data.length ? plotW / data.length : 0
  const barW = Math.min(MAX_BAR, Math.max(2, band - 6))
  const y = (v) => PAD.top + plotH - (v / max) * plotH

  return (
    <div className="chart-box" ref={ref}>
      <p className="chart-caption">{caption}</p>
      {empty && <p className="empty">Chưa có đơn hàng nào trong 14 ngày qua.</p>}
      {width > 0 && !empty && (
        <svg
          width={width}
          height={HEIGHT}
          role="img"
          aria-label={`${caption}, ${data.length} ngày gần nhất`}
        >
          {[0, max / 2, max].map((v) => (
            <g key={v}>
              <line
                x1={PAD.left} x2={width - PAD.right} y1={y(v)} y2={y(v)}
                className={v === 0 ? 'axis-rule' : 'gridline'}
              />
              <text x={PAD.left - 8} y={y(v) + 4} className="tick" textAnchor="end">
                {format(v)}
              </text>
            </g>
          ))}

          {data.map((d, i) => {
            const h = max === 0 ? 0 : (d.value / max) * plotH
            const x = PAD.left + i * band + (band - barW) / 2
            const showLabel = (data.length - 1 - i) % 2 === 0
            return (
              <g key={d.date}>
                {d.value > 0 && (
                  <path d={columnPath(x, y(d.value), barW, h, 4)} className="mark-1" />
                )}
                {showLabel && (
                  <text
                    x={PAD.left + i * band + band / 2}
                    y={HEIGHT - 8}
                    className="tick"
                    textAnchor="middle"
                  >
                    {formatDay(d.date)}
                  </text>
                )}
                {/* Vùng bắt hover phủ trọn ô ngày, không chỉ riêng cột: cột 0 đơn
                    cao 0px thì không thể trỏ trúng. */}
                <rect
                  x={PAD.left + i * band} y={PAD.top} width={band} height={plotH}
                  fill="transparent"
                  onMouseMove={(e) => show(e, `${formatDay(d.date)} · ${d.label}`)}
                  onMouseLeave={hide}
                />
              </g>
            )
          })}
        </svg>
      )}
      <Tooltip tip={tip} />
    </div>
  )
}
