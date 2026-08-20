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

func seedCatalog(t *testing.T, s *repo.Store) (catA, catB bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	catA, catB = bson.NewObjectID(), bson.NewObjectID()

	_, err := s.Categories().InsertMany(ctx, []any{
		domain.Category{ID: catA, Name: "Áo", Slug: "ao"},
		domain.Category{ID: catB, Name: "Quần", Slug: "quan"},
	})
	if err != nil {
		t.Fatal(err)
	}

	var docs []any
	for i := 0; i < 5; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "A" + string(rune('0'+i)),
			Price: int64(1000 + i), CategoryID: catA, SKU: "SKU-A",
			CreatedAt: time.Now(),
		})
	}
	for i := 0; i < 3; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "B" + string(rune('0'+i)),
			Price: int64(2000 + i), CategoryID: catB, SKU: "SKU-B",
			CreatedAt: time.Now(),
		})
	}
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}
	return catA, catB
}

func TestListCategories(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2", len(got))
	}
}

func TestListProductsLocTheoDanhMuc(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, _ := seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListProducts(ctx, repo.ProductFilter{CategoryID: &catA}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("len = %d, muốn 5 sản phẩm của danh mục A", len(got))
	}
	for _, p := range got {
		if p.CategoryID != catA {
			t.Fatalf("lọt sản phẩm của danh mục khác: %v", p.CategoryID)
		}
	}
}

func TestListProductsKhongLocThiTraTatCa(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListProducts(ctx, repo.ProductFilter{}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("len = %d, muốn 8", len(got))
	}
}

func TestListProductsPhanTrang(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, _ := seedCatalog(t, s)

	page, err := repo.NewCatalog(s).ListProducts(ctx, repo.ProductFilter{CategoryID: &catA}, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 {
		t.Fatalf("len = %d, muốn 2", len(page))
	}
}
