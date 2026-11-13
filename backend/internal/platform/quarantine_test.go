package platform

import (
	"context"
	"testing"
	"time"
)

func TestQuarantineReplayRequiresMappingAndDeduplicatesJobs(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	event := f.event("quarantine-replay", "firing", 1)
	event.SourceAssetID = "source:host:999"
	receipt := f.apply(t, event)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/quarantine/" + receipt.ID + "/replay"
	if response := f.keyed(path, Object{"reason": "mapping review"}, 0, "replay-once"); response.Code != 404 {
		t.Fatal("unknown mapping replayed", response.Body.String())
	}
	asset := NewObject(event.OccurredAt, Object{"name": "Mapped host", "connector_id": f.connector, "source_id": event.SourceAssetID, "site": "Tripoli DC", "state": "unknown"})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "assets", asset, 0) }); err != nil {
		t.Fatal(err)
	}
	first := f.keyed(path, Object{"reason": "mapping corrected"}, 0, "replay-once")
	second := f.keyed(path, Object{"reason": "mapping corrected"}, 0, "replay-once")
	if first.Code != 202 || second.Code != 202 || first.Body.String() != second.Body.String() {
		t.Fatal(first.Body.String(), second.Body.String())
	}
	job, err := f.store.Claim(ctx, CoreWorkspace, "replay-worker", 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.store.Process(ctx, job); err != nil {
		t.Fatal(err)
	}
	if err = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		_, err := tx.Find(ctx, "alerts", Object{"occurrence_id": "quarantine-replay"})
		return err
	}); err != nil {
		t.Fatal("replayed event failed", err)
	}
}
