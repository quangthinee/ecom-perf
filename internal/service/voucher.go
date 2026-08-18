package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrSoldOut        = errors.New("voucher đã hết")
	ErrAlreadyClaimed = errors.New("user đã nhận voucher này")
)

type Voucher struct {
	repo *repo.Voucher
	mode string
}

func NewVoucher(r *repo.Voucher, mode string) *Voucher {
	return &Voucher{repo: r, mode: mode}
}

func (v *Voucher) Claim(ctx context.Context, code string, userID bson.ObjectID) error {
	vc, err := v.repo.ByCode(ctx, code)
	if err != nil {
		return err
	}
	switch v.mode {
	case config.VoucherSlot:
		return v.claimSlot(ctx, vc.ID, userID)
	default:
		return v.claimBasic(ctx, vc, userID)
	}
}

// claimBasic là chế độ Cơ bản của chủ đề #5.
//
// Giữa bước đọc availableCount (đã xảy ra ở ByCode) và bước $inc bên dưới có
// một khoảng trống. Ở mức đồng thời cao, nhiều goroutine cùng đọc được giá trị
// "> 0" rồi cùng trừ, nên tổng số voucher phát ra VƯỢT hạn mức. Đây là hành vi
// cố ý để so sánh với chế độ slot, không phải lỗi cần vá.
func (v *Voucher) claimBasic(ctx context.Context, vc *domain.Voucher, userID bson.ObjectID) error {
	if vc.AvailableCount <= 0 {
		return ErrSoldOut
	}
	if err := v.repo.DecrementAvailable(ctx, vc.ID); err != nil {
		return fmt.Errorf("trừ available: %w", err)
	}
	if err := v.repo.RecordClaim(ctx, userID, vc.ID); err != nil {
		if errors.Is(err, repo.ErrDuplicate) {
			return ErrAlreadyClaimed
		}
		return err
	}
	return nil
}

func (v *Voucher) claimSlot(ctx context.Context, voucherID, userID bson.ObjectID) error {
	return errors.New("chưa cài đặt — xem Task 12")
}
