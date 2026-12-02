package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"noc.local/platform/internal/platform"
	"os"
	"os/signal"
	"syscall"
	"time"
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
	metricsServer, err := platform.WorkerMetricsServer(store)
	if err != nil {
		slog.Error("worker metrics configuration failed", "error", err)
		os.Exit(1)
	}
	if metricsServer != nil {
		listener, listenErr := net.Listen("tcp", metricsServer.Addr)
		if listenErr != nil {
			slog.Error("worker metrics listener failed", "error", listenErr)
			os.Exit(1)
		}
		defer func() {
			shutdownCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			_ = metricsServer.Shutdown(shutdownCtx)
		}()
		go func() {
			if serveErr := metricsServer.Serve(listener); serveErr != nil && serveErr != http.ErrServerClosed {
				slog.Error("worker metrics listener failed", "error", serveErr)
				cancel()
			}
		}()
		slog.Info("worker metrics listener starting", "address", listener.Addr().String())
	}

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
	network, err := platform.NewNetworkWorkerFromEnv(store)
	if err != nil {
		slog.Error("network discovery configuration failed", "error", err)
		os.Exit(1)
	}
	networkCtx, networkCancel := context.WithCancel(ctx)
	networkDone := make(chan struct{})
	go func() {
		defer close(networkDone)
		network.Run(networkCtx, func(err error) { slog.Error("network discovery operation failed", "error", err) })
	}()
	defer func() { networkCancel(); <-networkDone }()
	store.Worker(ctx, func(err error) { slog.Error("worker operation failed", "error", err) })
}
