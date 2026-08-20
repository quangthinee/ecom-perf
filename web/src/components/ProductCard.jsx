import Barcode from './Barcode'
import { formatVnd, skuIndex } from '../lib/format'

export default function ProductCard({ product, onOpen, onAdd }) {
  return (
    <article className="card">
      <div className="card-media">
        <Barcode sku={product.sku} />
      </div>
      <p className="eyebrow">{skuIndex(product.sku)}</p>
      <h3>
        <button type="button" className="link" onClick={() => onOpen(product.id)}>
          {product.name}
        </button>
      </h3>
      {/* Giá và nút nằm cùng một hàng: mười hai nút viền chiếm trọn chiều ngang
          làm cả lưới thành một bức tường nút, át mất chính sản phẩm. */}
      <div className="card-foot">
        <p className="price">{formatVnd(product.price)}</p>
        <button type="button" className="btn small-btn" onClick={() => onAdd(product)}>
          Thêm
        </button>
      </div>
    </article>
  )
}
