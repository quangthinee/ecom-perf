import http from 'k6/http'
import { check } from 'k6'
import { sharedIterations } from './lib/options.js'
import { pickCategory, uniqueToken } from './lib/data.js'

// Chủ đề #4: offset/limit CỐ ĐỊNH (0/100) đúng như ví dụ trong đề
// "offset=0;limit=100", chỉ danh mục thay đổi. Không gian key vì vậy chỉ
// bằng số danh mục — điểm này phải được nêu rõ trong report.
export const options = sharedIterations(1000, 20000)

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=100`,
    {
      headers: { Authorization: `Bearer ${uniqueToken()}` },
      tags: { topic: '04-query-cache' },
    },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
