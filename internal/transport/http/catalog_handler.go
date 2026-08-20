package httptransport

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeErr ghi lỗi cho client. Với lỗi >= 500 (lỗi hạ tầng, không phải lỗi
// người dùng), nó log chi tiết ra server (msg thường là err.Error() gốc, có
// thể chứa văn bản driver Mongo/Redis) và thay body trả về client bằng một
// thông điệp chung chung — driver internals không nên lộ ra ngoài, và người
// vận hành cần grep log thay vì đoán qua status code khi một lần chạy bench
// gặp lỗi hạ tầng.
func writeErr(w http.ResponseWriter, status int, msg string) {
	if status >= http.StatusInternalServerError {
		log.Printf("lỗi server (%d): %s", status, msg)
		msg = "đã xảy ra lỗi phía server, vui lòng thử lại sau"
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func (d Deps) handleCategories(w http.ResponseWriter, r *http.Request) {
	out, err := d.Catalog.Categories(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// parseProductQuery đọc bộ lọc sản phẩm từ query string. Dùng chung cho cả
// route công khai lẫn route admin để hai bên không trôi khỏi nhau — trước đây
// mỗi handler tự parse một bản gần giống nhau.
func parseProductQuery(r *http.Request) (service.ProductQuery, error) {
	offset, err := atoiOr(r.URL.Query().Get("offset"), 0)
	if err != nil {
		return service.ProductQuery{}, errors.New("offset không đúng định dạng số")
	}
	limit, err := atoiOr(r.URL.Query().Get("limit"), 0)
	if err != nil {
		return service.ProductQuery{}, errors.New("limit không đúng định dạng số")
	}
	q := service.ProductQuery{Offset: offset, Limit: limit, Q: r.URL.Query().Get("q")}
	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		id, err := bson.ObjectIDFromHex(raw)
		if err != nil {
			return service.ProductQuery{}, errors.New("categoryId không đúng định dạng ObjectID")
		}
		q.CategoryID = &id
	}
	return q, nil
}

func (d Deps) handleProducts(w http.ResponseWriter, r *http.Request) {
	q, err := parseProductQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	// Trả về mảng trần, KHÔNG bọc thành {items, total}. Chủ đề #2 so sánh
	// bytes received giữa JSON và protobuf trên chính endpoint này; đổi hình
	// dạng payload là làm con số đã công bố trong bench/report.md mất giá trị
	// so sánh. Storefront lấy tổng từ /api/products/count.
	out, err := d.Catalog.Products(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d Deps) handleProductsCount(w http.ResponseWriter, r *http.Request) {
	q, err := parseProductQuery(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	total, err := d.Catalog.CountProducts(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": total})
}

func (d Deps) handleProductByID(w http.ResponseWriter, r *http.Request) {
	id, err := bson.ObjectIDFromHex(chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id không đúng định dạng ObjectID")
		return
	}
	p, err := d.Catalog.ProductByID(r.Context(), id)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, p)
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "không tìm thấy sản phẩm")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

// atoiOr phân tích s thành số nguyên. Chuỗi rỗng/vắng mặt trả về def như cũ,
// nhưng một giá trị không rỗng mà không parse được (vd "1OOO") phải là lỗi —
// im lặng trả về def ở đây từng khiến limit=1OOO âm thầm biến thành limit=20,
// làm sai lệch số liệu bench mà không có tín hiệu gì báo lỗi.
func atoiOr(s string, def int) (int, error) {
	if s == "" {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%q không phải số nguyên hợp lệ", s)
	}
	return n, nil
}
