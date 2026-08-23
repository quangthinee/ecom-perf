// Executor dùng chung cho MỌI chủ đề. Cùng một định nghĩa tải và cùng một cách
// tính p95 là điều kiện để các con số so sánh được với nhau — đặc biệt ở chủ
// đề #2, nơi HTTP và gRPC phải chịu đúng cùng một hình dạng tải.
export const TREND_STATS = ['avg', 'min', 'med', 'max', 'p(50)', 'p(95)', 'p(99)']

export function sharedIterations(vus, iterations) {
  return {
    discardResponseBodies: false,
    // Spec §6 đòi p50/p95/p99 cho mọi chủ đề — mặc định k6 chỉ xuất
    // avg/min/med/max/p(90)/p(95), không có p(99). Khai báo ở ĐÂY (helper
    // dùng chung) chứ không phải ở từng script: executor dùng chung là điều
    // kiện để năm phép so sánh so được với nhau, và cấu hình percentile
    // thuộc về cùng một chỗ vì cùng một lý do.
    summaryTrendStats: TREND_STATS,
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

// ── Hồ sơ đo (A1/A2/A3) ─────────────────────────────────────────────────────
// `sharedIterations` ở trên là hồ sơ 'spec': đúng 20.000 request như đề bài
// yêu cầu, và nó KHÔNG ĐƯỢC thay đổi — mọi con số đã công bố dựa trên nó.
// Ba hồ sơ dưới đây là bổ sung, không phải thay thế, vì chúng trả lời những
// câu mà hồ sơ 'spec' về cấu trúc không trả lời được.

// A1 — cửa sổ đo dài. Vấn đề của hồ sơ 'spec' không phải là số request mà là
// THỜI GIAN: 8/10 cấu hình đo xong trong 2–5 giây (nhánh có index của chủ đề
// #1 chỉ 2,3 s). Trong 2 giây thì QueryTTL 60 s chưa từng có một key nào hết
// hạn, GC của Go chưa chạy đủ vòng, connection pool chưa kịp ổn định — nghĩa
// là ta đang đo trạng thái quá độ chứ không phải trạng thái vận hành.
export function timeBoxed(vus, duration) {
  return {
    discardResponseBodies: false,
    summaryTrendStats: TREND_STATS,
    scenarios: {
      main: { executor: 'constant-vus', vus, duration },
    },
  }
}

// A2 — mô hình MỞ. `shared-iterations` là mô hình ĐÓNG: mỗi VU gửi một request
// rồi ĐỢI trả lời mới gửi tiếp, nên server chậm đi thì tải tự động giảm theo và
// hệ thống không bao giờ bị đẩy quá sức. Hệ quả là hai nhánh của cùng một chủ
// đề chịu hai mức tải KHÁC NHAU (chủ đề #1: 355 rps so với 8.640 rps) — đó là
// hai thí nghiệm khác nhau đặt cạnh nhau, không phải một phép so sánh.
//
// constant-arrival-rate cố định NHỊP ĐẾN: request tới đều đặn bất kể server có
// kịp hay không, hàng đợi được phép dồn lại, và độ trễ phản ánh đúng thứ người
// dùng thật cảm nhận. Nhánh không theo kịp lộ ra ở `dropped_iterations`.
export function openModel({ rate, duration, maxVUs }) {
  return {
    discardResponseBodies: false,
    summaryTrendStats: TREND_STATS,
    scenarios: {
      main: {
        executor: 'constant-arrival-rate',
        rate,
        timeUnit: '1s',
        duration,
        // preAllocatedVUs thấp hơn maxVUs để k6 không giữ sẵn hàng nghìn VU khi
        // hệ thống thừa sức; maxVUs là trần cho phép hàng đợi dồn lại.
        preAllocatedVUs: Math.min(200, maxVUs),
        maxVUs,
      },
    },
  }
}

// Bộ chọn hồ sơ. Không đặt BENCH_PROFILE thì hành vi y hệt trước đây.
export function topicOptions({ vus, iterations, openRate, duration = '60s' }) {
  switch (__ENV.BENCH_PROFILE) {
    case 'long':
      return timeBoxed(vus, __ENV.LONG_DURATION || duration)
    case 'open':
      return openModel({
        rate: Number(__ENV.OPEN_RATE || openRate),
        duration: __ENV.OPEN_DURATION || duration,
        maxVUs: Number(__ENV.OPEN_MAX_VUS || Math.max(vus * 4, 2000)),
      })
    // A3 — một điểm trên đường cong bão hoà. bench/sweep.sh gọi lại nhiều lần
    // với SWEEP_VUS khác nhau để dựng cả đường.
    case 'sweep':
      return timeBoxed(Number(__ENV.SWEEP_VUS), __ENV.SWEEP_DURATION || '30s')
    default:
      return sharedIterations(vus, iterations)
  }
}
