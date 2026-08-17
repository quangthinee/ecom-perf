package repo_test

import (
	"context"
	"testing"

	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestEnsureBaseIndexes(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if err := s.EnsureBaseIndexes(ctx); err != nil {
		t.Fatalf("EnsureBaseIndexes: %v", err)
	}

	cur, err := s.UserVouchers().Indexes().List(ctx)
	if err != nil {
		t.Fatalf("list indexes: %v", err)
	}
	var idx []bson.M
	if err := cur.All(ctx, &idx); err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, i := range idx {
		if i["name"] == "userId_1_voucherId_1" {
			found = true
			if u, _ := i["unique"].(bool); !u {
				t.Error("index userId+voucherId phải unique")
			}
		}
	}
	if !found {
		t.Error("thiếu index userId_1_voucherId_1 trên user_vouchers")
	}
}

func TestEnsureBaseIndexesKhongTaoIndexCategoryIdCuaProducts(t *testing.T) {
	// Index products.categoryId là biến của chủ đề #1, chỉ script bench mới được tạo.
	ctx := context.Background()
	s := testsupport.Store(t)

	if err := s.EnsureBaseIndexes(ctx); err != nil {
		t.Fatalf("EnsureBaseIndexes: %v", err)
	}

	cur, err := s.Products().Indexes().List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var idx []bson.M
	if err := cur.All(ctx, &idx); err != nil {
		t.Fatal(err)
	}
	for _, i := range idx {
		if i["name"] == "categoryId_1" {
			t.Fatal("EnsureBaseIndexes không được tạo index categoryId_1")
		}
	}
}
