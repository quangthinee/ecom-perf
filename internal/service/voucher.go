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
	case config.VoucherBasic:
		return v.claimBasic(ctx, vc, userID)
	case config.VoucherSlot:
		return v.claimSlot(ctx, vc.ID, userID)
	default:
		// config.Load() đã chặn giá trị không hợp lệ nên nhánh này không thể
		// tới được trong vận hành bình thường. Nhưng nếu một mode string sai
		// lọt tới đây, phải trả lỗi rõ ràng — KHÔNG được rơi vào claimBasic,
		// vì đó là arm cố tình có race để đối chứng: chạy nhầm sang nó sẽ
		// khiến báo cáo gán nhầm hiện tượng oversell cho arm "Cải tiến".
		return fmt.Errorf("chế độ voucher %q không hợp lệ", v.mode)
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
	// Nếu RecordClaim thất bại vì trùng (user đã claim rồi) thì availableCount
	// ở trên đã bị trừ cho một lượt claim không hề được ghi nhận — availableCount
	// rò rỉ mất 1 mà không có gì bù lại. Đây KHÔNG làm sai con số chính của
	// benchmark (CountClaims đọc user_vouchers, chỉ chứa các claim thực sự thành
	// công), nhưng nghĩa là không thể coi availableCount là tín hiệu phụ đáng
	// tin cậy. Đây là một phần của sự "ngây thơ" cố ý ở bản Cơ bản, không phải
	// một lỗi khác cần vá — không thêm rollback hay retry ở đây.
	if err := v.repo.RecordClaim(ctx, userID, vc.ID); err != nil {
		if errors.Is(err, repo.ErrDuplicate) {
			return ErrAlreadyClaimed
		}
		return err
	}
	return nil
}

// claimSlot là chế độ Cải tiến của chủ đề #5.
//
// FindOneAndUpdate trên một slot còn trống là atomic ở mức document, nên số
// lần thành công không bao giờ vượt quá số slot đã tạo sẵn — bất kể mức đồng
// thời. Nếu ghi user_vouchers thất bại vì user đã nhận rồi, slot được trả về
// trạng thái trống để hạn mức không bị hụt.
//
// slotID lấy từ ClaimSlot được truyền thẳng vào ReleaseSlot: nhả đúng slot
// vừa chiếm theo _id, không phải theo {voucherId, userId}. Nếu user gọi claim
// hai lần liên tiếp, mỗi lần chiếm một slot khác nhau — lọc theo _id đảm bảo
// lần gọi thứ hai chỉ nhả đúng slot của chính nó, không đụng tới slot hợp lệ
// mà lần gọi thứ nhất đang giữ.
func (v *Voucher) claimSlot(ctx context.Context, voucherID, userID bson.ObjectID) error {
	slotID, claimed, err := v.repo.ClaimSlot(ctx, voucherID, userID)
	if err != nil {
		return fmt.Errorf("chiếm slot: %w", err)
	}
	if !claimed {
		return ErrSoldOut
	}

	if err := v.repo.RecordClaim(ctx, userID, voucherID); err != nil {
		if releaseErr := v.repo.ReleaseSlot(ctx, slotID); releaseErr != nil {
			return fmt.Errorf("ghi claim lỗi (%v) và trả slot cũng lỗi: %w", err, releaseErr)
		}
		if errors.Is(err, repo.ErrDuplicate) {
			return ErrAlreadyClaimed
		}
		return err
	}
	return nil
}

// ByCode tra cứu CHỈ ĐỌC, không tiêu suất nào. Trang thanh toán dùng nó để hiện
// mức giảm trước khi khách bấm đặt hàng — nếu phải Redeem mới biết giảm bao
// nhiêu thì chỉ xem thôi cũng đã đốt mất một suất.
func (v *Voucher) ByCode(ctx context.Context, code string) (*domain.Voucher, error) {
	return v.repo.ByCode(ctx, code)
}
