package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (d Deps) handleCreateCart(w http.ResponseWriter, r *http.Request) {
	c, err := d.Order.CreateCart(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (d Deps) handleAddItem(w http.ResponseWriter, r *http.Request) {
	cartID, err := bson.ObjectIDFromHex(chi.URLParam(r, "cartID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "cartId không hợp lệ")
		return
	}
	var body struct {
		ProductID string `json:"productId"`
		Qty       int    `json:"qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body không hợp lệ")
		return
	}
	pid, err := bson.ObjectIDFromHex(body.ProductID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "productId không hợp lệ")
		return
	}

	switch err := d.Order.AddItem(r.Context(), cartID, pid, body.Qty); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "không tìm thấy sản phẩm hoặc giỏ hàng")
	case errors.Is(err, service.ErrInvalidQuantity):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (d Deps) handlePlaceOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CartID      string          `json:"cartId"`
		Shipping    domain.Shipping `json:"shipping"`
		VoucherCode string          `json:"voucherCode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body không hợp lệ")
		return
	}
	cartID, err := bson.ObjectIDFromHex(body.CartID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "cartId không hợp lệ")
		return
	}

	ord, err := d.Order.Place(r.Context(), service.PlaceRequest{
		CartID: cartID, Shipping: body.Shipping, VoucherCode: body.VoucherCode,
	})
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, ord)
	case errors.Is(err, service.ErrEmptyCart), errors.Is(err, service.ErrInvalidShipping),
		errors.Is(err, service.ErrVoucherNotFound):
		writeErr(w, http.StatusBadRequest, err.Error())
	// Hết suất là xung đột trạng thái, không phải lỗi nhập liệu: mã khách gõ
	// đúng, chỉ là người khác vừa lấy mất suất cuối.
	case errors.Is(err, service.ErrVoucherSoldOut):
		writeErr(w, http.StatusConflict, err.Error())
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "không tìm thấy giỏ hàng")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
