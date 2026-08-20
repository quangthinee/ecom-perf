package httptransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func adminRouter(t *testing.T) (http.Handler, *repo.Store) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)
	if err := s.EnsureBaseIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	cat := bson.NewObjectID()
	if _, err := s.Categories().InsertOne(ctx, domain.Category{ID: cat, Name: "C", Slug: "c"}); err != nil {
		t.Fatal(err)
	}
	docs := []any{}
	for i := 0; i < 7; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "P", Price: 10,
			CategoryID: cat, SKU: "S", CreatedAt: time.Now(),
		})
	}
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Orders().InsertOne(ctx, domain.Order{
		ID: bson.NewObjectID(), Total: 999, Status: "pending", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Admin:         service.NewAdmin(repo.NewCatalog(s), repo.NewOrder(s), repo.NewVoucher(s)),
		AllowedOrigin: "http://localhost:5173",
	})
	return r, s
}

func TestAdminProductsTraKemTong(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/products?limit=3", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out struct {
		Items []domain.Product `json:"items"`
		Total int64            `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 3 {
		t.Errorf("items = %d, muốn 3", len(out.Items))
	}
	if out.Total != 7 {
		t.Errorf("total = %d, muốn 7", out.Total)
	}
}

func TestAdminProductsLimitKhongPhaiSoTra400(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/products?limit=1OOO", "")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400 khi limit không parse được", rec.Code)
	}
}

func TestAdminOrdersLimitKhongPhaiSoTra400(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/orders?limit=abc", "")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400 khi limit không parse được", rec.Code)
	}
}

func TestAdminOrders(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/orders", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var out []domain.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("len = %d, muốn 1", len(out))
	}
}

func TestAdminTaoVoucherTaoDuSlot(t *testing.T) {
	r, s := adminRouter(t)
	rec := do(t, r, http.MethodPost, "/api/admin/vouchers",
		`{"code":"SALE50","percent":50,"quantity":25}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var v domain.Voucher
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.AvailableCount != 25 {
		t.Errorf("AvailableCount = %d, muốn 25", v.AvailableCount)
	}

	n, err := s.VoucherSlots().CountDocuments(context.Background(), bson.M{"voucherId": v.ID})
	if err != nil {
		t.Fatal(err)
	}
	if n != 25 {
		t.Fatalf("slot = %d, muốn 25 — tạo voucher phải tạo kèm slot", n)
	}
}

func TestAdminDanhSachVoucher(t *testing.T) {
	r, _ := adminRouter(t)

	if rec := do(t, r, http.MethodPost, "/api/admin/vouchers",
		`{"code":"SALE50","percent":50,"quantity":25}`); rec.Code != http.StatusCreated {
		t.Fatalf("tạo mã fail: %d %s", rec.Code, rec.Body)
	}

	rec := do(t, r, http.MethodGet, "/api/admin/vouchers", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out []repo.VoucherRow
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("len = %d, muốn 1", len(out))
	}
	got := out[0]
	if got.Code != "SALE50" || got.DiscountPercent != 50 {
		t.Fatalf("got = %+v", got)
	}
	// Mã vừa tạo, chưa ai nhận: hạn mức 25, còn nguyên 25, đã nhận 0.
	if got.Quantity != 25 || got.Available != 25 || got.Claimed != 0 {
		t.Fatalf("got = %+v, muốn quantity=25 available=25 claimed=0", got)
	}
}

func TestAdminDanhSachVoucherRongLaMangJSON(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/vouchers", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Fatalf("body = %s, muốn [] khi chưa có mã nào", body)
	}
}

func TestAdminTaoVoucherTrungCodeTra409(t *testing.T) {
	r, _ := adminRouter(t)
	body := `{"code":"SALE50","percent":50,"quantity":5}`

	if rec := do(t, r, http.MethodPost, "/api/admin/vouchers", body); rec.Code != http.StatusCreated {
		t.Fatalf("lần 1 status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := do(t, r, http.MethodPost, "/api/admin/vouchers", body); rec.Code != http.StatusConflict {
		t.Fatalf("lần 2 status = %d, muốn 409", rec.Code)
	}
}

func TestAdminTaoVoucherSoLuongKhongHopLeTra400(t *testing.T) {
	r, _ := adminRouter(t)
	for _, body := range []string{
		`{"code":"X","percent":50,"quantity":0}`,
		`{"code":"X","percent":0,"quantity":5}`,
		`{"code":"","percent":50,"quantity":5}`,
		`{"code":"X","percent":150,"quantity":5}`,
	} {
		if rec := do(t, r, http.MethodPost, "/api/admin/vouchers", body); rec.Code != http.StatusBadRequest {
			t.Errorf("body %s → status %d, muốn 400", body, rec.Code)
		}
	}
}

func TestAdminStats(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/stats", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out service.Stats
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	// adminRouter seed 7 sản phẩm / 1 danh mục / 1 đơn 999đ trạng thái pending.
	if out.Totals.Products != 7 || out.Totals.Categories != 1 {
		t.Errorf("Totals = %+v, muốn 7 sản phẩm / 1 danh mục", out.Totals)
	}
	if out.Totals.Orders != 1 || out.Totals.Revenue != 999 {
		t.Errorf("Totals = %+v, muốn 1 đơn / 999", out.Totals)
	}
	if len(out.OrdersDaily) != 14 {
		t.Errorf("OrdersDaily = %d ngày, muốn 14", len(out.OrdersDaily))
	}
	if len(out.OrdersByStatus) != 1 || out.OrdersByStatus[0].Status != "pending" {
		t.Errorf("OrdersByStatus = %+v", out.OrdersByStatus)
	}
	if len(out.TopCategories) != 1 || out.TopCategories[0].Products != 7 {
		t.Errorf("TopCategories = %+v", out.TopCategories)
	}
}

// Mảng rỗng phải xuống dây là `[]`. Nếu là `null`, mọi .map() ở phía React nổ
// ngay lần render đầu trên một DB chưa chạy bench.
func TestAdminStatsMangRongSerializeThanhMangJSON(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/stats", "")

	if body := rec.Body.String(); strings.Contains(body, "null") {
		t.Fatalf("response còn null: %s", body)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"topVouchers":[]`) {
		t.Fatalf("topVouchers phải là [] khi chưa ai nhận voucher: %s", body)
	}
}

func TestCORSPreflight(t *testing.T) {
	r, _ := adminRouter(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/admin/products", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, muốn 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Allow-Origin = %q", got)
	}
}
