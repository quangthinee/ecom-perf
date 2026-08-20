import { useEffect, useState } from 'react'
import CategoryPicker from '../components/CategoryPicker'
import ProductCard from '../components/ProductCard'
import { countProducts, listCategories, listProducts } from '../lib/api'

const PAGE = 12

export default function Catalog({ onOpen, onAdd }) {
  const [cats, setCats] = useState([])
  const [categoryId, setCategoryId] = useState('')
  const [term, setTerm] = useState('')   // ô nhập, đổi theo từng phím
  const [q, setQ] = useState('')         // từ khoá đã chốt, gửi lên server
  const [page, setPage] = useState(0)
  const [nonce, setNonce] = useState(0) // tăng lên để bắt tải lại sau khi lỗi
  const [catsErr, setCatsErr] = useState(null)

  // Một ô state duy nhất cho kết quả, gắn kèm khoá của truy vấn sinh ra nó.
  // loading được SUY RA bằng cách so khoá, không lưu riêng: lưu riêng thì phải
  // setState đồng bộ ngay trong effect, kéo theo một lượt render thừa và một
  // khoảnh khắc mà loading và dữ liệu nói hai điều khác nhau.
  const key = `${categoryId}|${q}|${page}|${nonce}`
  const [res, setRes] = useState({ key: null, items: [], total: 0, err: null })
  const loading = res.key !== key

  useEffect(() => {
    listCategories().then(setCats).catch(setCatsErr)
  }, [])

  // Chờ 300ms sau phím cuối rồi mới gọi API: gõ "áo thun" mà bắn 7 request thì
  // 6 cái đầu vừa thừa vừa có thể về sau cái cuối và ghi đè kết quả đúng.
  useEffect(() => {
    const t = setTimeout(() => { setQ(term); setPage(0) }, 300)
    return () => clearTimeout(t)
  }, [term])

  useEffect(() => {
    let live = true
    Promise.all([
      listProducts({ categoryId, q, offset: page * PAGE, limit: PAGE }),
      countProducts({ categoryId, q }),
    ])
      // Bộ lọc có thể đã đổi trong lúc request đang bay; `live` chặn kết quả
      // cũ ghi đè kết quả mới.
      .then(([ps, n]) => live && setRes({ key, items: ps, total: n, err: null }))
      .catch((e) => live && setRes({ key, items: [], total: 0, err: e }))
    return () => { live = false }
  }, [categoryId, q, page, key])

  const { items, total } = res
  const err = res.err ?? catsErr
  const pages = Math.ceil(total / PAGE)
  const activeCat = cats.find((c) => c.id === categoryId)

  return (
    <>
      <div className="filters">
        <input
          type="search"
          value={term}
          onChange={(e) => setTerm(e.target.value)}
          placeholder="Tìm theo tên sản phẩm"
          aria-label="Tìm theo tên sản phẩm"
        />
        <CategoryPicker
          categories={cats}
          value={categoryId}
          onChange={(id) => { setCategoryId(id); setPage(0) }}
        />
      </div>

      <div className="result-bar">
        <p className="muted">
          <span className="mono">{total.toLocaleString('vi-VN')}</span> sản phẩm
        </p>
        {activeCat && (
          <button type="button" className="chip" onClick={() => { setCategoryId(''); setPage(0) }}>
            {activeCat.name} <span aria-hidden="true">×</span>
            <span className="sr-only">— bỏ lọc danh mục</span>
          </button>
        )}
        {q && (
          <button type="button" className="chip" onClick={() => setTerm('')}>
            «{q}» <span aria-hidden="true">×</span>
            <span className="sr-only">— xoá từ khoá</span>
          </button>
        )}
      </div>

      {err && (
        <p className="err">
          Không tải được danh sách: {String(err.message ?? err)}{' '}
          <button type="button" className="link" onClick={() => setNonce(nonce + 1)}>Thử lại</button>
        </p>
      )}

      {!err && !loading && items.length === 0 && (
        <p className="empty">
          Không có sản phẩm nào khớp bộ lọc hiện tại. Thử từ khoá khác, hoặc bỏ lọc danh mục.
        </p>
      )}

      {/* Giữ lưới cũ ở độ mờ thấp khi đang tải trang mới, thay vì thay bằng
          khung xương — không bị giật layout mỗi lần lật trang. */}
      <div className={loading ? 'grid loading' : 'grid'}>
        {items.map((p) => (
          <ProductCard key={p.id} product={p} onOpen={onOpen} onAdd={onAdd} />
        ))}
      </div>

      {pages > 1 && (
        <nav className="pager" aria-label="Phân trang">
          <button type="button" disabled={page === 0} onClick={() => setPage(page - 1)}>Trước</button>
          <span className="mono">{page + 1} / {pages}</span>
          <button type="button" disabled={page + 1 >= pages} onClick={() => setPage(page + 1)}>Sau</button>
        </nav>
      )}
    </>
  )
}
