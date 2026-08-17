package httptransport

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Deps gom mọi phụ thuộc của tầng HTTP. Các task sau bổ sung field vào đây.
type Deps struct{}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	return r
}
