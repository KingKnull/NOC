package sentinel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
)

func TestLogInputStatusPendingCapacityAndScopeDoNotInventSourceFailure(t *testing.T) {
	at := time.Now().UTC()
	cfg := LogsConfig{Files: []logcollector.FileInput{{ID: "auth"}, {ID: "not-polled"}}}
	s := logcollector.Status{At: at.Format(time.RFC3339Nano), Buffer: logcollector.Stats{MaxEvents: 10, MaxBytes: 8 << 20}, DeliveryState: "unknown", InputErrors: map[string]string{"auth": "private path must never escape"}, InputObservations: map[string]logcollector.InputObservation{"auth": logcollector.CompletedInputPoll(at, logcollector.ErrCapacity)}}
	h := LogHealthFromStatus(s, cfg)
	if h.Validate() != nil || h.State != "starting" || h.Queue.State != "capacity" || h.InputStatus.Inputs["not-polled"].State != "pending" || h.InputStates["not-polled"] != "input_unavailable" || h.InputStatus.Inputs["auth"].Issues[0] != "admission_backpressure" {
		t.Fatal(h)
	}
	raw, _ := json.Marshal(h)
	if strings.Contains(string(raw), "private path") || strings.Contains(string(raw), "source_unavailable") {
		t.Fatal("capacity became source failure", string(raw))
	}
	for _, change := range []func(*LogHealth){
		func(v *LogHealth) { v.InputStatus.Format = 2 },
		func(v *LogHealth) { v.InputStatus.Inputs["auth"] = logcollector.InputObservation{State: "available"} },
		func(v *LogHealth) { v.InputStates["auth"] = "available" },
		func(v *LogHealth) { v.InputStatus.Inputs["foreign"] = logcollector.InputObservation{State: "pending"} },
		func(v *LogHealth) {
			at := v.ObservedAt.Add(time.Second)
			v.InputStatus.Inputs["auth"] = logcollector.CompletedInputPoll(at, nil)
		},
	} {
		var bad LogHealth
		json.Unmarshal(raw, &bad)
		change(&bad)
		if bad.Validate() == nil {
			t.Fatal("invalid status accepted", bad)
		}
	}
}

func TestLogInputStatusNegotiatesLegacyStrictPeerAndResetsAfterDowngrade(t *testing.T) {
	var mu sync.Mutex
	mode := "legacy"
	var detailed []bool
	f := newTLSFixtureWithHandler(t, func(f *tlsFixture) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/heartbeat") {
				f.handle(w, r)
				return
			}
			if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 {
				w.WriteHeader(401)
				return
			}
			raw, err := io.ReadAll(io.LimitReader(r.Body, (32<<10)+1))
			var request HeartbeatRequest
			if err != nil || DecodeStrictJSON(raw, &request, 32<<10) != nil || request.Logs.Validate() != nil {
				w.WriteHeader(400)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			detailed = append(detailed, request.Logs.InputStatus != nil)
			if mode == "legacy" {
				// Reproduce the actual strict pre-extension nested shape.
				var body struct {
					Logs json.RawMessage `json:"logs"`
				}
				json.Unmarshal(raw, &body)
				var old struct {
					ObservedAt   time.Time                `json:"observed_at"`
					State        string                   `json:"state"`
					Queue        QueueStats               `json:"queue"`
					Captured     uint64                   `json:"captured"`
					Acknowledged uint64                   `json:"acknowledged"`
					InputStates  map[string]string        `json:"input_states"`
					Accounting   *logcollector.Accounting `json:"accounting,omitempty"`
				}
				if DecodeStrictJSON(body.Logs, &old, 16<<10) != nil {
					w.WriteHeader(400)
					return
				}
			}
			response := HeartbeatResponse{AgentID: testAgent, State: "active", ReceivedAt: time.Now().UTC(), DesiredConfigRevision: "1", DesiredConfigSHA256: f.managedHash}
			if mode == "new" {
				response.LogInputStatusFormat = 1
			}
			json.NewEncoder(w).Encode(response)
		})
	})
	c, _ := f.enrolledClient(t)
	at := time.Now().UTC()
	h := LogHealth{ObservedAt: at, State: "idle", Queue: QueueStats{MaxEvents: 10, MaxBytes: 8 << 20, State: "capacity"}, InputStates: map[string]string{"auth": "input_unavailable"}, InputStatus: &LogInputStatus{Format: 1, Inputs: map[string]logcollector.InputObservation{"auth": logcollector.CompletedInputPoll(at, logcollector.ErrCapacity)}}}
	request := HeartbeatRequest{ProtocolVersion: 1, ProducerID: testAsset, ObservedAt: at, AppliedConfigRevision: "1", AppliedConfigSHA256: f.managedHash, Queue: QueueStats{MaxEvents: 10, MaxBytes: 8 << 20, State: "ready"}, Logs: &h}
	beat := func(wantError bool) {
		t.Helper()
		_, err := c.Heartbeat(context.Background(), request)
		if (err != nil) != wantError {
			t.Fatal("heartbeat outcome", err)
		}
		if request.Logs.InputStatus == nil {
			t.Fatal("wire adaptation changed local evidence")
		}
	}
	beat(false) // New native → actual strict old nested codec: legacy body.
	mu.Lock()
	mode = "new"
	mu.Unlock()
	beat(false) // First new response advertises capability, still legacy body.
	beat(false) // Detailed observation is now sent.
	mu.Lock()
	mode = "legacy"
	mu.Unlock()
	beat(true)  // A downgrade rejects detailed JSON; this heartbeat is unconfirmed.
	beat(false) // Next recontact uses preserved legacy body without detail.
	mu.Lock()
	defer mu.Unlock()
	if len(detailed) != 5 || detailed[0] || detailed[1] || !detailed[2] || !detailed[3] || detailed[4] {
		t.Fatal("unsafe negotiation", detailed)
	}
}
