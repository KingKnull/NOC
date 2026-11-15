package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

func TestSentinelTypedCapacityTLSContactPersistenceAndFences(t *testing.T) {
	f, client, queue, agentID, hash, _, _ := softwareEndpoint(t)
	ctx := context.Background()
	packages := []sentinelrecords.Package{{Manager: "dpkg", Name: "openssl", Architecture: "amd64", Version: "3.0.1", Status: "installed"}}
	for i := 0; i < 32; i++ {
		if _, err := queue.Enqueue(ctx, softwareRequest(hash, packages, time.Now().UTC())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := queue.Enqueue(ctx, softwareRequest(hash, packages, time.Now().UTC())); !errors.Is(err, sentinel.ErrQueueCapacity) {
		t.Fatal(err)
	}
	fim := sentinelrecords.FileIntegritySnapshot{HashAlgorithm: "sha256", PolicySHA256: strings.Repeat("a", 64), State: "complete", Files: []sentinelrecords.FIMEntry{{ID: "missing", Path: "/etc/explicit-capacity-fixture", State: "missing", ParentDevice: "1", ParentInode: "2"}}}
	fim.SourceGeneration = sentinelrecords.FileIntegrityGeneration(fim)
	if _, err := queue.Enqueue(ctx, sentinelrecords.Request{ConfigRevision: "1", ConfigSHA256: hash, ObservedAt: time.Now().UTC(), FileIntegrity: &fim}); !errors.Is(err, sentinel.ErrQueueCapacity) {
		t.Fatal(err)
	}
	stats := queue.Stats()
	head, err := queue.Peek()
	if err != nil {
		t.Fatal(err)
	}
	request := sentinel.HeartbeatRequest{ProtocolVersion: 1, ProducerID: head.Request.ProducerID, ObservedAt: time.Now().UTC(), AppliedConfigRevision: "1", AppliedConfigSHA256: hash, Queue: sentinel.QueueStats{MaxBytes: 8 << 20, MaxEvents: 32, State: "ready"}, RecordsQueue: &stats}
	if _, err = client.Heartbeat(ctx, request); err != nil {
		t.Fatal("typed contact without active collector health rejected", err)
	}
	read := func() Object {
		t.Helper()
		var row Object
		if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			var err error
			row, err = tx.sentinelGet(ctx, "sentinel_agents", agentID)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return row
	}
	before := read()
	var stored sentinel.QueueStats
	if json.Unmarshal(Marshal(before["reported_records_queue"]), &stored) != nil || stored.TypedCapacityAccounting == nil || stored.TypedCapacityAccounting.RejectedSoftwareSnapshotsLowerBound != "1" || stored.TypedCapacityAccounting.RejectedFileIntegritySnapshotsLowerBound != "1" {
		t.Fatal("typed accounting not durably projected", stored)
	}
	operator := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/sentinel/agents/"+agentID, nil, 0, true)
	if operator.Code != 200 || !strings.Contains(operator.Body.String(), "typed_capacity_accounting") {
		t.Fatal("operator cannot inspect shared accounting", operator.Code)
	}
	for name, change := range map[string]func(*sentinel.HeartbeatRequest){
		"omitted queue":      func(r *sentinel.HeartbeatRequest) { r.RecordsQueue = nil },
		"omitted accounting": func(r *sentinel.HeartbeatRequest) { r.RecordsQueue.TypedCapacityAccounting = nil },
		"regressed software": func(r *sentinel.HeartbeatRequest) {
			r.RecordsQueue.TypedCapacityAccounting.RejectedSoftwareSnapshotsLowerBound = "0"
		},
		"regressed file integrity": func(r *sentinel.HeartbeatRequest) {
			r.RecordsQueue.TypedCapacityAccounting.RejectedFileIntegritySnapshotsLowerBound = "0"
		},
		"noncanonical counter": func(r *sentinel.HeartbeatRequest) { r.RecordsQueue.TypedCapacityAccounting.UncleanRestarts = "01" },
		"wrong scope":          func(r *sentinel.HeartbeatRequest) { r.RecordsQueue.TypedCapacityAccounting.Scope = "metric_samples" },
		"future baseline": func(r *sentinel.HeartbeatRequest) {
			r.RecordsQueue.TypedCapacityAccounting.Since = time.Now().UTC().Add(time.Hour)
			r.RecordsQueue.TypedCapacityAccounting.Uncertain = true
		},
		"future rejection": func(r *sentinel.HeartbeatRequest) {
			at := time.Now().UTC().Add(time.Hour)
			r.RecordsQueue.TypedCapacityAccounting.LastRejectionAt = &at
		},
		"undisclosed epoch": func(r *sentinel.HeartbeatRequest) {
			r.RecordsQueue.TypedCapacityAccounting.Since = r.RecordsQueue.TypedCapacityAccounting.Since.Add(time.Second)
		},
		"wrong lane": func(r *sentinel.HeartbeatRequest) {
			r.Queue.TypedCapacityAccounting = r.RecordsQueue.TypedCapacityAccounting
		},
		"wrong producer":      func(r *sentinel.HeartbeatRequest) { r.ProducerID = ID() },
		"wrong configuration": func(r *sentinel.HeartbeatRequest) { r.AppliedConfigSHA256 = strings.Repeat("c", 64) },
	} {
		t.Run(name, func(t *testing.T) {
			bad := request
			q := stats
			a := *stats.TypedCapacityAccounting
			q.TypedCapacityAccounting = &a
			bad.RecordsQueue = &q
			change(&bad)
			if _, err := client.Heartbeat(ctx, bad); err == nil {
				t.Fatal("untrusted report accepted")
			}
			if string(Marshal(before)) != string(Marshal(read())) {
				t.Fatal("rejected contact mutated operational state")
			}
		})
	}
	gap := *stats.TypedCapacityAccounting
	gap.Uncertain = true
	gap.UncleanRestarts = "1"
	stats.TypedCapacityAccounting = &gap
	if _, err = client.Heartbeat(ctx, request); err != nil {
		t.Fatal(err)
	}
	noGap := gap
	noGap.Uncertain = false
	noGap.UncleanRestarts = "0"
	badStats := stats
	badStats.TypedCapacityAccounting = &noGap
	bad := request
	bad.RecordsQueue = &badStats
	if _, err = client.Heartbeat(ctx, bad); err == nil {
		t.Fatal("known gap erased")
	}
	gap.Since = time.Now().UTC()
	gap.RejectedSoftwareSnapshotsLowerBound = "0"
	gap.RejectedFileIntegritySnapshotsLowerBound = "0"
	gap.LastRejectionAt = nil
	if _, err = client.Heartbeat(ctx, request); err != nil {
		t.Fatal("explicit recovery epoch cannot resume contact", err)
	}
	// Accounting neither manufactures receipts nor changes the full original.
	receipt, err := client.SendRecord(ctx, head)
	if err != nil {
		t.Fatal(err)
	}
	if err = queue.Ack(receipt); err != nil {
		t.Fatal(err)
	}
	if queue.Stats().Events != 31 {
		t.Fatal("contact changed queue/receipt boundary")
	}
	if err = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, err := tx.sentinelGet(ctx, "sentinel_agents", agentID)
		if err != nil {
			return err
		}
		version := Num(row, "version")
		row["state"] = "revoked"
		return tx.sentinelRecord(ctx, agentID, "sentinel.revoked", "sentinel_agents", row, version)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Heartbeat(ctx, request); err == nil {
		t.Fatal("revoked authority reported queue")
	}
}
