import http from 'k6/http'
import { check } from 'k6'
import { topicOptions } from './lib/options.js'
import { pickCategory, perVuToken } from './lib/data.js'

// Chủ đề #4: offset/limit CỐ ĐỊNH (0/100) đúng như ví dụ trong đề
// "offset=0;limit=100", chỉ danh mục thay đổi. Không gian key vì vậy chỉ
// bằng số danh mục — điểm này phải được nêu rõ trong report.
// Session cache BẬT ở cả hai nhánh của chủ đề này (biến duy nhất là query
// cache), nên dùng perVuToken() như #3: uniqueToken() sẽ làm đường xác
// thực miss 100% ở cả hai nhánh, thêm nhiễu không cần thiết vào phép so
// sánh mà không đổi biến đang đo.
export const options = topicOptions({ vus: 1000, iterations: 20000, openRate: 5000 })

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=100`,
    {
      headers: { Authorization: `Bearer ${perVuToken()}` },
      tags: { topic: '04-query-cache' },
    },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
