package platform

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/sentinel"
)

func TestSentinelLogAccountingTLSContactPersistenceAndFences(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	x.options.MaxEvents = 1
	if err := os.WriteFile(x.path, []byte("one\ntwo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	q, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	r, err := logcollector.NewFileReader(q, x.local.Logs.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if n, err := r.Poll(context.Background(), time.Now(), 8); n != 1 || !errors.Is(err, logcollector.ErrCapacity) {
		t.Fatal(n, err)
	}
	a := q.Stats().Accounting
	h := &sentinel.LogHealth{ObservedAt: time.Now().UTC(), State: "unconfirmed", Queue: sentinel.QueueStats{Events: 1, Bytes: q.Stats().QueuedBytes, MaxEvents: 1, MaxBytes: 8 << 20, State: "capacity"}, InputStates: map[string]string{"auth": "input_unavailable"}, Accounting: a}
	req := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: ID(), ObservedAt: time.Now().UTC(), AppliedConfigRevision: "2", AppliedConfigSHA256: x.options.Sentinel.ConfigSHA256, Queue: sentinel.QueueStats{MaxBytes: 8 << 20, MaxEvents: 100, State: "ready"}, Logs: h}
	ctx := context.Background()
	if _, err = x.client.Heartbeat(ctx, req); err != nil {
		t.Fatal(err)
	}
	read := func() Object {
		t.Helper()
		var row Object
		if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var e error
			row, e = tx.sentinelGet(ctx, "sentinel_agents", x.options.Sentinel.AgentID)
			return e
		}); err != nil {
			t.Fatal(err)
		}
		return row
	}
	before := read()
	var saved sentinel.LogHealth
	if json.Unmarshal(Marshal(before["reported_logs"]), &saved) != nil || saved.Accounting == nil || saved.Accounting.AdmissionBlocksLowerBound != "1" || saved.Accounting.LastBlock.StartOffset != "4" {
		t.Fatal("report not persisted", saved)
	}
	response := x.f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+x.options.Sentinel.AgentID, nil, 0, true)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "admission_blocks_lower_bound") {
		t.Fatal("operator report unavailable", response.Code)
	}
	for name, change := range map[string]func(*sentinel.HeartbeatRequest){
		"omitted accounting": func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting = nil },
		"regressed attempts": func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.AdmissionBlocksLowerBound = "0" },
		"regressed bytes":    func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.AdmissionBytesLowerBound = "3" },
		"noncanonical count": func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.UncleanRestarts = "01" },
		"overflow": func(v *sentinel.HeartbeatRequest) {
			v.Logs.Accounting.AdmissionBytesLowerBound = "18446744073709551616"
		},
		"missing boundary":   func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.LastBlock = nil },
		"invalid offsets":    func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.LastBlock.EndOffset = "3" },
		"unbounded input":    func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.LastBlock.InputID = strings.Repeat("a", 129) },
		"future observation": func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.LastBlock.At = time.Now().UTC().Add(time.Hour) },
		"regressed observation": func(v *sentinel.HeartbeatRequest) {
			v.Logs.Accounting.LastBlock.At = v.Logs.Accounting.LastBlock.At.Add(-time.Second)
		},
		"future baseline": func(v *sentinel.HeartbeatRequest) {
			v.Logs.Accounting.Since = time.Now().UTC().Add(time.Hour)
			v.Logs.Accounting.Uncertain = true
		},
		"undisclosed baseline": func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.Since = v.Logs.Accounting.Since.Add(time.Second) },
		"wrong scope":          func(v *sentinel.HeartbeatRequest) { v.Logs.Accounting.Scope = "metric_samples" },
		"unapproved input":     func(v *sentinel.HeartbeatRequest) { v.Logs.InputStates["unapproved"] = "available" },
		"wrong producer":       func(v *sentinel.HeartbeatRequest) { v.ProducerID = ID() },
		"wrong config":         func(v *sentinel.HeartbeatRequest) { v.AppliedConfigSHA256 = strings.Repeat("c", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			var bad sentinel.HeartbeatRequest
			if err := json.Unmarshal(Marshal(req), &bad); err != nil {
				t.Fatal(err)
			}
			change(&bad)
			if _, err := x.client.Heartbeat(ctx, bad); err == nil {
				t.Fatal("untrusted contact accepted")
			}
			if string(Marshal(before)) != string(Marshal(read())) {
				t.Fatal("denied contact mutated state")
			}
		})
	}
	// Source disappearance persists after restoration and successful collection.
	if err = os.Remove(x.path); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Poll(ctx, time.Now(), 8); !errors.Is(err, logcollector.ErrInputGap) {
		t.Fatal(err)
	}
	h.Accounting = q.Stats().Accounting
	if _, err = x.client.Heartbeat(ctx, req); err != nil {
		t.Fatal(err)
	}
	bad := *h.Accounting
	bad.SourceGapObservationsLowerBound = "0"
	bad.LastGap = nil
	bad.Uncertain = false
	h.Accounting = &bad
	if _, err = x.client.Heartbeat(ctx, req); err == nil {
		t.Fatal("known source gap erased")
	}
	// Explicit uncertain recovery baseline admits surviving lower bounds.
	bad.Since = time.Now().UTC()
	bad.Uncertain = true
	h.Accounting = &bad
	if _, err = x.client.Heartbeat(ctx, req); err != nil {
		t.Fatal("recovery contact wedged", err)
	}
	events, err := q.Pending(8)
	if err != nil || len(events) != 1 {
		t.Fatal("contact changed original", err)
	}
	ids, err := x.client.SendLogs(ctx, events)
	if err != nil || len(ids) != 1 || ids[0] != events[0].EventID {
		t.Fatal("original receipt boundary changed", ids, err)
	}
}
