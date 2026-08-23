import http from 'k6/http'
import { check } from 'k6'
import { topicOptions } from './lib/options.js'
import { uniqueToken } from './lib/data.js'

// Chủ đề #5: 500 CCR / 20k request, mỗi iteration là MỘT USER KHÁC NHAU.
// Nếu dùng lại token thì unique index user_vouchers sẽ chặn từ sớm và
// hiện tượng oversell của chế độ Cơ bản không bao giờ lộ ra.
export const options = topicOptions({ vus: 500, iterations: 20000, openRate: 7000 })

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.post(
    `${BASE}/api/wallet/vouchers`,
    JSON.stringify({ code: 'DEALHOT90' }),
    {
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${uniqueToken()}`,
      },
      tags: { topic: '05-voucher' },
    },
  )

  // 201 nhận được, 410 hết suất, 409 đã nhận rồi — cả ba đều là hành vi đúng.
  // Chỉ 5xx mới là hỏng.
  check(res, {
    'không lỗi server': (r) => r.status < 500,
    'status hợp lệ': (r) => [201, 409, 410].includes(r.status),
  })
}
