package repo

import (
	"context"
	"errors"
	"regexp"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ProductFilter gom các điều kiện lọc sản phẩm. Dùng struct thay vì thêm tham
// số vào ListProducts/CountProducts để hai hàm này không phình dần thành một
// dãy tham số vô danh mỗi lần có thêm bộ lọc mới.
type ProductFilter struct {
	CategoryID *bson.ObjectID
	Name       string // khớp chuỗi con, không phân biệt hoa thường; rỗng = bỏ qua
}

// toBSON dựng filter Mongo. Name đi qua regexp.QuoteMeta trước khi thành regex:
// người dùng gõ gì vào ô tìm kiếm cũng chỉ được hiểu là chuỗi ký tự thường.
// Không escape thì "(" làm Mongo trả lỗi cú pháp regex, ".*" biến thành
// khớp-tất-cả, và một chuỗi lồng nhau kiểu "(a+)+" mở đường cho ReDoS.
//
// Cố ý KHÔNG có index nào đỡ cho truy vấn này. products là collection mà chủ
// đề #1 đang đo (bench tạo/xoá đúng index categoryId_1 theo tên), thêm text
// index vào đây là làm lệch điều kiện đo đã công bố trong bench/report.md.
// COLLSCAN trên 15.000 document là vài ms — đủ cho ô tìm kiếm của storefront.
func (f ProductFilter) toBSON() bson.M {
	out := bson.M{}
	if f.CategoryID != nil {
		out["categoryId"] = *f.CategoryID
	}
	if f.Name != "" {
		out["name"] = bson.M{"$regex": regexp.QuoteMeta(f.Name), "$options": "i"}
	}
	return out
}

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

// ListProducts lọc theo ProductFilter. Đây là truy vấn trung tâm của chủ đề #1:
// khi products.categoryId chưa có index, Mongo phải COLLSCAN toàn bộ.
func (c *Catalog) ListProducts(ctx context.Context, f ProductFilter, offset, limit int) ([]domain.Product, error) {
	filter := f.toBSON()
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

func (c *Catalog) CountProducts(ctx context.Context, f ProductFilter) (int64, error) {
	return c.s.Products().CountDocuments(ctx, f.toBSON())
}

func (c *Catalog) ProductByID(ctx context.Context, id bson.ObjectID) (*domain.Product, error) {
	var p domain.Product
	err := c.s.Products().FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}
