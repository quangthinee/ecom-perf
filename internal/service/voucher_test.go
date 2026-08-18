package service_test

import (
	"context"
	"sync"
	"testing"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/seed"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const slotCount = 50

func voucherFixture(t *testing.T, mode string) (*service.Voucher, *repo.Voucher, bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, seed.Spec{
		Categories: 1, Products: 1, Users: 0, VoucherSlots: slotCount,
	}); err != nil {
		t.Fatal(err)
	}

	vr := repo.NewVoucher(s)
	v, err := vr.ByCode(ctx, seed.VoucherCode)
	if err != nil {
		t.Fatal(err)
	}
	return service.NewVoucher(vr, mode), vr, v.ID
}

// claimConcurrently cho N user khác nhau cùng claim một lúc, trả về số lần thành công.
func claimConcurrently(t *testing.T, sv *service.Voucher, n int) int {
	t.Helper()
	ctx := context.Background()

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0

	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return ok
}

// Bản Cơ bản có race giữa lúc đọc availableCount và lúc $inc.
// Test này khẳng định lỗ hổng đó tồn tại — đây là bằng chứng cho report,
// KHÔNG phải bug cần sửa.
func TestClaimCoBanOversell(t *testing.T) {
	sv, vr, vid := voucherFixture(t, config.VoucherBasic)

	claimConcurrently(t, sv, 1000)

	n, err := vr.CountClaims(context.Background(), vid)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bản Cơ bản phát ra %d voucher trên hạn mức %d", n, slotCount)
	if n <= int64(slotCount) {
		t.Fatalf("phát ra %d voucher, kỳ vọng VƯỢT %d do race condition. "+
			"Nếu không vượt, hãy tăng số goroutine hoặc kiểm tra lại là mã có thực sự "+
			"đọc-rồi-ghi thành hai bước tách rời không.", n, slotCount)
	}
}

func TestClaimCoBanHetHangThiBaoSoldOut(t *testing.T) {
	sv, _, _ := voucherFixture(t, config.VoucherBasic)
	ctx := context.Background()

	// Claim tuần tự cho tới khi hết — không có race thì đúng slotCount lần.
	for i := 0; i < slotCount; i++ {
		if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != nil {
			t.Fatalf("lần claim thứ %d lỗi: %v", i+1, err)
		}
	}
	if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != service.ErrSoldOut {
		t.Fatalf("err = %v, muốn ErrSoldOut", err)
	}
}

func TestClaimMaKhongTonTai(t *testing.T) {
	sv, _, _ := voucherFixture(t, config.VoucherBasic)
	err := sv.Claim(context.Background(), "KHONG-CO-MA-NAY", bson.NewObjectID())
	if err == nil {
		t.Fatal("muốn lỗi khi mã không tồn tại")
	}
}

// Chế độ Cải tiến: dù bao nhiêu request đồng thời, số voucher phát ra
// phải bằng ĐÚNG hạn mức. Đây là chỉ số quyết định của chủ đề #5.
func TestClaimSlotKhongBaoGioVuotHanMuc(t *testing.T) {
	sv, vr, vid := voucherFixture(t, config.VoucherSlot)

	ok := claimConcurrently(t, sv, 1000)

	n, err := vr.CountClaims(context.Background(), vid)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bản Cải tiến phát ra %d voucher trên hạn mức %d (%d lần claim thành công)", n, slotCount, ok)
	if n != int64(slotCount) {
		t.Fatalf("phát ra %d voucher, muốn đúng %d", n, slotCount)
	}
	if ok != slotCount {
		t.Fatalf("%d lần claim báo thành công, muốn đúng %d", ok, slotCount)
	}
}

func TestClaimSlotHetHangThiBaoSoldOut(t *testing.T) {
	sv, _, _ := voucherFixture(t, config.VoucherSlot)
	ctx := context.Background()

	for i := 0; i < slotCount; i++ {
		if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != nil {
			t.Fatalf("lần claim thứ %d lỗi: %v", i+1, err)
		}
	}
	if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != service.ErrSoldOut {
		t.Fatalf("err = %v, muốn ErrSoldOut", err)
	}
}

// Cùng một user claim hai lần: lần hai phải bị từ chối VÀ slot phải được
// trả lại, nếu không hạn mức thực tế sẽ bị hụt.
func TestClaimSlotTrungUserThiTraSlotVe(t *testing.T) {
	sv, vr, vid := voucherFixture(t, config.VoucherSlot)
	ctx := context.Background()
	uid := bson.NewObjectID()

	if err := sv.Claim(ctx, seed.VoucherCode, uid); err != nil {
		t.Fatal(err)
	}
	if err := sv.Claim(ctx, seed.VoucherCode, uid); err != service.ErrAlreadyClaimed {
		t.Fatalf("err = %v, muốn ErrAlreadyClaimed", err)
	}

	// Vẫn còn đủ chỗ cho slotCount-1 user khác.
	for i := 0; i < slotCount-1; i++ {
		if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != nil {
			t.Fatalf("user thứ %d bị từ chối sớm: %v", i+2, err)
		}
	}
	n, _ := vr.CountClaims(ctx, vid)
	if n != int64(slotCount) {
		t.Fatalf("tổng claim = %d, muốn %d — slot bị nuốt mất", n, slotCount)
	}
}

// TestClaimSlotTrungUserThiTraSlotVe chỉ kiểm được TỔNG số claim, nên nó vẫn
// pass ngay cả khi ReleaseSlot nhả nhầm slot (miễn tổng đúng). Test này ghim
// DANH TÍNH: sau lần claim trùng, slot mà user đang giữ hợp lệ (slot A) phải
// còn nguyên userId/claimedAt của user đó — không bị ReleaseSlot đụng vào —
// và tổng số slot đang bị chiếm vẫn đúng 1.
func TestClaimSlotTrungUserKhongLamHongSlotDangGiu(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, seed.Spec{
		Categories: 1, Products: 1, Users: 0, VoucherSlots: slotCount,
	}); err != nil {
		t.Fatal(err)
	}

	vr := repo.NewVoucher(s)
	vc, err := vr.ByCode(ctx, seed.VoucherCode)
	if err != nil {
		t.Fatal(err)
	}
	sv := service.NewVoucher(vr, config.VoucherSlot)
	uid := bson.NewObjectID()

	if err := sv.Claim(ctx, seed.VoucherCode, uid); err != nil {
		t.Fatal(err)
	}

	// Slot A: slot mà user đang giữ hợp lệ sau lần claim đầu tiên.
	var slotA domain.VoucherSlot
	if err := s.VoucherSlots().FindOne(ctx, bson.M{"voucherId": vc.ID, "userId": uid}).Decode(&slotA); err != nil {
		t.Fatalf("không tìm thấy slot mà user đang giữ: %v", err)
	}

	if err := sv.Claim(ctx, seed.VoucherCode, uid); err != service.ErrAlreadyClaimed {
		t.Fatalf("err = %v, muốn ErrAlreadyClaimed", err)
	}

	// Slot A phải còn nguyên — vẫn thuộc về user, vẫn có claimedAt.
	var after domain.VoucherSlot
	if err := s.VoucherSlots().FindOne(ctx, bson.M{"_id": slotA.ID}).Decode(&after); err != nil {
		t.Fatalf("slot A biến mất: %v", err)
	}
	if after.UserID == nil || *after.UserID != uid {
		t.Fatalf("slot A bị nhả nhầm: userId = %v, muốn %v", after.UserID, uid)
	}
	if after.ClaimedAt == nil {
		t.Fatalf("slot A bị nhả nhầm: claimedAt = nil")
	}

	taken, err := s.VoucherSlots().CountDocuments(ctx, bson.M{"voucherId": vc.ID, "userId": uid})
	if err != nil {
		t.Fatal(err)
	}
	if taken != 1 {
		t.Fatalf("số slot user đang giữ = %d, muốn đúng 1 — slot bị chiếm đúp mà không bị phát hiện", taken)
	}
}
