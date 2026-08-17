package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/testsupport"
)

func TestRedisRoundTrip(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)

	if err := rdb.Set(ctx, "k", "v", time.Minute).Err(); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := rdb.Get(ctx, "k").Result()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "v" {
		t.Fatalf("Get = %q, muốn v", got)
	}
}
