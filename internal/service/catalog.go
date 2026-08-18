package service

import (
	"context"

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

type Catalog struct{ repo *repo.Catalog }

func NewCatalog(r *repo.Catalog) *Catalog { return &Catalog{repo: r} }

func (c *Catalog) Categories(ctx context.Context) ([]domain.Category, error) {
	return c.repo.ListCategories(ctx)
}

func (c *Catalog) Products(ctx context.Context, q ProductQuery) ([]domain.Product, error) {
	q.Normalize()
	return c.repo.ListProducts(ctx, q.CategoryID, q.Offset, q.Limit)
}
