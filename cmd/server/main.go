package main

import (
	"log"
	"net/http"
	"runtime"
	"time"

	"nuage-go-api/internal/api"
)

func main() {
	// Use all cores for best perf
	if runtime.GOMAXPROCS(0) < runtime.NumCPU() {
		runtime.GOMAXPROCS(runtime.NumCPU())
	}

	srv := &http.Server{
		Addr:              ":8080",
		Handler:           api.Router(),
		ReadTimeout:       5 * time.Second,
		ReadHeaderTimeout: 2 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       90 * time.Second,
		// HTTPS is terminated at Ingress; in-cluster HTTP is fine.
	}

	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
