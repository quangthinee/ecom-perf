import http from 'k6/http'
import { check } from 'k6'
import { pickCategory, uniqueToken } from './lib/data.js'

export const options = {
  scenarios: { smoke: { executor: 'shared-iterations', vus: 5, iterations: 20 } },
  // run-all.sh dùng script này làm cổng môi trường trước khi bắt đầu chuỗi
  // 30 lần chạy. Không có threshold, k6 chỉ thoát khác 0 khi lỗi PARSE
  // script — API chết, seed hỏng, hay token sai vẫn cho exit 0 và checks
  // fail âm thầm, đúng lỗ hổng mà guard "checks" trong run.sh tồn tại để
  // sửa. Đặt threshold ở đây để cổng này thật sự chặn được môi trường hỏng.
  thresholds: { checks: ['rate>0.99'] },
}

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(`${BASE}/api/products?categoryId=${pickCategory()}&limit=20`)
  check(res, {
    'status 200': (r) => r.status === 200,
    'trả về mảng': (r) => Array.isArray(r.json()),
  })

  const authed = http.get(`${BASE}/api/products?limit=5`, {
    headers: { Authorization: `Bearer ${uniqueToken()}` },
  })
  check(authed, { 'auth status 200': (r) => r.status === 200 })
}
