package platform

import (
	"context"
	"net/http"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

type analyticsWindowProbe struct {
	*logTestBackend
	request logintel.SearchRequest
}

func (b *analyticsWindowProbe) Analytics(_ context.Context, req logintel.SearchRequest, _ time.Duration) (logintel.Analytics, error) {
	b.request = req
	return logintel.Analytics{}, nil
}

func TestLogAnalyticsAcceptsBoundedWindowParameter(t *testing.T) {
	f, backend := newLogsFixture(t)
	probe := &analyticsWindowProbe{logTestBackend: backend}
	f.s.Logs.Backend = probe
	p, cookie := logsReviewer(t, f)

	before := time.Now().UTC()
	response := logDoAs(f, p, cookie, http.MethodGet, "/api/v1/workspaces/"+CoreWorkspace+"/logs/analytics/volume?window=24h", nil, 0)
	if response.Code != http.StatusOK {
		t.Fatalf("analytics window request status=%d body=%s", response.Code, response.Body.String())
	}
	if got := probe.request.To.Sub(probe.request.From); got != 24*time.Hour {
		t.Fatalf("analytics window duration=%s, want 24h", got)
	}
	if probe.request.To.Before(before) || probe.request.To.After(time.Now().UTC().Add(time.Second)) {
		t.Fatalf("analytics window is not anchored to request time: %s", probe.request.To)
	}

	historicalTo := "2026-12-01T00:00:00Z"
	response = logDoAs(f, p, cookie, http.MethodGet, "/api/v1/workspaces/"+CoreWorkspace+"/logs/analytics/volume?window=24h&to="+historicalTo, nil, 0)
	if response.Code != http.StatusOK {
		t.Fatalf("analytics window with explicit end status=%d body=%s", response.Code, response.Body.String())
	}
	if probe.request.To.Format(time.RFC3339Nano) != historicalTo || probe.request.To.Sub(probe.request.From) != 24*time.Hour {
		t.Fatalf("explicit end did not anchor analytics window: from=%s to=%s", probe.request.From, probe.request.To)
	}

	for _, query := range []string{"window=24h&window=1h", "window=2h", "window=24h&from=2026-12-01T00%3A00%3A00Z", "window=24h&unexpected=1"} {
		response = logDoAs(f, p, cookie, http.MethodGet, "/api/v1/workspaces/"+CoreWorkspace+"/logs/analytics/volume?"+query, nil, 0)
		if response.Code != http.StatusBadRequest {
			t.Errorf("query %q status=%d body=%s, want 400", query, response.Code, response.Body.String())
		}
	}

	response = logDoAs(f, p, cookie, http.MethodGet, "/api/v1/workspaces/"+CoreWorkspace+"/logs/search?window=24h", nil, 0)
	if response.Code != http.StatusBadRequest {
		t.Errorf("event search accepted analytics-only window: status=%d body=%s", response.Code, response.Body.String())
	}
}
