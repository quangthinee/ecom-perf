package httptransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func catalogRouter(t *testing.T) (http.Handler, bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	catA, catB := bson.NewObjectID(), bson.NewObjectID()
	if _, err := s.Categories().InsertMany(ctx, []any{
		domain.Category{ID: catA, Name: "Áo", Slug: "ao"},
		domain.Category{ID: catB, Name: "Quần", Slug: "quan"},
	}); err != nil {
		t.Fatal(err)
	}
	docs := []any{}
	for i := 0; i < 3; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "A", Price: 100,
			CategoryID: catA, SKU: "S", CreatedAt: time.Now(),
		})
	}
	docs = append(docs, domain.Product{
		ID: bson.NewObjectID(), Name: "B", Price: 200,
		CategoryID: catB, SKU: "S", CreatedAt: time.Now(),
	})
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
	})
	return r, catA
}

func TestGetCategories(t *testing.T) {
	r, _ := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/categories", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got []domain.Category
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2", len(got))
	}
}

func TestGetProductsLocTheoCategoryId(t *testing.T) {
	r, catA := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products?categoryId="+catA.Hex(), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got []domain.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, muốn 3", len(got))
	}
}

func TestGetProductsCategoryIdSaiDinhDangTra400(t *testing.T) {
	r, _ := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products?categoryId=khong-phai-objectid", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}

func TestGetProductsGioiHanLimitToiDa1000(t *testing.T) {
	r, _ := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products?limit=99999", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200 (limit bị ép về 1000, không phải lỗi)", rec.Code)
	}
}
