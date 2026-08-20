package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrEmptyCart       = errors.New("giỏ hàng rỗng")
	ErrInvalidShipping = errors.New("thiếu thông tin giao hàng")
	ErrInvalidQuantity = errors.New("số lượng phải lớn hơn 0")
	// Hai lỗi voucher có sentinel riêng thay vì để lọt repo.ErrNotFound ra
	// ngoài: CartByID cũng trả ErrNotFound, nên nếu không tách, một mã giảm gõ
	// sai sẽ hiện thành "không tìm thấy giỏ hàng".
	ErrVoucherNotFound = errors.New("mã giảm giá không tồn tại")
	ErrVoucherSoldOut  = errors.New("mã giảm giá đã hết suất")
)

type Order struct {
	repo    *repo.Order
	voucher *repo.Voucher
}

func NewOrder(r *repo.Order, v *repo.Voucher) *Order { return &Order{repo: r, voucher: v} }

// PlaceRequest gom tham số của Place. Dùng struct thay vì thêm dần tham số:
// cartID, shipping và mã giảm giá là ba thứ độc lập, và danh sách tham số kiểu
// (ctx, id, shipping, code) rất dễ bị hoán nhầm chỗ khi thêm cái thứ tư.
type PlaceRequest struct {
	CartID      bson.ObjectID
	Shipping    domain.Shipping
	VoucherCode string // rỗng = không dùng mã
}

func (o *Order) CreateCart(ctx context.Context) (*domain.Cart, error) {
	return o.repo.CreateCart(ctx)
}

// AddItem snapshot tên và giá tại thời điểm thêm vào giỏ, để đơn hàng
// không thay đổi khi admin sửa giá sản phẩm sau đó.
func (o *Order) AddItem(ctx context.Context, cartID, productID bson.ObjectID, qty int) error {
	if qty <= 0 {
		return ErrInvalidQuantity
	}
	p, err := o.repo.ProductByID(ctx, productID)
	if err != nil {
		return err
	}
	return o.repo.AddItem(ctx, cartID, domain.CartItem{
		ProductID: p.ID, Name: p.Name, Price: p.Price, Qty: qty,
	})
}

func (o *Order) Place(ctx context.Context, req PlaceRequest) (*domain.Order, error) {
	if req.Shipping.Name == "" || req.Shipping.Phone == "" || req.Shipping.Address == "" {
		return nil, ErrInvalidShipping
	}
	cart, err := o.repo.CartByID(ctx, req.CartID)
	if err != nil {
		return nil, err
	}
	// Mọi thứ có thể làm đơn hỏng đều phải bị chặn TRƯỚC khi tiêu suất voucher —
	// một cú bấm nhầm trên giỏ rỗng không được phép đốt mất một suất của mã có
	// số lượng giới hạn.
	if len(cart.Items) == 0 {
		return nil, ErrEmptyCart
	}

	var subtotal int64
	for _, it := range cart.Items {
		subtotal += it.Price * int64(it.Qty)
	}

	var discount int64
	if req.VoucherCode != "" {
		vc, err := o.voucher.Redeem(ctx, req.VoucherCode)
		switch {
		case errors.Is(err, repo.ErrNotFound):
			return nil, ErrVoucherNotFound
		case errors.Is(err, repo.ErrSoldOut):
			return nil, ErrVoucherSoldOut
		case err != nil:
			return nil, err
		}
		// Chia nguyên, phần lẻ nghiêng về phía cửa hàng — không có tiền tệ nào
		// nhỏ hơn 1 đồng để mà làm tròn lên.
		discount = subtotal * int64(vc.DiscountPercent) / 100
	}

	ord := domain.Order{
		ID:          bson.NewObjectID(),
		Items:       cart.Items,
		Shipping:    req.Shipping,
		Total:       subtotal - discount,
		Discount:    discount,
		VoucherCode: req.VoucherCode,
		Status:      "pending",
		CreatedAt:   nowUTC(),
	}
	if err := o.repo.CreateOrder(ctx, ord); err != nil {
		// Suất voucher đã bị tiêu ở trên nhưng đơn không ghi được — trả suất lại,
		// nếu không hạn mức hụt đi mà không có đơn nào tương ứng. Cùng ý đồ với
		// ReleaseSlot ở luồng nhận mã.
		if req.VoucherCode != "" {
			if relErr := o.voucher.ReleaseVoucher(ctx, req.VoucherCode); relErr != nil {
				return nil, fmt.Errorf("ghi đơn lỗi (%v) và trả lại suất voucher cũng lỗi: %w", err, relErr)
			}
		}
		return nil, err
	}
	return &ord, nil
}
