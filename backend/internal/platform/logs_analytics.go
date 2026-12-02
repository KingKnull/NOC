package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"noc.local/platform/internal/logintel"
)

type logAnalyticsBackend interface {
	Analytics(context.Context, logintel.SearchRequest, time.Duration) (logintel.Analytics, error)
}

// logAnalyticsParameters accepts the bounded relative windows used by the
// analytics console while keeping the event-search parameter contract strict.
func logAnalyticsParameters(r *http.Request, m Membership) (logintel.SearchRequest, error) {
	values := r.URL.Query()
	windowValues, hasWindow := values["window"]
	if hasWindow {
		if len(windowValues) != 1 {
			return logintel.SearchRequest{}, fmt.Errorf("window must be supplied once")
		}
		if values.Has("from") {
			return logintel.SearchRequest{}, fmt.Errorf("window cannot be combined with from")
		}
	}
	window := time.Duration(0)
	if hasWindow {
		switch windowValues[0] {
		case "15m":
			window = 15 * time.Minute
		case "1h":
			window = time.Hour
		case "6h":
			window = 6 * time.Hour
		case "24h":
			window = 24 * time.Hour
		case "7d":
			window = 7 * 24 * time.Hour
		case "31d":
			window = 31 * 24 * time.Hour
		default:
			return logintel.SearchRequest{}, fmt.Errorf("window must be one of 15m, 1h, 6h, 24h, 7d, or 31d")
		}
	}

	// The shared parser validates all ordinary query fields and rejects
	// unknown/repeated keys. Remove only the analytics-specific window first.
	if hasWindow {
		copyRequest := r.Clone(r.Context())
		copyURL := *r.URL
		copyValues := url.Values(values)
		copyValues.Del("window")
		if window > 0 && !copyValues.Has("from") {
			toValues := copyValues["to"]
			if len(toValues) == 1 {
				if end, parseErr := time.Parse(time.RFC3339Nano, toValues[0]); parseErr == nil {
					copyValues.Set("from", end.Add(-window).Format(time.RFC3339Nano))
				}
			}
		}
		copyURL.RawQuery = copyValues.Encode()
		copyRequest.URL = &copyURL
		r = copyRequest
	}
	req, err := logSearchParameters(r, m)
	if err != nil {
		return logintel.SearchRequest{}, err
	}
	if window > 0 {
		req.From = req.To.Add(-window)
	}
	return req, nil
}

func (s *Server) logAnalytics(w http.ResponseWriter, r *http.Request) {
	p, m, ok := s.logScope(w, r, "read")
	if !ok {
		return
	}
	req, err := logAnalyticsParameters(r, m)
	if err != nil {
		problem(w, 400, "invalid_query", err.Error())
		return
	}
	backend, ok := s.Logs.Backend.(logAnalyticsBackend)
	if !ok {
		problem(w, 503, "analytics_unavailable", "The selected backend does not implement exact analytics.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	bucket := time.Minute
	for req.To.Sub(req.From)/bucket > 480 {
		bucket *= 2
	}
	analytics, err := backend.Analytics(ctx, req, bucket)
	if err != nil {
		logBackendFailure(w, err)
		return
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	out := Object{}
	if err = json.Unmarshal(Marshal(analytics), &out); err != nil {
		failure(w, err)
		return
	}
	status := Object{"active_sources": 0, "ingestion_failures": 0, "parsing_failures": 0, "complete": true}
	err = s.Store.With(ctx, m.ID, func(t *Tx) error {
		sources, err := t.logPage(ctx, "source", "", "", m, 1001)
		if err != nil {
			return err
		}
		if len(sources) > 1000 {
			status["complete"] = false
		}
		for _, source := range sources {
			if Str(source, "state") == "enabled" {
				status["active_sources"] = Num(status, "active_sources") + 1
			}
			status["parsing_failures"] = Num(status, "parsing_failures") + Num(source, "parsing_failures")
			status["ingestion_failures"] = Num(status, "ingestion_failures") + Num(source, "ingestion_failures")
		}
		return nil
	})
	if err != nil {
		failure(w, err)
		return
	}
	out["source_status"] = status
	out["query"] = Object{"q": req.Query, "from": Stamp(req.From), "to": Stamp(req.To), "as_of": Stamp(req.AsOf), "case_sensitive": req.CaseSensitive, "bucket_seconds": int(bucket / time.Second)}
	status["ingestion_failure_basis"] = "authenticated per-item rejections committed to source metadata"
	if s.Logs.RejectionCounterUnavailable.Load() > 0 {
		status["complete"] = false
	}
	if _, err = s.logCurrent(ctx, r, p, m); err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, out)
}
