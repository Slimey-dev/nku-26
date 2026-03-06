package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/jakubdolezal/nku-26/internal/config"
	"github.com/jakubdolezal/nku-26/internal/db"
	"github.com/jakubdolezal/nku-26/internal/httpapi"
	"github.com/jakubdolezal/nku-26/internal/workflow"
	"go.temporal.io/api/serviceerror"
	workflowservice "go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg := config.FromEnv()

	dbStore, err := db.New(ctx, cfg)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer dbStore.Close()

	temporalClient, err := connectTemporalWithRetry(ctx, cfg)
	if err != nil {
		log.Fatalf("temporal connect: %v", err)
	}
	defer temporalClient.Close()

	if err := waitForTemporalNamespace(ctx, temporalClient, cfg.TemporalNamespace); err != nil {
		log.Fatalf("temporal namespace check: %v", err)
	}

	temporalWorkers := workflow.NewWorkers(temporalClient, dbStore.Queries, cfg)
	for _, tw := range temporalWorkers {
		w := tw // capture
		if err := startTemporalWorkerWithRetry(ctx, w.Start); err != nil {
			log.Fatalf("temporal worker start: %v", err)
		}
		defer w.Stop()
	}

	h := httpapi.New(cfg, dbStore.Pool, dbStore.Queries, temporalClient)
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

func connectTemporalWithRetry(ctx context.Context, cfg config.Config) (client.Client, error) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		c, err := workflow.NewClient(cfg)
		if err == nil {
			return c, nil
		}
		log.Printf("temporal connect retry: %v", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func startTemporalWorkerWithRetry(ctx context.Context, start func() error) error {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		err := start()
		if err == nil {
			return nil
		}

		var nsNotFound *serviceerror.NamespaceNotFound
		if !errors.As(err, &nsNotFound) {
			return err
		}

		log.Printf("temporal worker start retry: %v", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func waitForTemporalNamespace(ctx context.Context, c client.Client, namespace string) error {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		_, err := c.WorkflowService().DescribeNamespace(reqCtx, &workflowservice.DescribeNamespaceRequest{
			Namespace: namespace,
		})
		cancel()

		if err == nil {
			return nil
		}

		var nsNotFound *serviceerror.NamespaceNotFound
		var unavailable *serviceerror.Unavailable
		if !errors.As(err, &nsNotFound) && !errors.As(err, &unavailable) {
			return err
		}

		log.Printf("temporal namespace wait retry (%s): %v", namespace, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
