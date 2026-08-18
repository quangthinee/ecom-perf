package config

import (
	"fmt"
	"os"
)

const (
	VoucherBasic = "basic"
	VoucherSlot  = "slot"
)

type Config struct {
	MongoURI  string
	MongoDB   string
	RedisAddr string
	HTTPAddr  string
	GRPCAddr  string

	SessionCache bool
	QueryCache   bool
	VoucherMode  string

	AdminOrigin string
}

func Load() (Config, error) {
	sessionCacheVal := env("OPT_SESSION_CACHE", "0")
	if sessionCacheVal != "0" && sessionCacheVal != "1" {
		return Config{}, fmt.Errorf("OPT_SESSION_CACHE=%q không hợp lệ, chỉ nhận %q hoặc %q",
			sessionCacheVal, "0", "1")
	}

	queryCacheVal := env("OPT_QUERY_CACHE", "0")
	if queryCacheVal != "0" && queryCacheVal != "1" {
		return Config{}, fmt.Errorf("OPT_QUERY_CACHE=%q không hợp lệ, chỉ nhận %q hoặc %q",
			queryCacheVal, "0", "1")
	}

	c := Config{
		MongoURI:     env("MONGO_URI", "mongodb://localhost:37017"),
		MongoDB:      env("MONGO_DB", "ecom"),
		RedisAddr:    env("REDIS_ADDR", "localhost:16379"),
		HTTPAddr:     env("HTTP_ADDR", ":8080"),
		GRPCAddr:     env("GRPC_ADDR", ":9090"),
		SessionCache: sessionCacheVal == "1",
		QueryCache:   queryCacheVal == "1",
		VoucherMode:  env("OPT_VOUCHER", VoucherBasic),
		AdminOrigin:  env("ADMIN_ORIGIN", "http://localhost:5173"),
	}
	if c.VoucherMode != VoucherBasic && c.VoucherMode != VoucherSlot {
		return Config{}, fmt.Errorf("OPT_VOUCHER=%q không hợp lệ, chỉ nhận %q hoặc %q",
			c.VoucherMode, VoucherBasic, VoucherSlot)
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
