// Meter: một tỉ lệ so với hạn mức. Rãnh nền là bậc nhạt hơn của CHÍNH dải màu
// đang tô, để trạng thái đọc được trên toàn bộ chiều dài thanh.
//
// Hạn mức là số slot đã pre-allocate, không phải claimed + available: ở chế độ
// Cơ bản của chủ đề #5, availableCount không giảm kịp nên tổng đó phình lên.
// Nhờ vậy voucher bị nhận vượt hạn mức hiện ra đúng bản chất — thanh đầy tràn
// kèm chữ "vượt hạn mức", chứ không bị làm phẳng thành một tỉ lệ trông bình
// thường.
export default function Meter({ rows, caption, emptyText }) {
  return (
    <div className="chart-box">
      <p className="chart-caption">{caption}</p>
      {rows.length === 0 ? (
        <p className="empty">{emptyText}</p>
      ) : (
        <ul className="meters">
          {rows.map((r) => {
            const over = r.quantity > 0 && r.claimed > r.quantity
            const ratio = r.quantity > 0 ? Math.min(1, r.claimed / r.quantity) : 1
            return (
              <li key={r.code}>
                <span className="meter-head">
                  <span className="mono">{r.code}</span>
                  <span className="meter-value">
                    {r.claimed} / {r.quantity} suất
                    {over && <span className="badge-over"> · vượt hạn mức</span>}
                  </span>
                </span>
                <span className="meter-track">
                  <span
                    className={over ? 'meter-fill over' : 'meter-fill'}
                    style={{ width: `${ratio * 100}%` }}
                  />
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}
