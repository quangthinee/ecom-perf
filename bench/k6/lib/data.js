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

// Mỗi VU bốc MỘT token lúc khởi tạo và dùng lại cho mọi iteration của nó.
// Với 1000 VU x 20 iteration, đây chính là "1000 CCR / 20k request" của đề:
// 1000 người dùng đồng thời, mỗi người gửi khoảng 20 request. Đó cũng là lý do
// session cache tồn tại — một user gửi nhiều request, không phải mỗi request
// một user. Dùng uniqueToken() ở đây sẽ khiến cache miss 100% và đo ngược.
export function perVuToken() {
  return tokens[(exec.vu.idInTest - 1) % tokens.length]
}
