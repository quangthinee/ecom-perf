package seed

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	VoucherCode     = "DEALHOT90"
	discountPercent = 90
	batchSize       = 1000
)

type Spec struct {
	Categories   int
	Products     int
	Users        int
	VoucherSlots int
}

func DefaultSpec() Spec {
	return Spec{Categories: 200, Products: 15000, Users: 20000, VoucherSlots: 500}
}

type Result struct {
	CategoryIDs []string `json:"categoryIds"`
	Tokens      []string `json:"tokens"`
	VoucherCode string   `json:"voucherCode"`
}

// Run xoá sạch dữ liệu cũ rồi sinh lại toàn bộ. Idempotent theo thiết kế:
// mỗi lần bench phải khởi động từ đúng một trạng thái dữ liệu.
func Run(ctx context.Context, s *repo.Store, spec Spec) (*Result, error) {
	for _, c := range []string{
		"categories", "products", "users", "sessions",
		"carts", "orders", "vouchers", "voucher_slots", "user_vouchers",
	} {
		if _, err := s.DB.Collection(c).DeleteMany(ctx, bson.M{}); err != nil {
			return nil, fmt.Errorf("xoá %s: %w", c, err)
		}
	}
	if err := s.EnsureBaseIndexes(ctx); err != nil {
		return nil, err
	}

	res := &Result{VoucherCode: VoucherCode}

	// Categories
	catIDs := make([]bson.ObjectID, spec.Categories)
	catDocs := make([]any, spec.Categories)
	for i := range catIDs {
		catIDs[i] = bson.NewObjectID()
		catDocs[i] = domain.Category{
			ID:   catIDs[i],
			Name: fmt.Sprintf("Danh mục %03d", i+1),
			Slug: fmt.Sprintf("danh-muc-%03d", i+1),
		}
		res.CategoryIDs = append(res.CategoryIDs, catIDs[i].Hex())
	}
	if _, err := s.Categories().InsertMany(ctx, catDocs); err != nil {
		return nil, fmt.Errorf("insert categories: %w", err)
	}

	// Products — chia đều vòng tròn để mọi danh mục có cùng số sản phẩm,
	// nhờ vậy latency không phụ thuộc vào việc bench bốc trúng danh mục nào.
	now := time.Now()
	if err := insertProductsBatched(ctx, s, spec.Products, func(i int) any {
		return domain.Product{
			ID:         bson.NewObjectID(),
			Name:       fmt.Sprintf("Sản phẩm %06d", i+1),
			Price:      int64(10000 + (i%900)*100),
			CategoryID: catIDs[i%len(catIDs)],
			SKU:        fmt.Sprintf("SKU-%06d", i+1),
			CreatedAt:  now,
		}
	}); err != nil {
		return nil, err
	}

	// Users + Sessions
	userDocs := make([]any, 0, batchSize)
	sessDocs := make([]any, 0, batchSize)
	flush := func() error {
		if len(userDocs) == 0 {
			return nil
		}
		if _, err := s.Users().InsertMany(ctx, userDocs); err != nil {
			return fmt.Errorf("insert users: %w", err)
		}
		if _, err := s.Sessions().InsertMany(ctx, sessDocs); err != nil {
			return fmt.Errorf("insert sessions: %w", err)
		}
		userDocs, sessDocs = userDocs[:0], sessDocs[:0]
		return nil
	}
	for i := 0; i < spec.Users; i++ {
		uid := bson.NewObjectID()
		tok, err := randomToken()
		if err != nil {
			return nil, err
		}
		userDocs = append(userDocs, domain.User{
			ID:           uid,
			Email:        fmt.Sprintf("user%06d@example.com", i+1),
			Name:         fmt.Sprintf("User %06d", i+1),
			PasswordHash: "x",
		})
		sessDocs = append(sessDocs, domain.Session{
			ID:        bson.NewObjectID(),
			Token:     tok,
			UserID:    uid,
			ExpiresAt: now.Add(24 * time.Hour),
		})
		res.Tokens = append(res.Tokens, tok)
		if len(userDocs) == batchSize {
			if err := flush(); err != nil {
				return nil, err
			}
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}

	// Voucher + slots
	vid := bson.NewObjectID()
	if _, err := s.Vouchers().InsertOne(ctx, domain.Voucher{
		ID:              vid,
		Code:            VoucherCode,
		DiscountPercent: discountPercent,
		AvailableCount:  spec.VoucherSlots,
	}); err != nil {
		return nil, fmt.Errorf("insert voucher: %w", err)
	}
	slots := make([]any, spec.VoucherSlots)
	for i := range slots {
		slots[i] = domain.VoucherSlot{
			ID:        bson.NewObjectID(),
			VoucherID: vid,
			SlotIndex: i,
			UserID:    nil,
			ClaimedAt: nil,
		}
	}
	if _, err := s.VoucherSlots().InsertMany(ctx, slots); err != nil {
		return nil, fmt.Errorf("insert voucher slots: %w", err)
	}

	return res, nil
}

// insertProductsBatched chèn n sản phẩm theo lô (batchSize mỗi lô) để tránh
// gửi hàng chục nghìn lệnh insert riêng lẻ.
func insertProductsBatched(ctx context.Context, s *repo.Store, n int, build func(i int) any) error {
	buf := make([]any, 0, batchSize)
	for i := 0; i < n; i++ {
		buf = append(buf, build(i))
		if len(buf) == batchSize {
			if _, err := s.Products().InsertMany(ctx, buf); err != nil {
				return fmt.Errorf("insert products: %w", err)
			}
			buf = buf[:0]
		}
	}
	if len(buf) > 0 {
		if _, err := s.Products().InsertMany(ctx, buf); err != nil {
			return fmt.Errorf("insert products: %w", err)
		}
	}
	return nil
}

func randomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
