package testsupport

import (
	"context"
	"os"
	"testing"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/redis/go-redis/v9"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// Store trả về Store trỏ vào DB ecom_test và tự drop DB sau khi test xong.
func Store(t *testing.T) *repo.Store {
	t.Helper()
	ctx := context.Background()
	s, err := repo.Connect(ctx, env("MONGO_URI", "mongodb://localhost:37017"), "ecom_test")
	if err != nil {
		t.Skipf("bỏ qua: không kết nối được Mongo (%v). Chạy `make infra` trước.", err)
	}
	if err := s.DB.Drop(ctx); err != nil {
		t.Fatalf("drop db: %v", err)
	}
	t.Cleanup(func() {
		_ = s.DB.Drop(ctx)
		_ = s.Close(ctx)
	})
	return s
}

func Redis(t *testing.T) *redis.Client {
	t.Helper()
	ctx := context.Background()
	rdb, err := cache.Connect(ctx, env("REDIS_ADDR", "localhost:16379"))
	if err != nil {
		t.Skipf("bỏ qua: không kết nối được Redis (%v). Chạy `make infra` trước.", err)
	}
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flushdb: %v", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(ctx).Err()
		_ = rdb.Close()
	})
	return rdb
}
