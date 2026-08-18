package testsupport

import (
	"context"
	"fmt"
	"net"
	"os"
	"testing"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/redis/go-redis/v9"
)

// Mỗi package test biên dịch thành một binary riêng, chạy trong tiến trình riêng,
// và `go test ./...` chạy chúng SONG SONG. Nếu dùng chung một tên DB thì package
// này có thể Drop database giữa lúc package kia đang chạy test. Gắn PID vào tên
// để mỗi binary có DB độc lập.
var testDBName = fmt.Sprintf("ecom_test_%d", os.Getpid())

// forbiddenRedisPort là cổng Redis của stack cxg-infra không liên quan trên
// máy này. testsupport.Redis gọi FLUSHDB nên tuyệt đối không được trỏ vào đó.
const forbiddenRedisPort = "6379"

// isForbiddenRedisAddr báo true nếu addr trỏ tới cổng Redis của cxg-infra
// (6379) thay vì cổng riêng của ecom-perf (16379).
func isForbiddenRedisAddr(addr string) bool {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	return port == forbiddenRedisPort
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// Store trả về Store trỏ vào một DB riêng cho tiến trình test hiện tại
// (ecom_test_<pid>) và tự drop DB sau khi test xong.
func Store(t *testing.T) *repo.Store {
	t.Helper()
	ctx := context.Background()
	s, err := repo.Connect(ctx, env("MONGO_URI", "mongodb://localhost:37017"), testDBName)
	if err != nil {
		t.Skipf("bỏ qua: không kết nối được Mongo (%v). Chạy `make infra` trước.", err)
	}
	t.Cleanup(func() {
		_ = s.DB.Drop(ctx)
		_ = s.Close(ctx)
	})
	if err := s.DB.Drop(ctx); err != nil {
		t.Fatalf("drop db: %v", err)
	}
	return s
}

func Redis(t *testing.T) *redis.Client {
	t.Helper()
	addr := env("REDIS_ADDR", "localhost:16379")
	if isForbiddenRedisAddr(addr) {
		t.Fatalf("từ chối kết nối tới %q: cổng 6379 thuộc Redis của dự án khác (cxg-infra), "+
			"trong khi helper này gọi FLUSHDB. Dùng localhost:16379 (cổng riêng của ecom-perf).", addr)
	}
	ctx := context.Background()
	rdb, err := cache.Connect(ctx, addr)
	if err != nil {
		t.Skipf("bỏ qua: không kết nối được Redis (%v). Chạy `make infra` trước.", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(ctx).Err()
		_ = rdb.Close()
	})
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flushdb: %v", err)
	}
	return rdb
}
