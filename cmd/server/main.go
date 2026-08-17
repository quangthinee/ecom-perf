package main

import (
	"log"
	"net/http"
	"os"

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

	addr := addrOrDefault()
	log.Printf("HTTP listening on %s", addr)
	if err := http.ListenAndServe(addr, httptransport.NewRouter(httptransport.Deps{})); err != nil {
		log.Fatal(err)
	}
}

func addrOrDefault() string {
	if a := os.Getenv("HTTP_ADDR"); a != "" {
		return a
	}
	return ":8080"
}
