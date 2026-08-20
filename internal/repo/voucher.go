package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var (
	ErrDuplicate = errors.New("duplicate")
	// ErrSoldOut tách riêng khỏi ErrNotFound: "mã không tồn tại" và "mã đã hết
	// suất" cần hai câu thông báo khác nhau cho người mua.
	ErrSoldOut = errors.New("voucher đã hết suất")
)

type Voucher struct{ s *Store }

func NewVoucher(s *Store) *Voucher { return &Voucher{s: s} }

func (v *Voucher) ByCode(ctx context.Context, code string) (*domain.Voucher, error) {
	var out domain.Voucher
	err := v.s.Vouchers().FindOne(ctx, bson.M{"code": code}).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DecrementAvailable trừ 1 KHÔNG kèm điều kiện. Đây chính là nửa sau của
// race condition ở chế độ Cơ bản: việc kiểm tra "> 0" nằm ở tầng service,
// tách rời khỏi thao tác ghi này.
func (v *Voucher) DecrementAvailable(ctx context.Context, id bson.ObjectID) error {
	_, err := v.s.Vouchers().UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$inc": bson.M{"availableCount": -1}})
	return err
}

// ClaimSlot chiếm một slot trống bằng một thao tác atomic ở mức document.
// Trả về false nếu không còn slot nào — kèm bson.ObjectID rỗng, gọi phía trên
// phải kiểm tra cờ bool trước khi dùng slotID.
//
// Trả về đúng _id của slot vừa chiếm (không chỉ true/false) là bắt buộc: nếu
// một user gọi claim hai lần liên tiếp (double-click, retry), lần gọi thứ hai
// sẽ chiếm một slot KHÁC (voucherId+userId:nil vẫn khớp nhiều document cho tới
// khi mỗi lần $set userId xong). Nếu ReleaseSlot chỉ biết lọc theo
// {voucherId, userId} như trước, cả hai slot đều khớp bộ lọc đó và có thể trả
// nhầm slot — làm hỏng liên kết slot-claim dù tổng số claim vẫn đúng. Trả về
// _id ở đây để ReleaseSlot chỉ có thể nhả đúng slot mà lần gọi này vừa chiếm.
func (v *Voucher) ClaimSlot(ctx context.Context, voucherID, userID bson.ObjectID) (bson.ObjectID, bool, error) {
	now := time.Now().UTC()
	var slot domain.VoucherSlot
	err := v.s.VoucherSlots().FindOneAndUpdate(ctx,
		bson.M{"voucherId": voucherID, "userId": nil},
		bson.M{"$set": bson.M{"userId": userID, "claimedAt": now}},
		options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "slotIndex", Value: 1}}).
			SetReturnDocument(options.After),
	).Decode(&slot)

	if errors.Is(err, mongo.ErrNoDocuments) {
		return bson.ObjectID{}, false, nil
	}
	if err != nil {
		return bson.ObjectID{}, false, err
	}
	return slot.ID, true, nil
}

// ReleaseSlot trả đúng một slot (theo _id) về trạng thái trống. Dùng khi ghi
// user_vouchers thất bại vì user đã claim trước đó — không được để slot bị
// nuốt mất. Lọc theo _id (thay vì {voucherId, userId}) là bắt buộc: nếu một
// user đang giữ hai slot khác nhau cùng lúc (do double-claim), lọc theo
// {voucherId, userId} sẽ khớp CẢ HAI và có thể nhả nhầm slot đang hợp lệ thay
// vì slot vừa chiếm hụt. Lọc theo _id đảm bảo chỉ đúng slot mà ClaimSlot vừa
// trả về bị nhả ra.
func (v *Voucher) ReleaseSlot(ctx context.Context, slotID bson.ObjectID) error {
	_, err := v.s.VoucherSlots().UpdateOne(ctx,
		bson.M{"_id": slotID},
		bson.M{"$set": bson.M{"userId": nil, "claimedAt": nil}})
	return err
}

func (v *Voucher) RecordClaim(ctx context.Context, userID, voucherID bson.ObjectID) error {
	_, err := v.s.UserVouchers().InsertOne(ctx, domain.UserVoucher{
		ID: bson.NewObjectID(), UserID: userID, VoucherID: voucherID,
		ClaimedAt: time.Now().UTC(),
	})
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	return err
}

func (v *Voucher) CountClaims(ctx context.Context, voucherID bson.ObjectID) (int64, error) {
	return v.s.UserVouchers().CountDocuments(ctx, bson.M{"voucherId": voucherID})
}

// Create tạo voucher kèm đúng `quantity` slot trống. Slot phải có sẵn ngay từ
// lúc tạo, vì chế độ Cải tiến của chủ đề #5 dựa hoàn toàn vào chúng.
func (v *Voucher) Create(ctx context.Context, code string, percent, quantity int) (*domain.Voucher, error) {
	vc := domain.Voucher{
		ID: bson.NewObjectID(), Code: code,
		DiscountPercent: percent, AvailableCount: quantity,
	}
	if _, err := v.s.Vouchers().InsertOne(ctx, vc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, ErrDuplicate
		}
		return nil, err
	}

	slots := make([]any, quantity)
	for i := range slots {
		slots[i] = domain.VoucherSlot{
			ID: bson.NewObjectID(), VoucherID: vc.ID, SlotIndex: i,
		}
	}
	if _, err := v.s.VoucherSlots().InsertMany(ctx, slots); err != nil {
		// Không để lại voucher không có slot — dọn cả voucher lẫn slot rồi báo
		// lỗi. InsertMany mặc định có thứ tự (ordered) và không atomic giữa các
		// document, nên khi lỗi xảy ra giữa chừng có thể đã có N/quantity slot
		// được ghi thành công — phải xoá theo voucherId để quét sạch số đó,
		// không chỉ xoá voucher.
		_, slotErr := v.s.VoucherSlots().DeleteMany(ctx, bson.M{"voucherId": vc.ID})
		_, voucherErr := v.s.Vouchers().DeleteOne(ctx, bson.M{"_id": vc.ID})
		// Lỗi InsertMany vẫn là lỗi chính trả về cho gọi phía trên; nếu việc dọn
		// dẹp cũng lỗi, bọc thêm vào để không bị nuốt mất — nếu không, voucher
		// và/hoặc slot mồ côi có thể còn sót lại trong DB mà không ai biết.
		if slotErr != nil {
			err = fmt.Errorf("%w (dọn slot cũng lỗi: %v)", err, slotErr)
		}
		if voucherErr != nil {
			err = fmt.Errorf("%w (dọn voucher cũng lỗi: %v)", err, voucherErr)
		}
		return nil, err
	}
	return &vc, nil
}

// Redeem tiêu một suất của voucher khi khách đặt hàng.
//
// Điều kiện availableCount > 0 nằm NGAY TRONG filter của update, nên việc kiểm
// tra và việc trừ là một thao tác atomic duy nhất ở mức document — không có
// khe hở nào giữa đọc và ghi để hai request cùng lọt qua. Đây đúng là cách làm
// của chế độ "Cải tiến" ở chủ đề #5; viết theo kiểu Cơ bản (đọc rồi $inc) thì
// chỗ này cũng oversell y hệt.
//
// Lưu ý: đây là đường ghi THỨ HAI vào availableCount, tách hẳn khỏi luồng nhận
// mã (Claim) mà chủ đề #5 đo. Script bench không đặt hàng nên không đụng vào
// đây; xem README mục Voucher.
func (v *Voucher) Redeem(ctx context.Context, code string) (*domain.Voucher, error) {
	var out domain.Voucher
	err := v.s.Vouchers().FindOneAndUpdate(ctx,
		bson.M{"code": code, "availableCount": bson.M{"$gt": 0}},
		bson.M{"$inc": bson.M{"availableCount": -1}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&out)

	if errors.Is(err, mongo.ErrNoDocuments) {
		// Filter trượt vì một trong hai lý do: không có mã đó, hoặc có nhưng đã
		// hết suất. Tra lại theo code để trả về đúng lỗi.
		if _, byCodeErr := v.ByCode(ctx, code); byCodeErr != nil {
			return nil, byCodeErr
		}
		return nil, ErrSoldOut
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ReleaseVoucher trả lại một suất đã tiêu. Dùng khi đã Redeem xong nhưng bước
// ghi đơn hàng thất bại — nếu không trả lại, hạn mức hụt đi một suất mà không
// có đơn nào tương ứng. Cùng ý đồ với ReleaseSlot ở luồng nhận mã.
func (v *Voucher) ReleaseVoucher(ctx context.Context, code string) error {
	_, err := v.s.Vouchers().UpdateOne(ctx,
		bson.M{"code": code},
		bson.M{"$inc": bson.M{"availableCount": 1}})
	return err
}
