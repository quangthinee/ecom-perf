package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// orderSvc dựng service kèm một giỏ có sẵn 1 sản phẩm giá 10.000 × 2 = 20.000.
func orderSvc(t *testing.T) (*service.Order, *repo.Store, bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	pid := bson.NewObjectID()
	if _, err := s.Products().InsertOne(ctx, domain.Product{
		ID: pid, Name: "Áo", Price: 10000, CategoryID: bson.NewObjectID(), SKU: "AO-1",
	}); err != nil {
		t.Fatal(err)
	}

	o := service.NewOrder(repo.NewOrder(s), repo.NewVoucher(s))
	cart, err := o.CreateCart(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.AddItem(ctx, cart.ID, pid, 2); err != nil {
		t.Fatal(err)
	}
	return o, s, cart.ID
}

var shipping = domain.Shipping{Name: "A", Phone: "0900000000", Address: "HN"}

func TestPlaceKhongMaGiam(t *testing.T) {
	ctx := context.Background()
	o, _, cartID := orderSvc(t)

	ord, err := o.Place(ctx, service.PlaceRequest{CartID: cartID, Shipping: shipping})
	if err != nil {
		t.Fatal(err)
	}
	if ord.Total != 20000 || ord.Discount != 0 || ord.VoucherCode != "" {
		t.Fatalf("got total=%d discount=%d code=%q, muốn 20000/0/\"\"", ord.Total, ord.Discount, ord.VoucherCode)
	}
}

func TestPlaceApMaGiamVaTruSuat(t *testing.T) {
	ctx := context.Background()
	o, s, cartID := orderSvc(t)
	v := repo.NewVoucher(s)
	if _, err := v.Create(ctx, "SALE90", 90, 5); err != nil {
		t.Fatal(err)
	}

	ord, err := o.Place(ctx, service.PlaceRequest{CartID: cartID, Shipping: shipping, VoucherCode: "SALE90"})
	if err != nil {
		t.Fatal(err)
	}
	if ord.Discount != 18000 {
		t.Fatalf("Discount = %d, muốn 18000 (90%% của 20000)", ord.Discount)
	}
	if ord.Total != 2000 {
		t.Fatalf("Total = %d, muốn 2000 sau giảm", ord.Total)
	}
	if ord.VoucherCode != "SALE90" {
		t.Fatalf("VoucherCode = %q", ord.VoucherCode)
	}

	after, err := v.ByCode(ctx, "SALE90")
	if err != nil {
		t.Fatal(err)
	}
	if after.AvailableCount != 4 {
		t.Fatalf("AvailableCount = %d, muốn 4 — đặt hàng phải tiêu một suất", after.AvailableCount)
	}
}

func TestPlaceMaGiamKhongTonTai(t *testing.T) {
	ctx := context.Background()
	o, s, cartID := orderSvc(t)

	_, err := o.Place(ctx, service.PlaceRequest{CartID: cartID, Shipping: shipping, VoucherCode: "KHONGCO"})
	if !errors.Is(err, service.ErrVoucherNotFound) {
		t.Fatalf("err = %v, muốn ErrVoucherNotFound", err)
	}
	// Mã sai thì KHÔNG được tạo đơn — nếu không, khách bấm nhầm một ký tự là
	// mất luôn đơn hàng ở giá gốc mà không hiểu vì sao.
	n, err := s.Orders().CountDocuments(ctx, bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("đã tạo %d đơn, muốn 0", n)
	}
}

func TestPlaceMaGiamHetSuat(t *testing.T) {
	ctx := context.Background()
	o, s, cartID := orderSvc(t)
	if _, err := repo.NewVoucher(s).Create(ctx, "HET", 50, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.NewVoucher(s).Redeem(ctx, "HET"); err != nil {
		t.Fatal(err)
	}

	_, err := o.Place(ctx, service.PlaceRequest{CartID: cartID, Shipping: shipping, VoucherCode: "HET"})
	if !errors.Is(err, service.ErrVoucherSoldOut) {
		t.Fatalf("err = %v, muốn ErrVoucherSoldOut", err)
	}
}

func TestPlaceGioRongVanBaoLoiTruocKhiTieuMa(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	o := service.NewOrder(repo.NewOrder(s), repo.NewVoucher(s))
	v := repo.NewVoucher(s)
	if _, err := v.Create(ctx, "SALE", 50, 3); err != nil {
		t.Fatal(err)
	}
	cart, err := o.CreateCart(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := o.Place(ctx, service.PlaceRequest{CartID: cart.ID, Shipping: shipping, VoucherCode: "SALE"}); !errors.Is(err, service.ErrEmptyCart) {
		t.Fatalf("err = %v, muốn ErrEmptyCart", err)
	}
	// Giỏ rỗng phải bị chặn TRƯỚC khi tiêu suất voucher, nếu không một cú bấm
	// nhầm trên giỏ rỗng cũng đốt mất một suất của mã giới hạn.
	after, err := v.ByCode(ctx, "SALE")
	if err != nil {
		t.Fatal(err)
	}
	if after.AvailableCount != 3 {
		t.Fatalf("AvailableCount = %d, muốn còn nguyên 3", after.AvailableCount)
	}
}
