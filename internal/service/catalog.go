package service

import (
	"context"
	"fmt"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	defaultLimit = 20
	maxLimit     = 1000 // chủ đề #2 bench đúng limit=1000
)

type ProductQuery struct {
	CategoryID *bson.ObjectID
	Offset     int
	Limit      int
}

func (q *ProductQuery) Normalize() {
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Limit <= 0 {
		q.Limit = defaultLimit
	}
	if q.Limit > maxLimit {
		q.Limit = maxLimit
	}
}

type ProductCache interface {
	Get(ctx context.Context, key string) ([]domain.Product, bool)
	Set(ctx context.Context, key string, ps []domain.Product)
}

func ProductCacheKey(q ProductQuery) string {
	cat := "all"
	if q.CategoryID != nil {
		cat = q.CategoryID.Hex()
	}
	return fmt.Sprintf("products:cat=%s:offset=%d:limit=%d", cat, q.Offset, q.Limit)
}

type Catalog struct {
	repo  *repo.Catalog
	cache ProductCache
}

func NewCatalog(r *repo.Catalog, c ProductCache) *Catalog {
	return &Catalog{repo: r, cache: c}
}

func (c *Catalog) Categories(ctx context.Context) ([]domain.Category, error) {
	return c.repo.ListCategories(ctx)
}

func (c *Catalog) Products(ctx context.Context, q ProductQuery) ([]domain.Product, error) {
	q.Normalize()

	key := ""
	if c.cache != nil {
		key = ProductCacheKey(q)
		if ps, ok := c.cache.Get(ctx, key); ok {
			return ps, nil
		}
	}

	ps, err := c.repo.ListProducts(ctx, q.CategoryID, q.Offset, q.Limit)
	if err != nil {
		return nil, err
	}
	if c.cache != nil {
		c.cache.Set(ctx, key, ps)
	}
	return ps, nil
}
