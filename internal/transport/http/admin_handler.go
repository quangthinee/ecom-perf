package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (d Deps) handleAdminProducts(w http.ResponseWriter, r *http.Request) {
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

	items, total, err := d.Admin.Products(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (d Deps) handleAdminCategories(w http.ResponseWriter, r *http.Request) {
	out, err := d.Admin.Categories(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d Deps) handleAdminOrders(w http.ResponseWriter, r *http.Request) {
	limit, err := atoiOr(r.URL.Query().Get("limit"), 0)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "limit không đúng định dạng số")
		return
	}
	out, err := d.Admin.Orders(r.Context(), limit)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d Deps) handleAdminCreateVoucher(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code     string `json:"code"`
		Percent  int    `json:"percent"`
		Quantity int    `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body không hợp lệ")
		return
	}

	v, err := d.Admin.CreateVoucher(r.Context(), body.Code, body.Percent, body.Quantity)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, v)
	case errors.Is(err, service.ErrInvalidVoucher):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, repo.ErrDuplicate):
		writeErr(w, http.StatusConflict, "mã giảm giá đã tồn tại")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (d Deps) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	out, err := d.Admin.Stats(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
