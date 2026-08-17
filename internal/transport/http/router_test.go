package httptransport_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
)

func TestHealthz(t *testing.T) {
	r := httptransport.NewRouter(httptransport.Deps{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200", rec.Code)
	}
	if got := rec.Body.String(); got != `{"status":"ok"}` {
		t.Fatalf("body = %q", got)
	}
}
