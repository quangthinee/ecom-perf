package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/redis/go-redis/v9"
)

const (
	QueryTTL      = 60 * time.Second
	productPrefix = "products:"
)

type Query struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewQuery(rdb *redis.Client, ttl time.Duration) *Query {
	return &Query{rdb: rdb, ttl: ttl}
}

func (q *Query) Get(ctx context.Context, key string) ([]domain.Product, bool) {
	b, err := q.rdb.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var ps []domain.Product
	if err := json.Unmarshal(b, &ps); err != nil {
		return nil, false
	}
	return ps, true
}

func (q *Query) Set(ctx context.Context, key string, ps []domain.Product) {
	b, err := json.Marshal(ps)
	if err != nil {
		return
	}
	_ = q.rdb.Set(ctx, key, b, q.ttl).Err()
}

// InvalidateProducts dùng SCAN thay cho KEYS để không block Redis.
func (q *Query) InvalidateProducts(ctx context.Context) error {
	var cursor uint64
	for {
		keys, next, err := q.rdb.Scan(ctx, cursor, productPrefix+"*", 500).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := q.rdb.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		if next == 0 {
			return nil
		}
		cursor = next
	}
}
