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

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
func main() {
	if err := platform.LoadSecretEnv(); err != nil {
		slog.Error("configuration failed", "error", err)
		os.Exit(1)
	}
	cfg := platform.Config{Addr: env("NOC_ADDR", "127.0.0.1:8728"), DatabaseURL: os.Getenv("NOC_DATABASE_URL"), MigrationURL: os.Getenv("NOC_MIGRATION_URL"), PublicURL: env("NOC_PUBLIC_URL", "http://127.0.0.1:9258"), FrontendDir: os.Getenv("NOC_FRONTEND_DIR"), AuthMode: env("NOC_AUTH_MODE", "oidc"), BootstrapUsername: env("NOC_BOOTSTRAP_USERNAME", "operator@local"), BootstrapPassword: os.Getenv("NOC_BOOTSTRAP_PASSWORD"), BootstrapSubject: os.Getenv("NOC_BOOTSTRAP_SUBJECT"), OIDCIssuer: os.Getenv("NOC_OIDC_ISSUER"), OIDCClientID: os.Getenv("NOC_OIDC_CLIENT_ID"), OIDCClientSecret: os.Getenv("NOC_OIDC_CLIENT_SECRET"), Dev: os.Getenv("NOC_DEV_MODE") == "1", Seed: os.Getenv("NOC_SEED_DEMO") == "1", RunWorker: os.Getenv("NOC_RUN_WORKER") == "1"}
	cfg.DevReviewerUsername = os.Getenv("NOC_DEV_REVIEWER_USERNAME")
	cfg.DevReviewerPassword = os.Getenv("NOC_DEV_REVIEWER_PASSWORD")
	cfg.CollectorRepairPublicKeyFile = os.Getenv("NOC_COLLECTOR_REPAIR_PUBLIC_KEY_FILE")
	cfg.CollectorRepairPublicKeyID = os.Getenv("NOC_COLLECTOR_REPAIR_PUBLIC_KEY_ID")
	cfg.SentinelAddr = os.Getenv("NOC_SENTINEL_ADDR")
	cfg.SentinelServerCertFile = os.Getenv("NOC_SENTINEL_SERVER_CERT_FILE")
	cfg.SentinelServerKeyFile = os.Getenv("NOC_SENTINEL_SERVER_KEY_FILE")
	cfg.SentinelCACertFile = os.Getenv("NOC_SENTINEL_CA_CERT_FILE")
	cfg.SentinelCAKeyFile = os.Getenv("NOC_SENTINEL_CA_KEY_FILE")
	cfg.SentinelJournalDirectory = os.Getenv("NOC_SENTINEL_JOURNAL_DIR")
	cfg.SentinelStorageKeyFile = os.Getenv("NOC_SENTINEL_STORAGE_KEY_FILE")
	if cfg.DatabaseURL == "" {
		slog.Error("NOC_DATABASE_URL is required")
		os.Exit(1)
	}
	if cfg.Dev && cfg.Addr != "127.0.0.1:8728" && cfg.Addr != "localhost:8728" {
		slog.Error("development password authentication must bind to loopback")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	store, err := platform.Open(ctx, cfg)
	if err != nil {
		slog.Error("database initialization failed", "error", err)
		os.Exit(1)
	}
	defer store.Pool.Close()
	auth := platform.NewAuth(store)
	if err = platform.Bootstrap(ctx, cfg, store, auth); err != nil {
		slog.Error("bootstrap failed", "error", err)
		os.Exit(1)
	}
	handler, err := platform.NewServer(ctx, cfg, store, auth)
	if err != nil {
		slog.Error("application initialization failed", "error", err)
		os.Exit(1)
	}
	if handler.Sentinel != nil {
		defer handler.Sentinel.Close()
	}
	if err = platform.Seed(ctx, handler); err != nil {
		slog.Error("training initialization failed", "error", err)
		os.Exit(1)
	}
	if err = handler.StartLogServices(ctx); err != nil {
		slog.Error("log subsystem initialization failed", "error", err)
		os.Exit(1)
	}
	handler.StartSentinelServices(ctx)
	if cfg.RunWorker {
		waitNetwork, networkErr := handler.StartNetworkWorker(ctx, func(err error) { slog.Error("network discovery operation failed", "error", err) })
		if networkErr != nil {
			slog.Error("network discovery configuration failed", "error", networkErr)
			os.Exit(1)
		}
		defer func() { cancel(); waitNetwork() }()
		pager, pagingErr := platform.PagingFromEnv()
		if pagingErr != nil {
			slog.Error("paging configuration failed", "error", pagingErr)
			os.Exit(1)
		}
		go store.Worker(ctx, func(err error) { slog.Error("worker operation failed", "error", err) })
		go store.CoverageWorker(ctx, func(err error) { slog.Error("coverage operation failed", "error", err) })
		if pager != nil {
			go store.PagingWorker(ctx, pager, func(err error) { slog.Error("paging operation failed", "error", err) })
		}
	}
	server := &http.Server{Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768}
	native, err := handler.NativeSentinelHTTPServer()
	if err != nil {
		slog.Error("native SENTINEL listener configuration failed", "error", err)
		os.Exit(1)
	}
	nativeFailure := make(chan error, 1)
	if native != nil {
		listener, listenErr := net.Listen("tcp", native.Addr)
		if listenErr != nil {
			slog.Error("native SENTINEL listener failed", "error", listenErr)
			os.Exit(1)
		}
		go func() {
			if serveErr := native.ServeTLS(listener, "", ""); serveErr != nil && serveErr != http.ErrServerClosed {
				nativeFailure <- serveErr
				cancel()
			}
		}()
		slog.Info("native SENTINEL direct TLS listener starting", "address", native.Addr)
	}
	go func() {
		<-ctx.Done()
		shutdown, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		_ = server.Shutdown(shutdown)
		if native != nil {
			_ = native.Shutdown(shutdown)
		}
	}()
	slog.Info("AETHER ATLAS API starting", "address", cfg.Addr, "development", cfg.Dev, "training_data", cfg.Seed)
	if err = server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("HTTP server failed", "error", err)
		os.Exit(1)
	}
	select {
	case nativeErr := <-nativeFailure:
		slog.Error("native SENTINEL TLS server failed", "error", nativeErr)
		os.Exit(1)
	default:
	}
}
