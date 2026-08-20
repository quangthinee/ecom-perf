import { useEffect, useState } from 'react'
import Barcode from '../components/Barcode'
import { getProduct, listCategories } from '../lib/api'
import { formatVnd, skuIndex } from '../lib/format'

export default function ProductDetail({ id, onBack, onAdd }) {
  // Cùng lý do như ở Catalog: một ô state gắn khoá, loading suy ra từ khoá.
  const [res, setRes] = useState({ id: null, product: null, catName: '', err: null })
  const { product, catName, err } = res
  const loading = res.id !== id

  useEffect(() => {
    let live = true
    // Gọi song song thay vì nối tiếp: tên danh mục không phụ thuộc vào sản phẩm,
    // chỉ cần khớp lại sau khi cả hai về.
    Promise.all([getProduct(id), listCategories()])
      .then(([p, cs]) => live && setRes({
        id, product: p, err: null,
        catName: cs.find((c) => c.id === p.categoryId)?.name ?? '',
      }))
      .catch((e) => live && setRes({ id, product: null, catName: '', err: e }))
    return () => { live = false }
  }, [id])

  return (
    <>
      <button type="button" className="link back" onClick={onBack}>← Về danh sách</button>

      {err && <p className="err">Không mở được sản phẩm: {String(err.message ?? err)}</p>}
      {!err && loading && <p className="empty">Đang tải…</p>}

      {product && (
        <article className="detail">
          <div className="card-media large">
            <Barcode sku={product.sku} />
          </div>
          <div>
            <p className="eyebrow">{skuIndex(product.sku)}</p>
            <h1>{product.name}</h1>
            <p className="price large">{formatVnd(product.price)}</p>
            <dl className="specs">
              <dt>SKU</dt><dd className="mono">{product.sku}</dd>
              {catName && <><dt>Danh mục</dt><dd>{catName}</dd></>}
            </dl>
            <button type="button" className="btn primary" onClick={() => onAdd(product)}>
              Thêm vào giỏ
            </button>
          </div>
        </article>
      )}
    </>
  )
}
