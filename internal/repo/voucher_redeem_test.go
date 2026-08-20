package repo_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
)

func TestRedeemTruMotSuat(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	if _, err := v.Create(ctx, "SALE90", 90, 5); err != nil {
		t.Fatal(err)
	}

	got, err := v.Redeem(ctx, "SALE90")
	if err != nil {
		t.Fatal(err)
	}
	if got.DiscountPercent != 90 {
		t.Fatalf("DiscountPercent = %d, muốn 90", got.DiscountPercent)
	}

	after, err := v.ByCode(ctx, "SALE90")
	if err != nil {
		t.Fatal(err)
	}
	if after.AvailableCount != 4 {
		t.Fatalf("AvailableCount = %d, muốn 4", after.AvailableCount)
	}
}

func TestRedeemMaKhongTonTai(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	_, err := repo.NewVoucher(s).Redeem(ctx, "KHONGCO")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("err = %v, muốn ErrNotFound", err)
	}
}

func TestRedeemHetSuat(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	if _, err := v.Create(ctx, "MOT", 50, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Redeem(ctx, "MOT"); err != nil {
		t.Fatal(err)
	}

	// Mã vẫn tồn tại nhưng đã hết suất — phải phân biệt được với mã sai, vì hai
	// trường hợp này cần hai câu thông báo khác nhau cho người mua.
	_, err := v.Redeem(ctx, "MOT")
	if !errors.Is(err, repo.ErrSoldOut) {
		t.Fatalf("err = %v, muốn ErrSoldOut", err)
	}
}

// Đây là lý do Redeem phải là một update có điều kiện chứ không phải đọc-rồi-ghi:
// dùng đúng cách của chế độ Cơ bản ở chủ đề #5 thì chỗ này cũng oversell y hệt.
func TestRedeemDongThoiKhongVuotHanMuc(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	const quantity = 5
	const racers = 50
	if _, err := v.Create(ctx, "HOT", 90, quantity); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok, soldOut := 0, 0
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := v.Redeem(ctx, "HOT")
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				ok++
			case errors.Is(err, repo.ErrSoldOut):
				soldOut++
			default:
				t.Errorf("lỗi ngoài dự kiến: %v", err)
			}
		}()
	}
	wg.Wait()

	if ok != quantity {
		t.Fatalf("số lượt dùng thành công = %d, muốn đúng %d", ok, quantity)
	}
	if soldOut != racers-quantity {
		t.Fatalf("số lượt báo hết = %d, muốn %d", soldOut, racers-quantity)
	}

	after, err := v.ByCode(ctx, "HOT")
	if err != nil {
		t.Fatal(err)
	}
	if after.AvailableCount != 0 {
		t.Fatalf("AvailableCount = %d, muốn 0 — không được âm", after.AvailableCount)
	}
}

func TestReleaseVoucherTraLaiSuat(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	if _, err := v.Create(ctx, "SALE", 20, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Redeem(ctx, "SALE"); err != nil {
		t.Fatal(err)
	}
	if err := v.ReleaseVoucher(ctx, "SALE"); err != nil {
		t.Fatal(err)
	}

	after, err := v.ByCode(ctx, "SALE")
	if err != nil {
		t.Fatal(err)
	}
	if after.AvailableCount != 3 {
		t.Fatalf("AvailableCount = %d, muốn 3 sau khi trả lại", after.AvailableCount)
	}
}
