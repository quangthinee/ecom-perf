package service_test

import (
	"context"
	"sync"
	"testing"

	"github.com/quangthine/ecom-perf/internal/config"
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
