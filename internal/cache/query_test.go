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

func TestQueryCacheRoundTrip(t *testing.T) {
	ctx := context.Background()
	c := cache.NewQuery(testsupport.Redis(t), time.Minute)

	if _, ok := c.Get(ctx, "products:cat=all:offset=0:limit=100"); ok {
		t.Fatal("muốn miss ở lần đầu")
	}

	ps := []domain.Product{{ID: bson.NewObjectID(), Name: "P", Price: 9}}
	c.Set(ctx, "products:cat=all:offset=0:limit=100", ps)

	got, ok := c.Get(ctx, "products:cat=all:offset=0:limit=100")
	if !ok {
		t.Fatal("muốn hit")
	}
	if len(got) != 1 || got[0].Name != "P" {
		t.Fatalf("got = %+v", got)
	}
}

func TestQueryCacheInvalidateXoaHetKeyProducts(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewQuery(rdb, time.Minute)

	c.Set(ctx, "products:cat=a:offset=0:limit=20", []domain.Product{{Name: "x"}})
	c.Set(ctx, "products:cat=b:offset=0:limit=20", []domain.Product{{Name: "y"}})
	if err := rdb.Set(ctx, "sess:giu-lai", "v", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}

	if err := c.InvalidateProducts(ctx); err != nil {
		t.Fatal(err)
	}

	if n, _ := rdb.Exists(ctx, "products:cat=a:offset=0:limit=20").Result(); n != 0 {
		t.Error("key products còn sót")
	}
	if n, _ := rdb.Exists(ctx, "sess:giu-lai").Result(); n != 1 {
		t.Error("InvalidateProducts không được đụng key sess:")
	}
}

func TestQueryCacheRongVanDuocCache(t *testing.T) {
	// Danh mục rỗng cũng phải được cache, nếu không sẽ dội hết vào DB.
	ctx := context.Background()
	c := cache.NewQuery(testsupport.Redis(t), time.Minute)

	c.Set(ctx, "products:cat=rong:offset=0:limit=20", []domain.Product{})
	got, ok := c.Get(ctx, "products:cat=rong:offset=0:limit=20")
	if !ok {
		t.Fatal("kết quả rỗng vẫn phải là hit")
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, muốn 0", len(got))
	}
}
