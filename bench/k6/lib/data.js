import { SharedArray } from 'k6/data'
import exec from 'k6/execution'

// SharedArray nạp một lần cho toàn bộ VU thay vì mỗi VU một bản sao —
// với 20k token thì đây là khác biệt giữa vài MB và vài GB RAM.
export const categoryIds = new SharedArray('categoryIds', () =>
  JSON.parse(open('../../data/categories.json')),
)

export const tokens = new SharedArray('tokens', () =>
  JSON.parse(open('../../data/tokens.json')),
)

export function pickCategory() {
  return categoryIds[Math.floor(Math.random() * categoryIds.length)]
}

// Mỗi iteration trong toàn bộ lần chạy nhận một token KHÁC NHAU.
// iterationInTest là bộ đếm toàn cục, không phải theo VU, nên không đụng nhau.
export function uniqueToken() {
  return tokens[exec.scenario.iterationInTest % tokens.length]
}
