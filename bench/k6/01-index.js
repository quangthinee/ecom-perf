import http from 'k6/http'
import { check } from 'k6'
import { topicOptions } from './lib/options.js'
import { pickCategory } from './lib/data.js'

// Chủ đề #1: 1000 CCR / 20k request, lấy danh sách sản phẩm theo danh mục.
// KHÔNG gửi Authorization — auth là biến của chủ đề #3, phải loại khỏi đây.
export const options = topicOptions({ vus: 1000, iterations: 20000, openRate: 1500 })

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=20`,
    { tags: { topic: '01-index' } },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
