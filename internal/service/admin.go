package service

import (
	"context"
	"errors"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
)

var ErrInvalidVoucher = errors.New("mã, phần trăm giảm hoặc số lượng không hợp lệ")

const defaultOrderLimit = 50

// Admin nhận thẳng *repo.Catalog thay vì *service.Catalog (là service đi kèm
// Redis query cache). Đây là lựa chọn cố ý: trang quản trị không được phép trả
// dữ liệu sản phẩm cũ từ cache, và cũng không nên tạo thêm entry trong cache
// key space vốn dành cho khách hàng.
type Admin struct {
	catalog *repo.Catalog
	order   *repo.Order
	voucher *repo.Voucher
}

func NewAdmin(c *repo.Catalog, o *repo.Order, v *repo.Voucher) *Admin {
	return &Admin{catalog: c, order: o, voucher: v}
}

func (a *Admin) Products(ctx context.Context, q ProductQuery) ([]domain.Product, int64, error) {
	q.Normalize()
	items, err := a.catalog.ListProducts(ctx, q.CategoryID, q.Offset, q.Limit)
	if err != nil {
		return nil, 0, err
	}
	total, err := a.catalog.CountProducts(ctx, q.CategoryID)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (a *Admin) Categories(ctx context.Context) ([]domain.Category, error) {
	return a.catalog.ListCategories(ctx)
}

func (a *Admin) Orders(ctx context.Context, limit int) ([]domain.Order, error) {
	if limit <= 0 || limit > 500 {
		limit = defaultOrderLimit
	}
	return a.order.ListOrders(ctx, limit)
}

func (a *Admin) CreateVoucher(ctx context.Context, code string, percent, quantity int) (*domain.Voucher, error) {
	if code == "" || percent <= 0 || percent > 100 || quantity <= 0 {
		return nil, ErrInvalidVoucher
	}
	return a.voucher.Create(ctx, code, percent, quantity)
}
