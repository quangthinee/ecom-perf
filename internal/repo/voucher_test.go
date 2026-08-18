package repo_test

import (
	"context"
	"errors"
	"testing"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// TestVoucherCreateDonDepKhiInsertManySlotThatBaiGiuaChung ép InsertMany của
// slot vỡ ra giữa batch (sau khi đã ghi thành công một phần) bằng một index
// unique tạm thời trên slotIndex — không scope theo voucherId, chỉ tồn tại
// trong phạm vi test này, KHÔNG phải ràng buộc thật của hệ thống. Mục tiêu là
// tái hiện đúng kịch bản mà finding của review mô tả: InsertMany mặc định có
// thứ tự (ordered) và không atomic, nên khi lỗi xảy ra có thể đã có vài slot
// được ghi thành công trước đó — Create phải dọn sạch CẢ những slot đó (theo
// voucherId), không chỉ xoá voucher.
func TestVoucherCreateDonDepKhiInsertManySlotThatBaiGiuaChung(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	if err := s.EnsureBaseIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := s.VoucherSlots().Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "slotIndex", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		t.Fatal(err)
	}

	// "Chiếm trước" slotIndex=2 bằng một slot ngoại lai (voucherId khác), để
	// InsertMany của voucher thử nghiệm ghi thành công slotIndex 0 và 1 rồi mới
	// vỡ ở slotIndex 2 — đúng kịch bản ghi thành công một phần.
	foreignVoucherID := bson.NewObjectID()
	if _, err := s.VoucherSlots().InsertOne(ctx, domain.VoucherSlot{
		ID: bson.NewObjectID(), VoucherID: foreignVoucherID, SlotIndex: 2,
	}); err != nil {
		t.Fatal(err)
	}

	v := repo.NewVoucher(s)
	if _, err := v.Create(ctx, "FAILCASE", 10, 5); err == nil {
		t.Fatal("muốn lỗi khi InsertMany slot thất bại giữa chừng")
	}

	var vc domain.Voucher
	err := s.Vouchers().FindOne(ctx, bson.M{"code": "FAILCASE"}).Decode(&vc)
	if !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("voucher mồ côi vẫn còn trong DB: err = %v", err)
	}

	n, err := s.VoucherSlots().CountDocuments(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("voucher_slots còn %d document, muốn 1 (chỉ slot ngoại lai) — slot mồ côi chưa được dọn", n)
	}
}
