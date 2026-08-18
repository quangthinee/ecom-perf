package grpctransport_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/pb"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	grpctransport "github.com/quangthine/ecom-perf/internal/transport/grpc"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func grpcClient(t *testing.T) (pb.CatalogClient, bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	cat := bson.NewObjectID()
	if _, err := s.Categories().InsertOne(ctx, domain.Category{ID: cat, Name: "C", Slug: "c"}); err != nil {
		t.Fatal(err)
	}
	docs := []any{}
	for i := 0; i < 4; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "P", Price: 500,
			CategoryID: cat, SKU: "S", CreatedAt: time.Now(),
		})
	}
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpctransport.NewServer(service.NewCatalog(repo.NewCatalog(s), nil))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return pb.NewCatalogClient(conn), cat
}

func TestGRPCListProductsLocTheoDanhMuc(t *testing.T) {
	c, cat := grpcClient(t)

	res, err := c.ListProducts(context.Background(), &pb.ListProductsRequest{
		CategoryId: cat.Hex(), Limit: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 4 {
		t.Fatalf("len = %d, muốn 4", len(res.Items))
	}
	if res.Items[0].Price != 500 {
		t.Errorf("Price = %d, muốn 500", res.Items[0].Price)
	}
	if res.Items[0].CategoryId != cat.Hex() {
		t.Errorf("CategoryId = %q", res.Items[0].CategoryId)
	}
}

func TestGRPCListProductsCategoryIdRongThiKhongLoc(t *testing.T) {
	c, _ := grpcClient(t)

	res, err := c.ListProducts(context.Background(), &pb.ListProductsRequest{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 4 {
		t.Fatalf("len = %d, muốn 4", len(res.Items))
	}
}

func TestGRPCListProductsCategoryIdSaiTraLoi(t *testing.T) {
	c, _ := grpcClient(t)

	if _, err := c.ListProducts(context.Background(), &pb.ListProductsRequest{
		CategoryId: "khong-phai-objectid", Limit: 10,
	}); err == nil {
		t.Fatal("muốn lỗi InvalidArgument")
	}
}

func TestGRPCListCategories(t *testing.T) {
	c, _ := grpcClient(t)

	res, err := c.ListCategories(context.Background(), &pb.ListCategoriesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("len = %d, muốn 1", len(res.Items))
	}
}
