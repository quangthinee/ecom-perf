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

func authRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{
		ID: uid, Email: "a@example.com", Name: "A", PasswordHash: "x",
	}); err != nil {
		t.Fatal(err)
	}
	const token = "token-hop-le"
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: uid,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
		Auth:    service.NewAuth(repo.NewAuth(s), nil),
	})
	return r, token
}

func TestProductsKhongCoTokenVanTra200(t *testing.T) {
	r, _ := authRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200 — auth phải là tuỳ chọn", rec.Code)
	}
}

func TestProductsTokenHopLeTra200(t *testing.T) {
	r, token := authRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestProductsTokenSaiTra401(t *testing.T) {
	r, _ := authRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req.Header.Set("Authorization", "Bearer token-bay-ba")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, muốn 401", rec.Code)
	}
}

// TestProductsMongoLoiTra500KhongPhai401 mô phỏng sự cố hạ tầng (Mongo mất
// kết nối) giữa lúc chạy: OptionalAuth phải trả 500, không phải 401 —
// trước bản vá, mọi lỗi từ UserByToken (kể cả lỗi hạ tầng) đều bị gộp thành
// "token không hợp lệ", khiến một sự cố Mongo hiện ra như hàng loạt lỗi xác
// thực trong log k6, không có tín hiệu gì cho biết Mongo đang lỗi.
func TestProductsMongoLoiTra500KhongPhai401(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{
		ID: uid, Email: "b@example.com", Name: "B", PasswordHash: "x",
	}); err != nil {
		t.Fatal(err)
	}
	const token = "token-se-mat-ket-noi"
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: uid,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
		Auth:    service.NewAuth(repo.NewAuth(s), nil),
	})

	// Ngắt kết nối Mongo để FindOne trả về lỗi kết nối thay vì mongo.ErrNoDocuments.
	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, muốn 500 — lỗi hạ tầng không được lẫn với lỗi xác thực", rec.Code)
	}
}

func TestLoginTraToken(t *testing.T) {
	r, _ := authRouter(t)
	body := `{"email":"a@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", stringReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Token == "" {
		t.Fatal("token rỗng")
	}
}
