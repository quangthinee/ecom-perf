package repo_test

import (
	"context"
	"testing"

	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestListWithClaimsGomDuSoLieu(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	vc, err := v.Create(ctx, "SALE50", 50, 4)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := v.RecordClaim(ctx, bson.NewObjectID(), vc.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := v.Redeem(ctx, "SALE50"); err != nil {
		t.Fatal(err)
	}

	rows, err := v.ListWithClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("len = %d, muốn 1", len(rows))
	}
	got := rows[0]
	if got.Code != "SALE50" || got.DiscountPercent != 50 {
		t.Fatalf("got = %+v", got)
	}
	if got.Claimed != 3 {
		t.Fatalf("Claimed = %d, muốn 3", got.Claimed)
	}
	// Hạn mức gốc = số slot đã tạo sẵn, không đổi khi có người nhận hay dùng mã.
	if got.Quantity != 4 {
		t.Fatalf("Quantity = %d, muốn 4 (số slot)", got.Quantity)
	}
	// availableCount là số thô trong document: Redeem vừa trừ 1 từ 4 → 3.
	if got.Available != 3 {
		t.Fatalf("Available = %d, muốn 3", got.Available)
	}
}

// Đây là khác biệt then chốt so với TopClaimed: bảng quản trị phải liệt kê MỌI
// mã, kể cả mã vừa tạo xong chưa ai đụng tới — nếu không, admin tạo mã xong
// nhìn vào bảng thấy trống và tưởng tạo hỏng.
func TestListWithClaimsGomCaMaChuaAiNhan(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	if _, err := v.Create(ctx, "MOI", 10, 7); err != nil {
		t.Fatal(err)
	}

	rows, err := v.ListWithClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("len = %d, muốn 1", len(rows))
	}
	if rows[0].Claimed != 0 || rows[0].Quantity != 7 || rows[0].Available != 7 {
		t.Fatalf("got = %+v, muốn claimed=0 quantity=7 available=7", rows[0])
	}
}

func TestListWithClaimsSapXepTheoMa(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	v := repo.NewVoucher(s)

	for _, code := range []string{"ZETA", "ALPHA", "MID"} {
		if _, err := v.Create(ctx, code, 10, 1); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := v.ListWithClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := []string{rows[0].Code, rows[1].Code, rows[2].Code}
	want := []string{"ALPHA", "MID", "ZETA"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("thứ tự = %v, muốn %v", got, want)
		}
	}
}

func TestListWithClaimsDBRongTraMangRong(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	rows, err := repo.NewVoucher(s).ListWithClaims(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rows == nil {
		t.Fatal("trả nil — phải là mảng rỗng để JSON ra [] chứ không phải null")
	}
	if len(rows) != 0 {
		t.Fatalf("len = %d, muốn 0", len(rows))
	}
}
