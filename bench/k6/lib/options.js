// Executor dùng chung cho MỌI chủ đề. Cùng một định nghĩa tải và cùng một cách
// tính p95 là điều kiện để các con số so sánh được với nhau — đặc biệt ở chủ
// đề #2, nơi HTTP và gRPC phải chịu đúng cùng một hình dạng tải.
export function sharedIterations(vus, iterations) {
  return {
    discardResponseBodies: false,
    // Spec §6 đòi p50/p95/p99 cho mọi chủ đề — mặc định k6 chỉ xuất
    // avg/min/med/max/p(90)/p(95), không có p(99). Khai báo ở ĐÂY (helper
    // dùng chung) chứ không phải ở từng script: executor dùng chung là điều
    // kiện để năm phép so sánh so được với nhau, và cấu hình percentile
    // thuộc về cùng một chỗ vì cùng một lý do.
    summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(50)', 'p(95)', 'p(99)'],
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
