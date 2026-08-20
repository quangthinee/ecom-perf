package httptransport

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/quangthine/ecom-perf/internal/service"
)

// Deps gom mọi phụ thuộc của tầng HTTP. Các task sau bổ sung field vào đây.
type Deps struct {
	Catalog       *service.Catalog
	Auth          *service.Auth
	Order         *service.Order
	Voucher       *service.Voucher
	Admin         *service.Admin
	AllowedOrigin string
}

func cors(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(cors(d.AllowedOrigin))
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
			// /products/count phải khai báo trước /products/{id}: chi ưu tiên
			// node tĩnh hơn node tham số, nhưng thứ tự này nói rõ ý đồ cho
			// người đọc thay vì để họ phải tin vào cơ chế định tuyến.
			api.Get("/products/count", d.handleProductsCount)
			api.Get("/products/{id}", d.handleProductByID)
		}
		if d.Order != nil {
			api.Post("/cart", d.handleCreateCart)
			api.Post("/cart/{cartID}/items", d.handleAddItem)
			api.Post("/orders", d.handlePlaceOrder)
		}
		if d.Voucher != nil {
			api.Get("/vouchers/{code}", d.handleVoucherByCode)
			api.Post("/wallet/vouchers", d.handleClaimVoucher)
		}
		if d.Admin != nil {
			api.Route("/admin", func(ad chi.Router) {
				ad.Get("/products", d.handleAdminProducts)
				ad.Get("/categories", d.handleAdminCategories)
				ad.Get("/orders", d.handleAdminOrders)
				ad.Get("/stats", d.handleAdminStats)
				ad.Get("/vouchers", d.handleAdminVouchers)
				ad.Post("/vouchers", d.handleAdminCreateVoucher)
			})
		}
	})

	return r
}
