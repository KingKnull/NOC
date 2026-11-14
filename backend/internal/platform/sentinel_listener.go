package platform

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func sentinelRuntimeForConfig(cfg Config) (*SentinelRuntime, error) {
	paths := []string{cfg.SentinelAddr, cfg.SentinelServerCertFile, cfg.SentinelServerKeyFile, cfg.SentinelCACertFile, cfg.SentinelCAKeyFile, cfg.SentinelJournalDirectory, cfg.SentinelStorageKeyFile}
	configured := 0
	for _, value := range paths {
		if value != "" {
			configured++
		}
	}
	if configured == 0 {
		return nil, nil
	}
	if configured != len(paths) {
		return nil, fmt.Errorf("native SENTINEL requires address, server certificate/key, issuing CA/key, encrypted journal directory and storage key")
	}
	host, port, err := net.SplitHostPort(cfg.SentinelAddr)
	n, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || n < 1 || n > 65535 || host == "" || cfg.SentinelAddr == cfg.Addr {
		return nil, fmt.Errorf("native SENTINEL requires an explicit separate host:port listener")
	}
	if _, err = sentinelServerCertificate(cfg); err != nil {
		return nil, err
	}
	return NewSentinelRuntime(SentinelRuntimeConfig{CACertFile: cfg.SentinelCACertFile, CAKeyFile: cfg.SentinelCAKeyFile, JournalDirectory: cfg.SentinelJournalDirectory, StorageKeyFile: cfg.SentinelStorageKeyFile, JournalMaxBytes: 1 << 30, JournalMaxRecords: 100000})
}

func readSentinelTLSFile(path string, private bool) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("native SENTINEL TLS credential unavailable")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() < 1 || st.Size() > 1<<20 || private && st.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("native SENTINEL TLS credential must be a bounded regular file; private key permissions must be 0600 or stricter")
	}
	raw, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 {
		return nil, fmt.Errorf("native SENTINEL TLS credential read failed")
	}
	return raw, nil
}

func sentinelServerCertificate(cfg Config) (tls.Certificate, error) {
	cert, err := readSentinelTLSFile(cfg.SentinelServerCertFile, false)
	if err != nil {
		return tls.Certificate{}, err
	}
	key, err := readSentinelTLSFile(cfg.SentinelServerKeyFile, true)
	if err != nil {
		return tls.Certificate{}, err
	}
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("native SENTINEL TLS server certificate and key do not match")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.IsCA || time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
		return tls.Certificate{}, fmt.Errorf("native SENTINEL TLS server certificate must be a currently valid leaf certificate")
	}
	serverUsage := false
	for _, usage := range leaf.ExtKeyUsage {
		if usage == x509.ExtKeyUsageServerAuth {
			serverUsage = true
		}
	}
	if !serverUsage {
		return tls.Certificate{}, fmt.Errorf("native SENTINEL TLS server certificate requires explicit server authentication usage")
	}
	pair.Leaf = leaf
	return pair, nil
}

// NativeSentinelHTTPServer exposes only direct TLS endpoint routes. Operator
// session routes remain on the normal API; proxy identity headers confer no trust.
func (s *Server) NativeSentinelHTTPServer() (*http.Server, error) {
	if s.Sentinel == nil {
		return nil, nil
	}
	pair, err := sentinelServerCertificate(s.Config)
	if err != nil {
		return nil, err
	}
	config := s.Sentinel.TLSConfig().Clone()
	config.MinVersion = tls.VersionTLS13
	config.Certificates = []tls.Certificate{pair}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.TLS == nil || !strings.HasPrefix(r.URL.Path, "/api/v1/sentinel/") {
			http.NotFound(w, r)
			return
		}
		s.ServeHTTP(w, r)
	})
	return &http.Server{Addr: s.Config.SentinelAddr, Handler: handler, TLSConfig: config, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}, nil
}

// StartSentinelServices retries metrics projection from committed originals.
// Original acceptance is independent of VictoriaMetrics availability.
func (s *Server) StartSentinelServices(ctx context.Context) {
	if s.Sentinel == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		rotation := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			workspaces, err := s.Store.OperationalWorkspaces(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("native SENTINEL workspace retry census failed", "error", err)
				}
				continue
			}
			if len(workspaces) > 1000 {
				slog.Error("native SENTINEL retry workspace limit exceeded")
				continue
			}
			sort.Strings(workspaces)
			if len(workspaces) == 0 {
				continue
			}
			count := min(8, len(workspaces))
			start := rotation % len(workspaces)
			rotation = (start + count) % len(workspaces)
			for i := 0; i < count && ctx.Err() == nil; i++ {
				bounded, cancel := context.WithTimeout(ctx, 20*time.Second)
				_, err = s.ProcessSentinelSamples(bounded, workspaces[(start+i)%len(workspaces)], 16)
				cancel()
				if err != nil && ctx.Err() == nil {
					slog.Error("native SENTINEL metrics projection retry failed", "error", err)
				}
			}
		}
	}()
}
