import { useEffect, useState } from 'react'

// Điều hướng bằng hash chứ không bằng state trong bộ nhớ. Lý do là nút Back của
// trình duyệt: với state, bấm Back ở trang chi tiết sẽ rời khỏi hẳn trang web
// thay vì quay lại danh sách. Hash cũng làm mỗi màn có URL riêng để chia sẻ và
// để chụp lại khi kiểm tra.
export function parseHash(hash) {
  const path = hash.replace(/^#/, '') || '/'
  const detail = path.match(/^\/p\/([0-9a-f]{24})$/i)
  if (detail) return { name: 'product', id: detail[1] }
  if (path === '/checkout') return { name: 'checkout' }
  if (path === '/done') return { name: 'done' }
  return { name: 'catalog' }
}

export function useHashRoute() {
  const [route, setRoute] = useState(() => parseHash(location.hash))

  useEffect(() => {
    const onChange = () => setRoute(parseHash(location.hash))
    window.addEventListener('hashchange', onChange)
    return () => window.removeEventListener('hashchange', onChange)
  }, [])

  return route
}

export const go = (path) => { location.hash = path }
