package platform

import (
	"context"
	"fmt"
	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/recovery"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type LogRuntime struct {
	Backend       logintel.Backend
	Journal       *logintel.Journal
	Indexed       atomic.Int64
	Failed        atomic.Int64
	ParsingFailed atomic.Int64
	SearchFailed  atomic.Int64
}

func logEnvInt(key string, fallback, min, max int64) (int64, error) {
	s := os.Getenv(key)
	if s == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < min || n > max {
		return 0, fmt.Errorf("invalid %s", key)
	}
	return n, nil
}
func LogsFromEnv() (*LogRuntime, error) {
	if os.Getenv("NOC_LOGS_URL") == "" {
		return nil, nil
	}
	backend, err := logintel.NewVictoriaLogs(os.Getenv("NOC_LOGS_URL"), os.Getenv("NOC_LOGS_PASSWORD"), strings.Split(os.Getenv("NOC_LOGS_ALLOWED_HOSTS"), ","), os.Getenv("NOC_LOGS_ALLOW_INTERNAL_HTTP") == "1")
	if err != nil {
		return nil, err
	}
	key, err := recovery.ReadStorageKey(os.Getenv("NOC_LOGS_STORAGE_KEY_FILE"))
	if err != nil {
		return nil, fmt.Errorf("log storage key: %w", err)
	}
	derived, err := key.DeriveKey("noc/log-journal/v1")
	if err != nil {
		return nil, err
	}
	maxBytes, err := logEnvInt("NOC_LOGS_SPOOL_MAX_BYTES", 1<<30, 1<<20, 1<<40)
	if err != nil {
		return nil, err
	}
	maxEvents, err := logEnvInt("NOC_LOGS_SPOOL_MAX_EVENTS", 100000, 1, 1000000)
	if err != nil {
		return nil, err
	}
	reserve, err := logEnvInt("NOC_LOGS_DISK_RESERVE_BYTES", 256<<20, 0, 1<<40)
	if err != nil {
		return nil, err
	}
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: os.Getenv("NOC_LOGS_SPOOL_DIR"), Key: derived, MaxBytes: maxBytes, MaxEvents: int(maxEvents), ReserveBytes: uint64(reserve)})
	if err != nil {
		return nil, err
	}
	return &LogRuntime{Backend: backend, Journal: journal}, nil
}
func (s *Server) logAvailable(w interface{ Write([]byte) (int, error) }) bool { return s.Logs != nil }

// RunLogWorker is separate from operational incident workers and has bounded
// batches and deadlines. Every final state change is version fenced.
func (s *Server) RunLogWorker(ctx context.Context, report func(error)) {
	if s.Logs == nil {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			workspaces, err := s.Store.OperationalWorkspaces(ctx)
			if err != nil {
				report(err)
				continue
			}
			if len(workspaces) > 1000 {
				report(fmt.Errorf("log workspace scheduling budget exceeded"))
				continue
			}
			for _, ws := range workspaces {
				if ctx.Err() != nil {
					return
				}
				cycle, cancel := context.WithTimeout(ctx, 15*time.Second)
				err = s.logCycle(cycle, ws)
				cancel()
				if err != nil {
					report(err)
				}
			}
		}
	}
}
func (s *Store) LogWorkerFromEnv(ctx context.Context, report func(error)) error {
	runtime, err := LogsFromEnv()
	if err != nil {
		return err
	}
	if runtime == nil {
		return nil
	}
	server := &Server{Store: s, Logs: runtime, Auth: NewAuth(s)}
	go server.RunLogWorker(ctx, report)
	return nil
}
