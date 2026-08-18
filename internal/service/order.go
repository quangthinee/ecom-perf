package service

import (
	"context"
	"errors"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrEmptyCart       = errors.New("giỏ hàng rỗng")
	ErrInvalidShipping = errors.New("thiếu thông tin giao hàng")
	ErrInvalidQuantity = errors.New("số lượng phải lớn hơn 0")
)

type Order struct{ repo *repo.Order }

func NewOrder(r *repo.Order) *Order { return &Order{repo: r} }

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

func (o *Order) Place(ctx context.Context, cartID bson.ObjectID, sh domain.Shipping) (*domain.Order, error) {
	if sh.Name == "" || sh.Phone == "" || sh.Address == "" {
		return nil, ErrInvalidShipping
	}
	cart, err := o.repo.CartByID(ctx, cartID)
	if err != nil {
		return nil, err
	}
	if len(cart.Items) == 0 {
		return nil, ErrEmptyCart
	}

	var total int64
	for _, it := range cart.Items {
		total += it.Price * int64(it.Qty)
	}

	ord := domain.Order{
		ID:        bson.NewObjectID(),
		Items:     cart.Items,
		Shipping:  sh,
		Total:     total,
		Status:    "pending",
		CreatedAt: nowUTC(),
	}
	if err := o.repo.CreateOrder(ctx, ord); err != nil {
		return nil, err
	}
	return &ord, nil
}
