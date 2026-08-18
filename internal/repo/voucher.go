package repo

import (
	"context"
	"errors"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var ErrDuplicate = errors.New("duplicate")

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
// Trả false nếu không còn slot nào. Đây là lõi của chế độ Cải tiến.
func (v *Voucher) ClaimSlot(ctx context.Context, voucherID, userID bson.ObjectID) (bool, error) {
	now := time.Now().UTC()
	err := v.s.VoucherSlots().FindOneAndUpdate(ctx,
		bson.M{"voucherId": voucherID, "userId": nil},
		bson.M{"$set": bson.M{"userId": userID, "claimedAt": now}},
		options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "slotIndex", Value: 1}}).
			SetReturnDocument(options.After),
	).Err()

	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ReleaseSlot trả slot về trạng thái trống. Dùng khi ghi user_vouchers thất bại
// vì user đã claim trước đó — không được để slot bị nuốt mất.
func (v *Voucher) ReleaseSlot(ctx context.Context, voucherID, userID bson.ObjectID) error {
	_, err := v.s.VoucherSlots().UpdateOne(ctx,
		bson.M{"voucherId": voucherID, "userId": userID},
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
