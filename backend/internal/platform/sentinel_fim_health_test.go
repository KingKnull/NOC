package platform

import (
	"context"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

func TestSentinelFIMHeartbeatRequiresApprovedExactPolicyAndCoverage(t *testing.T) {
	x := fimEndpoint(t)
	ctx := context.Background()
	snapshot := fimTestSnapshot(x.policy, fimTestFiles())
	r, err := x.queue.Enqueue(ctx, sentinelrecords.Request{ConfigRevision: "1", ConfigSHA256: x.hash, ObservedAt: time.Now().UTC(), FileIntegrity: &snapshot})
	if err != nil {
		t.Fatal(err)
	}
	recordsStats := x.queue.Stats()
	collectorStats := recordsStats
	collectorStats.TypedCapacityAccounting = nil
	h := sentinel.FIMHealth{ObservedAt: time.Now().UTC(), State: "captured", CollectionState: "complete", FileCount: 2, PolicySHA256: x.policy, Queue: collectorStats}
	request := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: r.ProducerID, ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: x.hash, Queue: sentinel.QueueStats{MaxBytes: 8 << 20, MaxEvents: 32, State: "ready"}, RecordsQueue: &recordsStats, FileIntegrity: &h}
	if _, err = x.client.Heartbeat(ctx, request); err != nil {
		t.Fatal("approved FIM health rejected", err)
	}
	if err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_agents", x.agent)
		if e != nil {
			return e
		}
		if row["reported_file_integrity"] == nil {
			t.Fatal("health was not persisted")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*sentinel.FIMHealth){
		"wrong policy":               func(h *sentinel.FIMHealth) { h.PolicySHA256 = strings.Repeat("a", 64) },
		"missing coverage":           func(h *sentinel.FIMHealth) { h.FileCount = 1 },
		"too many":                   func(h *sentinel.FIMHealth) { h.FileCount = 3 },
		"future":                     func(h *sentinel.FIMHealth) { h.ObservedAt = time.Now().Add(3 * time.Minute) },
		"unknown state":              func(h *sentinel.FIMHealth) { h.State = "healthy" },
		"inconsistent coverage":      func(h *sentinel.FIMHealth) { h.CollectionState = "partial" },
		"invalid queue":              func(h *sentinel.FIMHealth) { h.Queue.MaxBytes = 1 << 20 },
		"invented starting coverage": func(h *sentinel.FIMHealth) { h.State = "starting" },
	} {
		t.Run(name, func(t *testing.T) {
			copy := h
			mutate(&copy)
			negative := request
			negative.FileIntegrity = &copy
			if _, e := x.client.Heartbeat(ctx, negative); e == nil {
				t.Fatal("untrusted health accepted")
			}
		})
	}
	starting := h
	starting.State, starting.CollectionState, starting.FileCount = "starting", "", 0
	request.FileIntegrity = &starting
	if _, err = x.client.Heartbeat(ctx, request); err != nil {
		t.Fatal("truthful starting health rejected", err)
	}
}
