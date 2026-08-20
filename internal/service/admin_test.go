package service_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func adminSvc(t *testing.T) (*service.Admin, *repo.Store) {
	t.Helper()
	s := testsupport.Store(t)
	return service.NewAdmin(repo.NewCatalog(s), repo.NewOrder(s), repo.NewVoucher(s)), s
}

func TestStatsChuoiNgayLuonDayDu(t *testing.T) {
	ctx := context.Background()
	a, s := adminSvc(t)

	// Một đơn hôm nay, một đơn đã quá cũ để lọt vào cửa sổ 14 ngày.
	now := time.Now().UTC()
	_, err := s.Orders().InsertMany(ctx, []any{
		domain.Order{ID: bson.NewObjectID(), Total: 500, Status: "paid", CreatedAt: now},
		domain.Order{ID: bson.NewObjectID(), Total: 900, Status: "paid", CreatedAt: now.AddDate(0, 0, -60)},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := a.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.OrdersDaily) != 14 {
		t.Fatalf("len(OrdersDaily) = %d, muốn đúng 14 ngày kể cả ngày không có đơn", len(got.OrdersDaily))
	}

	// Ngày phải liên tục, tăng dần, và kết thúc ở hôm nay.
	for i, d := range got.OrdersDaily {
		want := now.AddDate(0, 0, i-13).Format("2006-01-02")
		if d.Date != want {
			t.Fatalf("OrdersDaily[%d].Date = %q, muốn %q", i, d.Date, want)
		}
	}

	last := got.OrdersDaily[13]
	if last.Orders != 1 || last.Revenue != 500 {
		t.Fatalf("hôm nay = %+v, muốn 1 đơn / 500", last)
	}
	// Ngày trống phải là số 0 thật, không phải khoảng trống trên biểu đồ.
	if first := got.OrdersDaily[0]; first.Orders != 0 || first.Revenue != 0 {
		t.Fatalf("ngày trống = %+v, muốn 0/0", first)
	}

	// Totals đếm toàn bộ lịch sử, không bị cửa sổ 14 ngày cắt.
	if got.Totals.Orders != 2 || got.Totals.Revenue != 1400 {
		t.Fatalf("Totals = %+v, muốn 2 đơn / 1400", got.Totals)
	}
}

func TestStatsTraMangRongThayViNil(t *testing.T) {
	ctx := context.Background()
	a, _ := adminSvc(t)

	got, err := a.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// DB trống là trạng thái hợp lệ (chưa seed, chưa chạy bench). Các mảng phải
	// serialize thành `[]` để phía React map được ngay, không phải `null`.
	if got.OrdersByStatus == nil || got.TopCategories == nil || got.TopVouchers == nil {
		t.Fatalf("còn mảng nil: %+v", got)
	}
	if got.Totals.Orders != 0 || got.Totals.Products != 0 || got.Totals.Categories != 0 {
		t.Fatalf("Totals = %+v, muốn tất cả 0", got.Totals)
	}
}

func TestStatsGomDuCacPhan(t *testing.T) {
	ctx := context.Background()
	a, s := adminSvc(t)

	cat := bson.NewObjectID()
	if _, err := s.Categories().InsertOne(ctx, domain.Category{ID: cat, Name: "Áo", Slug: "ao"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Products().InsertOne(ctx, domain.Product{
		ID: bson.NewObjectID(), Name: "P", Price: 10, CategoryID: cat, SKU: "S", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Orders().InsertOne(ctx, domain.Order{
		ID: bson.NewObjectID(), Total: 10, Status: "pending", CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	v := repo.NewVoucher(s)
	vc, err := v.Create(ctx, "SALE", 90, 3)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.RecordClaim(ctx, bson.NewObjectID(), vc.ID); err != nil {
		t.Fatal(err)
	}

	got, err := a.Stats(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Totals.Products != 1 || got.Totals.Categories != 1 {
		t.Fatalf("Totals = %+v, muốn 1 sản phẩm / 1 danh mục", got.Totals)
	}
	if len(got.TopCategories) != 1 || got.TopCategories[0].Name != "Áo" {
		t.Fatalf("TopCategories = %+v", got.TopCategories)
	}
	if len(got.OrdersByStatus) != 1 || got.OrdersByStatus[0].Status != "pending" {
		t.Fatalf("OrdersByStatus = %+v", got.OrdersByStatus)
	}
	if len(got.TopVouchers) != 1 || got.TopVouchers[0].Code != "SALE" || got.TopVouchers[0].Claimed != 1 {
		t.Fatalf("TopVouchers = %+v", got.TopVouchers)
	}
}
