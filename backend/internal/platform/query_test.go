package platform

import (
	"context"
	"strings"
	"testing"
)

func TestSearchCannotMatchRestrictedTimelineContents(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	incident := NewObject(f.store.Clock(), Object{"summary": "Public network incident", "site": "Tripoli DC", "timeline": []any{Object{"audience": "restricted", "body": "restricted-marker-8364"}}})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "incidents", incident, 0) }); err != nil {
		t.Fatal(err)
	}
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/incidents?q=restricted-marker-8364", nil, 0, true)
	if response.Code != 200 || strings.Contains(response.Body.String(), Str(incident, "id")) {
		t.Fatal("search matched confidential content", response.Body.String())
	}
}
func TestOccurrenceCannotMoveBetweenAssets(t *testing.T) {
	f := newFixture(t)
	occurrence := ID()
	f.apply(t, f.event(occurrence, "firing", 1))
	next := f.event(occurrence, "recovered", 2)
	next.SourceAssetID = "lab:host:2"
	receipt := f.apply(t, next)
	f.store.mu.Lock()
	stored := f.store.mem.Receipts[receipt.ID]
	f.store.mu.Unlock()
	if stored.Status != "quarantined" {
		t.Fatal("occurrence changed asset identity")
	}
}
