import { useEffect, useState } from 'react'
import { listCategories } from '../api'

export default function Categories() {
  const [cats, setCats] = useState([])
  const [err, setErr] = useState(null)

  function load() {
    setErr(null)
    listCategories().then(setCats).catch(setErr)
  }

  useEffect(load, [])

  return (
    <section>
      {err && (
        <p className="err">
          Lỗi: {String(err.message ?? err)}{' '}
          <button type="button" className="retry" onClick={load}>Thử lại</button>
        </p>
      )}
      <table>
        <thead><tr><th>Tên</th><th>Slug</th></tr></thead>
        <tbody>
          {cats.map((c) => <tr key={c.id}><td>{c.name}</td><td>{c.slug}</td></tr>)}
        </tbody>
      </table>
    </section>
  )
}
