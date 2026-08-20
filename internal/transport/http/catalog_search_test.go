package httptransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

// storefrontRouter seed 3 sản phẩm "Áo thun" ở danh mục A và 1 "Quần jean" ở B.
func storefrontRouter(t *testing.T) (http.Handler, bson.ObjectID, bson.ObjectID) {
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

	first := bson.NewObjectID()
	docs := []any{
		domain.Product{ID: first, Name: "Áo thun trắng", Price: 100, CategoryID: catA, SKU: "AO-1", CreatedAt: time.Now()},
		domain.Product{ID: bson.NewObjectID(), Name: "Áo thun đen", Price: 120, CategoryID: catA, SKU: "AO-2", CreatedAt: time.Now()},
		domain.Product{ID: bson.NewObjectID(), Name: "Áo khoác", Price: 300, CategoryID: catA, SKU: "AO-3", CreatedAt: time.Now()},
		domain.Product{ID: bson.NewObjectID(), Name: "Quần jean", Price: 200, CategoryID: catB, SKU: "QU-1", CreatedAt: time.Now()},
	}
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
	})
	return r, first, catA
}

func TestGetProductsTimTheoTen(t *testing.T) {
	r, _, _ := storefrontRouter(t)
	rec := do(t, r, http.MethodGet, "/api/products?q=thun", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out []domain.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("len = %d, muốn 2 áo thun, got = %+v", len(out), out)
	}
}

func TestGetProductsTimKetHopDanhMuc(t *testing.T) {
	r, _, catA := storefrontRouter(t)
	rec := do(t, r, http.MethodGet, "/api/products?q=jean&categoryId="+catA.Hex(), "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var out []domain.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("got = %+v, muốn rỗng: quần jean không nằm trong danh mục Áo", out)
	}
}

func TestGetProductsCount(t *testing.T) {
	r, _, catA := storefrontRouter(t)

	for _, tc := range []struct {
		path string
		want int64
	}{
		{"/api/products/count", 4},
		{"/api/products/count?q=áo", 3},
		{"/api/products/count?categoryId=" + catA.Hex(), 3},
		{"/api/products/count?categoryId=" + catA.Hex() + "&q=thun", 2},
	} {
		rec := do(t, r, http.MethodGet, tc.path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s → status %d, body %s", tc.path, rec.Code, rec.Body)
		}
		var out struct {
			Total int64 `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out.Total != tc.want {
			t.Errorf("%s → total %d, muốn %d", tc.path, out.Total, tc.want)
		}
	}
}

// /products/count là route tĩnh, phải thắng /products/{id} chứ không bị hiểu
// thành một ObjectID tên là "count".
func TestProductsCountKhongBiHieuNhamLaID(t *testing.T) {
	r, _, _ := storefrontRouter(t)
	rec := do(t, r, http.MethodGet, "/api/products/count", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestGetProductByID(t *testing.T) {
	r, first, _ := storefrontRouter(t)
	rec := do(t, r, http.MethodGet, "/api/products/"+first.Hex(), "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var p domain.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.SKU != "AO-1" || p.Name != "Áo thun trắng" {
		t.Fatalf("got = %+v", p)
	}
}

func TestGetProductByIDKhongThayTra404(t *testing.T) {
	r, _, _ := storefrontRouter(t)
	rec := do(t, r, http.MethodGet, "/api/products/"+bson.NewObjectID().Hex(), "")

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, muốn 404", rec.Code)
	}
}

func TestGetProductByIDSaiDinhDangTra400(t *testing.T) {
	r, _, _ := storefrontRouter(t)
	rec := do(t, r, http.MethodGet, "/api/products/khong-phai-objectid", "")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}
