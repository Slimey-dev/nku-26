package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/jakubdolezal/nku-26/internal/config"
	"github.com/jakubdolezal/nku-26/internal/db"
	"github.com/jakubdolezal/nku-26/internal/httpapi"
	"github.com/jakubdolezal/nku-26/internal/observability"
	"github.com/jakubdolezal/nku-26/internal/queue"
	"github.com/jakubdolezal/nku-26/internal/workflow"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.FromEnv()

	shutdownTrace, err := observability.Init(ctx, cfg)
	if err != nil {
		log.Fatalf("otel init: %v", err)
	}
	defer shutdownTrace()

	dbStore, err := db.New(ctx, cfg)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer dbStore.Close()

	natsConn, js, err := queue.New(ctx, cfg)
	if err != nil {
		log.Fatalf("nats connect: %v", err)
	}
	defer natsConn.Close()

	temporalClient, err := workflow.NewClient(cfg)
	if err != nil {
		log.Fatalf("temporal connect: %v", err)
	}
	defer temporalClient.Close()

	h := httpapi.New(cfg, dbStore.Pool, dbStore.Queries, js, temporalClient)
	server := &http.Server{
		Addr:    cfg.ListenAddr,
		Handler: h.Routes(),
	}

	go func() {
		log.Printf("api listening on %s", cfg.ListenAddr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
}
