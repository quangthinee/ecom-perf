import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'
import { pickCategory, uniqueToken } from './lib/data.js'

// Chủ đề #3: cùng endpoint với chủ đề #1 nhưng CÓ gửi Authorization.
// Chênh lệch đo được chỉ đến từ đường xác thực: 2 query Mongo mỗi request
// (Cơ bản) so với một lần GET Redis (Cải tiến).
export const options = sharedIterations(1000, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=20`,
    {
      headers: { Authorization: `Bearer ${uniqueToken()}` },
      tags: { topic: '03-session-cache' },
    },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
