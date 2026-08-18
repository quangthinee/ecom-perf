// Executor dùng chung cho MỌI chủ đề. Cùng một định nghĩa tải và cùng một cách
// tính p95 là điều kiện để các con số so sánh được với nhau — đặc biệt ở chủ
// đề #2, nơi HTTP và gRPC phải chịu đúng cùng một hình dạng tải.
export function sharedIterations(vus, iterations) {
  return {
    discardResponseBodies: false,
    scenarios: {
      main: {
        executor: 'shared-iterations',
        vus,
        iterations,
        maxDuration: '15m',
      },
    },
  }
}

export const WARMUP = {
  scenarios: {
    warmup: {
      executor: 'constant-vus',
      vus: 100,
      duration: '30s',
    },
  },
}
