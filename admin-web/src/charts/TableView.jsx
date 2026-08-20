// TableView là bản song sinh dạng bảng của mỗi biểu đồ: mọi giá trị đều đọc
// được mà không cần phân biệt màu và không cần rê chuột. Tooltip chỉ để bổ
// sung, không bao giờ là đường duy nhất tới con số.
export default function TableView({ headers, rows }) {
  if (rows.length === 0) return null
  return (
    <details className="table-view">
      <summary>Xem dạng bảng</summary>
      <table>
        <thead>
          <tr>{headers.map((h, i) => <th key={h} className={i ? 'num' : undefined}>{h}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((cells) => (
            <tr key={String(cells[0])}>
              {cells.map((c, i) => <td key={i} className={i ? 'num' : undefined}>{c}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </details>
  )
}
