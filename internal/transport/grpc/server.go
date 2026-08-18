package grpctransport

import (
	"context"

	"github.com/quangthine/ecom-perf/internal/pb"
	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type catalogServer struct {
	pb.UnimplementedCatalogServer
	svc *service.Catalog
}

// NewServer dựng gRPC server trên CÙNG service.Catalog mà HTTP dùng.
// Đây là điều kiện để chủ đề #2 chỉ so sánh chi phí protocol, không so
// sánh hai đường truy vấn khác nhau.
func NewServer(c *service.Catalog) *grpc.Server {
	s := grpc.NewServer()
	pb.RegisterCatalogServer(s, &catalogServer{svc: c})
	return s
}

func (s *catalogServer) ListProducts(ctx context.Context, req *pb.ListProductsRequest) (*pb.ListProductsResponse, error) {
	q := service.ProductQuery{Offset: int(req.GetOffset()), Limit: int(req.GetLimit())}
	if raw := req.GetCategoryId(); raw != "" {
		id, err := bson.ObjectIDFromHex(raw)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "category_id không đúng định dạng ObjectID")
		}
		q.CategoryID = &id
	}

	ps, err := s.svc.Products(ctx, q)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	items := make([]*pb.Product, len(ps))
	for i, p := range ps {
		items[i] = &pb.Product{
			Id: p.ID.Hex(), Name: p.Name, Price: p.Price,
			CategoryId: p.CategoryID.Hex(), Sku: p.SKU,
			CreatedAt: p.CreatedAt.UnixMilli(),
		}
	}
	return &pb.ListProductsResponse{Items: items}, nil
}

func (s *catalogServer) ListCategories(ctx context.Context, _ *pb.ListCategoriesRequest) (*pb.ListCategoriesResponse, error) {
	cs, err := s.svc.Categories(ctx)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	items := make([]*pb.Category, len(cs))
	for i, c := range cs {
		items[i] = &pb.Category{Id: c.ID.Hex(), Name: c.Name, Slug: c.Slug}
	}
	return &pb.ListCategoriesResponse{Items: items}, nil
}
