package httptransport_test

import (
	"context"
	"encoding/json"
	"fmt"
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

func orderRouter(t *testing.T) (http.Handler, bson.ObjectID, *repo.Store) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	pid := bson.NewObjectID()
	if _, err := s.Products().InsertOne(ctx, domain.Product{
		ID: pid, Name: "Áo thun", Price: 150000,
		CategoryID: bson.NewObjectID(), SKU: "AT-01", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
		Order:   service.NewOrder(repo.NewOrder(s), repo.NewVoucher(s)),
	})
	return r, pid, s
}

func do(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, stringReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestGuestDatHangDayDu(t *testing.T) {
	r, pid, s := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("tạo cart: status = %d, body = %s", rec.Code, rec.Body)
	}
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":2}`, pid.Hex()))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("thêm item: status = %d, body = %s", rec.Code, rec.Body)
	}

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"Quang","phone":"0900000000","address":"Hà Nội"}}`,
		cart.ID.Hex()))
	if rec.Code != http.StatusCreated {
		t.Fatalf("đặt hàng: status = %d, body = %s", rec.Code, rec.Body)
	}

	var got domain.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 300000 {
		t.Errorf("Total = %d, muốn 300000 (150000 x 2)", got.Total)
	}
	if got.Shipping.Name != "Quang" {
		t.Errorf("Shipping.Name = %q", got.Shipping.Name)
	}
	if got.Status != "pending" {
		t.Errorf("Status = %q, muốn pending", got.Status)
	}

	n, err := s.Orders().CountDocuments(context.Background(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("orders trong DB = %d, muốn 1", n)
	}
}

func TestDatHangGioRongTra400(t *testing.T) {
	r, _, _ := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"A","phone":"09","address":"X"}}`, cart.ID.Hex()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}

func TestDatHangThieuThongTinGiaoHangTra400(t *testing.T) {
	r, pid, _ := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}
	do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":1}`, pid.Hex()))

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"","phone":"","address":""}}`, cart.ID.Hex()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}

func TestThemSanPhamKhongTonTaiTra404(t *testing.T) {
	r, _, _ := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":1}`, bson.NewObjectID().Hex()))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, muốn 404", rec.Code)
	}
}

// TestDatHangGiuGiaTaiThoiDiemThemVaoGio kiểm tra CartItem snapshot giá sản
// phẩm tại thời điểm thêm vào giỏ: nếu admin sửa giá sau đó, giỏ hàng và đơn
// hàng đã đặt không được thay đổi theo giá mới.
func TestDatHangGiuGiaTaiThoiDiemThemVaoGio(t *testing.T) {
	r, pid, s := orderRouter(t)
	ctx := context.Background()

	const giaGoc = int64(150000)
	const soLuong = 2
	const giaMoi = int64(999999)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":%d}`, pid.Hex(), soLuong))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("thêm item: status = %d, body = %s", rec.Code, rec.Body)
	}

	// Mô phỏng admin sửa giá sản phẩm sau khi khách đã thêm vào giỏ.
	if _, err := s.Products().UpdateOne(ctx,
		bson.M{"_id": pid},
		bson.M{"$set": bson.M{"price": giaMoi}}); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"Quang","phone":"0900000000","address":"Hà Nội"}}`,
		cart.ID.Hex()))
	if rec.Code != http.StatusCreated {
		t.Fatalf("đặt hàng: status = %d, body = %s", rec.Code, rec.Body)
	}

	var got domain.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}

	wantTotal := giaGoc * soLuong
	if got.Total != wantTotal {
		t.Errorf("Total = %d, muốn %d (giá gốc %d x %d, KHÔNG dùng giá mới %d)",
			got.Total, wantTotal, giaGoc, soLuong, giaMoi)
	}
	if len(got.Items) != 1 {
		t.Fatalf("Items = %d phần tử, muốn 1", len(got.Items))
	}
	if got.Items[0].Price != giaGoc {
		t.Errorf("Items[0].Price = %d, muốn %d (giá tại thời điểm thêm vào giỏ, không phải giá mới %d)",
			got.Items[0].Price, giaGoc, giaMoi)
	}
}
