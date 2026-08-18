package httptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/quangthine/ecom-perf/internal/domain"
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
				writeErr(w, http.StatusUnauthorized, "token không hợp lệ")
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
		writeErr(w, http.StatusUnauthorized, "email không tồn tại")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}
