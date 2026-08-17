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
