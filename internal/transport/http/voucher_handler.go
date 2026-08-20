package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
)

func (d Deps) handleClaimVoucher(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFrom(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, "cần đăng nhập")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code == "" {
		writeErr(w, http.StatusBadRequest, "thiếu code")
		return
	}

	err := d.Voucher.Claim(r.Context(), body.Code, u.ID)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, map[string]string{"status": "claimed"})
	case errors.Is(err, service.ErrSoldOut):
		writeErr(w, http.StatusGone, "voucher đã hết")
	case errors.Is(err, service.ErrAlreadyClaimed):
		writeErr(w, http.StatusConflict, "bạn đã nhận voucher này")
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "mã không tồn tại")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

// handleVoucherByCode cho trang thanh toán xem trước mức giảm. CHỈ ĐỌC — không
// tiêu suất nào, nên khách gõ thử một mã sai cũng không làm hụt hạn mức.
func (d Deps) handleVoucherByCode(w http.ResponseWriter, r *http.Request) {
	vc, err := d.Voucher.ByCode(r.Context(), chi.URLParam(r, "code"))
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{
			"code":            vc.Code,
			"discountPercent": vc.DiscountPercent,
			"availableCount":  vc.AvailableCount,
		})
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "mã giảm giá không tồn tại")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
