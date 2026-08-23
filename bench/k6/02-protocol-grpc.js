import grpc from 'k6/net/grpc'
import { check } from 'k6'
import { topicOptions } from './lib/options.js'

// Chủ đề #2 nhánh gRPC: cùng 500 CCR / 20k iterations, cùng limit=1000.
export const options = topicOptions({ vus: 500, iterations: 20000, openRate: 400 })

const ADDR = __ENV.GRPC_ADDR || 'localhost:19090'

const client = new grpc.Client()
client.load(['../../proto'], 'catalog.proto')

export default function () {
  // Mỗi VU mở connection ở iteration đầu rồi tái sử dụng — tương ứng với
  // keep-alive của HTTP, nếu không sẽ tính nhầm chi phí bắt tay vào gRPC.
  if (__ITER === 0) {
    client.connect(ADDR, { plaintext: true })
  }

  const res = client.invoke('catalog.Catalog/ListProducts', { limit: 1000 })
  check(res, {
    'status OK': (r) => r.status === grpc.StatusOK,
    'đủ 1000 phần tử': (r) => r.message.items.length === 1000,
  })
}
