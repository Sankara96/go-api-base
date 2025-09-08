package api

import (
	"database/sql"
	"embed"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/redis/go-redis/v9"
)

//go:embed openapi/openapi.json
var openAPI embed.FS

func Router(db *sql.DB, rdb *redis.Client) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/health", Health)
	r.Post("/upload", UploadHandler(db))
	r.Post("/rebalance", RebalanceHandler(db))

	// serve OpenAPI spec
	r.Get("/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		b, _ := openAPI.ReadFile("openapi/openapi.json")
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
	})

	return r
}
