package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSessionCacheMissRoiHit(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewSession(rdb, time.Minute)

	if _, ok := c.Get(ctx, "chua-co"); ok {
		t.Fatal("muốn miss ở lần đầu")
	}

	u := &domain.User{ID: bson.NewObjectID(), Email: "a@b.com", Name: "A"}
	c.Set(ctx, "tok", u)

	got, ok := c.Get(ctx, "tok")
	if !ok {
		t.Fatal("muốn hit sau khi Set")
	}
	if got.ID != u.ID || got.Email != u.Email {
		t.Fatalf("got = %+v, muốn %+v", got, u)
	}
}

func TestSessionCacheDatDungKeyVaTTL(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewSession(rdb, 30*time.Second)

	c.Set(ctx, "tok", &domain.User{ID: bson.NewObjectID(), Email: "a@b.com"})

	ttl, err := rdb.TTL(ctx, "sess:tok").Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("TTL = %v, muốn trong khoảng (0, 30s]", ttl)
	}
}

func TestSessionCacheDuLieuHongThiCoiNhuMiss(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewSession(rdb, time.Minute)

	if err := rdb.Set(ctx, "sess:tok", "{khong-phai-json", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Get(ctx, "tok"); ok {
		t.Fatal("JSON hỏng phải coi như miss, không được panic")
	}
}
