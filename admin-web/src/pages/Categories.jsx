import { useEffect, useState } from 'react'
import { listCategories } from '../api'

export default function Categories() {
  const [cats, setCats] = useState([])
  const [err, setErr] = useState(null)

  useEffect(() => { listCategories().then(setCats).catch(setErr) }, [])
  if (err) return <p className="err">Lỗi: {String(err.message ?? err)}</p>

  return (
    <table>
      <thead><tr><th>Tên</th><th>Slug</th></tr></thead>
      <tbody>
        {cats.map((c) => <tr key={c.id}><td>{c.name}</td><td>{c.slug}</td></tr>)}
      </tbody>
    </table>
  )
}
