package config_test

import (
	"testing"

	"github.com/quangthine/ecom-perf/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	c, err := config.Load()
	if err != nil {
		t.Fatalf("Load() lỗi: %v", err)
	}
	if c.MongoDB != "ecom" {
		t.Errorf("MongoDB = %q, muốn ecom", c.MongoDB)
	}
	if c.SessionCache || c.QueryCache {
		t.Error("mặc định cả hai cache phải tắt")
	}
	if c.VoucherMode != config.VoucherBasic {
		t.Errorf("VoucherMode = %q, muốn basic", c.VoucherMode)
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
