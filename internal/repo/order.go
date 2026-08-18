package repo

import (
	"context"
	"errors"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Order struct{ s *Store }

func NewOrder(s *Store) *Order { return &Order{s: s} }

func (o *Order) CreateCart(ctx context.Context) (*domain.Cart, error) {
	c := domain.Cart{ID: bson.NewObjectID(), Items: []domain.CartItem{}, CreatedAt: nowUTC()}
	if _, err := o.s.Carts().InsertOne(ctx, c); err != nil {
		return nil, err
	}
	return &c, nil
}

func (o *Order) CartByID(ctx context.Context, id bson.ObjectID) (*domain.Cart, error) {
	var c domain.Cart
	err := o.s.Carts().FindOne(ctx, bson.M{"_id": id}).Decode(&c)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (o *Order) AddItem(ctx context.Context, cartID bson.ObjectID, it domain.CartItem) error {
	res, err := o.s.Carts().UpdateOne(ctx,
		bson.M{"_id": cartID},
		bson.M{"$push": bson.M{"items": it}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (o *Order) ProductByID(ctx context.Context, id bson.ObjectID) (*domain.Product, error) {
	var p domain.Product
	err := o.s.Products().FindOne(ctx, bson.M{"_id": id}).Decode(&p)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (o *Order) CreateOrder(ctx context.Context, ord domain.Order) error {
	_, err := o.s.Orders().InsertOne(ctx, ord)
	return err
}

func (o *Order) ListOrders(ctx context.Context, limit int) ([]domain.Order, error) {
	cur, err := o.s.Orders().Find(ctx, bson.M{}, findRecent(limit))
	if err != nil {
		return nil, err
	}
	out := []domain.Order{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
