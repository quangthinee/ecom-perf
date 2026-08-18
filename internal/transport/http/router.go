package httptransport

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/quangthine/ecom-perf/internal/service"
)

// Deps gom mọi phụ thuộc của tầng HTTP. Các task sau bổ sung field vào đây.
type Deps struct {
	Catalog *service.Catalog
	Auth    *service.Auth
	Order   *service.Order
	Voucher *service.Voucher
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Route("/api", func(api chi.Router) {
		api.Use(OptionalAuth(d.Auth))

		if d.Auth != nil {
			api.Post("/auth/login", d.handleLogin)
		}
		if d.Catalog != nil {
			api.Get("/categories", d.handleCategories)
			api.Get("/products", d.handleProducts)
		}
		if d.Order != nil {
			api.Post("/cart", d.handleCreateCart)
			api.Post("/cart/{cartID}/items", d.handleAddItem)
			api.Post("/orders", d.handlePlaceOrder)
		}
		if d.Voucher != nil {
			api.Post("/wallet/vouchers", d.handleClaimVoucher)
		}
	})

	return r
}
