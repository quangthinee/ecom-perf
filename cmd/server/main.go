package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	grpctransport "github.com/quangthine/ecom-perf/internal/transport/grpc"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		resp, err := http.Get("http://127.0.0.1" + addrOrDefault() + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	store, err := repo.Connect(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close(ctx)

	// EnsureBaseIndexes phải chạy ở cả hai chế độ bench: nếu thiếu, baseline
	// của chủ đề #3 âm thầm biến thành collection scan mà API vẫn khởi động
	// bình thường, không có tín hiệu gì báo sai. Idempotent, và theo định
	// nghĩa không bao giờ tạo categoryId_1 nên không ảnh hưởng chủ đề #1.
	if err := store.EnsureBaseIndexes(ctx); err != nil {
		log.Fatal(err)
	}

	// Luôn kết nối Redis dù OPT_SESSION_CACHE=0: cả hai nhánh bench phải làm
	// đúng cùng một việc lúc khởi động và giữ cùng một client Redis rảnh rỗi,
	// để biến duy nhất khác nhau giữa hai lần chạy là biến đang được đo —
	// không được "tối ưu" bỏ dòng này đi.
	rdb, err := cache.Connect(ctx, cfg.RedisAddr)
	if err != nil {
		log.Fatal(err)
	}
	defer rdb.Close()

	var userCache service.UserCache
	if cfg.SessionCache {
		userCache = cache.NewSession(rdb, cache.SessionTTL)
		log.Printf("chủ đề #3: BẬT session cache")
	} else {
		log.Printf("chủ đề #3: TẮT session cache (mỗi request 2 query Mongo)")
	}

	var prodCache service.ProductCache
	if cfg.QueryCache {
		prodCache = cache.NewQuery(rdb, cache.QueryTTL)
		log.Printf("chủ đề #4: BẬT query cache (TTL %s)", cache.QueryTTL)
	} else {
		log.Printf("chủ đề #4: TẮT query cache")
	}

	log.Printf("chủ đề #5: chế độ voucher = %s", cfg.VoucherMode)

	// catalogSvc được dùng chung cho cả HTTP và gRPC — chủ đề #2 chỉ so
	// sánh chi phí protocol, không so sánh hai đường truy vấn khác nhau.
	catalogSvc := service.NewCatalog(repo.NewCatalog(store), prodCache)

	deps := httptransport.Deps{
		Catalog:       catalogSvc,
		Auth:          service.NewAuth(repo.NewAuth(store), userCache),
		Order:         service.NewOrder(repo.NewOrder(store), repo.NewVoucher(store)),
		Voucher:       service.NewVoucher(repo.NewVoucher(store), cfg.VoucherMode),
		Admin:         service.NewAdmin(repo.NewCatalog(store), repo.NewOrder(store), repo.NewVoucher(store)),
		AllowedOrigin: cfg.AdminOrigin,
	}

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatal(err)
	}
	grpcSrv := grpctransport.NewServer(catalogSvc)
	go func() {
		log.Printf("gRPC listening on %s", cfg.GRPCAddr)
		if err := grpcSrv.Serve(lis); err != nil {
			log.Fatal(err)
		}
	}()

	log.Printf("HTTP listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, httptransport.NewRouter(deps)); err != nil {
		log.Fatal(err)
	}
}

func addrOrDefault() string {
	if a := os.Getenv("HTTP_ADDR"); a != "" {
		return a
	}
	return ":8080"
}
