package service

import (
	"context"
	"fmt"
	"net/url"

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
	Q          string // từ khoá tìm theo tên; rỗng = không lọc
	Offset     int
	Limit      int
}

func (q ProductQuery) Filter() repo.ProductFilter {
	return repo.ProductFilter{CategoryID: q.CategoryID, Name: q.Q}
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

// ProductCacheKey phải chứa MỌI thứ ảnh hưởng tới kết quả — kể cả từ khoá tìm
// kiếm. Thiếu q, một request tìm kiếm sẽ ghi đè cache của listing thường và
// người dùng tiếp theo nhận về kết quả của người khác.
//
// q được escape vì nó là chuỗi tự do người dùng gõ: để nguyên thì "x:offset=99"
// dựng ra đúng key của một truy vấn khác và đọc trúng cache của nó.
func ProductCacheKey(q ProductQuery) string {
	cat := "all"
	if q.CategoryID != nil {
		cat = q.CategoryID.Hex()
	}
	return fmt.Sprintf("products:cat=%s:q=%s:offset=%d:limit=%d",
		cat, url.QueryEscape(q.Q), q.Offset, q.Limit)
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

	ps, err := c.repo.ListProducts(ctx, q.Filter(), q.Offset, q.Limit)
	if err != nil {
		return nil, err
	}
	if c.cache != nil {
		c.cache.Set(ctx, key, ps)
	}
	return ps, nil
}

// CountProducts không đi qua cache: storefront chỉ gọi nó khi đổi bộ lọc, và
// query cache là biến đo của chủ đề #4 — thêm một loại entry mới vào key space
// đó sẽ làm nhiễu hit ratio đã công bố.
func (c *Catalog) CountProducts(ctx context.Context, q ProductQuery) (int64, error) {
	return c.repo.CountProducts(ctx, q.Filter())
}

func (c *Catalog) ProductByID(ctx context.Context, id bson.ObjectID) (*domain.Product, error) {
	return c.repo.ProductByID(ctx, id)
}
