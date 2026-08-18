package httptransport

import (
	"encoding/json"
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

func writeErr(w http.ResponseWriter, status int, msg string) {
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
	q := service.ProductQuery{
		Offset: atoiOr(r.URL.Query().Get("offset"), 0),
		Limit:  atoiOr(r.URL.Query().Get("limit"), 0),
	}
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

func atoiOr(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
