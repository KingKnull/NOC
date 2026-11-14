package platform

import (
	"context"
	"net/http"
	"time"
)

// Bound concurrent log requests independently of the operational API. Eight
// requests leave connection capacity for normal work in the development pool.
func (s *Server) logHandler(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Logs == nil {
			next(w, r)
			return
		}
		s.mu.Lock()
		if s.Logs.Requests == nil {
			s.Logs.Requests = make(chan struct{}, 8)
		}
		slots := s.Logs.Requests
		s.mu.Unlock()
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.Header().Set("Retry-After", "1")
			problem(w, 429, "log_concurrency_limit", "The log module is busy. Retry after the current requests finish.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		next(w, r.WithContext(ctx))
	}
}
