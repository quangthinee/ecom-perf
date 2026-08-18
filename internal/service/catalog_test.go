package service_test

import (
	"testing"

	"github.com/quangthine/ecom-perf/internal/service"
)

func TestProductQueryNormalize(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		in                    service.ProductQuery
		wantOffset, wantLimit int
	}{
		{"mặc định", service.ProductQuery{}, 0, 20},
		{"limit vượt trần bị ép về 1000", service.ProductQuery{Limit: 99999}, 0, 1000},
		{"offset âm bị ép về 0", service.ProductQuery{Offset: -5, Limit: 10}, 0, 10},
		{"giá trị hợp lệ giữ nguyên", service.ProductQuery{Offset: 100, Limit: 100}, 100, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := tc.in
			q.Normalize()
			if q.Offset != tc.wantOffset || q.Limit != tc.wantLimit {
				t.Fatalf("= (%d, %d), muốn (%d, %d)", q.Offset, q.Limit, tc.wantOffset, tc.wantLimit)
			}
		})
	}
}
