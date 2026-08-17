package seed_test

import (
	"context"
	"testing"

	"github.com/quangthine/ecom-perf/internal/seed"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func smallSpec() seed.Spec {
	return seed.Spec{Categories: 5, Products: 50, Users: 20, VoucherSlots: 10}
}

func TestRunTaoDuSoLuong(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	res, err := seed.Run(ctx, s, smallSpec())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, c := range []struct {
		name string
		got  func() int64
		want int64
	}{
		{"categories", func() int64 { n, _ := s.Categories().CountDocuments(ctx, bson.M{}); return n }, 5},
		{"products", func() int64 { n, _ := s.Products().CountDocuments(ctx, bson.M{}); return n }, 50},
		{"users", func() int64 { n, _ := s.Users().CountDocuments(ctx, bson.M{}); return n }, 20},
		{"sessions", func() int64 { n, _ := s.Sessions().CountDocuments(ctx, bson.M{}); return n }, 20},
		{"vouchers", func() int64 { n, _ := s.Vouchers().CountDocuments(ctx, bson.M{}); return n }, 1},
		{"voucher_slots", func() int64 { n, _ := s.VoucherSlots().CountDocuments(ctx, bson.M{}); return n }, 10},
	} {
		if got := c.got(); got != c.want {
			t.Errorf("%s = %d, muốn %d", c.name, got, c.want)
		}
	}

	if len(res.CategoryIDs) != 5 {
		t.Errorf("CategoryIDs = %d, muốn 5", len(res.CategoryIDs))
	}
	if len(res.Tokens) != 20 {
		t.Errorf("Tokens = %d, muốn 20", len(res.Tokens))
	}
	if res.VoucherCode != "DEALHOT90" {
		t.Errorf("VoucherCode = %q", res.VoucherCode)
	}
}

func TestRunPhanBoSanPhamDeuTheoDanhMuc(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatal(err)
	}

	// 50 sản phẩm / 5 danh mục = 10 mỗi danh mục, không danh mục nào rỗng.
	var cats []struct {
		ID bson.ObjectID `bson:"_id"`
	}
	cur, _ := s.Categories().Find(ctx, bson.M{})
	if err := cur.All(ctx, &cats); err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		n, err := s.Products().CountDocuments(ctx, bson.M{"categoryId": c.ID})
		if err != nil {
			t.Fatal(err)
		}
		if n != 10 {
			t.Errorf("danh mục %v có %d sản phẩm, muốn 10", c.ID.Hex(), n)
		}
	}
}

func TestRunIdempotent(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatalf("chạy lần 2: %v", err)
	}

	n, _ := s.Products().CountDocuments(ctx, bson.M{})
	if n != 50 {
		t.Fatalf("products = %d sau 2 lần seed, muốn 50", n)
	}
}

func TestRunSlotBanDauDeuTrong(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatal(err)
	}
	n, err := s.VoucherSlots().CountDocuments(ctx, bson.M{"userId": nil})
	if err != nil {
		t.Fatal(err)
	}
	if n != 10 {
		t.Fatalf("slot trống = %d, muốn 10", n)
	}
}
