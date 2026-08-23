import http from 'k6/http'
import { check } from 'k6'
import { topicOptions } from './lib/options.js'
import { pickCategory, perVuToken } from './lib/data.js'

// Chủ đề #3: cùng endpoint với chủ đề #1 nhưng CÓ gửi Authorization.
// Chênh lệch đo được chỉ đến từ đường xác thực: 2 query Mongo mỗi request
// (Cơ bản) so với một lần GET Redis (Cải tiến). Dùng perVuToken() (mỗi VU
// giữ một token cho toàn bộ vòng đời) chứ KHÔNG dùng uniqueToken(): với
// 1000 VU x 20 iteration, một VU gửi lại request nhiều lần dưới cùng một
// user — đúng điều kiện session cache mới có cơ hội hit. uniqueToken() sẽ
// khiến mọi request là cache-miss và đo ngược tác dụng của cache.
export const options = topicOptions({ vus: 1000, iterations: 20000, openRate: 7000 })

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(
    `${BASE}/api/products?categoryId=${pickCategory()}&offset=0&limit=20`,
    {
      headers: { Authorization: `Bearer ${perVuToken()}` },
      tags: { topic: '03-session-cache' },
    },
  )
  check(res, { 'status 200': (r) => r.status === 200 })
}
