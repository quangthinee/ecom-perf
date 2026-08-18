package repo

import (
	"context"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Catalog struct{ s *Store }

func NewCatalog(s *Store) *Catalog { return &Catalog{s: s} }

func (c *Catalog) ListCategories(ctx context.Context) ([]domain.Category, error) {
	cur, err := c.s.Categories().Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	out := []domain.Category{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListProducts lọc theo categoryID nếu khác nil. Đây là truy vấn trung tâm của
// chủ đề #1: khi products.categoryId chưa có index, Mongo phải COLLSCAN toàn bộ.
func (c *Catalog) ListProducts(ctx context.Context, categoryID *bson.ObjectID, offset, limit int) ([]domain.Product, error) {
	filter := bson.M{}
	if categoryID != nil {
		filter["categoryId"] = *categoryID
	}
	opts := options.Find().
		SetSkip(int64(offset)).
		SetLimit(int64(limit)).
		SetSort(bson.D{{Key: "_id", Value: 1}})

	cur, err := c.s.Products().Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	out := []domain.Product{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Catalog) CountProducts(ctx context.Context, categoryID *bson.ObjectID) (int64, error) {
	filter := bson.M{}
	if categoryID != nil {
		filter["categoryId"] = *categoryID
	}
	return c.s.Products().CountDocuments(ctx, filter)
}
