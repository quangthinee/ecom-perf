export const formatVnd = (n) => `${n.toLocaleString('vi-VN')} ₫`

// Số thứ tự sản phẩm lấy thẳng từ SKU. Dữ liệu ở đây được seed theo dãy tăng
// dần nên thứ tự là thông tin thật, không phải trang trí.
export function skuIndex(sku) {
  const digits = sku.match(/\d+/)
  return digits ? `#${digits[0]}` : sku
}
