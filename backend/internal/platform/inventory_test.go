package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func (f *fixture) inventorySource(t *testing.T) string {
	t.Helper()
	scope := HashToken("approved-group-set")
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		o["inventory_scope_hash"] = scope
		return tx.Put(context.Background(), "connectors", o, Num(o, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	return scope
}
func inventoryFixture(scope string, at time.Time, count int) []InventoryBatch {
	items := []InventoryItem{}
	for i := 0; i < count; i++ {
		items = append(items, InventoryItem{SourceAssetID: fmt.Sprintf("source:host:%d", i+1000), Name: fmt.Sprintf("Discovered switch %d", i), IP: "10.7.0.1", Type: "Switch", Manufacturer: "Fixture", Model: "Local", SourceStatus: "present"})
	}
	id := ID()
	batches := []InventoryBatch{}
	for index := 0; index < inventoryBatchCount(count); index++ {
		end := (index + 1) * 100
		if end > count {
			end = count
		}
		batches = append(batches, InventoryBatch{SchemaVersion: 1, SnapshotID: id, ScopeHash: scope, ObservedAt: at, ExpectedCount: count, BatchIndex: index, Items: items[index*100 : end]})
	}
	return batches
}
func (f *fixture) inventoryCandidate(t *testing.T, source string) Object {
	t.Helper()
	var row Object
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		row, err = tx.Find(context.Background(), "inventory_candidates", Object{"connector_id": f.connector, "source_id": source})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return row
}
func TestInventorySnapshotPublishesOnlyCompleteManifestAndSurvivesRestart(t *testing.T) {
	f := newFixture(t)
	scope := f.inventorySource(t)
	ctx := context.Background()
	at := f.store.Clock()
	batch := inventoryFixture(scope, at, 101)
	r, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, batch[1])
	if err != nil || Str(r, "disposition") != "staged" {
		t.Fatal(r, err)
	}
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, _ := tx.All(ctx, "inventory_candidates")
		if len(rows) != 0 {
			t.Fatal("partial inventory published")
		}
		return nil
	})
	// Serialize/reopen the persistent memory harness just as a repository restart.
	f.store.mu.Lock()
	raw := Marshal(f.store.mem)
	var reopened MemoryState
	_ = json.Unmarshal(raw, &reopened)
	f.store.mem = &reopened
	f.store.mu.Unlock()
	r, err = f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, batch[0])
	if err != nil || Str(r, "disposition") != "accepted" {
		t.Fatal(r, err)
	}
	row := f.inventoryCandidate(t, batch[0].Items[0].SourceAssetID)
	if Str(row, "state") != "awaiting_review" || Str(row, "site") != "Tripoli DC" {
		t.Fatal(row)
	}
	retry, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, batch[1])
	if err != nil || Str(retry, "disposition") != "duplicate" {
		t.Fatal(retry, err)
	}
	after := f.inventoryCandidate(t, batch[0].Items[0].SourceAssetID)
	if Num(after, "version") != Num(row, "version") {
		t.Fatal("duplicate publication changed evidence")
	}
	changed := batch[1]
	changed.Items = append([]InventoryItem{}, changed.Items...)
	changed.Items[0].Name = "changed"
	if _, err = f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, changed); !errors.Is(err, ErrIdempotency) {
		t.Fatal("changed batch accepted", err)
	}
}
func TestReviewedInventoryImportPreservesConfiguredFieldsAndAbsence(t *testing.T) {
	f := newFixture(t)
	scope := f.inventorySource(t)
	ctx := context.Background()
	at := f.store.Clock()
	batch := inventoryFixture(scope, at, 1)[0]
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, batch); err != nil {
		t.Fatal(err)
	}
	row := f.inventoryCandidate(t, batch.Items[0].SourceAssetID)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/inventory_candidates/" + Str(row, "id") + "/import-inventory"
	body := Object{"name": "Operator-owned name", "ip": "10.9.0.1", "type": "Router", "owner": "NOC engineering", "service": "WAN", "reason": "Reviewed source identity and ownership"}
	req := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://noc.test")
		r.Header.Set("X-CSRF-Token", f.user.CSRF)
		r.Header.Set("If-Match", fmt.Sprint(Num(row, "version")))
		r.Header.Set("Idempotency-Key", "inventory-import-retry")
		r.AddCookie(f.cookie)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}
	response := req()
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	var imported Object
	_ = json.Unmarshal(response.Body.Bytes(), &imported)
	assetID := Str(imported, "asset_id")
	if assetID == "" {
		t.Fatal("asset not imported")
	}
	if r := req(); r.Code != 200 || !strings.Contains(r.Body.String(), assetID) {
		t.Fatal("import retry lost binding", r.Body.String())
	}
	// New source fields become drift; operator metadata remains authoritative.
	next := inventoryFixture(scope, at.Add(time.Second), 1)[0]
	next.Items[0].Name = "Upstream rename"
	next.Items[0].IP = "10.7.0.2"
	next.Items[0].SourceStatus = "disabled"
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, next); err != nil {
		t.Fatal(err)
	}
	updated := f.inventoryCandidate(t, batch.Items[0].SourceAssetID)
	if Str(updated, "state") != "imported" || Str(updated, "source_status") != "disabled" || len(updated["drift_fields"].([]any)) != 3 {
		t.Fatal(updated)
	}
	empty := inventoryFixture(scope, at.Add(2*time.Second), 0)[0]
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, empty); err != nil {
		t.Fatal(err)
	}
	absent := f.inventoryCandidate(t, batch.Items[0].SourceAssetID)
	if Str(absent, "source_status") != "absent" || Str(absent, "asset_id") != assetID {
		t.Fatal("absence removed configured binding", absent)
	}
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, err := tx.Get(ctx, "assets", assetID)
		if err != nil {
			return err
		}
		if Str(asset, "name") != "Operator-owned name" || Str(asset, "ip") != "10.9.0.1" || Str(asset, "state") != "unknown" || Str(asset, "owner") != "NOC engineering" {
			t.Fatal("source overwrote configuration/health", asset)
		}
		return nil
	})
}
func TestInventoryScopeStaleAndCrossSiteBindingsDoNotLeak(t *testing.T) {
	f := newFixture(t)
	scope := f.inventorySource(t)
	ctx := context.Background()
	at := f.store.Clock()
	batch := inventoryFixture(scope, at, 1)[0]
	foreign := NewObject(at, Object{"connector_id": f.connector, "source_id": batch.Items[0].SourceAssetID, "site": "Benghazi edge", "name": "foreign-configured-name-9021", "ip": "10.8.0.1", "type": "Router"})
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "assets", foreign, 0) }); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, batch); err != nil {
		t.Fatal(err)
	}
	row := f.inventoryCandidate(t, batch.Items[0].SourceAssetID)
	if Str(row, "binding_status") != "site_conflict" || Str(row, "asset_id") != "" || strings.Contains(string(Marshal(row)), "foreign-configured-name") {
		t.Fatal("cross-site binding leaked", row)
	}
	old := inventoryFixture(scope, at.Add(-time.Second), 0)[0]
	r, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, old)
	if err != nil || Str(r, "disposition") != "stale" {
		t.Fatal(r, err)
	}
	if Str(f.inventoryCandidate(t, batch.Items[0].SourceAssetID), "source_status") != "present" {
		t.Fatal("old snapshot changed lifecycle")
	}
	unapproved := inventoryFixture(HashToken("unapproved"), at, 1)[0]
	if _, err = f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, unapproved); err != ErrNotFound {
		t.Fatal("unapproved scope accepted", err)
	}
	second := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[second][0].Sites = []string{"Benghazi edge"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, second)
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/inventory_candidates", nil, 0, true)
	if response.Code != 200 || strings.Contains(response.Body.String(), batch.Items[0].SourceAssetID) {
		t.Fatal("discovery scope leak", response.Body.String())
	}
	response = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/inventory", nil, 0, true)
	restore()
	if response.Code != 404 {
		t.Fatal("snapshot scope leak", response.Body.String())
	}
}
func TestInventoryPendingBudgetAbandonAndInvalidManifestRollback(t *testing.T) {
	f := newFixture(t)
	scope := f.inventorySource(t)
	ctx := context.Background()
	at := f.store.Clock()
	batches := []InventoryBatch{}
	for i := 0; i < 3; i++ {
		batch := inventoryFixture(scope, at, 101)[0]
		if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, batch); err != nil {
			t.Fatal(err)
		}
		batches = append(batches, batch)
	}
	extra := inventoryFixture(scope, at, 101)[0]
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, extra); !errors.Is(err, errInventoryBudget) {
		t.Fatal("unfinished snapshot budget bypass", err)
	}
	var connection Object
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { connection, _ = tx.Get(ctx, "connectors", f.connector); return nil })
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/abandon-inventory", Object{"snapshot_id": batches[0].SnapshotID, "reason": "Damaged upstream collection; retain staging evidence"}, Num(connection, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, extra); err != nil {
		t.Fatal("abandonment did not release capacity", err)
	}
	remaining := batches[1]
	remaining.BatchIndex = 1
	remaining.Items = []InventoryItem{remaining.Items[0]}
	if _, err := f.store.AcceptInventory(ctx, CoreWorkspace, f.connector, remaining); err == nil {
		t.Fatal("duplicate source identity across batches published")
	}
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		rows, _ := tx.All(ctx, "inventory_candidates")
		if len(rows) != 0 {
			t.Fatal("failed manifest partially published")
		}
		return nil
	})
}
func TestInventoryIngressAuthenticationHeadersAndReviewRoles(t *testing.T) {
	f := newFixture(t)
	for _, raw := range []string{`{"schema_version":1,"snapshot_id":"10000000-0000-4000-8000-000000000001","scope_hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","observed_at":"2026-11-03T12:00:00Z","batch_index":0,"items":[]}`, `{"schema_version":1,"snapshot_id":"10000000-0000-4000-8000-000000000001","scope_hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","observed_at":"2026-11-03T12:00:00Z","expected_count":0,"batch_index":0,"items":[],"url":"http://device"}`} {
		var b InventoryBatch
		if json.Unmarshal([]byte(raw), &b) == nil {
			t.Fatal("ambiguous inventory manifest accepted")
		}
	}
	scope := f.inventorySource(t)
	batch := inventoryFixture(scope, f.store.Clock(), 1)[0]
	token := strings.Repeat("inventory-test-token", 3)
	f.s.mu.Lock()
	f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(token)}
	f.s.mu.Unlock()
	send := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/inventory", bytes.NewReader(Marshal(batch)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		return w
	}
	if r := send("wrong"); r.Code != 401 {
		t.Fatal("inventory credential bypass")
	}
	if r := send(token); r.Code != 202 {
		t.Fatal(r.Body.String())
	}
	row := f.inventoryCandidate(t, batch.Items[0].SourceAssetID)
	second := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[second][0].Role = "operator"
	f.auth.mu.Unlock()
	restore := f.asUser(t, second)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/inventory_candidates/" + Str(row, "id") + "/ignore-inventory"
	r := f.do("POST", path, Object{"reason": "review"}, Num(row, "version"), true)
	restore()
	if r.Code != 403 {
		t.Fatal("operator changed discovery review", r.Body.String())
	}
	f.transitionWorkspace(t, "suspended", 1)
	if _, err := f.store.AcceptInventory(context.Background(), CoreWorkspace, f.connector, batch); err != ErrWorkspaceInactive {
		t.Fatal("snapshot bypassed workspace suspension", err)
	}
}
