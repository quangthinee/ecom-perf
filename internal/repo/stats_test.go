package repo_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// seedOrders tạo 4 đơn trải trên 3 ngày UTC khác nhau, tính từ mốc `day0`.
func seedOrders(t *testing.T, s *repo.Store, day0 time.Time) {
	t.Helper()
	ctx := context.Background()
	docs := []any{
		domain.Order{ID: bson.NewObjectID(), Total: 100, Status: "pending", CreatedAt: day0},
		domain.Order{ID: bson.NewObjectID(), Total: 200, Status: "paid", CreatedAt: day0.Add(time.Hour)},
		domain.Order{ID: bson.NewObjectID(), Total: 300, Status: "paid", CreatedAt: day0.AddDate(0, 0, 1)},
		domain.Order{ID: bson.NewObjectID(), Total: 400, Status: "paid", CreatedAt: day0.AddDate(0, 0, 3)},
	}
	if _, err := s.Orders().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}
}

func TestCountCategories(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).CountCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != 2 {
		t.Fatalf("CountCategories = %d, muốn 2", got)
	}
}

func TestProductsPerCategorySapXepGiamDan(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s) // Áo: 5 sản phẩm, Quần: 3

	got, err := repo.NewCatalog(s).ProductsPerCategory(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2", len(got))
	}
	if got[0].Name != "Áo" || got[0].Products != 5 {
		t.Fatalf("đầu bảng = %+v, muốn {Áo 5}", got[0])
	}
	if got[1].Name != "Quần" || got[1].Products != 3 {
		t.Fatalf("thứ hai = %+v, muốn {Quần 3}", got[1])
	}
}

func TestProductsPerCategoryTonTrongLimit(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ProductsPerCategory(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, muốn 1", len(got))
	}
}

func TestOrderTotals(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedOrders(t, s, time.Date(2026, 8, 10, 2, 0, 0, 0, time.UTC))

	got, err := repo.NewOrder(s).Totals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Orders != 4 {
		t.Fatalf("Orders = %d, muốn 4", got.Orders)
	}
	if got.Revenue != 1000 {
		t.Fatalf("Revenue = %d, muốn 1000", got.Revenue)
	}
}

func TestOrderTotalsKhiChuaCoDon(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	got, err := repo.NewOrder(s).Totals(ctx)
	if err != nil {
		t.Fatalf("collection rỗng phải trả tổng 0 chứ không phải lỗi: %v", err)
	}
	if got.Orders != 0 || got.Revenue != 0 {
		t.Fatalf("got = %+v, muốn {0 0}", got)
	}
}

func TestDailySinceGomTheoNgayUTC(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	day0 := time.Date(2026, 8, 10, 2, 0, 0, 0, time.UTC)
	seedOrders(t, s, day0)

	got, err := repo.NewOrder(s).DailySince(ctx, day0.AddDate(0, 0, -1))
	if err != nil {
		t.Fatal(err)
	}
	// 3 ngày có đơn: 08-10 (2 đơn), 08-11, 08-13. Ngày trống không xuất hiện.
	if len(got) != 3 {
		t.Fatalf("len = %d, muốn 3 ngày có đơn, got = %+v", len(got), got)
	}
	if got[0].Date != "2026-08-10" || got[0].Orders != 2 || got[0].Revenue != 300 {
		t.Fatalf("ngày đầu = %+v, muốn {2026-08-10 2 300}", got[0])
	}
	if got[2].Date != "2026-08-13" {
		t.Fatalf("ngày cuối = %q, muốn 2026-08-13", got[2].Date)
	}
}

func TestDailySinceLocBoDonCu(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	day0 := time.Date(2026, 8, 10, 2, 0, 0, 0, time.UTC)
	seedOrders(t, s, day0)

	got, err := repo.NewOrder(s).DailySince(ctx, day0.AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Date != "2026-08-13" {
		t.Fatalf("got = %+v, muốn chỉ còn ngày 2026-08-13", got)
	}
}

func TestCountByStatus(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedOrders(t, s, time.Date(2026, 8, 10, 2, 0, 0, 0, time.UTC))

	got, err := repo.NewOrder(s).CountByStatus(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2 trạng thái, got = %+v", len(got), got)
	}
	// Sắp xếp giảm dần theo số lượng: paid 3, pending 1.
	if got[0].Status != "paid" || got[0].Count != 3 {
		t.Fatalf("đầu bảng = %+v, muốn {paid 3}", got[0])
	}
	if got[1].Status != "pending" || got[1].Count != 1 {
		t.Fatalf("thứ hai = %+v, muốn {pending 1}", got[1])
	}
}

func TestTopClaimedSapXepTheoSoLuotNhan(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	hot, err := v.Create(ctx, "HOT", 90, 5)
	if err != nil {
		t.Fatal(err)
	}
	cold, err := v.Create(ctx, "COLD", 10, 5)
	if err != nil {
		t.Fatal(err)
	}
	// HOT được nhận 3 lượt, COLD 1 lượt — mỗi lượt một user khác nhau.
	for i := 0; i < 3; i++ {
		if err := v.RecordClaim(ctx, bson.NewObjectID(), hot.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := v.RecordClaim(ctx, bson.NewObjectID(), cold.ID); err != nil {
		t.Fatal(err)
	}

	got, err := v.TopClaimed(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2, got = %+v", len(got), got)
	}
	if got[0].Code != "HOT" || got[0].Claimed != 3 {
		t.Fatalf("đầu bảng = %+v, muốn {HOT 3 ...}", got[0])
	}
	// Available đọc thẳng từ document voucher, không phải quantity - claimed:
	// ở chế độ Cơ bản hai con số này có thể lệch nhau, và đó chính là điều
	// trang quản trị cần nhìn thấy.
	if got[0].Available != 5 {
		t.Fatalf("Available = %d, muốn 5 (giá trị thô trong document)", got[0].Available)
	}
	// Quantity là số slot pre-allocate — hạn mức GỐC của voucher. Ở chế độ Cơ
	// bản, claimed có thể vượt quá nó; claimed + available thì không phải hạn
	// mức nào cả.
	if got[0].Quantity != 5 {
		t.Fatalf("Quantity = %d, muốn 5 (số slot đã tạo)", got[0].Quantity)
	}
	if got[1].Code != "COLD" || got[1].Claimed != 1 {
		t.Fatalf("thứ hai = %+v, muốn {COLD 1 ...}", got[1])
	}
}

func TestTopClaimedBoQuaVoucherChuaAiNhan(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	if _, err := v.Create(ctx, "NOBODY", 10, 5); err != nil {
		t.Fatal(err)
	}

	got, err := v.TopClaimed(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("got = %+v, muốn rỗng: voucher chưa ai nhận không có gì để vẽ", got)
	}
}
