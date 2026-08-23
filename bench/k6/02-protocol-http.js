import http from 'k6/http'
import { check } from 'k6'
import { topicOptions } from './lib/options.js'

// Chủ đề #2 nhánh HTTP: 500 CCR / 20k request, limit=1000.
export const options = topicOptions({ vus: 500, iterations: 20000, openRate: 400 })

const BASE = __ENV.BASE_URL || 'http://localhost:18080'

export default function () {
  const res = http.get(`${BASE}/api/products?limit=1000`, {
    tags: { topic: '02-protocol', proto: 'http' },
  })
  check(res, {
    'status 200': (r) => r.status === 200,
    'đủ 1000 phần tử': (r) => r.json().length === 1000,
  })
}
