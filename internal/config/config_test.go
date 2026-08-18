package config_test

import (
	"testing"

	"github.com/quangthine/ecom-perf/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	// Cô lập khỏi môi trường xung quanh: orchestrator bench export các biến
	// OPT_*/MONGO_URI/... thật cho toàn bộ shell, nên nếu test này đọc env
	// thật thì `make test` chạy từ shell đó sẽ fail giả (đã kiểm chứng với
	// OPT_QUERY_CACHE=1 MONGO_URI=... go test ./internal/config/).
	t.Setenv("MONGO_URI", "mongodb://localhost:37017")
	t.Setenv("MONGO_DB", "ecom")
	t.Setenv("REDIS_ADDR", "localhost:16379")
	t.Setenv("HTTP_ADDR", ":8080")
	t.Setenv("GRPC_ADDR", ":9090")
	t.Setenv("OPT_SESSION_CACHE", "0")
	t.Setenv("OPT_QUERY_CACHE", "0")
	t.Setenv("OPT_VOUCHER", config.VoucherBasic)
	t.Setenv("ADMIN_ORIGIN", "http://localhost:5173")

	c, err := config.Load()
	if err != nil {
		t.Fatalf("Load() lỗi: %v", err)
	}
	if c.MongoDB != "ecom" {
		t.Errorf("MongoDB = %q, muốn ecom", c.MongoDB)
	}
	if c.MongoURI != "mongodb://localhost:37017" {
		t.Errorf("MongoURI = %q, muốn mongodb://localhost:37017", c.MongoURI)
	}
	if c.RedisAddr != "localhost:16379" {
		t.Errorf("RedisAddr = %q, muốn localhost:16379", c.RedisAddr)
	}
	if c.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, muốn :8080", c.HTTPAddr)
	}
	if c.GRPCAddr != ":9090" {
		t.Errorf("GRPCAddr = %q, muốn :9090", c.GRPCAddr)
	}
	if c.SessionCache || c.QueryCache {
		t.Error("mặc định cả hai cache phải tắt")
	}
	if c.VoucherMode != config.VoucherBasic {
		t.Errorf("VoucherMode = %q, muốn basic", c.VoucherMode)
	}
	if c.AdminOrigin != "http://localhost:5173" {
		t.Errorf("AdminOrigin = %q, muốn http://localhost:5173", c.AdminOrigin)
	}
}

func TestLoadFlagsOn(t *testing.T) {
	t.Setenv("OPT_SESSION_CACHE", "1")
	t.Setenv("OPT_QUERY_CACHE", "1")
	t.Setenv("OPT_VOUCHER", "slot")

	c, err := config.Load()
	if err != nil {
		t.Fatalf("Load() lỗi: %v", err)
	}
	if !c.SessionCache || !c.QueryCache {
		t.Error("cả hai cache phải bật")
	}
	if c.VoucherMode != config.VoucherSlot {
		t.Errorf("VoucherMode = %q, muốn slot", c.VoucherMode)
	}
}

func TestLoadRejectsUnknownVoucherMode(t *testing.T) {
	t.Setenv("OPT_VOUCHER", "turbo")
	if _, err := config.Load(); err == nil {
		t.Fatal("muốn lỗi khi OPT_VOUCHER không hợp lệ")
	}
}

func TestLoadRejectsInvalidSessionCache(t *testing.T) {
	t.Setenv("OPT_SESSION_CACHE", "true")
	if _, err := config.Load(); err == nil {
		t.Fatal("muốn lỗi khi OPT_SESSION_CACHE không hợp lệ")
	}
}

func TestLoadRejectsInvalidQueryCache(t *testing.T) {
	t.Setenv("OPT_QUERY_CACHE", "yes")
	if _, err := config.Load(); err == nil {
		t.Fatal("muốn lỗi khi OPT_QUERY_CACHE không hợp lệ")
	}
}
