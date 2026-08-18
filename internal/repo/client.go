package repo

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Store struct {
	Client *mongo.Client
	DB     *mongo.Database
}

func Connect(ctx context.Context, uri, dbName string) (*Store, error) {
	cl, err := mongo.Connect(options.Client().ApplyURI(uri).SetMaxPoolSize(200))
	if err != nil {
		return nil, fmt.Errorf("mongo connect: %w", err)
	}
	if err := cl.Ping(ctx, nil); err != nil {
		return nil, fmt.Errorf("mongo ping: %w", err)
	}
	return &Store{Client: cl, DB: cl.Database(dbName)}, nil
}

func (s *Store) Close(ctx context.Context) error { return s.Client.Disconnect(ctx) }

func nowUTC() time.Time { return time.Now().UTC() }

func findRecent(limit int) options.Lister[options.FindOptions] {
	return options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetLimit(int64(limit))
}

func (s *Store) Categories() *mongo.Collection   { return s.DB.Collection("categories") }
func (s *Store) Products() *mongo.Collection     { return s.DB.Collection("products") }
func (s *Store) Users() *mongo.Collection        { return s.DB.Collection("users") }
func (s *Store) Sessions() *mongo.Collection     { return s.DB.Collection("sessions") }
func (s *Store) Carts() *mongo.Collection        { return s.DB.Collection("carts") }
func (s *Store) Orders() *mongo.Collection       { return s.DB.Collection("orders") }
func (s *Store) Vouchers() *mongo.Collection     { return s.DB.Collection("vouchers") }
func (s *Store) VoucherSlots() *mongo.Collection { return s.DB.Collection("voucher_slots") }
func (s *Store) UserVouchers() *mongo.Collection { return s.DB.Collection("user_vouchers") }

// EnsureBaseIndexes tạo mọi index PHẢI tồn tại ở cả chế độ Cơ bản lẫn Cải tiến.
// Index products.categoryId cố tình KHÔNG có ở đây: nó là biến của chủ đề #1
// và do script bench tạo/xoá.
func (s *Store) EnsureBaseIndexes(ctx context.Context) error {
	specs := []struct {
		coll  *mongo.Collection
		model mongo.IndexModel
	}{
		{s.Categories(), mongo.IndexModel{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true),
		}},
		{s.Users(), mongo.IndexModel{
			Keys:    bson.D{{Key: "email", Value: 1}},
			Options: options.Index().SetUnique(true),
		}},
		{s.Sessions(), mongo.IndexModel{
			Keys:    bson.D{{Key: "token", Value: 1}},
			Options: options.Index().SetUnique(true),
		}},
		{s.Vouchers(), mongo.IndexModel{
			Keys:    bson.D{{Key: "code", Value: 1}},
			Options: options.Index().SetUnique(true),
		}},
		{s.VoucherSlots(), mongo.IndexModel{
			Keys: bson.D{{Key: "voucherId", Value: 1}, {Key: "userId", Value: 1}},
		}},
		{s.UserVouchers(), mongo.IndexModel{
			Keys:    bson.D{{Key: "userId", Value: 1}, {Key: "voucherId", Value: 1}},
			Options: options.Index().SetUnique(true),
		}},
	}
	for _, sp := range specs {
		if _, err := sp.coll.Indexes().CreateOne(ctx, sp.model); err != nil {
			return fmt.Errorf("create index on %s: %w", sp.coll.Name(), err)
		}
	}
	return nil
}
