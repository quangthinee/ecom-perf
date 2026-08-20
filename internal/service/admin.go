package service

import (
	"context"
	"errors"
	"time"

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
	items, err := a.catalog.ListProducts(ctx, q.Filter(), q.Offset, q.Limit)
	if err != nil {
		return nil, 0, err
	}
	total, err := a.catalog.CountProducts(ctx, q.Filter())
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

func (a *Admin) Vouchers(ctx context.Context) ([]repo.VoucherRow, error) {
	return a.voucher.ListWithClaims(ctx)
}

func (a *Admin) CreateVoucher(ctx context.Context, code string, percent, quantity int) (*domain.Voucher, error) {
	if code == "" || percent <= 0 || percent > 100 || quantity <= 0 {
		return nil, ErrInvalidVoucher
	}
	return a.voucher.Create(ctx, code, percent, quantity)
}

// Cửa sổ và số dòng của trang Tổng quan. Cắt top ở đây chứ không ở frontend:
// gửi cả 200 danh mục về rồi mới bỏ đi 192 dòng là lãng phí băng thông cho một
// biểu đồ chỉ vẽ được vài thanh.
const (
	statsDays       = 14
	topCategories   = 8
	topVoucherCodes = 5
)

// StatsTotals là hàng số liệu tổng ở đầu trang Tổng quan.
type StatsTotals struct {
	Products   int64 `json:"products"`
	Categories int64 `json:"categories"`
	Orders     int64 `json:"orders"`
	Revenue    int64 `json:"revenue"`
}

// Stats là toàn bộ dữ liệu trang Tổng quan, gom trong một response để trang chỉ
// phải gọi một request thay vì năm.
type Stats struct {
	Totals         StatsTotals          `json:"totals"`
	OrdersDaily    []repo.DailyOrders   `json:"ordersDaily"`
	OrdersByStatus []repo.StatusCount   `json:"ordersByStatus"`
	TopCategories  []repo.CategoryCount `json:"topCategories"`
	TopVouchers    []repo.VoucherClaims `json:"topVouchers"`
}

func (a *Admin) Stats(ctx context.Context) (*Stats, error) {
	products, err := a.catalog.CountProducts(ctx, repo.ProductFilter{})
	if err != nil {
		return nil, err
	}
	categories, err := a.catalog.CountCategories(ctx)
	if err != nil {
		return nil, err
	}
	totals, err := a.order.Totals(ctx)
	if err != nil {
		return nil, err
	}
	byStatus, err := a.order.CountByStatus(ctx)
	if err != nil {
		return nil, err
	}
	topCats, err := a.catalog.ProductsPerCategory(ctx, topCategories)
	if err != nil {
		return nil, err
	}
	topVouchers, err := a.voucher.TopClaimed(ctx, topVoucherCodes)
	if err != nil {
		return nil, err
	}

	end := nowUTC()
	// Lùi statsDays-1 ngày rồi cắt về 00:00 UTC: ngày đầu của chuỗi phải được
	// lấy TRỌN VẸN. Nếu $match từ đúng thời điểm hiện tại của 13 ngày trước thì
	// cột đầu tiên sẽ thiếu phần đầu ngày và thấp giả tạo.
	since := startOfDayUTC(end.AddDate(0, 0, -(statsDays - 1)))
	daily, err := a.order.DailySince(ctx, since)
	if err != nil {
		return nil, err
	}

	return &Stats{
		Totals: StatsTotals{
			Products: products, Categories: categories,
			Orders: totals.Orders, Revenue: totals.Revenue,
		},
		OrdersDaily:    fillMissingDays(daily, since, statsDays),
		OrdersByStatus: byStatus,
		TopCategories:  topCats,
		TopVouchers:    topVouchers,
	}, nil
}

func startOfDayUTC(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// fillMissingDays biến kết quả thưa của Mongo thành chuỗi `days` ngày liên tục
// bắt đầu từ `since`. Ngày không có đơn thành 0 chứ không bị bỏ trống — biểu đồ
// cột cần trục thời gian đều nhau, nếu nhảy cóc ngày thì hình dạng sai lệch.
func fillMissingDays(rows []repo.DailyOrders, since time.Time, days int) []repo.DailyOrders {
	byDate := make(map[string]repo.DailyOrders, len(rows))
	for _, r := range rows {
		byDate[r.Date] = r
	}
	out := make([]repo.DailyOrders, days)
	for i := range out {
		date := since.AddDate(0, 0, i).Format(time.DateOnly)
		if r, ok := byDate[date]; ok {
			out[i] = r
		} else {
			out[i] = repo.DailyOrders{Date: date}
		}
	}
	return out
}
