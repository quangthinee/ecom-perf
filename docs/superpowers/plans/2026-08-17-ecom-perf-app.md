# ecom-perf — Application Implementation Plan (Plan 1/2)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Dựng ứng dụng e-commerce tối giản (Go + MongoDB + Redis + admin SPA React) có đủ hai nhánh Cơ bản / Cải tiến cho cả 5 chủ đề tối ưu, sẵn sàng để Plan 2 chạy benchmark.

**Architecture:** Một binary Go phục vụ đồng thời HTTP `:8080` và gRPC `:9090` trên cùng một `service` layer. Nhánh Cơ bản và Cải tiến của chủ đề #3, #4, #5 được chọn lúc khởi động qua biến môi trường; chủ đề #1 do script bench bật/tắt index trực tiếp trên Mongo; chủ đề #2 luôn có sẵn cả hai protocol.

**Tech Stack:** Go 1.24.5 · `go.mongodb.org/mongo-driver/v2` · `github.com/redis/go-redis/v9` · `github.com/go-chi/chi/v5` · `google.golang.org/grpc` · React 19 + Vite · Docker Compose v2

**Spec:** `docs/superpowers/specs/2026-08-17-ecom-perf-design.md`

## Global Constraints

- Go module path: `github.com/quangthine/ecom-perf`
- Go version floor: `go 1.24`
- MongoDB driver: **v2** (`go.mongodb.org/mongo-driver/v2`). Lưu ý v2 khác v1: `mongo.Connect(opts)` không nhận `ctx`; `primitive.ObjectID` đã đổi thành `bson.ObjectID`; `bson.NewObjectID()`.
- Database name: `ecom` (production), `ecom_test` (test).
- Mọi test cần Mongo/Redis đều chạy với `MONGO_URI=mongodb://localhost:37017` và `REDIS_ADDR=localhost:16379` do `make up` cung cấp. Test nào không thấy service thì `t.Skip`.
- Feature flag đọc từ env, giá trị hợp lệ: `OPT_SESSION_CACHE=0|1`, `OPT_QUERY_CACHE=0|1`, `OPT_VOUCHER=basic|slot`.
- Giới hạn tài nguyên trong `docker-compose.yml`: `api` 2 cpu / 1g, `mongo` 2 cpu / 2g, `redis` 1 cpu / 512m. Máy có 12 core nên k6 trên host luôn dư tài nguyên, không bao giờ là nút thắt.
- **Cổng host phải nằm ở dải riêng, không dùng cổng mặc định.** Máy này đang chạy sẵn stack `cxg-infra` chiếm 8080 (proxy) và 6379 (redis). Nếu ta bind cổng mặc định thì `api` và `redis` không lên được, và tệ hơn — `testsupport.Redis(t)` gọi `FLUSHDB` sẽ nối nhầm vào Redis của stack kia và **xoá dữ liệu của họ**. Vì vậy: host `18080`→api HTTP, `19090`→api gRPC, `37017`→mongo, `16379`→redis. **Cổng bên trong container giữ nguyên chuẩn** (8080/9090/27017/6379), chỉ phần publish ra host đổi; do đó env nội bộ vẫn là `mongodb://mongo:27017` và `redis:6379`, còn default phía host trong `config.Load()` là `mongodb://localhost:37017` và `localhost:16379`.
- Mã voucher dùng xuyên suốt: `DEALHOT90`, `discountPercent: 90`, số lượng 500.
- Commit sau mỗi task, message tiếng Việt, prefix `feat:` / `test:` / `chore:`.

---

## File Structure

| File | Trách nhiệm |
|---|---|
| `cmd/server/main.go` | wire dependency, chạy 2 listener, graceful shutdown |
| `cmd/seed/main.go` | sinh dữ liệu, tạo index nền, xuất `bench/data/*.json` |
| `internal/config/config.go` | đọc + validate env |
| `internal/domain/*.go` | struct thuần, không phụ thuộc driver |
| `internal/repo/client.go` | khởi tạo Mongo client, đảm bảo index nền |
| `internal/repo/catalog.go` | truy vấn category + product |
| `internal/repo/auth.go` | truy vấn session + user |
| `internal/repo/order.go` | cart + order |
| `internal/repo/voucher.go` | voucher, slot, user_voucher |
| `internal/cache/redis.go` | khởi tạo Redis client |
| `internal/cache/session.go` | cache-aside cho session (#3) |
| `internal/cache/query.go` | cache-aside cho product list (#4) |
| `internal/service/catalog.go` | logic list/filter, dùng chung HTTP + gRPC |
| `internal/service/auth.go` | login + resolve token → user |
| `internal/service/order.go` | cart + đặt hàng guest |
| `internal/service/voucher.go` | hai chiến lược claim (#5) |
| `internal/transport/http/router.go` | router + CORS |
| `internal/transport/http/*_handler.go` | handler theo nhóm |
| `internal/transport/grpc/server.go` | gRPC service impl (#2) |
| `proto/catalog.proto` | định nghĩa service |
| `admin-web/` | SPA React |

---

## Task 1: Scaffold — compose, Dockerfile, Makefile, healthz

**Files:**
- Create: `go.mod`, `.gitignore`, `docker-compose.yml`, `Dockerfile`, `Makefile`, `cmd/server/main.go`, `internal/transport/http/router.go`, `internal/transport/http/router_test.go`

**Interfaces:**
- Produces: `httptransport.NewRouter(deps Deps) http.Handler` — Task 6 trở đi sẽ mở rộng `Deps`.

- [ ] **Step 1: Khởi tạo module và dependency**

```bash
cd /Users/quangthine/work/personal/ecom-perf
go mod init github.com/quangthine/ecom-perf
go get github.com/go-chi/chi/v5@latest
```

- [ ] **Step 2: Viết test thất bại**

`internal/transport/http/router_test.go`:

```go
package httptransport_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
)

func TestHealthz(t *testing.T) {
	r := httptransport.NewRouter(httptransport.Deps{})
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200", rec.Code)
	}
	if got := rec.Body.String(); got != `{"status":"ok"}` {
		t.Fatalf("body = %q", got)
	}
}
```

- [ ] **Step 3: Chạy test để xác nhận fail**

Run: `go test ./internal/transport/http/ -run TestHealthz -v`
Expected: FAIL — package `httptransport` chưa tồn tại.

- [ ] **Step 4: Viết implementation tối thiểu**

`internal/transport/http/router.go`:

```go
package httptransport

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Deps gom mọi phụ thuộc của tầng HTTP. Các task sau bổ sung field vào đây.
type Deps struct{}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	return r
}
```

`cmd/server/main.go`:

```go
package main

import (
	"log"
	"net/http"
	"os"

	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
)

func main() {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	log.Printf("HTTP listening on %s", addr)
	if err := http.ListenAndServe(addr, httptransport.NewRouter(httptransport.Deps{})); err != nil {
		log.Fatal(err)
	}
}
```

- [ ] **Step 5: Chạy test để xác nhận pass**

Run: `go test ./internal/transport/http/ -run TestHealthz -v`
Expected: PASS

- [ ] **Step 6: Viết docker-compose.yml**

```yaml
services:
  mongo:
    image: mongo:8
    command: ["--wiredTigerCacheSizeGB", "1"]
    ports: ["37017:27017"]
    cpus: 2
    mem_limit: 2g
    healthcheck:
      test: ["CMD", "mongosh", "--quiet", "--eval", "db.adminCommand('ping').ok"]
      interval: 3s
      timeout: 3s
      retries: 20

  redis:
    image: redis:7-alpine
    ports: ["16379:6379"]
    cpus: 1
    mem_limit: 512m
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 3s
      timeout: 3s
      retries: 20

  api:
    build: .
    ports: ["18080:8080", "19090:9090"]
    cpus: 2
    mem_limit: 1g
    depends_on:
      mongo: {condition: service_healthy}
      redis: {condition: service_healthy}
    environment:
      MONGO_URI: mongodb://mongo:27017
      MONGO_DB: ecom
      REDIS_ADDR: redis:6379
      HTTP_ADDR: ":8080"
      GRPC_ADDR: ":9090"
      OPT_SESSION_CACHE: "${OPT_SESSION_CACHE:-0}"
      OPT_QUERY_CACHE: "${OPT_QUERY_CACHE:-0}"
      OPT_VOUCHER: "${OPT_VOUCHER:-basic}"
    healthcheck:
      test: ["CMD", "/app/server", "-healthcheck"]
      interval: 3s
      timeout: 3s
      retries: 20
```

Lưu ý: healthcheck của `api` dùng chính binary với cờ `-healthcheck` vì image `scratch`/`alpine` không có `curl`. Bổ sung vào `cmd/server/main.go` ở Step 7.

- [ ] **Step 7: Thêm cờ `-healthcheck` vào main.go**

Chèn vào đầu `main()`:

```go
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		resp, err := http.Get("http://127.0.0.1" + addrOrDefault() + "/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}
```

với helper:

```go
func addrOrDefault() string {
	if a := os.Getenv("HTTP_ADDR"); a != "" {
		return a
	}
	return ":8080"
}
```

và sửa `main()` dùng `addrOrDefault()` thay cho khối đọc env cũ.

- [ ] **Step 8: Viết Dockerfile**

```dockerfile
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/server /app/server
EXPOSE 8080 9090
ENTRYPOINT ["/app/server"]
```

- [ ] **Step 9: Viết Makefile và .gitignore**

`Makefile`:

```makefile
.PHONY: up down infra build test seed logs
infra:
	docker compose up -d mongo redis
up:
	docker compose up -d --build
down:
	docker compose down -v
build:
	go build ./...
test:
	go test ./... -count=1
seed:
	go run ./cmd/seed
logs:
	docker compose logs -f api
```

`.gitignore`:

```
/bin/
/bench/results/
/bench/data/
admin-web/node_modules/
admin-web/dist/
.DS_Store
```

- [ ] **Step 10: Xác minh compose chạy được**

Run:
```bash
make up
sleep 15
curl -s localhost:18080/healthz
docker compose ps
```
Expected: in ra `{"status":"ok"}`, cả 3 service `healthy`.

- [ ] **Step 11: Commit**

```bash
git add -A
git commit -m "feat: scaffold dự án - compose, Dockerfile, Makefile, endpoint healthz"
```

---

## Task 2: Config — đọc và validate feature flag

**Files:**
- Create: `internal/config/config.go`, `internal/config/config_test.go`

**Interfaces:**
- Produces:
  - `type Config struct { MongoURI, MongoDB, RedisAddr, HTTPAddr, GRPCAddr string; SessionCache, QueryCache bool; VoucherMode string }`
  - `func Load() (Config, error)`
  - Hằng: `VoucherBasic = "basic"`, `VoucherSlot = "slot"`

- [ ] **Step 1: Viết test thất bại**

`internal/config/config_test.go`:

```go
package config_test

import (
	"testing"

	"github.com/quangthine/ecom-perf/internal/config"
)

func TestLoadDefaults(t *testing.T) {
	c, err := config.Load()
	if err != nil {
		t.Fatalf("Load() lỗi: %v", err)
	}
	if c.MongoDB != "ecom" {
		t.Errorf("MongoDB = %q, muốn ecom", c.MongoDB)
	}
	if c.SessionCache || c.QueryCache {
		t.Error("mặc định cả hai cache phải tắt")
	}
	if c.VoucherMode != config.VoucherBasic {
		t.Errorf("VoucherMode = %q, muốn basic", c.VoucherMode)
	}
}

func TestLoadFlagsOn(t *testing.T) {
	t.Setenv("OPT_SESSION_CACHE", "1")
	t.Setenv("OPT_QUERY_CACHE", "1")
	t.Setenv("OPT_VOUCHER", "slot")

	c, err := config.Load()
	if err != nil {
		t.Fatalf("Load() lỗi: %v", err)
	}
	if !c.SessionCache || !c.QueryCache {
		t.Error("cả hai cache phải bật")
	}
	if c.VoucherMode != config.VoucherSlot {
		t.Errorf("VoucherMode = %q, muốn slot", c.VoucherMode)
	}
}

func TestLoadRejectsUnknownVoucherMode(t *testing.T) {
	t.Setenv("OPT_VOUCHER", "turbo")
	if _, err := config.Load(); err == nil {
		t.Fatal("muốn lỗi khi OPT_VOUCHER không hợp lệ")
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/config/ -v`
Expected: FAIL — package chưa tồn tại.

- [ ] **Step 3: Viết implementation**

`internal/config/config.go`:

```go
package config

import (
	"fmt"
	"os"
)

const (
	VoucherBasic = "basic"
	VoucherSlot  = "slot"
)

type Config struct {
	MongoURI  string
	MongoDB   string
	RedisAddr string
	HTTPAddr  string
	GRPCAddr  string

	SessionCache bool
	QueryCache   bool
	VoucherMode  string
}

func Load() (Config, error) {
	c := Config{
		MongoURI:     env("MONGO_URI", "mongodb://localhost:37017"),
		MongoDB:      env("MONGO_DB", "ecom"),
		RedisAddr:    env("REDIS_ADDR", "localhost:16379"),
		HTTPAddr:     env("HTTP_ADDR", ":8080"),
		GRPCAddr:     env("GRPC_ADDR", ":9090"),
		SessionCache: env("OPT_SESSION_CACHE", "0") == "1",
		QueryCache:   env("OPT_QUERY_CACHE", "0") == "1",
		VoucherMode:  env("OPT_VOUCHER", VoucherBasic),
	}
	if c.VoucherMode != VoucherBasic && c.VoucherMode != VoucherSlot {
		return Config{}, fmt.Errorf("OPT_VOUCHER=%q không hợp lệ, chỉ nhận %q hoặc %q",
			c.VoucherMode, VoucherBasic, VoucherSlot)
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
```

- [ ] **Step 4: Chạy test để xác nhận pass**

Run: `go test ./internal/config/ -v`
Expected: PASS — cả 3 test.

- [ ] **Step 5: Commit**

```bash
git add internal/config
git commit -m "feat: package config đọc và validate feature flag từ env"
```

---

## Task 3: Kết nối Mongo + Redis, index nền

**Files:**
- Create: `internal/repo/client.go`, `internal/repo/client_test.go`, `internal/cache/redis.go`, `internal/cache/redis_test.go`, `internal/testsupport/testsupport.go`

**Interfaces:**
- Consumes: `config.Config` (Task 2)
- Produces:
  - `func repo.Connect(ctx context.Context, uri, dbName string) (*repo.Store, error)`
  - `type repo.Store struct { Client *mongo.Client; DB *mongo.Database }` với method `Close(ctx) error`, `EnsureBaseIndexes(ctx) error`
  - Getter collection: `(*Store).Categories()`, `.Products()`, `.Users()`, `.Sessions()`, `.Carts()`, `.Orders()`, `.Vouchers()`, `.VoucherSlots()`, `.UserVouchers()` — tất cả trả `*mongo.Collection`
  - `func cache.Connect(ctx context.Context, addr string) (*redis.Client, error)`
  - `func testsupport.Store(t *testing.T) *repo.Store` — trả store trỏ DB `ecom_test`, tự `t.Skip` nếu không có Mongo, tự dọn dữ liệu qua `t.Cleanup`
  - `func testsupport.Redis(t *testing.T) *redis.Client` — tương tự, tự `FLUSHDB`

- [ ] **Step 1: Cài dependency**

```bash
go get go.mongodb.org/mongo-driver/v2/mongo@latest
go get github.com/redis/go-redis/v9@latest
```

- [ ] **Step 2: Viết test thất bại**

`internal/repo/client_test.go`:

```go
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
```

`internal/cache/redis_test.go`:

```go
package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/testsupport"
)

func TestRedisRoundTrip(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)

	if err := rdb.Set(ctx, "k", "v", time.Minute).Err(); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := rdb.Get(ctx, "k").Result()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "v" {
		t.Fatalf("Get = %q, muốn v", got)
	}
}
```

- [ ] **Step 3: Chạy test để xác nhận fail**

Run: `go test ./internal/repo/ ./internal/cache/ -v`
Expected: FAIL — package `repo`, `cache`, `testsupport` chưa tồn tại.

- [ ] **Step 4: Viết `internal/repo/client.go`**

```go
package repo

import (
	"context"
	"fmt"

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
```

- [ ] **Step 5: Viết `internal/cache/redis.go`**

```go
package cache

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

func Connect(ctx context.Context, addr string) (*redis.Client, error) {
	rdb := redis.NewClient(&redis.Options{Addr: addr, PoolSize: 200})
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return rdb, nil
}
```

- [ ] **Step 6: Viết `internal/testsupport/testsupport.go`**

```go
package testsupport

import (
	"context"
	"os"
	"testing"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/redis/go-redis/v9"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// Store trả về Store trỏ vào DB ecom_test và tự drop DB sau khi test xong.
func Store(t *testing.T) *repo.Store {
	t.Helper()
	ctx := context.Background()
	s, err := repo.Connect(ctx, env("MONGO_URI", "mongodb://localhost:37017"), "ecom_test")
	if err != nil {
		t.Skipf("bỏ qua: không kết nối được Mongo (%v). Chạy `make infra` trước.", err)
	}
	if err := s.DB.Drop(ctx); err != nil {
		t.Fatalf("drop db: %v", err)
	}
	t.Cleanup(func() {
		_ = s.DB.Drop(ctx)
		_ = s.Close(ctx)
	})
	return s
}

func Redis(t *testing.T) *redis.Client {
	t.Helper()
	ctx := context.Background()
	rdb, err := cache.Connect(ctx, env("REDIS_ADDR", "localhost:16379"))
	if err != nil {
		t.Skipf("bỏ qua: không kết nối được Redis (%v). Chạy `make infra` trước.", err)
	}
	if err := rdb.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flushdb: %v", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(ctx).Err()
		_ = rdb.Close()
	})
	return rdb
}
```

- [ ] **Step 7: Chạy test để xác nhận pass**

Run:
```bash
make infra
sleep 8
go test ./internal/repo/ ./internal/cache/ -v -count=1
```
Expected: PASS — 3 test.

- [ ] **Step 8: Commit**

```bash
git add internal/repo internal/cache internal/testsupport go.mod go.sum
git commit -m "feat: kết nối Mongo/Redis, index nền và helper cho test tích hợp"
```

---

## Task 4: Domain types + repository catalog

**Files:**
- Create: `internal/domain/catalog.go`, `internal/domain/user.go`, `internal/domain/order.go`, `internal/domain/voucher.go`, `internal/repo/catalog.go`, `internal/repo/catalog_test.go`

**Interfaces:**
- Consumes: `repo.Store` (Task 3)
- Produces:
  - `domain.Category{ID bson.ObjectID; Name, Slug string}`
  - `domain.Product{ID bson.ObjectID; Name string; Price int64; CategoryID bson.ObjectID; SKU string; CreatedAt time.Time}`
  - `domain.User{ID bson.ObjectID; Email, Name, PasswordHash string}`
  - `domain.Session{ID bson.ObjectID; Token string; UserID bson.ObjectID; ExpiresAt time.Time}`
  - `domain.CartItem{ProductID bson.ObjectID; Name string; Price int64; Qty int}`
  - `domain.Cart{ID bson.ObjectID; Items []CartItem; CreatedAt time.Time}`
  - `domain.Shipping{Name, Phone, Address string}`
  - `domain.Order{ID bson.ObjectID; Items []CartItem; Shipping Shipping; Total int64; VoucherCode string; Status string; CreatedAt time.Time}`
  - `domain.Voucher{ID bson.ObjectID; Code string; DiscountPercent int; AvailableCount int}`
  - `domain.VoucherSlot{ID bson.ObjectID; VoucherID bson.ObjectID; SlotIndex int; UserID *bson.ObjectID; ClaimedAt *time.Time}`
  - `domain.UserVoucher{ID, UserID, VoucherID bson.ObjectID; ClaimedAt time.Time}`
  - `func repo.NewCatalog(s *Store) *Catalog`
  - `(*Catalog).ListCategories(ctx) ([]domain.Category, error)`
  - `(*Catalog).ListProducts(ctx context.Context, categoryID *bson.ObjectID, offset, limit int) ([]domain.Product, error)`

- [ ] **Step 1: Viết test thất bại**

`internal/repo/catalog_test.go`:

```go
package repo_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func seedCatalog(t *testing.T, s *repo.Store) (catA, catB bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	catA, catB = bson.NewObjectID(), bson.NewObjectID()

	_, err := s.Categories().InsertMany(ctx, []any{
		domain.Category{ID: catA, Name: "Áo", Slug: "ao"},
		domain.Category{ID: catB, Name: "Quần", Slug: "quan"},
	})
	if err != nil {
		t.Fatal(err)
	}

	var docs []any
	for i := 0; i < 5; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "A" + string(rune('0'+i)),
			Price: int64(1000 + i), CategoryID: catA, SKU: "SKU-A",
			CreatedAt: time.Now(),
		})
	}
	for i := 0; i < 3; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "B" + string(rune('0'+i)),
			Price: int64(2000 + i), CategoryID: catB, SKU: "SKU-B",
			CreatedAt: time.Now(),
		})
	}
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}
	return catA, catB
}

func TestListCategories(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListCategories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2", len(got))
	}
}

func TestListProductsLocTheoDanhMuc(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, _ := seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListProducts(ctx, &catA, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("len = %d, muốn 5 sản phẩm của danh mục A", len(got))
	}
	for _, p := range got {
		if p.CategoryID != catA {
			t.Fatalf("lọt sản phẩm của danh mục khác: %v", p.CategoryID)
		}
	}
}

func TestListProductsKhongLocThiTraTatCa(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	seedCatalog(t, s)

	got, err := repo.NewCatalog(s).ListProducts(ctx, nil, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("len = %d, muốn 8", len(got))
	}
}

func TestListProductsPhanTrang(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)
	catA, _ := seedCatalog(t, s)

	page, err := repo.NewCatalog(s).ListProducts(ctx, &catA, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 {
		t.Fatalf("len = %d, muốn 2", len(page))
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/repo/ -run TestList -v`
Expected: FAIL — `domain` và `repo.NewCatalog` chưa tồn tại.

- [ ] **Step 3: Viết các file domain**

`internal/domain/catalog.go`:

```go
package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Category struct {
	ID   bson.ObjectID `bson:"_id"          json:"id"`
	Name string        `bson:"name"         json:"name"`
	Slug string        `bson:"slug"         json:"slug"`
}

type Product struct {
	ID         bson.ObjectID `bson:"_id"        json:"id"`
	Name       string        `bson:"name"       json:"name"`
	Price      int64         `bson:"price"      json:"price"`
	CategoryID bson.ObjectID `bson:"categoryId" json:"categoryId"`
	SKU        string        `bson:"sku"        json:"sku"`
	CreatedAt  time.Time     `bson:"createdAt"  json:"createdAt"`
}
```

`internal/domain/user.go`:

```go
package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type User struct {
	ID           bson.ObjectID `bson:"_id"          json:"id"`
	Email        string        `bson:"email"        json:"email"`
	Name         string        `bson:"name"         json:"name"`
	PasswordHash string        `bson:"passwordHash" json:"-"`
}

type Session struct {
	ID        bson.ObjectID `bson:"_id"       json:"id"`
	Token     string        `bson:"token"     json:"token"`
	UserID    bson.ObjectID `bson:"userId"    json:"userId"`
	ExpiresAt time.Time     `bson:"expiresAt" json:"expiresAt"`
}
```

`internal/domain/order.go`:

```go
package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type CartItem struct {
	ProductID bson.ObjectID `bson:"productId" json:"productId"`
	Name      string        `bson:"name"      json:"name"`
	Price     int64         `bson:"price"     json:"price"`
	Qty       int           `bson:"qty"       json:"qty"`
}

type Cart struct {
	ID        bson.ObjectID `bson:"_id"       json:"id"`
	Items     []CartItem    `bson:"items"     json:"items"`
	CreatedAt time.Time     `bson:"createdAt" json:"createdAt"`
}

type Shipping struct {
	Name    string `bson:"name"    json:"name"`
	Phone   string `bson:"phone"   json:"phone"`
	Address string `bson:"address" json:"address"`
}

type Order struct {
	ID          bson.ObjectID `bson:"_id"         json:"id"`
	Items       []CartItem    `bson:"items"       json:"items"`
	Shipping    Shipping      `bson:"shipping"    json:"shipping"`
	Total       int64         `bson:"total"       json:"total"`
	VoucherCode string        `bson:"voucherCode" json:"voucherCode"`
	Status      string        `bson:"status"      json:"status"`
	CreatedAt   time.Time     `bson:"createdAt"   json:"createdAt"`
}
```

`internal/domain/voucher.go`:

```go
package domain

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Voucher struct {
	ID              bson.ObjectID `bson:"_id"             json:"id"`
	Code            string        `bson:"code"            json:"code"`
	DiscountPercent int           `bson:"discountPercent" json:"discountPercent"`
	AvailableCount  int           `bson:"availableCount"  json:"availableCount"`
}

type VoucherSlot struct {
	ID        bson.ObjectID  `bson:"_id"       json:"id"`
	VoucherID bson.ObjectID  `bson:"voucherId" json:"voucherId"`
	SlotIndex int            `bson:"slotIndex" json:"slotIndex"`
	UserID    *bson.ObjectID `bson:"userId"    json:"userId"`
	ClaimedAt *time.Time     `bson:"claimedAt" json:"claimedAt"`
}

type UserVoucher struct {
	ID        bson.ObjectID `bson:"_id"       json:"id"`
	UserID    bson.ObjectID `bson:"userId"    json:"userId"`
	VoucherID bson.ObjectID `bson:"voucherId" json:"voucherId"`
	ClaimedAt time.Time     `bson:"claimedAt" json:"claimedAt"`
}
```

- [ ] **Step 4: Viết `internal/repo/catalog.go`**

```go
package repo

import (
	"context"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Catalog struct{ s *Store }

func NewCatalog(s *Store) *Catalog { return &Catalog{s: s} }

func (c *Catalog) ListCategories(ctx context.Context) ([]domain.Category, error) {
	cur, err := c.s.Categories().Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	out := []domain.Category{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ListProducts lọc theo categoryID nếu khác nil. Đây là truy vấn trung tâm của
// chủ đề #1: khi products.categoryId chưa có index, Mongo phải COLLSCAN toàn bộ.
func (c *Catalog) ListProducts(ctx context.Context, categoryID *bson.ObjectID, offset, limit int) ([]domain.Product, error) {
	filter := bson.M{}
	if categoryID != nil {
		filter["categoryId"] = *categoryID
	}
	opts := options.Find().
		SetSkip(int64(offset)).
		SetLimit(int64(limit)).
		SetSort(bson.D{{Key: "_id", Value: 1}})

	cur, err := c.s.Products().Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	out := []domain.Product{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
```

- [ ] **Step 5: Chạy test để xác nhận pass**

Run: `go test ./internal/repo/ -v -count=1`
Expected: PASS — toàn bộ test của package.

- [ ] **Step 6: Commit**

```bash
git add internal/domain internal/repo
git commit -m "feat: domain model và repository catalog (list category, filter product)"
```

---

## Task 5: Seed dữ liệu + xuất data cho bench

**Files:**
- Create: `cmd/seed/main.go`, `internal/seed/seed.go`, `internal/seed/seed_test.go`

**Interfaces:**
- Consumes: `repo.Store` (Task 3), domain types (Task 4)
- Produces:
  - `type seed.Spec struct { Categories, Products, Users, VoucherSlots int }`
  - `func seed.DefaultSpec() Spec` → `{Categories: 200, Products: 15000, Users: 20000, VoucherSlots: 500}`
  - `func seed.Run(ctx context.Context, s *repo.Store, spec Spec) (*seed.Result, error)`
  - `type seed.Result struct { CategoryIDs []string; Tokens []string; VoucherCode string }`

Seed phải **idempotent**: chạy lại thì xoá sạch rồi tạo mới, để mỗi lần bench có dữ liệu y hệt.

- [ ] **Step 1: Viết test thất bại**

`internal/seed/seed_test.go`:

```go
package seed_test

import (
	"context"
	"testing"

	"github.com/quangthine/ecom-perf/internal/seed"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func smallSpec() seed.Spec {
	return seed.Spec{Categories: 5, Products: 50, Users: 20, VoucherSlots: 10}
}

func TestRunTaoDuSoLuong(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	res, err := seed.Run(ctx, s, smallSpec())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, c := range []struct {
		name string
		got  func() int64
		want int64
	}{
		{"categories", func() int64 { n, _ := s.Categories().CountDocuments(ctx, bson.M{}); return n }, 5},
		{"products", func() int64 { n, _ := s.Products().CountDocuments(ctx, bson.M{}); return n }, 50},
		{"users", func() int64 { n, _ := s.Users().CountDocuments(ctx, bson.M{}); return n }, 20},
		{"sessions", func() int64 { n, _ := s.Sessions().CountDocuments(ctx, bson.M{}); return n }, 20},
		{"vouchers", func() int64 { n, _ := s.Vouchers().CountDocuments(ctx, bson.M{}); return n }, 1},
		{"voucher_slots", func() int64 { n, _ := s.VoucherSlots().CountDocuments(ctx, bson.M{}); return n }, 10},
	} {
		if got := c.got(); got != c.want {
			t.Errorf("%s = %d, muốn %d", c.name, got, c.want)
		}
	}

	if len(res.CategoryIDs) != 5 {
		t.Errorf("CategoryIDs = %d, muốn 5", len(res.CategoryIDs))
	}
	if len(res.Tokens) != 20 {
		t.Errorf("Tokens = %d, muốn 20", len(res.Tokens))
	}
	if res.VoucherCode != "DEALHOT90" {
		t.Errorf("VoucherCode = %q", res.VoucherCode)
	}
}

func TestRunPhanBoSanPhamDeuTheoDanhMuc(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatal(err)
	}

	// 50 sản phẩm / 5 danh mục = 10 mỗi danh mục, không danh mục nào rỗng.
	var cats []struct {
		ID bson.ObjectID `bson:"_id"`
	}
	cur, _ := s.Categories().Find(ctx, bson.M{})
	if err := cur.All(ctx, &cats); err != nil {
		t.Fatal(err)
	}
	for _, c := range cats {
		n, err := s.Products().CountDocuments(ctx, bson.M{"categoryId": c.ID})
		if err != nil {
			t.Fatal(err)
		}
		if n != 10 {
			t.Errorf("danh mục %v có %d sản phẩm, muốn 10", c.ID.Hex(), n)
		}
	}
}

func TestRunIdempotent(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatal(err)
	}
	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatalf("chạy lần 2: %v", err)
	}

	n, _ := s.Products().CountDocuments(ctx, bson.M{})
	if n != 50 {
		t.Fatalf("products = %d sau 2 lần seed, muốn 50", n)
	}
}

func TestRunSlotBanDauDeuTrong(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, smallSpec()); err != nil {
		t.Fatal(err)
	}
	n, err := s.VoucherSlots().CountDocuments(ctx, bson.M{"userId": nil})
	if err != nil {
		t.Fatal(err)
	}
	if n != 10 {
		t.Fatalf("slot trống = %d, muốn 10", n)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/seed/ -v`
Expected: FAIL — package `seed` chưa tồn tại.

- [ ] **Step 3: Viết `internal/seed/seed.go`**

```go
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
	if err := insertBatched(ctx, s.Products().Name(), spec.Products, func(i int) any {
		return domain.Product{
			ID:         bson.NewObjectID(),
			Name:       fmt.Sprintf("Sản phẩm %06d", i+1),
			Price:      int64(10000 + (i%900)*100),
			CategoryID: catIDs[i%len(catIDs)],
			SKU:        fmt.Sprintf("SKU-%06d", i+1),
			CreatedAt:  now,
		}
	}, s); err != nil {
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

func insertBatched(ctx context.Context, _ string, n int, build func(i int) any, s *repo.Store) error {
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
```

- [ ] **Step 4: Chạy test để xác nhận pass**

Run: `go test ./internal/seed/ -v -count=1`
Expected: PASS — 4 test.

- [ ] **Step 5: Viết `cmd/seed/main.go` xuất data cho bench**

```go
package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/seed"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	s, err := repo.Connect(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close(ctx)

	start := time.Now()
	res, err := seed.Run(ctx, s, seed.DefaultSpec())
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("seed xong trong %s", time.Since(start).Round(time.Millisecond))

	outDir := "bench/data"
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	write(filepath.Join(outDir, "categories.json"), res.CategoryIDs)
	write(filepath.Join(outDir, "tokens.json"), res.Tokens)
	log.Printf("đã xuất %d categoryId và %d token vào %s/", len(res.CategoryIDs), len(res.Tokens), outDir)
}

func write(path string, v any) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := json.NewEncoder(f).Encode(v); err != nil {
		log.Fatal(err)
	}
}
```

- [ ] **Step 6: Chạy seed thật và kiểm chứng**

Run:
```bash
make infra
go run ./cmd/seed
docker compose exec -T mongo mongosh --quiet ecom --eval \
  'print(db.products.countDocuments({}), db.categories.countDocuments({}), db.users.countDocuments({}), db.voucher_slots.countDocuments({}))'
```
Expected: in ra `15000 200 20000 500`. Thư mục `bench/data/` có `categories.json` (200 phần tử) và `tokens.json` (20000 phần tử).

- [ ] **Step 7: Commit**

```bash
git add internal/seed cmd/seed
git commit -m "feat: seed 15k sản phẩm, 200 danh mục, 20k user và 500 slot voucher"
```

---

## Task 6: Catalog service + HTTP endpoint công khai

**Files:**
- Create: `internal/service/catalog.go`, `internal/transport/http/catalog_handler.go`, `internal/transport/http/catalog_handler_test.go`
- Modify: `internal/transport/http/router.go` (thêm field vào `Deps`, đăng ký route), `cmd/server/main.go` (wire)

**Interfaces:**
- Consumes: `repo.Catalog` (Task 4)
- Produces:
  - `type service.Catalog struct` với `func service.NewCatalog(c *repo.Catalog) *service.Catalog`
  - `(*service.Catalog).Categories(ctx) ([]domain.Category, error)`
  - `(*service.Catalog).Products(ctx context.Context, q service.ProductQuery) ([]domain.Product, error)`
  - `type service.ProductQuery struct { CategoryID *bson.ObjectID; Offset, Limit int }` với method `Normalize()` ép `Limit` vào khoảng 1–1000 (mặc định 20) và `Offset >= 0`
  - `Deps` bổ sung field `Catalog *service.Catalog`

Giới hạn trên của `Limit` là **1000** vì chủ đề #2 bench đúng `limit=1000`.

- [ ] **Step 1: Viết test thất bại**

`internal/transport/http/catalog_handler_test.go`:

```go
package httptransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func catalogRouter(t *testing.T) (http.Handler, bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	catA, catB := bson.NewObjectID(), bson.NewObjectID()
	if _, err := s.Categories().InsertMany(ctx, []any{
		domain.Category{ID: catA, Name: "Áo", Slug: "ao"},
		domain.Category{ID: catB, Name: "Quần", Slug: "quan"},
	}); err != nil {
		t.Fatal(err)
	}
	docs := []any{}
	for i := 0; i < 3; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "A", Price: 100,
			CategoryID: catA, SKU: "S", CreatedAt: time.Now(),
		})
	}
	docs = append(docs, domain.Product{
		ID: bson.NewObjectID(), Name: "B", Price: 200,
		CategoryID: catB, SKU: "S", CreatedAt: time.Now(),
	})
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s)),
	})
	return r, catA
}

func TestGetCategories(t *testing.T) {
	r, _ := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/categories", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got []domain.Category
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, muốn 2", len(got))
	}
}

func TestGetProductsLocTheoCategoryId(t *testing.T) {
	r, catA := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products?categoryId="+catA.Hex(), nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got []domain.Product
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("len = %d, muốn 3", len(got))
	}
}

func TestGetProductsCategoryIdSaiDinhDangTra400(t *testing.T) {
	r, _ := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products?categoryId=khong-phai-objectid", nil))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}

func TestGetProductsGioiHanLimitToiDa1000(t *testing.T) {
	r, _ := catalogRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products?limit=99999", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200 (limit bị ép về 1000, không phải lỗi)", rec.Code)
	}
}
```

Thêm vào `internal/service/catalog_test.go`:

```go
package service_test

import (
	"testing"

	"github.com/quangthine/ecom-perf/internal/service"
)

func TestProductQueryNormalize(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		in                          service.ProductQuery
		wantOffset, wantLimit       int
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
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/service/ ./internal/transport/http/ -v`
Expected: FAIL — `service.NewCatalog` và field `Deps.Catalog` chưa tồn tại.

- [ ] **Step 3: Viết `internal/service/catalog.go`**

```go
package service

import (
	"context"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const (
	defaultLimit = 20
	maxLimit     = 1000 // chủ đề #2 bench đúng limit=1000
)

type ProductQuery struct {
	CategoryID *bson.ObjectID
	Offset     int
	Limit      int
}

func (q *ProductQuery) Normalize() {
	if q.Offset < 0 {
		q.Offset = 0
	}
	if q.Limit <= 0 {
		q.Limit = defaultLimit
	}
	if q.Limit > maxLimit {
		q.Limit = maxLimit
	}
}

type Catalog struct{ repo *repo.Catalog }

func NewCatalog(r *repo.Catalog) *Catalog { return &Catalog{repo: r} }

func (c *Catalog) Categories(ctx context.Context) ([]domain.Category, error) {
	return c.repo.ListCategories(ctx)
}

func (c *Catalog) Products(ctx context.Context, q ProductQuery) ([]domain.Product, error) {
	q.Normalize()
	return c.repo.ListProducts(ctx, q.CategoryID, q.Offset, q.Limit)
}
```

- [ ] **Step 4: Viết `internal/transport/http/catalog_handler.go`**

```go
package httptransport

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (d Deps) handleCategories(w http.ResponseWriter, r *http.Request) {
	out, err := d.Catalog.Categories(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d Deps) handleProducts(w http.ResponseWriter, r *http.Request) {
	q := service.ProductQuery{
		Offset: atoiOr(r.URL.Query().Get("offset"), 0),
		Limit:  atoiOr(r.URL.Query().Get("limit"), 0),
	}
	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		id, err := bson.ObjectIDFromHex(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "categoryId không đúng định dạng ObjectID")
			return
		}
		q.CategoryID = &id
	}

	out, err := d.Catalog.Products(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func atoiOr(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}
```

- [ ] **Step 5: Cập nhật `internal/transport/http/router.go`**

```go
package httptransport

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/quangthine/ecom-perf/internal/service"
)

type Deps struct {
	Catalog *service.Catalog
}

func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Route("/api", func(api chi.Router) {
		if d.Catalog != nil {
			api.Get("/categories", d.handleCategories)
			api.Get("/products", d.handleProducts)
		}
	})

	return r
}
```

- [ ] **Step 6: Wire vào `cmd/server/main.go`**

Thay phần khởi tạo router:

```go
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

	deps := httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(store)),
	}
	log.Printf("HTTP listening on %s", cfg.HTTPAddr)
	if err := http.ListenAndServe(cfg.HTTPAddr, httptransport.NewRouter(deps)); err != nil {
		log.Fatal(err)
	}
```

- [ ] **Step 7: Chạy test để xác nhận pass**

Run: `go test ./internal/... -v -count=1`
Expected: PASS toàn bộ.

- [ ] **Step 8: Kiểm chứng end-to-end**

Run:
```bash
make up && sleep 15
curl -s "localhost:18080/api/categories" | head -c 200; echo
CAT=$(curl -s localhost:18080/api/categories | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')
curl -s "localhost:18080/api/products?categoryId=$CAT&limit=3" | head -c 300; echo
```
Expected: trả JSON danh mục và đúng 3 sản phẩm của danh mục đó.

- [ ] **Step 9: Commit**

```bash
git add internal/service internal/transport/http cmd/server
git commit -m "feat: API công khai list danh mục và filter sản phẩm theo danh mục"
```

---

## Task 7: Auth — login, resolver token, middleware tuỳ chọn

**Files:**
- Create: `internal/repo/auth.go`, `internal/service/auth.go`, `internal/transport/http/auth.go`, `internal/transport/http/auth_test.go`
- Modify: `internal/transport/http/router.go`, `cmd/server/main.go`

**Interfaces:**
- Consumes: `repo.Store`, `domain.User`, `domain.Session`
- Produces:
  - `func repo.NewAuth(s *Store) *repo.Auth`
  - `(*repo.Auth).UserByToken(ctx, token string) (*domain.User, error)` — trả `repo.ErrNotFound` nếu không có hoặc session hết hạn. **Đây là đường Cơ bản của chủ đề #3: đúng 2 query Mongo mỗi lần gọi.**
  - `(*repo.Auth).SessionByEmail(ctx, email string) (*domain.Session, error)`
  - `var repo.ErrNotFound = errors.New("not found")`
  - `func service.NewAuth(a *repo.Auth, c UserCache) *service.Auth` với `type service.UserCache interface { Get(ctx, token string) (*domain.User, bool); Set(ctx, token string, u *domain.User) }` — Task 8 sẽ cắm Redis vào; ở task này truyền `nil`.
  - `(*service.Auth).UserByToken(ctx, token) (*domain.User, error)`
  - `(*service.Auth).Login(ctx, email string) (string, error)` → trả token
  - `func httptransport.OptionalAuth(a *service.Auth) func(http.Handler) http.Handler`
  - `func httptransport.UserFrom(ctx context.Context) (*domain.User, bool)`
  - `Deps` bổ sung `Auth *service.Auth`

Middleware **tuỳ chọn** theo đúng spec mục 2.3: không có header `Authorization` thì đi tiếp, không tốn query nào. Có header mà token sai thì trả 401.

- [ ] **Step 1: Viết test thất bại**

`internal/transport/http/auth_test.go`:

```go
package httptransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func authRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{
		ID: uid, Email: "a@example.com", Name: "A", PasswordHash: "x",
	}); err != nil {
		t.Fatal(err)
	}
	const token = "token-hop-le"
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: uid,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s)),
		Auth:    service.NewAuth(repo.NewAuth(s), nil),
	})
	return r, token
}

func TestProductsKhongCoTokenVanTra200(t *testing.T) {
	r, _ := authRouter(t)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/products", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, muốn 200 — auth phải là tuỳ chọn", rec.Code)
	}
}

func TestProductsTokenHopLeTra200(t *testing.T) {
	r, token := authRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestProductsTokenSaiTra401(t *testing.T) {
	r, _ := authRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/products", nil)
	req.Header.Set("Authorization", "Bearer token-bay-ba")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, muốn 401", rec.Code)
	}
}

func TestLoginTraToken(t *testing.T) {
	r, _ := authRouter(t)
	body := `{"email":"a@example.com"}`
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", stringReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Token == "" {
		t.Fatal("token rỗng")
	}
}
```

Thêm helper dùng chung `internal/transport/http/helpers_test.go`:

```go
package httptransport_test

import (
	"io"
	"strings"
)

func stringReader(s string) io.Reader { return strings.NewReader(s) }
```

Test cho repo, `internal/repo/auth_test.go`:

```go
package repo_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestUserByTokenHetHanTraErrNotFound(t *testing.T) {
	ctx := context.Background()
	s := testsupport.Store(t)

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{ID: uid, Email: "e@e.com", Name: "E"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: "het-han", UserID: uid,
		ExpiresAt: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	_, err := repo.NewAuth(s).UserByToken(ctx, "het-han")
	if !errors.Is(err, repo.ErrNotFound) {
		t.Fatalf("err = %v, muốn ErrNotFound", err)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/repo/ ./internal/transport/http/ -v`
Expected: FAIL — `repo.NewAuth`, `service.NewAuth`, `Deps.Auth` chưa tồn tại.

- [ ] **Step 3: Viết `internal/repo/auth.go`**

```go
package repo

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

var ErrNotFound = errors.New("not found")

type Auth struct{ s *Store }

func NewAuth(s *Store) *Auth { return &Auth{s: s} }

// UserByToken là đường Cơ bản của chủ đề #3: mỗi lần gọi tốn đúng 2 query Mongo
// (một cho sessions, một cho users). Bản Cải tiến ở Task 8 cache kết quả này.
func (a *Auth) UserByToken(ctx context.Context, token string) (*domain.User, error) {
	var sess domain.Session
	err := a.s.Sessions().FindOne(ctx, bson.M{"token": token}).Decode(&sess)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if time.Now().After(sess.ExpiresAt) {
		return nil, ErrNotFound
	}

	var u domain.User
	err = a.s.Users().FindOne(ctx, bson.M{"_id": sess.UserID}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// IssueToken tạo session mới cho email đã tồn tại. Dùng cho endpoint login.
func (a *Auth) IssueToken(ctx context.Context, email string) (string, error) {
	var u domain.User
	err := a.s.Users().FindOne(ctx, bson.M{"email": email}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)

	_, err = a.s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: u.ID,
		ExpiresAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		return "", err
	}
	return token, nil
}
```

- [ ] **Step 4: Viết `internal/service/auth.go`**

```go
package service

import (
	"context"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
)

// UserCache là điểm cắm của chủ đề #3. nil = chế độ Cơ bản (luôn hỏi Mongo).
type UserCache interface {
	Get(ctx context.Context, token string) (*domain.User, bool)
	Set(ctx context.Context, token string, u *domain.User)
}

type Auth struct {
	repo  *repo.Auth
	cache UserCache
}

func NewAuth(a *repo.Auth, c UserCache) *Auth { return &Auth{repo: a, cache: c} }

func (a *Auth) UserByToken(ctx context.Context, token string) (*domain.User, error) {
	if a.cache != nil {
		if u, ok := a.cache.Get(ctx, token); ok {
			return u, nil
		}
	}
	u, err := a.repo.UserByToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if a.cache != nil {
		a.cache.Set(ctx, token, u)
	}
	return u, nil
}

func (a *Auth) Login(ctx context.Context, email string) (string, error) {
	return a.repo.IssueToken(ctx, email)
}
```

- [ ] **Step 5: Viết `internal/transport/http/auth.go`**

```go
package httptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/service"
)

type ctxKey int

const userKey ctxKey = iota

func UserFrom(ctx context.Context) (*domain.User, bool) {
	u, ok := ctx.Value(userKey).(*domain.User)
	return u, ok
}

// OptionalAuth chỉ chạm DB/cache khi request thực sự gửi Authorization.
// Nhờ vậy chủ đề #1 (bench không token) không bị nhiễu bởi chi phí auth.
func OptionalAuth(a *service.Auth) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := r.Header.Get("Authorization")
			if raw == "" || a == nil {
				next.ServeHTTP(w, r)
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
			u, err := a.UserByToken(r.Context(), token)
			if err != nil {
				writeErr(w, http.StatusUnauthorized, "token không hợp lệ")
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey, u)))
		})
	}
}

func (d Deps) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Email == "" {
		writeErr(w, http.StatusBadRequest, "thiếu email")
		return
	}
	token, err := d.Auth.Login(r.Context(), body.Email)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "email không tồn tại")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"token": token})
}
```

- [ ] **Step 6: Cập nhật router**

Trong `NewRouter`, thay khối `r.Route("/api", ...)`:

```go
	r.Route("/api", func(api chi.Router) {
		api.Use(OptionalAuth(d.Auth))

		if d.Auth != nil {
			api.Post("/auth/login", d.handleLogin)
		}
		if d.Catalog != nil {
			api.Get("/categories", d.handleCategories)
			api.Get("/products", d.handleProducts)
		}
	})
```

và thêm field vào `Deps`:

```go
type Deps struct {
	Catalog *service.Catalog
	Auth    *service.Auth
}
```

- [ ] **Step 7: Wire vào `cmd/server/main.go`**

```go
	deps := httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(store)),
		Auth:    service.NewAuth(repo.NewAuth(store), nil), // Task 8 thay nil bằng cache
	}
```

- [ ] **Step 8: Chạy test để xác nhận pass**

Run: `go test ./internal/... -v -count=1`
Expected: PASS — gồm 4 test HTTP mới và 1 test repo mới.

- [ ] **Step 9: Commit**

```bash
git add internal/repo/auth.go internal/service/auth.go internal/transport/http cmd/server
git commit -m "feat: login và middleware auth tuỳ chọn (đường Cơ bản của chủ đề #3)"
```

---

## Task 8: Session cache Redis — Cải tiến của chủ đề #3

**Files:**
- Create: `internal/cache/session.go`, `internal/cache/session_test.go`
- Modify: `cmd/server/main.go`

**Interfaces:**
- Consumes: `service.UserCache` interface (Task 7), `*redis.Client` (Task 3)
- Produces:
  - `func cache.NewSession(rdb *redis.Client, ttl time.Duration) *cache.Session` — thoả `service.UserCache`
  - `const cache.SessionTTL = 15 * time.Minute`
  - Key Redis: `sess:<token>`, value là JSON của `domain.User`

- [ ] **Step 1: Viết test thất bại**

`internal/cache/session_test.go`:

```go
package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestSessionCacheMissRoiHit(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewSession(rdb, time.Minute)

	if _, ok := c.Get(ctx, "chua-co"); ok {
		t.Fatal("muốn miss ở lần đầu")
	}

	u := &domain.User{ID: bson.NewObjectID(), Email: "a@b.com", Name: "A"}
	c.Set(ctx, "tok", u)

	got, ok := c.Get(ctx, "tok")
	if !ok {
		t.Fatal("muốn hit sau khi Set")
	}
	if got.ID != u.ID || got.Email != u.Email {
		t.Fatalf("got = %+v, muốn %+v", got, u)
	}
}

func TestSessionCacheDatDungKeyVaTTL(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewSession(rdb, 30*time.Second)

	c.Set(ctx, "tok", &domain.User{ID: bson.NewObjectID(), Email: "a@b.com"})

	ttl, err := rdb.TTL(ctx, "sess:tok").Result()
	if err != nil {
		t.Fatal(err)
	}
	if ttl <= 0 || ttl > 30*time.Second {
		t.Fatalf("TTL = %v, muốn trong khoảng (0, 30s]", ttl)
	}
}

func TestSessionCacheDuLieuHongThiCoiNhuMiss(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewSession(rdb, time.Minute)

	if err := rdb.Set(ctx, "sess:tok", "{khong-phai-json", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Get(ctx, "tok"); ok {
		t.Fatal("JSON hỏng phải coi như miss, không được panic")
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/cache/ -v`
Expected: FAIL — `cache.NewSession` chưa tồn tại.

- [ ] **Step 3: Viết `internal/cache/session.go`**

```go
package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/redis/go-redis/v9"
)

const SessionTTL = 15 * time.Minute

type Session struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewSession(rdb *redis.Client, ttl time.Duration) *Session {
	return &Session{rdb: rdb, ttl: ttl}
}

func (s *Session) key(token string) string { return "sess:" + token }

func (s *Session) Get(ctx context.Context, token string) (*domain.User, bool) {
	b, err := s.rdb.Get(ctx, s.key(token)).Bytes()
	if err != nil {
		return nil, false
	}
	var u domain.User
	if err := json.Unmarshal(b, &u); err != nil {
		return nil, false
	}
	return &u, true
}

func (s *Session) Set(ctx context.Context, token string, u *domain.User) {
	b, err := json.Marshal(u)
	if err != nil {
		return
	}
	// Lỗi ghi cache không được làm hỏng request: cache là tối ưu, không phải nguồn sự thật.
	_ = s.rdb.Set(ctx, s.key(token), b, s.ttl).Err()
}
```

- [ ] **Step 4: Chạy test để xác nhận pass**

Run: `go test ./internal/cache/ -v -count=1`
Expected: PASS — 4 test (gồm `TestRedisRoundTrip` cũ).

- [ ] **Step 5: Wire theo flag trong `cmd/server/main.go`**

```go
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

	deps := httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(store)),
		Auth:    service.NewAuth(repo.NewAuth(store), userCache),
	}
```

- [ ] **Step 6: Kiểm chứng hai chế độ khác nhau thật**

Run:
```bash
OPT_SESSION_CACHE=0 docker compose up -d --force-recreate api && sleep 12
docker compose logs api | grep "chủ đề #3"
TOK=$(curl -s -X POST localhost:18080/api/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"user000001@example.com"}' | python3 -c 'import json,sys;print(json.load(sys.stdin)["token"])')
docker compose exec -T redis redis-cli KEYS 'sess:*' | wc -l   # muốn 0
curl -s -o /dev/null -H "Authorization: Bearer $TOK" localhost:18080/api/products
docker compose exec -T redis redis-cli KEYS 'sess:*' | wc -l   # vẫn muốn 0

OPT_SESSION_CACHE=1 docker compose up -d --force-recreate api && sleep 12
curl -s -o /dev/null -H "Authorization: Bearer $TOK" localhost:18080/api/products
docker compose exec -T redis redis-cli KEYS 'sess:*' | wc -l   # muốn 1
```
Expected: 0 / 0 / 1 đúng như chú thích.

- [ ] **Step 7: Commit**

```bash
git add internal/cache cmd/server
git commit -m "feat: cache session user ở Redis (Cải tiến chủ đề #3)"
```

---

## Task 9: Query cache Redis — Cải tiến của chủ đề #4

**Files:**
- Create: `internal/cache/query.go`, `internal/cache/query_test.go`
- Modify: `internal/service/catalog.go`, `internal/service/catalog_test.go`, `cmd/server/main.go`

**Interfaces:**
- Consumes: `*redis.Client`, `domain.Product`
- Produces:
  - `func cache.NewQuery(rdb *redis.Client, ttl time.Duration) *cache.Query`
  - `(*cache.Query).Get(ctx, key string) ([]domain.Product, bool)`
  - `(*cache.Query).Set(ctx, key string, ps []domain.Product)`
  - `(*cache.Query).InvalidateProducts(ctx) error` — xoá theo prefix `products:` bằng `SCAN`, gọi khi admin đổi sản phẩm
  - `const cache.QueryTTL = 60 * time.Second`
  - `func service.ProductCacheKey(q ProductQuery) string` → `products:cat=<hex|all>:offset=<n>:limit=<n>`
  - `type service.ProductCache interface { Get(ctx, key string) ([]domain.Product, bool); Set(ctx, key string, ps []domain.Product) }`
  - `service.NewCatalog` đổi chữ ký thành `NewCatalog(r *repo.Catalog, c ProductCache) *Catalog` — **mọi nơi gọi phải cập nhật** (`catalog_handler_test.go`, `auth_test.go`, `cmd/server/main.go`); truyền `nil` cho chế độ Cơ bản.

- [ ] **Step 1: Viết test thất bại**

`internal/cache/query_test.go`:

```go
package cache_test

import (
	"context"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/cache"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestQueryCacheRoundTrip(t *testing.T) {
	ctx := context.Background()
	c := cache.NewQuery(testsupport.Redis(t), time.Minute)

	if _, ok := c.Get(ctx, "products:cat=all:offset=0:limit=100"); ok {
		t.Fatal("muốn miss ở lần đầu")
	}

	ps := []domain.Product{{ID: bson.NewObjectID(), Name: "P", Price: 9}}
	c.Set(ctx, "products:cat=all:offset=0:limit=100", ps)

	got, ok := c.Get(ctx, "products:cat=all:offset=0:limit=100")
	if !ok {
		t.Fatal("muốn hit")
	}
	if len(got) != 1 || got[0].Name != "P" {
		t.Fatalf("got = %+v", got)
	}
}

func TestQueryCacheInvalidateXoaHetKeyProducts(t *testing.T) {
	ctx := context.Background()
	rdb := testsupport.Redis(t)
	c := cache.NewQuery(rdb, time.Minute)

	c.Set(ctx, "products:cat=a:offset=0:limit=20", []domain.Product{{Name: "x"}})
	c.Set(ctx, "products:cat=b:offset=0:limit=20", []domain.Product{{Name: "y"}})
	if err := rdb.Set(ctx, "sess:giu-lai", "v", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}

	if err := c.InvalidateProducts(ctx); err != nil {
		t.Fatal(err)
	}

	if n, _ := rdb.Exists(ctx, "products:cat=a:offset=0:limit=20").Result(); n != 0 {
		t.Error("key products còn sót")
	}
	if n, _ := rdb.Exists(ctx, "sess:giu-lai").Result(); n != 1 {
		t.Error("InvalidateProducts không được đụng key sess:")
	}
}

func TestQueryCacheRongVanDuocCache(t *testing.T) {
	// Danh mục rỗng cũng phải được cache, nếu không sẽ dội hết vào DB.
	ctx := context.Background()
	c := cache.NewQuery(testsupport.Redis(t), time.Minute)

	c.Set(ctx, "products:cat=rong:offset=0:limit=20", []domain.Product{})
	got, ok := c.Get(ctx, "products:cat=rong:offset=0:limit=20")
	if !ok {
		t.Fatal("kết quả rỗng vẫn phải là hit")
	}
	if len(got) != 0 {
		t.Fatalf("len = %d, muốn 0", len(got))
	}
}
```

Thêm vào `internal/service/catalog_test.go`:

```go
func TestProductCacheKey(t *testing.T) {
	id, err := bson.ObjectIDFromHex("0123456789abcdef01234567")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		q    service.ProductQuery
		want string
	}{
		{"có danh mục", service.ProductQuery{CategoryID: &id, Offset: 0, Limit: 100},
			"products:cat=0123456789abcdef01234567:offset=0:limit=100"},
		{"không danh mục", service.ProductQuery{Offset: 20, Limit: 20},
			"products:cat=all:offset=20:limit=20"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := service.ProductCacheKey(tc.q); got != tc.want {
				t.Fatalf("= %q, muốn %q", got, tc.want)
			}
		})
	}
}
```

(thêm import `"go.mongodb.org/mongo-driver/v2/bson"` vào file test này)

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/cache/ ./internal/service/ -v`
Expected: FAIL — `cache.NewQuery` và `service.ProductCacheKey` chưa tồn tại.

- [ ] **Step 3: Viết `internal/cache/query.go`**

```go
package cache

import (
	"context"
	"encoding/json"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/redis/go-redis/v9"
)

const (
	QueryTTL      = 60 * time.Second
	productPrefix = "products:"
)

type Query struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewQuery(rdb *redis.Client, ttl time.Duration) *Query {
	return &Query{rdb: rdb, ttl: ttl}
}

func (q *Query) Get(ctx context.Context, key string) ([]domain.Product, bool) {
	b, err := q.rdb.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var ps []domain.Product
	if err := json.Unmarshal(b, &ps); err != nil {
		return nil, false
	}
	return ps, true
}

func (q *Query) Set(ctx context.Context, key string, ps []domain.Product) {
	b, err := json.Marshal(ps)
	if err != nil {
		return
	}
	_ = q.rdb.Set(ctx, key, b, q.ttl).Err()
}

// InvalidateProducts dùng SCAN thay cho KEYS để không block Redis.
func (q *Query) InvalidateProducts(ctx context.Context) error {
	var cursor uint64
	for {
		keys, next, err := q.rdb.Scan(ctx, cursor, productPrefix+"*", 500).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := q.rdb.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		if next == 0 {
			return nil
		}
		cursor = next
	}
}
```

- [ ] **Step 4: Cập nhật `internal/service/catalog.go`**

Thêm interface, hàm key, và cắm cache vào `Products`:

```go
type ProductCache interface {
	Get(ctx context.Context, key string) ([]domain.Product, bool)
	Set(ctx context.Context, key string, ps []domain.Product)
}

func ProductCacheKey(q ProductQuery) string {
	cat := "all"
	if q.CategoryID != nil {
		cat = q.CategoryID.Hex()
	}
	return fmt.Sprintf("products:cat=%s:offset=%d:limit=%d", cat, q.Offset, q.Limit)
}

type Catalog struct {
	repo  *repo.Catalog
	cache ProductCache
}

func NewCatalog(r *repo.Catalog, c ProductCache) *Catalog {
	return &Catalog{repo: r, cache: c}
}

func (c *Catalog) Products(ctx context.Context, q ProductQuery) ([]domain.Product, error) {
	q.Normalize()

	key := ""
	if c.cache != nil {
		key = ProductCacheKey(q)
		if ps, ok := c.cache.Get(ctx, key); ok {
			return ps, nil
		}
	}

	ps, err := c.repo.ListProducts(ctx, q.CategoryID, q.Offset, q.Limit)
	if err != nil {
		return nil, err
	}
	if c.cache != nil {
		c.cache.Set(ctx, key, ps)
	}
	return ps, nil
}
```

Thêm import `"fmt"`. **Quan trọng:** `Normalize()` phải chạy TRƯỚC khi tính key, nếu không `limit=99999` và `limit=1000` sẽ sinh hai key khác nhau cho cùng một kết quả.

- [ ] **Step 5: Cập nhật mọi nơi gọi `NewCatalog`**

Trong `internal/transport/http/catalog_handler_test.go` và `auth_test.go`, đổi:

```go
	Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
```

- [ ] **Step 6: Chạy test để xác nhận pass**

Run: `go test ./internal/... -v -count=1`
Expected: PASS toàn bộ, gồm 3 test cache mới và `TestProductCacheKey`.

- [ ] **Step 7: Wire theo flag trong `cmd/server/main.go`**

```go
	var prodCache service.ProductCache
	if cfg.QueryCache {
		prodCache = cache.NewQuery(rdb, cache.QueryTTL)
		log.Printf("chủ đề #4: BẬT query cache (TTL %s)", cache.QueryTTL)
	} else {
		log.Printf("chủ đề #4: TẮT query cache")
	}

	deps := httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(store), prodCache),
		Auth:    service.NewAuth(repo.NewAuth(store), userCache),
	}
```

- [ ] **Step 8: Kiểm chứng**

Run:
```bash
OPT_QUERY_CACHE=1 docker compose up -d --force-recreate api && sleep 12
docker compose exec -T redis redis-cli FLUSHALL
CAT=$(curl -s localhost:18080/api/categories | python3 -c 'import json,sys;print(json.load(sys.stdin)[0]["id"])')
curl -s -o /dev/null "localhost:18080/api/products?categoryId=$CAT&offset=0&limit=100"
docker compose exec -T redis redis-cli KEYS 'products:*'
```
Expected: in ra đúng một key `products:cat=<hex>:offset=0:limit=100`.

- [ ] **Step 9: Commit**

```bash
git add internal/cache internal/service internal/transport/http cmd/server
git commit -m "feat: cache danh sách sản phẩm theo offset/limit ở Redis (Cải tiến chủ đề #4)"
```

---

## Task 10: Giỏ hàng guest + đặt hàng

**Files:**
- Create: `internal/repo/order.go`, `internal/service/order.go`, `internal/transport/http/order_handler.go`, `internal/transport/http/order_handler_test.go`
- Modify: `internal/transport/http/router.go`, `cmd/server/main.go`

**Interfaces:**
- Consumes: `repo.Store`, `repo.Catalog`, `domain.Cart/CartItem/Order/Shipping`
- Produces:
  - `func repo.NewOrder(s *Store) *repo.Order`
  - `(*repo.Order).CreateCart(ctx) (*domain.Cart, error)`
  - `(*repo.Order).CartByID(ctx, id bson.ObjectID) (*domain.Cart, error)` — `repo.ErrNotFound` nếu không có
  - `(*repo.Order).AddItem(ctx, cartID bson.ObjectID, it domain.CartItem) error`
  - `(*repo.Order).ProductByID(ctx, id bson.ObjectID) (*domain.Product, error)`
  - `(*repo.Order).CreateOrder(ctx, o domain.Order) error`
  - `func service.NewOrder(o *repo.Order) *service.Order`
  - `(*service.Order).CreateCart(ctx) (*domain.Cart, error)`
  - `(*service.Order).AddItem(ctx, cartID, productID bson.ObjectID, qty int) error`
  - `(*service.Order).Place(ctx, cartID bson.ObjectID, sh domain.Shipping) (*domain.Order, error)`
  - `var service.ErrEmptyCart`, `service.ErrInvalidShipping`
  - `Deps` bổ sung `Order *service.Order`

Giá và tên sản phẩm được **snapshot** vào `CartItem` lúc thêm vào giỏ, để đơn hàng không đổi khi admin sửa giá.

- [ ] **Step 1: Viết test thất bại**

`internal/transport/http/order_handler_test.go`:

```go
package httptransport_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func orderRouter(t *testing.T) (http.Handler, bson.ObjectID, *repo.Store) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	pid := bson.NewObjectID()
	if _, err := s.Products().InsertOne(ctx, domain.Product{
		ID: pid, Name: "Áo thun", Price: 150000,
		CategoryID: bson.NewObjectID(), SKU: "AT-01", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Catalog: service.NewCatalog(repo.NewCatalog(s), nil),
		Order:   service.NewOrder(repo.NewOrder(s)),
	})
	return r, pid, s
}

func do(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, stringReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestGuestDatHangDayDu(t *testing.T) {
	r, pid, s := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("tạo cart: status = %d, body = %s", rec.Code, rec.Body)
	}
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":2}`, pid.Hex()))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("thêm item: status = %d, body = %s", rec.Code, rec.Body)
	}

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"Quang","phone":"0900000000","address":"Hà Nội"}}`,
		cart.ID.Hex()))
	if rec.Code != http.StatusCreated {
		t.Fatalf("đặt hàng: status = %d, body = %s", rec.Code, rec.Body)
	}

	var got domain.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 300000 {
		t.Errorf("Total = %d, muốn 300000 (150000 x 2)", got.Total)
	}
	if got.Shipping.Name != "Quang" {
		t.Errorf("Shipping.Name = %q", got.Shipping.Name)
	}
	if got.Status != "pending" {
		t.Errorf("Status = %q, muốn pending", got.Status)
	}

	n, err := s.Orders().CountDocuments(context.Background(), bson.M{})
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("orders trong DB = %d, muốn 1", n)
	}
}

func TestDatHangGioRongTra400(t *testing.T) {
	r, _, _ := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"A","phone":"09","address":"X"}}`, cart.ID.Hex()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}

func TestDatHangThieuThongTinGiaoHangTra400(t *testing.T) {
	r, pid, _ := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}
	do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":1}`, pid.Hex()))

	rec = do(t, r, http.MethodPost, "/api/orders", fmt.Sprintf(
		`{"cartId":%q,"shipping":{"name":"","phone":"","address":""}}`, cart.ID.Hex()))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, muốn 400", rec.Code)
	}
}

func TestThemSanPhamKhongTonTaiTra404(t *testing.T) {
	r, _, _ := orderRouter(t)

	rec := do(t, r, http.MethodPost, "/api/cart", "")
	var cart domain.Cart
	if err := json.Unmarshal(rec.Body.Bytes(), &cart); err != nil {
		t.Fatal(err)
	}

	rec = do(t, r, http.MethodPost, "/api/cart/"+cart.ID.Hex()+"/items",
		fmt.Sprintf(`{"productId":%q,"qty":1}`, bson.NewObjectID().Hex()))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, muốn 404", rec.Code)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/transport/http/ -run 'Order|DatHang|ThemSanPham' -v`
Expected: FAIL — `repo.NewOrder`, `service.NewOrder`, `Deps.Order` chưa tồn tại.

- [ ] **Step 3: Viết `internal/repo/order.go`**

```go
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
```

Thêm helper dùng chung vào `internal/repo/client.go`:

```go
func nowUTC() time.Time { return time.Now().UTC() }

func findRecent(limit int) options.Lister[options.FindOptions] {
	return options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}}).
		SetLimit(int64(limit))
}
```

(thêm import `"time"` vào `client.go`)

- [ ] **Step 4: Viết `internal/service/order.go`**

```go
package service

import (
	"context"
	"errors"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrEmptyCart        = errors.New("giỏ hàng rỗng")
	ErrInvalidShipping  = errors.New("thiếu thông tin giao hàng")
	ErrInvalidQuantity  = errors.New("số lượng phải lớn hơn 0")
)

type Order struct{ repo *repo.Order }

func NewOrder(r *repo.Order) *Order { return &Order{repo: r} }

func (o *Order) CreateCart(ctx context.Context) (*domain.Cart, error) {
	return o.repo.CreateCart(ctx)
}

// AddItem snapshot tên và giá tại thời điểm thêm vào giỏ, để đơn hàng
// không thay đổi khi admin sửa giá sản phẩm sau đó.
func (o *Order) AddItem(ctx context.Context, cartID, productID bson.ObjectID, qty int) error {
	if qty <= 0 {
		return ErrInvalidQuantity
	}
	p, err := o.repo.ProductByID(ctx, productID)
	if err != nil {
		return err
	}
	return o.repo.AddItem(ctx, cartID, domain.CartItem{
		ProductID: p.ID, Name: p.Name, Price: p.Price, Qty: qty,
	})
}

func (o *Order) Place(ctx context.Context, cartID bson.ObjectID, sh domain.Shipping) (*domain.Order, error) {
	if sh.Name == "" || sh.Phone == "" || sh.Address == "" {
		return nil, ErrInvalidShipping
	}
	cart, err := o.repo.CartByID(ctx, cartID)
	if err != nil {
		return nil, err
	}
	if len(cart.Items) == 0 {
		return nil, ErrEmptyCart
	}

	var total int64
	for _, it := range cart.Items {
		total += it.Price * int64(it.Qty)
	}

	ord := domain.Order{
		ID:        bson.NewObjectID(),
		Items:     cart.Items,
		Shipping:  sh,
		Total:     total,
		Status:    "pending",
		CreatedAt: nowUTC(),
	}
	if err := o.repo.CreateOrder(ctx, ord); err != nil {
		return nil, err
	}
	return &ord, nil
}
```

Thêm `internal/service/time.go`:

```go
package service

import "time"

func nowUTC() time.Time { return time.Now().UTC() }
```

- [ ] **Step 5: Viết `internal/transport/http/order_handler.go`**

```go
package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (d Deps) handleCreateCart(w http.ResponseWriter, r *http.Request) {
	c, err := d.Order.CreateCart(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (d Deps) handleAddItem(w http.ResponseWriter, r *http.Request) {
	cartID, err := bson.ObjectIDFromHex(chi.URLParam(r, "cartID"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "cartId không hợp lệ")
		return
	}
	var body struct {
		ProductID string `json:"productId"`
		Qty       int    `json:"qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body không hợp lệ")
		return
	}
	pid, err := bson.ObjectIDFromHex(body.ProductID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "productId không hợp lệ")
		return
	}

	switch err := d.Order.AddItem(r.Context(), cartID, pid, body.Qty); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "không tìm thấy sản phẩm hoặc giỏ hàng")
	case errors.Is(err, service.ErrInvalidQuantity):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}

func (d Deps) handlePlaceOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CartID   string          `json:"cartId"`
		Shipping domain.Shipping `json:"shipping"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body không hợp lệ")
		return
	}
	cartID, err := bson.ObjectIDFromHex(body.CartID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "cartId không hợp lệ")
		return
	}

	ord, err := d.Order.Place(r.Context(), cartID, body.Shipping)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, ord)
	case errors.Is(err, service.ErrEmptyCart), errors.Is(err, service.ErrInvalidShipping):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "không tìm thấy giỏ hàng")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
```

- [ ] **Step 6: Đăng ký route và wire**

`router.go` — thêm field `Order *service.Order` vào `Deps` và trong `r.Route("/api", ...)`:

```go
		if d.Order != nil {
			api.Post("/cart", d.handleCreateCart)
			api.Post("/cart/{cartID}/items", d.handleAddItem)
			api.Post("/orders", d.handlePlaceOrder)
		}
```

`cmd/server/main.go` — thêm `Order: service.NewOrder(repo.NewOrder(store)),` vào `deps`.

- [ ] **Step 7: Chạy test để xác nhận pass**

Run: `go test ./internal/... -v -count=1`
Expected: PASS toàn bộ, gồm 4 test đơn hàng mới.

- [ ] **Step 8: Commit**

```bash
git add internal/repo/order.go internal/repo/client.go internal/service internal/transport/http cmd/server
git commit -m "feat: giỏ hàng guest và đặt hàng có thông tin giao hàng"
```

---

## Task 11: Voucher — chiến lược Cơ bản và test chứng minh oversell

**Files:**
- Create: `internal/repo/voucher.go`, `internal/service/voucher.go`, `internal/service/voucher_test.go`

**Interfaces:**
- Consumes: `repo.Store`, `domain.Voucher/VoucherSlot/UserVoucher`
- Produces:
  - `func repo.NewVoucher(s *Store) *repo.Voucher`
  - `(*repo.Voucher).ByCode(ctx, code string) (*domain.Voucher, error)`
  - `(*repo.Voucher).DecrementAvailable(ctx, id bson.ObjectID) error`
  - `(*repo.Voucher).ClaimSlot(ctx, voucherID, userID bson.ObjectID) (bool, error)` — Task 12 dùng
  - `(*repo.Voucher).ReleaseSlot(ctx, voucherID, userID bson.ObjectID) error` — Task 12 dùng
  - `(*repo.Voucher).RecordClaim(ctx, userID, voucherID bson.ObjectID) error` — trả `repo.ErrDuplicate` nếu vi phạm unique index
  - `(*repo.Voucher).CountClaims(ctx, voucherID bson.ObjectID) (int64, error)`
  - `var repo.ErrDuplicate`
  - `func service.NewVoucher(v *repo.Voucher, mode string) *service.Voucher`
  - `(*service.Voucher).Claim(ctx, code string, userID bson.ObjectID) error`
  - `var service.ErrSoldOut`, `service.ErrAlreadyClaimed`

**Điểm mấu chốt của task này:** bản Cơ bản *phải* oversell. Đó là hành vi được kỳ vọng, không phải bug. Test khẳng định điều đó để report có bằng chứng.

- [ ] **Step 1: Viết test thất bại**

`internal/service/voucher_test.go`:

```go
package service_test

import (
	"context"
	"sync"
	"testing"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/seed"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	"go.mongodb.org/mongo-driver/v2/bson"
)

const slotCount = 50

func voucherFixture(t *testing.T, mode string) (*service.Voucher, *repo.Voucher, bson.ObjectID) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, seed.Spec{
		Categories: 1, Products: 1, Users: 0, VoucherSlots: slotCount,
	}); err != nil {
		t.Fatal(err)
	}

	vr := repo.NewVoucher(s)
	v, err := vr.ByCode(ctx, seed.VoucherCode)
	if err != nil {
		t.Fatal(err)
	}
	return service.NewVoucher(vr, mode), vr, v.ID
}

// claimConcurrently cho N user khác nhau cùng claim một lúc, trả về số lần thành công.
func claimConcurrently(t *testing.T, sv *service.Voucher, n int) int {
	t.Helper()
	ctx := context.Background()

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0

	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return ok
}

// Bản Cơ bản có race giữa lúc đọc availableCount và lúc $inc.
// Test này khẳng định lỗ hổng đó tồn tại — đây là bằng chứng cho report,
// KHÔNG phải bug cần sửa.
func TestClaimCoBanOversell(t *testing.T) {
	sv, vr, vid := voucherFixture(t, config.VoucherBasic)

	claimConcurrently(t, sv, 1000)

	n, err := vr.CountClaims(context.Background(), vid)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bản Cơ bản phát ra %d voucher trên hạn mức %d", n, slotCount)
	if n <= int64(slotCount) {
		t.Fatalf("phát ra %d voucher, kỳ vọng VƯỢT %d do race condition. "+
			"Nếu không vượt, hãy tăng số goroutine hoặc kiểm tra lại là mã có thực sự "+
			"đọc-rồi-ghi thành hai bước tách rời không.", n, slotCount)
	}
}

func TestClaimCoBanHetHangThiBaoSoldOut(t *testing.T) {
	sv, _, _ := voucherFixture(t, config.VoucherBasic)
	ctx := context.Background()

	// Claim tuần tự cho tới khi hết — không có race thì đúng slotCount lần.
	for i := 0; i < slotCount; i++ {
		if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != nil {
			t.Fatalf("lần claim thứ %d lỗi: %v", i+1, err)
		}
	}
	if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != service.ErrSoldOut {
		t.Fatalf("err = %v, muốn ErrSoldOut", err)
	}
}

func TestClaimMaKhongTonTai(t *testing.T) {
	sv, _, _ := voucherFixture(t, config.VoucherBasic)
	err := sv.Claim(context.Background(), "KHONG-CO-MA-NAY", bson.NewObjectID())
	if err == nil {
		t.Fatal("muốn lỗi khi mã không tồn tại")
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/service/ -run Claim -v`
Expected: FAIL — `repo.NewVoucher`, `service.NewVoucher` chưa tồn tại.

- [ ] **Step 3: Viết `internal/repo/voucher.go`**

```go
package repo

import (
	"context"
	"errors"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var ErrDuplicate = errors.New("duplicate")

type Voucher struct{ s *Store }

func NewVoucher(s *Store) *Voucher { return &Voucher{s: s} }

func (v *Voucher) ByCode(ctx context.Context, code string) (*domain.Voucher, error) {
	var out domain.Voucher
	err := v.s.Vouchers().FindOne(ctx, bson.M{"code": code}).Decode(&out)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DecrementAvailable trừ 1 KHÔNG kèm điều kiện. Đây chính là nửa sau của
// race condition ở chế độ Cơ bản: việc kiểm tra "> 0" nằm ở tầng service,
// tách rời khỏi thao tác ghi này.
func (v *Voucher) DecrementAvailable(ctx context.Context, id bson.ObjectID) error {
	_, err := v.s.Vouchers().UpdateOne(ctx,
		bson.M{"_id": id},
		bson.M{"$inc": bson.M{"availableCount": -1}})
	return err
}

// ClaimSlot chiếm một slot trống bằng một thao tác atomic ở mức document.
// Trả false nếu không còn slot nào. Đây là lõi của chế độ Cải tiến.
func (v *Voucher) ClaimSlot(ctx context.Context, voucherID, userID bson.ObjectID) (bool, error) {
	now := time.Now().UTC()
	err := v.s.VoucherSlots().FindOneAndUpdate(ctx,
		bson.M{"voucherId": voucherID, "userId": nil},
		bson.M{"$set": bson.M{"userId": userID, "claimedAt": now}},
		options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "slotIndex", Value: 1}}).
			SetReturnDocument(options.After),
	).Err()

	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// ReleaseSlot trả slot về trạng thái trống. Dùng khi ghi user_vouchers thất bại
// vì user đã claim trước đó — không được để slot bị nuốt mất.
func (v *Voucher) ReleaseSlot(ctx context.Context, voucherID, userID bson.ObjectID) error {
	_, err := v.s.VoucherSlots().UpdateOne(ctx,
		bson.M{"voucherId": voucherID, "userId": userID},
		bson.M{"$set": bson.M{"userId": nil, "claimedAt": nil}})
	return err
}

func (v *Voucher) RecordClaim(ctx context.Context, userID, voucherID bson.ObjectID) error {
	_, err := v.s.UserVouchers().InsertOne(ctx, domain.UserVoucher{
		ID: bson.NewObjectID(), UserID: userID, VoucherID: voucherID,
		ClaimedAt: time.Now().UTC(),
	})
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	return err
}

func (v *Voucher) CountClaims(ctx context.Context, voucherID bson.ObjectID) (int64, error) {
	return v.s.UserVouchers().CountDocuments(ctx, bson.M{"voucherId": voucherID})
}
```

- [ ] **Step 4: Viết `internal/service/voucher.go` (chỉ nhánh basic ở task này)**

```go
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/repo"
	"go.mongodb.org/mongo-driver/v2/bson"
)

var (
	ErrSoldOut        = errors.New("voucher đã hết")
	ErrAlreadyClaimed = errors.New("user đã nhận voucher này")
)

type Voucher struct {
	repo *repo.Voucher
	mode string
}

func NewVoucher(r *repo.Voucher, mode string) *Voucher {
	return &Voucher{repo: r, mode: mode}
}

func (v *Voucher) Claim(ctx context.Context, code string, userID bson.ObjectID) error {
	vc, err := v.repo.ByCode(ctx, code)
	if err != nil {
		return err
	}
	switch v.mode {
	case config.VoucherSlot:
		return v.claimSlot(ctx, vc.ID, userID)
	default:
		return v.claimBasic(ctx, vc, userID)
	}
}

// claimBasic là chế độ Cơ bản của chủ đề #5.
//
// Giữa bước đọc availableCount (đã xảy ra ở ByCode) và bước $inc bên dưới có
// một khoảng trống. Ở mức đồng thời cao, nhiều goroutine cùng đọc được giá trị
// "> 0" rồi cùng trừ, nên tổng số voucher phát ra VƯỢT hạn mức. Đây là hành vi
// cố ý để so sánh với chế độ slot, không phải lỗi cần vá.
func (v *Voucher) claimBasic(ctx context.Context, vc *domain.Voucher, userID bson.ObjectID) error {
	if vc.AvailableCount <= 0 {
		return ErrSoldOut
	}
	if err := v.repo.DecrementAvailable(ctx, vc.ID); err != nil {
		return fmt.Errorf("trừ available: %w", err)
	}
	if err := v.repo.RecordClaim(ctx, userID, vc.ID); err != nil {
		if errors.Is(err, repo.ErrDuplicate) {
			return ErrAlreadyClaimed
		}
		return err
	}
	return nil
}
```

Thêm import `"github.com/quangthine/ecom-perf/internal/domain"`. Hàm `claimSlot` được viết ở Task 12; tạm thời thêm stub để biên dịch được:

```go
func (v *Voucher) claimSlot(ctx context.Context, voucherID, userID bson.ObjectID) error {
	return errors.New("chưa cài đặt — xem Task 12")
}
```

- [ ] **Step 5: Chạy test để xác nhận pass**

Run: `go test ./internal/service/ -run Claim -v -count=1`
Expected: PASS — 3 test. Log của `TestClaimCoBanOversell` phải in ra con số **lớn hơn 50**.

- [ ] **Step 6: Commit**

```bash
git add internal/repo/voucher.go internal/service/voucher.go internal/service/voucher_test.go
git commit -m "feat: chiến lược voucher Cơ bản kèm test chứng minh oversell (chủ đề #5)"
```

---

## Task 12: Voucher — chiến lược slot atomic + endpoint HTTP

**Files:**
- Modify: `internal/service/voucher.go`, `internal/service/voucher_test.go`, `internal/transport/http/router.go`, `cmd/server/main.go`
- Create: `internal/transport/http/voucher_handler.go`, `internal/transport/http/voucher_handler_test.go`

**Interfaces:**
- Consumes: `repo.Voucher.ClaimSlot/ReleaseSlot/RecordClaim` (Task 11), `UserFrom` (Task 7)
- Produces: `Deps` bổ sung `Voucher *service.Voucher`; route `POST /api/wallet/vouchers`

- [ ] **Step 1: Viết test thất bại**

Thêm vào `internal/service/voucher_test.go`:

```go
// Chế độ Cải tiến: dù bao nhiêu request đồng thời, số voucher phát ra
// phải bằng ĐÚNG hạn mức. Đây là chỉ số quyết định của chủ đề #5.
func TestClaimSlotKhongBaoGioVuotHanMuc(t *testing.T) {
	sv, vr, vid := voucherFixture(t, config.VoucherSlot)

	ok := claimConcurrently(t, sv, 1000)

	n, err := vr.CountClaims(context.Background(), vid)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("bản Cải tiến phát ra %d voucher trên hạn mức %d (%d lần claim thành công)", n, slotCount, ok)
	if n != int64(slotCount) {
		t.Fatalf("phát ra %d voucher, muốn đúng %d", n, slotCount)
	}
	if ok != slotCount {
		t.Fatalf("%d lần claim báo thành công, muốn đúng %d", ok, slotCount)
	}
}

func TestClaimSlotHetHangThiBaoSoldOut(t *testing.T) {
	sv, _, _ := voucherFixture(t, config.VoucherSlot)
	ctx := context.Background()

	for i := 0; i < slotCount; i++ {
		if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != nil {
			t.Fatalf("lần claim thứ %d lỗi: %v", i+1, err)
		}
	}
	if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != service.ErrSoldOut {
		t.Fatalf("err = %v, muốn ErrSoldOut", err)
	}
}

// Cùng một user claim hai lần: lần hai phải bị từ chối VÀ slot phải được
// trả lại, nếu không hạn mức thực tế sẽ bị hụt.
func TestClaimSlotTrungUserThiTraSlotVe(t *testing.T) {
	sv, vr, vid := voucherFixture(t, config.VoucherSlot)
	ctx := context.Background()
	uid := bson.NewObjectID()

	if err := sv.Claim(ctx, seed.VoucherCode, uid); err != nil {
		t.Fatal(err)
	}
	if err := sv.Claim(ctx, seed.VoucherCode, uid); err != service.ErrAlreadyClaimed {
		t.Fatalf("err = %v, muốn ErrAlreadyClaimed", err)
	}

	// Vẫn còn đủ chỗ cho slotCount-1 user khác.
	for i := 0; i < slotCount-1; i++ {
		if err := sv.Claim(ctx, seed.VoucherCode, bson.NewObjectID()); err != nil {
			t.Fatalf("user thứ %d bị từ chối sớm: %v", i+2, err)
		}
	}
	n, _ := vr.CountClaims(ctx, vid)
	if n != int64(slotCount) {
		t.Fatalf("tổng claim = %d, muốn %d — slot bị nuốt mất", n, slotCount)
	}
}
```

`internal/transport/http/voucher_handler_test.go`:

```go
package httptransport_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/config"
	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/seed"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func walletRouter(t *testing.T) (http.Handler, string) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)

	if _, err := seed.Run(ctx, s, seed.Spec{
		Categories: 1, Products: 1, Users: 0, VoucherSlots: 3,
	}); err != nil {
		t.Fatal(err)
	}

	uid := bson.NewObjectID()
	if _, err := s.Users().InsertOne(ctx, domain.User{ID: uid, Email: "w@e.com", Name: "W"}); err != nil {
		t.Fatal(err)
	}
	const token = "wallet-token"
	if _, err := s.Sessions().InsertOne(ctx, domain.Session{
		ID: bson.NewObjectID(), Token: token, UserID: uid,
		ExpiresAt: time.Now().Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Auth:    service.NewAuth(repo.NewAuth(s), nil),
		Voucher: service.NewVoucher(repo.NewVoucher(s), config.VoucherSlot),
	})
	return r, token
}

func TestThemVoucherVaoViThanhCong(t *testing.T) {
	r, token := walletRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/wallet/vouchers",
		stringReader(`{"code":"DEALHOT90"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
}

func TestThemVoucherKhongCoTokenTra401(t *testing.T) {
	r, _ := walletRouter(t)

	req := httptest.NewRequest(http.MethodPost, "/api/wallet/vouchers",
		stringReader(`{"code":"DEALHOT90"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, muốn 401", rec.Code)
	}
}

func TestThemVoucherLanHaiTra409(t *testing.T) {
	r, token := walletRouter(t)

	send := func() int {
		req := httptest.NewRequest(http.MethodPost, "/api/wallet/vouchers",
			stringReader(`{"code":"DEALHOT90"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	if got := send(); got != http.StatusCreated {
		t.Fatalf("lần 1 status = %d", got)
	}
	if got := send(); got != http.StatusConflict {
		t.Fatalf("lần 2 status = %d, muốn 409", got)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/service/ ./internal/transport/http/ -run 'Slot|Voucher' -v`
Expected: FAIL — `claimSlot` còn là stub, `Deps.Voucher` chưa tồn tại.

- [ ] **Step 3: Thay stub `claimSlot` bằng cài đặt thật**

Trong `internal/service/voucher.go`:

```go
// claimSlot là chế độ Cải tiến của chủ đề #5.
//
// FindOneAndUpdate trên một slot còn trống là atomic ở mức document, nên số
// lần thành công không bao giờ vượt quá số slot đã tạo sẵn — bất kể mức đồng
// thời. Nếu ghi user_vouchers thất bại vì user đã nhận rồi, slot được trả về
// trạng thái trống để hạn mức không bị hụt.
func (v *Voucher) claimSlot(ctx context.Context, voucherID, userID bson.ObjectID) error {
	claimed, err := v.repo.ClaimSlot(ctx, voucherID, userID)
	if err != nil {
		return fmt.Errorf("chiếm slot: %w", err)
	}
	if !claimed {
		return ErrSoldOut
	}

	if err := v.repo.RecordClaim(ctx, userID, voucherID); err != nil {
		if releaseErr := v.repo.ReleaseSlot(ctx, voucherID, userID); releaseErr != nil {
			return fmt.Errorf("ghi claim lỗi (%v) và trả slot cũng lỗi: %w", err, releaseErr)
		}
		if errors.Is(err, repo.ErrDuplicate) {
			return ErrAlreadyClaimed
		}
		return err
	}
	return nil
}
```

- [ ] **Step 4: Viết `internal/transport/http/voucher_handler.go`**

```go
package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
)

func (d Deps) handleClaimVoucher(w http.ResponseWriter, r *http.Request) {
	u, ok := UserFrom(r.Context())
	if !ok {
		writeErr(w, http.StatusUnauthorized, "cần đăng nhập")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code == "" {
		writeErr(w, http.StatusBadRequest, "thiếu code")
		return
	}

	err := d.Voucher.Claim(r.Context(), body.Code, u.ID)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, map[string]string{"status": "claimed"})
	case errors.Is(err, service.ErrSoldOut):
		writeErr(w, http.StatusGone, "voucher đã hết")
	case errors.Is(err, service.ErrAlreadyClaimed):
		writeErr(w, http.StatusConflict, "bạn đã nhận voucher này")
	case errors.Is(err, repo.ErrNotFound):
		writeErr(w, http.StatusNotFound, "mã không tồn tại")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
```

- [ ] **Step 5: Đăng ký route và wire**

`router.go` — thêm `Voucher *service.Voucher` vào `Deps`, và trong `r.Route("/api", ...)`:

```go
		if d.Voucher != nil {
			api.Post("/wallet/vouchers", d.handleClaimVoucher)
		}
```

`cmd/server/main.go`:

```go
	log.Printf("chủ đề #5: chế độ voucher = %s", cfg.VoucherMode)
	// ...
		Voucher: service.NewVoucher(repo.NewVoucher(store), cfg.VoucherMode),
```

- [ ] **Step 6: Chạy test để xác nhận pass**

Run: `go test ./internal/... -v -count=1`
Expected: PASS toàn bộ. Đối chiếu hai dòng log:
- `TestClaimCoBanOversell`: phát ra **> 50**
- `TestClaimSlotKhongBaoGioVuotHanMuc`: phát ra **đúng 50**

- [ ] **Step 7: Commit**

```bash
git add internal/service internal/transport/http cmd/server
git commit -m "feat: chiến lược voucher slot atomic và API thêm voucher vào ví (Cải tiến chủ đề #5)"
```

---

## Task 13: Admin API + CORS

**Files:**
- Create: `internal/service/admin.go`, `internal/transport/http/admin_handler.go`, `internal/transport/http/admin_handler_test.go`
- Modify: `internal/repo/voucher.go` (thêm `Create`), `internal/repo/catalog.go` (thêm `CountProducts`), `internal/transport/http/router.go`, `cmd/server/main.go`

**Interfaces:**
- Consumes: `repo.Catalog`, `repo.Order`, `repo.Voucher`, `cache.Query` (để invalidate)
- Produces:
  - `(*repo.Voucher).Create(ctx, code string, percent, quantity int) (*domain.Voucher, error)` — tạo voucher **và** `quantity` slot trống trong một lần; trả `repo.ErrDuplicate` nếu trùng code
  - `(*repo.Catalog).CountProducts(ctx, categoryID *bson.ObjectID) (int64, error)`
  - `func service.NewAdmin(c *repo.Catalog, o *repo.Order, v *repo.Voucher) *service.Admin`
  - `(*service.Admin).Products(ctx, q ProductQuery) (items []domain.Product, total int64, err error)`
  - `(*service.Admin).Categories(ctx) ([]domain.Category, error)`
  - `(*service.Admin).Orders(ctx, limit int) ([]domain.Order, error)`
  - `(*service.Admin).CreateVoucher(ctx, code string, percent, quantity int) (*domain.Voucher, error)`
  - `var service.ErrInvalidVoucher`
  - `Deps` bổ sung `Admin *service.Admin`, `AllowedOrigin string`

Admin listing trả kèm `total` để SPA phân trang được.

- [ ] **Step 1: Viết test thất bại**

`internal/transport/http/admin_handler_test.go`:

```go
package httptransport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"github.com/quangthine/ecom-perf/internal/testsupport"
	httptransport "github.com/quangthine/ecom-perf/internal/transport/http"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func adminRouter(t *testing.T) (http.Handler, *repo.Store) {
	t.Helper()
	ctx := context.Background()
	s := testsupport.Store(t)
	if err := s.EnsureBaseIndexes(ctx); err != nil {
		t.Fatal(err)
	}

	cat := bson.NewObjectID()
	if _, err := s.Categories().InsertOne(ctx, domain.Category{ID: cat, Name: "C", Slug: "c"}); err != nil {
		t.Fatal(err)
	}
	docs := []any{}
	for i := 0; i < 7; i++ {
		docs = append(docs, domain.Product{
			ID: bson.NewObjectID(), Name: "P", Price: 10,
			CategoryID: cat, SKU: "S", CreatedAt: time.Now(),
		})
	}
	if _, err := s.Products().InsertMany(ctx, docs); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Orders().InsertOne(ctx, domain.Order{
		ID: bson.NewObjectID(), Total: 999, Status: "pending", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	r := httptransport.NewRouter(httptransport.Deps{
		Admin:         service.NewAdmin(repo.NewCatalog(s), repo.NewOrder(s), repo.NewVoucher(s)),
		AllowedOrigin: "http://localhost:5173",
	})
	return r, s
}

func TestAdminProductsTraKemTong(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/products?limit=3", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var out struct {
		Items []domain.Product `json:"items"`
		Total int64            `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 3 {
		t.Errorf("items = %d, muốn 3", len(out.Items))
	}
	if out.Total != 7 {
		t.Errorf("total = %d, muốn 7", out.Total)
	}
}

func TestAdminOrders(t *testing.T) {
	r, _ := adminRouter(t)
	rec := do(t, r, http.MethodGet, "/api/admin/orders", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var out []domain.Order
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("len = %d, muốn 1", len(out))
	}
}

func TestAdminTaoVoucherTaoDuSlot(t *testing.T) {
	r, s := adminRouter(t)
	rec := do(t, r, http.MethodPost, "/api/admin/vouchers",
		`{"code":"SALE50","percent":50,"quantity":25}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var v domain.Voucher
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	if v.AvailableCount != 25 {
		t.Errorf("AvailableCount = %d, muốn 25", v.AvailableCount)
	}

	n, err := s.VoucherSlots().CountDocuments(context.Background(), bson.M{"voucherId": v.ID})
	if err != nil {
		t.Fatal(err)
	}
	if n != 25 {
		t.Fatalf("slot = %d, muốn 25 — tạo voucher phải tạo kèm slot", n)
	}
}

func TestAdminTaoVoucherTrungCodeTra409(t *testing.T) {
	r, _ := adminRouter(t)
	body := `{"code":"SALE50","percent":50,"quantity":5}`

	if rec := do(t, r, http.MethodPost, "/api/admin/vouchers", body); rec.Code != http.StatusCreated {
		t.Fatalf("lần 1 status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec := do(t, r, http.MethodPost, "/api/admin/vouchers", body); rec.Code != http.StatusConflict {
		t.Fatalf("lần 2 status = %d, muốn 409", rec.Code)
	}
}

func TestAdminTaoVoucherSoLuongKhongHopLeTra400(t *testing.T) {
	r, _ := adminRouter(t)
	for _, body := range []string{
		`{"code":"X","percent":50,"quantity":0}`,
		`{"code":"X","percent":0,"quantity":5}`,
		`{"code":"","percent":50,"quantity":5}`,
		`{"code":"X","percent":150,"quantity":5}`,
	} {
		if rec := do(t, r, http.MethodPost, "/api/admin/vouchers", body); rec.Code != http.StatusBadRequest {
			t.Errorf("body %s → status %d, muốn 400", body, rec.Code)
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	r, _ := adminRouter(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/admin/products", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "GET")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, muốn 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Allow-Origin = %q", got)
	}
}
```

- [ ] **Step 2: Chạy test để xác nhận fail**

Run: `go test ./internal/transport/http/ -run 'Admin|CORS' -v`
Expected: FAIL — `service.NewAdmin` và `Deps.Admin` chưa tồn tại.

- [ ] **Step 3: Thêm `Create` vào `internal/repo/voucher.go`**

```go
// Create tạo voucher kèm đúng `quantity` slot trống. Slot phải có sẵn ngay từ
// lúc tạo, vì chế độ Cải tiến của chủ đề #5 dựa hoàn toàn vào chúng.
func (v *Voucher) Create(ctx context.Context, code string, percent, quantity int) (*domain.Voucher, error) {
	vc := domain.Voucher{
		ID: bson.NewObjectID(), Code: code,
		DiscountPercent: percent, AvailableCount: quantity,
	}
	if _, err := v.s.Vouchers().InsertOne(ctx, vc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return nil, ErrDuplicate
		}
		return nil, err
	}

	slots := make([]any, quantity)
	for i := range slots {
		slots[i] = domain.VoucherSlot{
			ID: bson.NewObjectID(), VoucherID: vc.ID, SlotIndex: i,
		}
	}
	if _, err := v.s.VoucherSlots().InsertMany(ctx, slots); err != nil {
		// Không để lại voucher không có slot — dọn rồi báo lỗi.
		_, _ = v.s.Vouchers().DeleteOne(ctx, bson.M{"_id": vc.ID})
		return nil, err
	}
	return &vc, nil
}
```

- [ ] **Step 4: Thêm `CountProducts` vào `internal/repo/catalog.go`**

```go
func (c *Catalog) CountProducts(ctx context.Context, categoryID *bson.ObjectID) (int64, error) {
	filter := bson.M{}
	if categoryID != nil {
		filter["categoryId"] = *categoryID
	}
	return c.s.Products().CountDocuments(ctx, filter)
}
```

- [ ] **Step 5: Viết `internal/service/admin.go`**

```go
package service

import (
	"context"
	"errors"

	"github.com/quangthine/ecom-perf/internal/domain"
	"github.com/quangthine/ecom-perf/internal/repo"
)

var ErrInvalidVoucher = errors.New("mã, phần trăm giảm hoặc số lượng không hợp lệ")

const defaultOrderLimit = 50

type Admin struct {
	catalog *repo.Catalog
	order   *repo.Order
	voucher *repo.Voucher
}

func NewAdmin(c *repo.Catalog, o *repo.Order, v *repo.Voucher) *Admin {
	return &Admin{catalog: c, order: o, voucher: v}
}

func (a *Admin) Products(ctx context.Context, q ProductQuery) ([]domain.Product, int64, error) {
	q.Normalize()
	items, err := a.catalog.ListProducts(ctx, q.CategoryID, q.Offset, q.Limit)
	if err != nil {
		return nil, 0, err
	}
	total, err := a.catalog.CountProducts(ctx, q.CategoryID)
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (a *Admin) Categories(ctx context.Context) ([]domain.Category, error) {
	return a.catalog.ListCategories(ctx)
}

func (a *Admin) Orders(ctx context.Context, limit int) ([]domain.Order, error) {
	if limit <= 0 || limit > 500 {
		limit = defaultOrderLimit
	}
	return a.order.ListOrders(ctx, limit)
}

func (a *Admin) CreateVoucher(ctx context.Context, code string, percent, quantity int) (*domain.Voucher, error) {
	if code == "" || percent <= 0 || percent > 100 || quantity <= 0 {
		return nil, ErrInvalidVoucher
	}
	return a.voucher.Create(ctx, code, percent, quantity)
}
```

- [ ] **Step 6: Viết `internal/transport/http/admin_handler.go`**

```go
package httptransport

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/quangthine/ecom-perf/internal/repo"
	"github.com/quangthine/ecom-perf/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func (d Deps) handleAdminProducts(w http.ResponseWriter, r *http.Request) {
	q := service.ProductQuery{
		Offset: atoiOr(r.URL.Query().Get("offset"), 0),
		Limit:  atoiOr(r.URL.Query().Get("limit"), 0),
	}
	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		id, err := bson.ObjectIDFromHex(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "categoryId không đúng định dạng ObjectID")
			return
		}
		q.CategoryID = &id
	}

	items, total, err := d.Admin.Products(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (d Deps) handleAdminCategories(w http.ResponseWriter, r *http.Request) {
	out, err := d.Admin.Categories(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d Deps) handleAdminOrders(w http.ResponseWriter, r *http.Request) {
	out, err := d.Admin.Orders(r.Context(), atoiOr(r.URL.Query().Get("limit"), 0))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (d Deps) handleAdminCreateVoucher(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Code     string `json:"code"`
		Percent  int    `json:"percent"`
		Quantity int    `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "body không hợp lệ")
		return
	}

	v, err := d.Admin.CreateVoucher(r.Context(), body.Code, body.Percent, body.Quantity)
	switch {
	case err == nil:
		writeJSON(w, http.StatusCreated, v)
	case errors.Is(err, service.ErrInvalidVoucher):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, repo.ErrDuplicate):
		writeErr(w, http.StatusConflict, "mã giảm giá đã tồn tại")
	default:
		writeErr(w, http.StatusInternalServerError, err.Error())
	}
}
```

- [ ] **Step 7: Thêm CORS và route vào `router.go`**

```go
func cors(origin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
```

`Deps` bổ sung:

```go
type Deps struct {
	Catalog       *service.Catalog
	Auth          *service.Auth
	Order         *service.Order
	Voucher       *service.Voucher
	Admin         *service.Admin
	AllowedOrigin string
}
```

Trong `NewRouter`, đặt `r.Use(cors(d.AllowedOrigin))` **trước** `r.Route`, và thêm:

```go
		if d.Admin != nil {
			api.Route("/admin", func(ad chi.Router) {
				ad.Get("/products", d.handleAdminProducts)
				ad.Get("/categories", d.handleAdminCategories)
				ad.Get("/orders", d.handleAdminOrders)
				ad.Post("/vouchers", d.handleAdminCreateVoucher)
			})
		}
```

- [ ] **Step 8: Wire vào `cmd/server/main.go`**

```go
		Admin:         service.NewAdmin(repo.NewCatalog(store), repo.NewOrder(store), repo.NewVoucher(store)),
		AllowedOrigin: env("ADMIN_ORIGIN", "http://localhost:5173"),
```

Thêm helper `env` cục bộ trong `main.go` (hoặc thêm field `AdminOrigin` vào `config.Config` với default `http://localhost:5173` — chọn cách sau cho nhất quán, và bổ sung một case vào `config_test.go` khẳng định default đó).

- [ ] **Step 9: Chạy test để xác nhận pass**

Run: `go test ./internal/... -v -count=1`
Expected: PASS toàn bộ, gồm 6 test admin/CORS mới.

- [ ] **Step 10: Commit**

```bash
git add internal/repo internal/service internal/transport/http cmd/server internal/config
git commit -m "feat: API admin (listing sản phẩm/danh mục, đơn hàng, tạo mã giảm giá) và CORS"
```

---

## Task 14: gRPC transport — chủ đề #2

**Files:**
- Create: `proto/catalog.proto`, `internal/transport/grpc/server.go`, `internal/transport/grpc/server_test.go`
- Modify: `cmd/server/main.go`, `Dockerfile`, `Makefile`

**Interfaces:**
- Consumes: `service.Catalog` (Task 6/9)
- Produces:
  - Package Go sinh ra tại `internal/pb` với `pb.CatalogClient` / `pb.RegisterCatalogServer`
  - `func grpctransport.NewServer(c *service.Catalog) *grpc.Server`
  - Message `Product{id, name, price, category_id, sku}`, `ListProductsRequest{category_id, offset, limit}`, `ListProductsResponse{items}`

gRPC dùng **cùng một `service.Catalog`** với HTTP — đó là điều kiện để chủ đề #2 chỉ so sánh protocol.

- [ ] **Step 1: Cài plugin sinh code**

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
export PATH="$PATH:$(go env GOPATH)/bin"
protoc-gen-go --version && protoc-gen-go-grpc --version
```

- [ ] **Step 2: Viết `proto/catalog.proto`**

```protobuf
syntax = "proto3";

package catalog;

option go_package = "github.com/quangthine/ecom-perf/internal/pb;pb";

service Catalog {
  rpc ListProducts(ListProductsRequest) returns (ListProductsResponse);
  rpc ListCategories(ListCategoriesRequest) returns (ListCategoriesResponse);
}

message Product {
  string id = 1;
  string name = 2;
  int64  price = 3;
  string category_id = 4;
  string sku = 5;
}

message Category {
  string id = 1;
  string name = 2;
  string slug = 3;
}

message ListProductsRequest {
  string category_id = 1;
  int32  offset = 2;
  int32  limit = 3;
}

message ListProductsResponse {
  repeated Product items = 1;
}

message ListCategoriesRequest {}

message ListCategoriesResponse {
  repeated Category items = 1;
}
```

- [ ] **Step 3: Sinh code và thêm target Makefile**

```bash
mkdir -p internal/pb
protoc --go_out=. --go_opt=module=github.com/quangthine/ecom-perf \
       --go-grpc_out=. --go-grpc_opt=module=github.com/quangthine/ecom-perf \
       proto/catalog.proto
ls internal/pb
```
Expected: có `catalog.pb.go` và `catalog_grpc.pb.go`.

Thêm vào `Makefile`:

```makefile
.PHONY: proto
proto:
	protoc --go_out=. --go_opt=module=github.com/quangthine/ecom-perf \
	       --go-grpc_out=. --go-grpc_opt=module=github.com/quangthine/ecom-perf \
	       proto/catalog.proto
```

- [ ] **Step 4: Viết test thất bại**

`internal/transport/grpc/server_test.go`:

```go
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
```

- [ ] **Step 5: Chạy test để xác nhận fail**

Run: `go test ./internal/transport/grpc/ -v`
Expected: FAIL — `grpctransport.NewServer` chưa tồn tại.

- [ ] **Step 6: Viết `internal/transport/grpc/server.go`**

```go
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
```

- [ ] **Step 7: Chạy test để xác nhận pass**

Run: `go test ./internal/transport/grpc/ -v -count=1`
Expected: PASS — 4 test.

- [ ] **Step 8: Chạy hai listener trong `cmd/server/main.go`**

```go
	catalogSvc := service.NewCatalog(repo.NewCatalog(store), prodCache)

	deps := httptransport.Deps{ /* ... Catalog: catalogSvc ... */ }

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
```

- [ ] **Step 9: Cập nhật Dockerfile để copy proto**

Thêm trước `RUN go build`: proto đã được sinh sẵn vào `internal/pb` và commit vào repo, nên `COPY . .` là đủ — **không** cần protoc trong image. Xác nhận `internal/pb/` không nằm trong `.gitignore`.

- [ ] **Step 10: Kiểm chứng gRPC chạy trong container**

Run:
```bash
make up && sleep 15
docker compose logs api | grep -E "gRPC|HTTP" 
go run - <<'EOF'
package main
import (
  "context"; "fmt"; "log"
  "github.com/quangthine/ecom-perf/internal/pb"
  "google.golang.org/grpc"; "google.golang.org/grpc/credentials/insecure"
)
func main() {
  conn, err := grpc.NewClient("localhost:19090", grpc.WithTransportCredentials(insecure.NewCredentials()))
  if err != nil { log.Fatal(err) }
  defer conn.Close()
  res, err := pb.NewCatalogClient(conn).ListProducts(context.Background(), &pb.ListProductsRequest{Limit: 1000})
  if err != nil { log.Fatal(err) }
  fmt.Println("nhận được", len(res.Items), "sản phẩm qua gRPC")
}
EOF
```
Expected: `nhận được 1000 sản phẩm qua gRPC`.

- [ ] **Step 11: Commit**

```bash
git add proto internal/pb internal/transport/grpc cmd/server Makefile
git commit -m "feat: gRPC transport dùng chung service với HTTP (chủ đề #2)"
```

---

## Task 15: Admin SPA (React + Vite)

**Files:**
- Create: `admin-web/package.json`, `admin-web/vite.config.js`, `admin-web/index.html`, `admin-web/src/main.jsx`, `admin-web/src/api.js`, `admin-web/src/App.jsx`, `admin-web/src/pages/Products.jsx`, `admin-web/src/pages/Categories.jsx`, `admin-web/src/pages/Orders.jsx`, `admin-web/src/pages/Vouchers.jsx`, `admin-web/src/styles.css`
- Modify: `Makefile`

**Interfaces:**
- Consumes: `GET /api/admin/products`, `GET /api/admin/categories`, `GET /api/admin/orders`, `POST /api/admin/vouchers`
- Produces: `admin-web/src/api.js` export `listProducts({categoryId, offset, limit})`, `listCategories()`, `listOrders()`, `createVoucher({code, percent, quantity})`

SPA này **không tham gia benchmark** — giữ tối giản, không thư viện UI, không router ngoài.

- [ ] **Step 1: Khởi tạo project**

```bash
cd admin-web
npm create vite@latest . -- --template react
npm install
```

Sửa `vite.config.js` để proxy API, tránh phải bật CORS khi dev:

```js
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: { '/api': 'http://localhost:18080' },
  },
})
```

- [ ] **Step 2: Viết `src/api.js`**

```js
async function get(path) {
  const res = await fetch(path)
  if (!res.ok) throw new Error(`${res.status} ${await res.text()}`)
  return res.json()
}

export const listCategories = () => get('/api/admin/categories')

export const listOrders = () => get('/api/admin/orders?limit=50')

export const listProducts = ({ categoryId = '', offset = 0, limit = 20 }) => {
  const q = new URLSearchParams({ offset, limit })
  if (categoryId) q.set('categoryId', categoryId)
  return get(`/api/admin/products?${q}`)
}

export async function createVoucher({ code, percent, quantity }) {
  const res = await fetch('/api/admin/vouchers', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ code, percent: Number(percent), quantity: Number(quantity) }),
  })
  if (!res.ok) throw new Error((await res.json()).error ?? res.statusText)
  return res.json()
}
```

- [ ] **Step 3: Viết `src/pages/Products.jsx`**

```jsx
import { useEffect, useState } from 'react'
import { listCategories, listProducts } from '../api'

const PAGE = 20

export default function Products() {
  const [cats, setCats] = useState([])
  const [categoryId, setCategoryId] = useState('')
  const [page, setPage] = useState(0)
  const [data, setData] = useState({ items: [], total: 0 })
  const [err, setErr] = useState(null)

  useEffect(() => { listCategories().then(setCats).catch(setErr) }, [])

  useEffect(() => {
    listProducts({ categoryId, offset: page * PAGE, limit: PAGE })
      .then(setData)
      .catch(setErr)
  }, [categoryId, page])

  if (err) return <p className="err">Lỗi: {String(err.message ?? err)}</p>

  const pages = Math.ceil(data.total / PAGE)

  return (
    <section>
      <header className="toolbar">
        <select
          value={categoryId}
          onChange={(e) => { setCategoryId(e.target.value); setPage(0) }}
        >
          <option value="">Tất cả danh mục</option>
          {cats.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
        <span>{data.total} sản phẩm</span>
      </header>

      <table>
        <thead>
          <tr><th>Tên</th><th>SKU</th><th className="num">Giá</th></tr>
        </thead>
        <tbody>
          {data.items.map((p) => (
            <tr key={p.id}>
              <td>{p.name}</td>
              <td>{p.sku}</td>
              <td className="num">{p.price.toLocaleString('vi-VN')} ₫</td>
            </tr>
          ))}
        </tbody>
      </table>

      <footer className="toolbar">
        <button disabled={page === 0} onClick={() => setPage(page - 1)}>Trước</button>
        <span>Trang {page + 1} / {pages || 1}</span>
        <button disabled={page + 1 >= pages} onClick={() => setPage(page + 1)}>Sau</button>
      </footer>
    </section>
  )
}
```

- [ ] **Step 4: Viết `src/pages/Categories.jsx` và `src/pages/Orders.jsx`**

`Categories.jsx`:

```jsx
import { useEffect, useState } from 'react'
import { listCategories } from '../api'

export default function Categories() {
  const [cats, setCats] = useState([])
  const [err, setErr] = useState(null)

  useEffect(() => { listCategories().then(setCats).catch(setErr) }, [])
  if (err) return <p className="err">Lỗi: {String(err.message ?? err)}</p>

  return (
    <table>
      <thead><tr><th>Tên</th><th>Slug</th></tr></thead>
      <tbody>
        {cats.map((c) => <tr key={c.id}><td>{c.name}</td><td>{c.slug}</td></tr>)}
      </tbody>
    </table>
  )
}
```

`Orders.jsx`:

```jsx
import { useEffect, useState } from 'react'
import { listOrders } from '../api'

export default function Orders() {
  const [orders, setOrders] = useState([])
  const [err, setErr] = useState(null)

  useEffect(() => { listOrders().then(setOrders).catch(setErr) }, [])
  if (err) return <p className="err">Lỗi: {String(err.message ?? err)}</p>
  if (orders.length === 0) return <p>Chưa có đơn hàng nào.</p>

  return (
    <table>
      <thead>
        <tr><th>Mã đơn</th><th>Người nhận</th><th>Số món</th><th className="num">Tổng</th><th>Trạng thái</th></tr>
      </thead>
      <tbody>
        {orders.map((o) => (
          <tr key={o.id}>
            <td className="mono">{o.id.slice(-8)}</td>
            <td>{o.shipping?.name ?? '—'}</td>
            <td>{o.items?.length ?? 0}</td>
            <td className="num">{o.total.toLocaleString('vi-VN')} ₫</td>
            <td>{o.status}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}
```

- [ ] **Step 5: Viết `src/pages/Vouchers.jsx`**

```jsx
import { useState } from 'react'
import { createVoucher } from '../api'

export default function Vouchers() {
  const [form, setForm] = useState({ code: '', percent: 10, quantity: 100 })
  const [result, setResult] = useState(null)
  const [err, setErr] = useState(null)

  const set = (k) => (e) => setForm({ ...form, [k]: e.target.value })

  async function submit(e) {
    e.preventDefault()
    setErr(null); setResult(null)
    try {
      setResult(await createVoucher(form))
    } catch (e2) {
      setErr(e2)
    }
  }

  return (
    <form onSubmit={submit} className="card">
      <label>Mã giảm giá
        <input value={form.code} onChange={set('code')} placeholder="SALE50" required />
      </label>
      <label>Phần trăm giảm
        <input type="number" min="1" max="100" value={form.percent} onChange={set('percent')} required />
      </label>
      <label>Số lượng giới hạn
        <input type="number" min="1" value={form.quantity} onChange={set('quantity')} required />
      </label>
      <button type="submit">Tạo mã</button>

      {result && <p className="ok">Đã tạo {result.code} — {result.availableCount} suất.</p>}
      {err && <p className="err">Lỗi: {String(err.message ?? err)}</p>}
    </form>
  )
}
```

- [ ] **Step 6: Viết `src/App.jsx`, `src/main.jsx`, `src/styles.css`**

`App.jsx`:

```jsx
import { useState } from 'react'
import Products from './pages/Products'
import Categories from './pages/Categories'
import Orders from './pages/Orders'
import Vouchers from './pages/Vouchers'
import './styles.css'

const TABS = {
  products: ['Sản phẩm', Products],
  categories: ['Danh mục', Categories],
  orders: ['Đơn hàng', Orders],
  vouchers: ['Mã giảm giá', Vouchers],
}

export default function App() {
  const [tab, setTab] = useState('products')
  const Page = TABS[tab][1]

  return (
    <main>
      <h1>ecom-perf · Admin</h1>
      <nav>
        {Object.entries(TABS).map(([key, [label]]) => (
          <button key={key} className={key === tab ? 'active' : ''} onClick={() => setTab(key)}>
            {label}
          </button>
        ))}
      </nav>
      <Page />
    </main>
  )
}
```

`main.jsx`:

```jsx
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import App from './App'

createRoot(document.getElementById('root')).render(
  <StrictMode><App /></StrictMode>,
)
```

`styles.css`:

```css
:root { color-scheme: light dark; font-family: system-ui, sans-serif; }
main { max-width: 60rem; margin: 2rem auto; padding: 0 1rem; }
h1 { font-size: 1.25rem; }
nav { display: flex; gap: .5rem; margin-bottom: 1.5rem; }
nav button { padding: .4rem .8rem; border: 1px solid currentColor; background: none; cursor: pointer; }
nav button.active { font-weight: 600; }
table { width: 100%; border-collapse: collapse; }
th, td { text-align: left; padding: .5rem; border-bottom: 1px solid #8884; }
.num { text-align: right; font-variant-numeric: tabular-nums; }
.mono { font-family: ui-monospace, monospace; }
.toolbar { display: flex; gap: 1rem; align-items: center; margin: 1rem 0; }
.card { display: grid; gap: .75rem; max-width: 24rem; }
.card label { display: grid; gap: .25rem; }
.err { color: #c00; }
.ok { color: #070; }
```

Xoá các file mẫu Vite không dùng: `src/App.css`, `src/assets/`, `src/index.css`.

- [ ] **Step 7: Thêm target Makefile**

```makefile
.PHONY: admin
admin:
	cd admin-web && npm run dev
```

- [ ] **Step 8: Kiểm chứng thủ công**

Run:
```bash
make up && sleep 15
go run ./cmd/seed
make admin
```
Mở `http://localhost:5173`. Kiểm tra:
- Tab **Sản phẩm**: hiện 15000 tổng, đổi danh mục thì tổng còn 75, phân trang chạy.
- Tab **Danh mục**: hiện 200 dòng.
- Tab **Đơn hàng**: rỗng, hoặc có đơn nếu đã đặt thử ở Task 10.
- Tab **Mã giảm giá**: tạo `SALE50` / 50% / 100 suất → hiện thông báo thành công; tạo lại lần hai → báo lỗi trùng mã.

- [ ] **Step 9: Commit**

```bash
git add admin-web Makefile .gitignore
git commit -m "feat: admin SPA React (sản phẩm, danh mục, đơn hàng, tạo mã giảm giá)"
```

---

## Self-Review

**Spec coverage:**

| Yêu cầu trong spec | Task |
|---|---|
| Admin listing sản phẩm & danh mục | 13, 15 |
| Admin xem danh sách đơn hàng | 13, 15 |
| Admin tạo mã giảm giá số lượng giới hạn | 13, 15 |
| Guest thêm giỏ + đặt hàng | 10 |
| Filter theo danh mục | 6 |
| Data model + index nền | 3, 4 |
| Seed 15k/200/20k/500 | 5 |
| Chủ đề #1 — index bật/tắt | 4 (truy vấn), Plan 2 (bật/tắt index) |
| Chủ đề #2 — HTTP vs gRPC | 6, 14 |
| Chủ đề #3 — session cache | 7 (Cơ bản), 8 (Cải tiến) |
| Chủ đề #4 — query cache | 6 (Cơ bản), 9 (Cải tiến) |
| Chủ đề #5 — voucher | 11 (Cơ bản + test oversell), 12 (Cải tiến) |
| Feature flag qua env | 2, wire ở 8, 9, 12 |
| Compose có giới hạn CPU | 1 |
| Testing theo TDD | mọi task |

Phần chưa thuộc Plan 1, đã chuyển sang Plan 2: script k6, orchestrator `bench/run.sh`, thu thập `opcounters`, chạy bench, `report.md`, biểu đồ HTML.

**Type consistency đã đối chiếu:**
- `service.NewCatalog` đổi chữ ký ở Task 9 → Task 9 Step 5 liệt kê đủ 3 nơi gọi cần sửa; Task 13/14 dùng chữ ký mới.
- `repo.ErrNotFound` khai ở Task 7 (`auth.go`), dùng lại ở Task 10, 11, 13 — cùng một package nên không trùng lặp khai báo.
- `nowUTC()` khai một lần trong `repo` (Task 10 Step 3) và một lần trong `service` (Task 10 Step 4) — hai package khác nhau, hợp lệ.
- `service.UserCache` (Task 7) được `cache.Session` (Task 8) thoả; `service.ProductCache` (Task 9) được `cache.Query` (Task 9) thoả.
- `Deps` lớn dần qua Task 1 → 6 → 7 → 10 → 12 → 13; mỗi task ghi rõ field mình thêm.

