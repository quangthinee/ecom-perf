package repo_test

import (
	"context"
	"testing"

	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// TestEnsureBaseIndexes bảo vệ cam kết ở spec §4: mọi index dưới đây PHẢI tồn
// tại ở cả hai chế độ bench (Cơ bản lẫn Cải tiến). cmd/server/main.go gọi
// EnsureBaseIndexes ngay sau khi kết nối Mongo; nếu một index nào đó biến
// mất khỏi danh sách này mà không đỏ, baseline của chủ đề #3 có thể âm thầm
// biến thành collection scan mà không có tín hiệu gì báo sai.
func TestEnsureBaseIndexes(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if err := s.EnsureBaseIndexes(ctx); err != nil {
		t.Fatalf("EnsureBaseIndexes: %v", err)
	}

	cases := []struct {
		name   string
		coll   *mongo.Collection
		index  string
		unique bool
	}{
		{"categories.slug", s.Categories(), "slug_1", true},
		{"users.email", s.Users(), "email_1", true},
		{"sessions.token", s.Sessions(), "token_1", true},
		{"vouchers.code", s.Vouchers(), "code_1", true},
		{"voucher_slots.voucherId+userId", s.VoucherSlots(), "voucherId_1_userId_1", false},
		{"user_vouchers.userId+voucherId", s.UserVouchers(), "userId_1_voucherId_1", true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cur, err := c.coll.Indexes().List(ctx)
			if err != nil {
				t.Fatalf("list indexes: %v", err)
			}
			var idx []bson.M
			if err := cur.All(ctx, &idx); err != nil {
				t.Fatal(err)
			}

			var found bool
			for _, i := range idx {
				if i["name"] == c.index {
					found = true
					u, _ := i["unique"].(bool)
					if u != c.unique {
						t.Errorf("index %s: unique = %v, muốn %v", c.index, u, c.unique)
					}
				}
			}
			if !found {
				t.Errorf("thiếu index %s trên %s", c.index, c.coll.Name())
			}
		})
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
