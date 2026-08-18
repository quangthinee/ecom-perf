package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
)

type ctxKey int

const userKey ctxKey = iota

func UserFrom(ctx context.Context) (*domain.User, bool) {
	u, ok := ctx.Value(userKey).(*domain.User)
	return u, ok
}

// OptionalAuth chỉ chạm DB/cache khi request thực sự gửi Authorization.
// Nhờ vậy chủ đề #1 (bench không token) không bị nhiễu bởi chi phí auth.
func OptionalAuth(a *service.Auth) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := r.Header.Get("Authorization")
			if raw == "" || a == nil {
				next.ServeHTTP(w, r)
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
			u, err := a.UserByToken(r.Context(), token)
			if err != nil {
				// Chỉ "không tìm thấy" (token sai/hết hạn) mới là 401. Mọi lỗi
				// khác (Mongo timeout, lỗi hạ tầng...) phải là 500 — nếu không,
				// một sự cố hạ tầng giữa lúc chạy bench sẽ hiện ra như hàng loạt
				// lỗi xác thực, không có tín hiệu gì cho biết Mongo đang lỗi.
				if errors.Is(err, repo.ErrNotFound) {
					writeErr(w, http.StatusUnauthorized, "token không hợp lệ")
					return
				}
				writeErr(w, http.StatusInternalServerError, err.Error())
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
		})
	}
}

func (d Deps) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" {
		writeErr(w, http.StatusBadRequest, "thiếu email")
		return
	}
	token, err := d.Auth.Login(r.Context(), body.Email)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			writeErr(w, http.StatusUnauthorized, "email không tồn tại")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}
