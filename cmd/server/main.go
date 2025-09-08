package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"nuage-go-api/internal/api"
	"nuage-go-api/internal/config"
	"nuage-go-api/internal/infra/pg"
	"nuage-go-api/internal/infra/redis"
	"nuage-go-api/internal/jobs"
	"nuage-go-api/internal/outbox"
	"nuage-go-api/internal/queue"
)

func main() {
	if runtime.GOMAXPROCS(0) < runtime.NumCPU() {
		runtime.GOMAXPROCS(runtime.NumCPU())
	}

	cfg := config.Load()

	// init infra
	db := pg.Connect(cfg.PostgresDSN)
	rdb := redis.Connect(cfg.RedisAddr)
	httpc := &http.Client{Timeout: 10 * time.Second}

	// worker ctx
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// start pools
	go queue.RunPool(ctx, db, "upload", cfg.WorkersUpload, jobs.HandleUploadJob(db, rdb))
	go queue.RunPool(ctx, db, "rebalance", cfg.WorkersRebalance, jobs.HandleRebalanceJob(db, rdb))
	go queue.Reaper(ctx, db)
	go outbox.Dispatcher(ctx, db, httpc, cfg.EvaluatorBaseURL)

	// outbox dispatcher (LISTEN/NOTIFY + local channel + sweep)
	httpc := &http.Client{Timeout: 10 * time.Second}
	go outbox.Dispatcher(ctx, db, httpc, cfg.EvaluatorBaseURL, outbox.Config{
		BatchLimit:          cfg.OutboxBatchLimit,
		BasePollInterval:    cfg.OutboxPollInterval,
		MaxIdleBackoff:      cfg.OutboxMaxIdleBackoff,
		ListenChannel:       "outbox_wakeup",
	})

	// http server
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Router(db, rdb),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("listening on %s", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	// wait for shutdown
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("shutting down...")

	shCtx, cancel2 := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel2()
	_ = srv.Shutdown(shCtx)
	cancel()
}
