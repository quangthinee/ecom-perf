package repo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestProductByID(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, _ := seedCatalog(t, s)

	want := domain.Product{
		ID: bson.NewObjectID(), Name: "Áo thun", Price: 99000,
		CategoryID: catA, SKU: "SKU-XYZ", CreatedAt: time.Now(),
	}
	if _, err := s.Products().InsertOne(ctx, want); err != nil {
		t.Fatal(err)
	}

	got, err := repo.NewCatalog(s).ProductByID(ctx, want.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SKU != "SKU-XYZ" || got.Name != "Áo thun" || got.Price != 99000 {
		t.Fatalf("got = %+v", got)
	}
}

func TestProductByIDKhongThayTraErrNotFound(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	_, err := repo.NewCatalog(s).ProductByID(ctx, bson.NewObjectID())
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("err = %v, muốn ErrNotFound", err)
	}
}

func TestListProductsLocTheoTenKhongPhanBietHoaThuong(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s) // A0..A4 ở danh mục A, B0..B2 ở danh mục B

	c := repo.NewCatalog(s)
	got, err := c.ListProducts(ctx, repo.ProductFilter{Name: "a"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("len = %d, muốn 5 (a0..a4, tìm chữ thường vẫn khớp tên viết hoa)", len(got))
	}
}

func TestListProductsLocTheoTenLaSubstring(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListProducts(ctx, repo.ProductFilter{Name: "3"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	// A3 và B... chỉ có A3 vì B chỉ tới B2.
	if len(got) != 1 || got[0].Name != "A3" {
		t.Fatalf("got = %+v, muốn đúng A3", got)
	}
}

func TestListProductsKetHopDanhMucVaTen(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, catB := seedCatalog(t, s)

	c := repo.NewCatalog(s)
	inA, err := c.ListProducts(ctx, repo.ProductFilter{CategoryID: &catA, Name: "0"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(inA) != 1 || inA[0].Name != "A0" {
		t.Fatalf("got = %+v, muốn đúng A0", inA)
	}

	inB, err := c.ListProducts(ctx, repo.ProductFilter{CategoryID: &catB, Name: "A"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(inB) != 0 {
		t.Fatalf("got = %+v, muốn rỗng: không sản phẩm nào tên A nằm trong danh mục B", inB)
	}
}

// Người dùng gõ gì vào ô tìm kiếm cũng phải an toàn. Không escape thì "(" làm
// Mongo trả lỗi regex, còn ".*" biến thành khớp-tất-cả thay vì tìm đúng chuỗi
// người dùng gõ.
func TestListProductsEscapeKyTuDacBietCuaRegex(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, _ := seedCatalog(t, s)

	_, err := s.Products().InsertOne(ctx, domain.Product{
		ID: bson.NewObjectID(), Name: "Áo (size L)", Price: 1,
		CategoryID: catA, SKU: "SKU-P", CreatedAt: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	c := repo.NewCatalog(s)

	got, err := c.ListProducts(ctx, repo.ProductFilter{Name: "(size"}, 0, 100)
	if err != nil {
		t.Fatalf("dấu ngoặc chưa escape làm Mongo lỗi regex: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len = %d, muốn 1", len(got))
	}

	// ".*" phải được hiểu là hai ký tự người dùng gõ, không phải wildcard.
	all, err := c.ListProducts(ctx, repo.ProductFilter{Name: ".*"}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 0 {
		t.Fatalf("len = %d, muốn 0: '.*' phải là chuỗi thường, không phải wildcard", len(all))
	}
}

func TestCountProductsTheoTen(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	n, err := repo.NewCatalog(s).CountProducts(ctx, repo.ProductFilter{Name: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("n = %d, muốn 3", n)
	}
}
