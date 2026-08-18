package httptransport_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/seed"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func walletRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, seed.Spec{
		Categories: 1, Products: 1, Users: 0, VoucherSlots: 3,
	}); err != nil {
		t.Fatal(err)
	}

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{ID: uid, Email: "w@e.com", Name: "W"}); err != nil {
		t.Fatal(err)
	}
	const token = "wallet-token"
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: uid,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Auth:    service.NewAuth(repo.NewAuth(s), nil),
		Voucher: service.NewVoucher(repo.NewVoucher(s), config.VoucherSlot),
	})
	return r, token
}

func TestThemVoucherVaoViThanhCong(t *testing.T) {
	r, token := walletRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/wallet/vouchers",
		stringReader(`{"code":"DEALHOT90"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestThemVoucherKhongCoTokenTra401(t *testing.T) {
	r, _ := walletRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/wallet/vouchers",
		stringReader(`{"code":"DEALHOT90"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, muốn 401", rec.Code)
	}
}

func TestThemVoucherLanHaiTra409(t *testing.T) {
	r, token := walletRouter(t)

	send := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/wallet/vouchers",
			stringReader(`{"code":"DEALHOT90"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := send(); got != http.StatusCreated {
		t.Fatalf("lần 1 status = %d", got)
	}
	if got := send(); got != http.StatusConflict {
		t.Fatalf("lần 2 status = %d, muốn 409", got)
	}
}
