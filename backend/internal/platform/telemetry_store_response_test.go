package platform

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestVictoriaMetricsWriteResponseBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		bodyBytes int
		shortBody bool
		stallBody bool
		cancel    bool
		wantError bool
	}{
		{name: "normal_no_content", status: 204},
		{name: "complete_200", status: 200, bodyBytes: 16},
		{name: "exact_drain_boundary", status: 200, bodyBytes: 4096},
		{name: "over_drain_boundary", status: 200, bodyBytes: 4097, wantError: true},
		{name: "truncated_200", status: 200, bodyBytes: 16, shortBody: true, wantError: true},
		{name: "deadline_after_headers", status: 200, stallBody: true, wantError: true},
		{name: "cancel_after_headers", status: 200, stallBody: true, cancel: true, wantError: true},
		{name: "rejected", status: 503, bodyBytes: 16, wantError: true},
		{name: "redirect", status: 307, bodyBytes: 16, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts atomic.Int32
			headers := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				attempts.Add(1)
				_, _ = io.Copy(io.Discard, r.Body)
				user, password, ok := r.BasicAuth()
				if !ok || user != "noc" || password != strings.Repeat("test-only-", 4) || r.Method != "POST" || r.URL.Path != "/api/v1/import" {
					t.Error("unexpected authenticated import request")
				}
				if tc.status == 307 {
					w.Header().Set("Location", "/must-not-follow")
				}
				if tc.shortBody || tc.stallBody {
					w.Header().Set("Content-Length", strconv.Itoa(tc.bodyBytes+1))
				}
				w.WriteHeader(tc.status)
				if tc.stallBody {
					w.(http.Flusher).Flush()
					close(headers)
					<-r.Context().Done()
					return
				}
				_, _ = io.WriteString(w, strings.Repeat("x", tc.bodyBytes))
			}))
			defer server.Close()
			vm, err := NewVictoriaMetrics(server.URL, strings.Repeat("test-only-", 4), []string{"127.0.0.1"}, true)
			if err != nil {
				t.Fatal(err)
			}
			defer vm.Client.CloseIdleConnections()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if tc.stallBody && !tc.cancel {
				vm.Client.Timeout = 80 * time.Millisecond
			}
			if tc.cancel {
				go func() {
					select {
					case <-headers:
						cancel()
					case <-ctx.Done():
					}
				}()
			}
			err = vm.Write(ctx, []TelemetrySample{{Metric: map[string]string{"__name__": "response_fixture"}, Values: []float64{0}, Timestamps: []int64{1000}}})
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected response result: error=%v, want_error=%v", err, tc.wantError)
			}
			if attempts.Load() != 1 {
				t.Fatal("adapter retried or followed redirect", attempts.Load())
			}
			if err != nil && (strings.Contains(err.Error(), vm.Password) || strings.Contains(err.Error(), server.URL)) {
				t.Fatal("private transport details escaped safe error")
			}
		})
	}
}

func TestTelegrafAmbiguousHTTPResponsePreservesEvidenceAndAttemptCost(t *testing.T) {
	f, connector, token := telegrafFixture(t)
	connector = approveTelegraf(t, f, proposeTelegraf(t, f, connector))
	config := monitoringProfile(connector, "collector_config")
	approved, _ := time.Parse(time.RFC3339Nano, Str(config, "approved_at"))
	now := approved.Add(time.Second)
	f.store.Clock = func() time.Time { return now }
	var recovered atomic.Bool
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		if recovered.Load() {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Length", "64")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "private-fixture-truncated-ack")
	}))
	defer server.Close()
	vm, err := NewVictoriaMetrics(server.URL, strings.Repeat("test-only-", 4), []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	defer vm.Client.CloseIdleConnections()
	f.s.Telemetry = vm
	// Attempted-write accounting is intentionally durable even on ambiguity.
	// Compare every other retained field without mutating the live state.
	domainSnapshot := func() []byte {
		t.Helper()
		var raw []byte
		if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			state := *tx.mem
			state.TelemetryBuckets, state.TelemetrySeries = nil, nil
			raw = Marshal(state)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return raw
	}
	before := domainSnapshot()
	batch := telegrafPayload(config, now, true)
	response := f.sendTelegraf(token, batch)
	if response.Code != 503 || !strings.Contains(response.Body.String(), "telemetry_unavailable") || strings.Contains(response.Body.String(), "private-fixture") || attempts.Load() != 1 {
		t.Fatal("incomplete acknowledgement falsely accepted or retried", response.Code, response.Body.String(), attempts.Load())
	}
	if !bytes.Equal(before, domainSnapshot()) {
		t.Fatal("ambiguous store response advanced operational evidence")
	}
	limits := f.s.TelemetryCapacity.Collector
	bucket := f.store.mem.TelemetryBuckets[CoreWorkspace+":collector:"+f.connector]
	if bucket.Samples != (limits.SampleBurst-2)*telemetryTokenUnit || len(f.store.mem.TelemetrySeries) != 2 {
		t.Fatal("ambiguous attempt was refunded or series costs were lost", bucket)
	}
	recovered.Store(true)
	if response := f.sendTelegraf(token, batch); response.Code != 204 || attempts.Load() != 2 {
		t.Fatal("explicit unchanged-batch retry did not recover", response.Code, response.Body.String(), attempts.Load())
	}
	bucket = f.store.mem.TelemetryBuckets[CoreWorkspace+":collector:"+f.connector]
	if bucket.Samples != (limits.SampleBurst-4)*telemetryTokenUnit || len(f.store.mem.TelemetrySeries) != 2 {
		t.Fatal("explicit retry did not retain both attempted-write costs", bucket)
	}
	page := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/telemetry", nil, 0, true)
	body := decodeObject(t, page)
	if page.Code != 200 || Str(body, "last_seen") != Stamp(now) || Str(body, "last_sample_at") != Stamp(now) {
		t.Fatal("completed retry did not advance exact source clocks", page.Code, body)
	}
}
