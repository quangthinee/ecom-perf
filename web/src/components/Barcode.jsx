// Barcode dựng một glyph từ chính chữ số trong SKU. Dữ liệu seed không có ảnh
// sản phẩm, và bịa ra ảnh giả thì vừa không thật vừa nặng — nên "ảnh" ở đây mã
// hoá đúng thứ phân biệt các sản phẩm với nhau. SKU tăng dần theo dãy seed nên
// lướt lưới sẽ thấy hoa văn đếm lên, không phải nhiễu ngẫu nhiên.
export default function Barcode({ sku }) {
  const digits = (sku.match(/\d/g) ?? ['0']).map(Number)

  // Mỗi chữ số sinh hai vạch để glyph đủ dày: một vạch cao theo giá trị, một
  // vạch cao theo phần bù. Hoàn toàn tất định — cùng SKU luôn ra cùng hình.
  const bars = digits.flatMap((d, i) => [
    { key: `${i}a`, w: 2 + (d % 3), h: 35 + (d / 9) * 65 },
    { key: `${i}b`, w: 2 + ((d + 5) % 3), h: 30 + ((9 - d) / 9) * 60 },
  ])

  return (
    <div className="barcode" aria-hidden="true">
      {bars.map((b, i) => (
        <span
          key={b.key}
          style={{ width: `${b.w}px`, height: `${b.h}%`, opacity: i % 2 ? 0.45 : 1 }}
        />
      ))}
    </div>
  )
}
