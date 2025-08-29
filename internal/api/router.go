package api

import (
	"embed"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NOTE: go:embed cannot go up directories; place the spec under this package.
//go:embed openapi/openapi.yaml
var openAPI embed.FS

func Router() http.Handler {
	r := chi.NewRouter()

	// Fast, minimal middlewares
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(10 * time.Second))

	r.Get("/healthz", Health)
	r.Post("/orders", PlaceOrder)

	// Serve the current OpenAPI contract (you'll replace on Sept 2)
	r.Get("/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		b, _ := openAPI.ReadFile("openapi/openapi.yaml")
		w.Header().Set("content-type", "application/yaml")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
	})

	return r
}
