package httptransport

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"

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

func (d Deps) handleProducts(w http.ResponseWriter, r *http.Request) {
	offset, err := atoiOr(r.URL.Query().Get("offset"), 0)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "offset không đúng định dạng số")
		return
	}
	limit, err := atoiOr(r.URL.Query().Get("limit"), 0)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "limit không đúng định dạng số")
		return
	}
	q := service.ProductQuery{Offset: offset, Limit: limit}
	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		id, err := bson.ObjectIDFromHex(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "categoryId không đúng định dạng ObjectID")
			return
		}
		q.CategoryID = &id
	}

	out, err := d.Catalog.Products(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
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
