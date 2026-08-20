import { useEffect, useMemo, useRef, useState } from 'react'

const ALL = { id: '', name: 'Tất cả danh mục' }

// CategoryPicker thay cho <select> gốc. Với 200 danh mục, trình duyệt bung
// danh sách gốc ra kín màn hình và không có cách nào lọc — phải cuộn tay qua
// hàng trăm dòng để tới "Danh mục 137". Dropdown này giới hạn chiều cao, cuộn
// bên trong, và lọc ngay khi gõ.
export default function CategoryPicker({ categories, value, onChange }) {
  const [open, setOpen] = useState(false)
  const [term, setTerm] = useState('')
  const [active, setActive] = useState(0)
  const rootRef = useRef(null)
  const inputRef = useRef(null)
  const listRef = useRef(null)

  const options = useMemo(() => {
    const all = [ALL, ...categories]
    const t = term.trim().toLowerCase()
    return t ? all.filter((o) => o.name.toLowerCase().includes(t)) : all
  }, [categories, term])

  const label = categories.find((c) => c.id === value)?.name ?? ALL.name

  // Bấm ra ngoài thì đóng. Dùng pointerdown chứ không phải click: click chỉ bắn
  // sau khi thả chuột, nên kéo chọn chữ trong ô lọc rồi thả ra ngoài sẽ đóng
  // mất dropdown giữa chừng.
  useEffect(() => {
    if (!open) return
    const onDown = (e) => {
      if (!rootRef.current?.contains(e.target)) setOpen(false)
    }
    document.addEventListener('pointerdown', onDown)
    return () => document.removeEventListener('pointerdown', onDown)
  }, [open])

  useEffect(() => {
    if (open) inputRef.current?.focus()
  }, [open])

  // Giữ dòng đang chọn bằng bàn phím luôn nằm trong tầm nhìn của khung cuộn.
  useEffect(() => {
    listRef.current?.children[active]?.scrollIntoView({ block: 'nearest' })
  }, [active])

  function choose(option) {
    onChange(option.id)
    setOpen(false)
    setTerm('')
    setActive(0)
  }

  function onKeyDown(e) {
    if (e.key === 'Escape') {
      setOpen(false)
    } else if (e.key === 'ArrowDown') {
      e.preventDefault()
      setActive((i) => Math.min(i + 1, options.length - 1))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setActive((i) => Math.max(i - 1, 0))
    } else if (e.key === 'Enter' && options[active]) {
      e.preventDefault()
      choose(options[active])
    }
  }

  return (
    <div className="picker" ref={rootRef} onKeyDown={onKeyDown}>
      <button
        type="button"
        className="picker-btn"
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <span className={value ? undefined : 'muted'}>{label}</span>
        <span aria-hidden="true" className="caret">▾</span>
      </button>

      {open && (
        <div className="picker-pop">
          <input
            ref={inputRef}
            type="text"
            value={term}
            onChange={(e) => { setTerm(e.target.value); setActive(0) }}
            placeholder="Lọc danh mục"
            aria-label="Lọc danh mục"
          />
          {options.length === 0 ? (
            <p className="picker-empty">Không có danh mục nào khớp.</p>
          ) : (
            <ul className="picker-list" role="listbox" ref={listRef}>
              {options.map((o, i) => (
                <li
                  key={o.id || 'all'}
                  role="option"
                  aria-selected={o.id === value}
                  className={i === active ? 'active' : undefined}
                  onMouseEnter={() => setActive(i)}
                  onClick={() => choose(o)}
                >
                  {o.name}
                  {o.id === value && <span aria-hidden="true">✓</span>}
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  )
}
