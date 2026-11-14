package main

import (
	"context"
	"log/slog"
	"noc.local/platform/internal/platform"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if err := platform.LoadSecretEnv(); err != nil {
		slog.Error("configuration failed", "error", err)
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	store, err := platform.Open(ctx, platform.Config{DatabaseURL: os.Getenv("NOC_DATABASE_URL")})
	if err != nil {
		slog.Error("worker database failed", "error", err)
		os.Exit(1)
	}
	defer store.Pool.Close()
	if err = store.LogWorkerFromEnv(ctx, func(err error) { slog.Error("log worker operation failed", "error", err) }); err != nil {
		slog.Error("log worker configuration failed", "error", err)
		os.Exit(1)
	}
	go store.CoverageWorker(ctx, func(err error) { slog.Error("coverage operation failed", "error", err) })
	pager, err := platform.PagingFromEnv()
	if err != nil {
		slog.Error("paging configuration failed", "error", err)
		os.Exit(1)
	}
	if pager != nil {
		go store.PagingWorker(ctx, pager, func(err error) { slog.Error("paging operation failed", "error", err) })
	}
	store.Worker(ctx, func(err error) { slog.Error("worker operation failed", "error", err) })
}
