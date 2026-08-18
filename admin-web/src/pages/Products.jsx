import { useEffect, useState } from 'react'
import { listCategories, listProducts } from '../api'

const PAGE = 20

export default function Products() {
  const [cats, setCats] = useState([])
  const [categoryId, setCategoryId] = useState('')
  const [page, setPage] = useState(0)
  const [data, setData] = useState({ items: [], total: 0 })
  const [err, setErr] = useState(null)

  function loadCats() {
    setErr(null)
    listCategories().then(setCats).catch(setErr)
  }

  function loadProducts() {
    setErr(null)
    listProducts({ categoryId, offset: page * PAGE, limit: PAGE })
      .then(setData)
      .catch(setErr)
  }

  useEffect(loadCats, [])
  useEffect(loadProducts, [categoryId, page])

  const pages = Math.ceil(data.total / PAGE)

  return (
    <section>
      {err && (
        <p className="err">
          Lỗi: {String(err.message ?? err)}{' '}
          <button type="button" className="retry" onClick={() => { loadCats(); loadProducts() }}>Thử lại</button>
        </p>
      )}

      <header className="toolbar">
        <select
          value={categoryId}
          onChange={(e) => { setCategoryId(e.target.value); setPage(0) }}
        >
          <option value="">Tất cả danh mục</option>
          {cats.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
        <span>{data.total} sản phẩm</span>
      </header>

      <table>
        <thead>
          <tr><th>Tên</th><th>SKU</th><th className="num">Giá</th></tr>
        </thead>
        <tbody>
          {data.items.map((p) => (
            <tr key={p.id}>
              <td>{p.name}</td>
              <td>{p.sku}</td>
              <td className="num">{p.price.toLocaleString('vi-VN')} ₫</td>
            </tr>
          ))}
        </tbody>
      </table>

      <footer className="toolbar">
        <button disabled={page === 0} onClick={() => setPage(page - 1)}>Trước</button>
        <span>Trang {page + 1} / {pages || 1}</span>
        <button disabled={page + 1 >= pages} onClick={() => setPage(page + 1)}>Sau</button>
      </footer>
    </section>
  )
}
