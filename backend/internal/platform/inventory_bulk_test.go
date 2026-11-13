package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func (f *fixture) reviewBatch(t *testing.T, count int) []InventoryReviewItem {
	t.Helper()
	scope := f.inventorySource(t)
	batch := inventoryFixture(scope, f.store.Clock(), count)
	for _, page := range batch {
		if _, err := f.store.AcceptInventory(context.Background(), CoreWorkspace, f.connector, page); err != nil {
			t.Fatal(err)
		}
	}
	items := []InventoryReviewItem{}
	for _, page := range batch {
		for _, source := range page.Items {
			candidate := f.inventoryCandidate(t, source.SourceAssetID)
			items = append(items, InventoryReviewItem{Str(candidate, "id"), Num(candidate, "version"), source.Name, source.IP, source.Type, "Reviewed local operations", "WAN"})
		}
	}
	return items
}
func (f *fixture) postReviewBatch(items any, reason, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/v1/workspaces/"+CoreWorkspace+"/inventory_candidates/bulk-import", bytes.NewReader(Marshal(Object{"items": items, "reason": reason})))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://noc.test")
	r.Header.Set("X-CSRF-Token", f.user.CSRF)
	r.Header.Set("Idempotency-Key", key)
	r.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}

func TestInventoryBatchConcurrentRetryCreatesOneAtomicImport(t *testing.T) {
	f := newFixture(t)
	items := f.reviewBatch(t, 3)
	key := "review-batch-lost-response"
	var wg sync.WaitGroup
	results := make(chan Object, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			response := f.postReviewBatch(items, "Reviewed device identity and ownership", key)
			if response.Code != 200 {
				t.Error(response.Code, response.Body.String())
				return
			}
			var result Object
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Error(err)
				return
			}
			results <- result
		}()
	}
	wg.Wait()
	close(results)
	var original string
	for result := range results {
		if Num(result, "imported") != 3 {
			t.Fatal(result)
		}
		encoded := string(Marshal(result))
		if original != "" && encoded != original {
			t.Fatal("same batch did not replay original bindings")
		}
		original = encoded
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, item := range items {
			candidate, err := tx.Get(context.Background(), "inventory_candidates", item.CandidateID)
			if err != nil {
				return err
			}
			asset, err := tx.Get(context.Background(), "assets", Str(candidate, "asset_id"))
			if err != nil {
				return err
			}
			if Num(candidate, "version") != item.Version+1 || Str(asset, "state") != "unknown" || len(monitoringProfile(asset, "monitoring_profile")) != 0 || Str(asset, "owner") != item.Owner {
				t.Fatal("import altered device evidence or repeated mutation", candidate, asset)
			}
		}
		batches := 0
		for _, entry := range tx.mem.Audit[CoreWorkspace] {
			if Str(entry, "action") == "inventory.batch_imported" {
				batches++
			}
		}
		if batches != 1 {
			t.Fatal("duplicate batch audit", batches)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	changed := append([]InventoryReviewItem{}, items...)
	changed[0].Name = "Changed after submission"
	if response := f.postReviewBatch(changed, "Reviewed device identity and ownership", key); response.Code != 409 {
		t.Fatal("batch key accepted changed content", response.Code, response.Body.String())
	}
}

func TestInventoryBatchStaleMemberRollsBackEarlierAssetAuditAndRetryState(t *testing.T) {
	f := newFixture(t)
	items := f.reviewBatch(t, 2)
	items[1].Version++
	f.store.mu.Lock()
	before := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	response := f.postReviewBatch(items, "Reviewed atomic failure proof", "rollback-batch")
	if response.Code != 412 {
		t.Fatal(response.Code, response.Body.String())
	}
	f.store.mu.Lock()
	after := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	if before != after {
		t.Fatal("failed batch committed partial asset/audit/cursor/cache state")
	}
	items[1].Version--
	if response := f.postReviewBatch(items, "Reviewed atomic failure proof", "rollback-batch"); response.Code != 200 {
		t.Fatal("rolled-back batch retained a cache conflict", response.Code, response.Body.String())
	}
}

func TestInventoryBatchReplayRequiresCurrentRoleSiteSourceAndWorkspace(t *testing.T) {
	f := newFixture(t)
	items := f.reviewBatch(t, 1)
	post := func() *httptest.ResponseRecorder {
		return f.postReviewBatch(items, "Reviewed authority proof", "authority-batch")
	}
	if response := post(); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.mu.Unlock()
	if response := post(); response.Code != 403 {
		t.Fatal("revoked role replayed batch", response.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "admin"
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi edge"}
	f.auth.mu.Unlock()
	if response := post(); response.Code != 404 || strings.Contains(response.Body.String(), items[0].CandidateID) {
		t.Fatal("revoked site replayed batch IDs", response.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = nil
	f.auth.mu.Unlock()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		connector, err := tx.Get(context.Background(), "connectors", f.connector)
		if err != nil {
			return err
		}
		connector["state"] = "disabled"
		return tx.Put(context.Background(), "connectors", connector, Num(connector, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	if response := post(); response.Code != 404 {
		t.Fatal("disabled source replayed batch", response.Code)
	}
	f.transitionWorkspace(t, "suspended", 1)
	if response := post(); response.Code != 404 && response.Code != 503 {
		t.Fatal("paused workspace replayed batch", response.Code)
	}
}

func TestInventoryBatchValidationAndFiftyDeviceBoundary(t *testing.T) {
	f := newFixture(t)
	items := f.reviewBatch(t, 51)
	for _, test := range []struct {
		items       any
		reason, key string
	}{
		{items, "Reviewed bounds", "oversized"},
		{[]InventoryReviewItem{}, "Reviewed bounds", "empty"},
		{items[:1], "Reviewed bounds", ""},
		{items[:1], "", "no-reason"},
		{[]InventoryReviewItem{items[0], items[0]}, "Reviewed bounds", "duplicate"},
		{[]Object{{"candidate_id": items[0].CandidateID, "version": items[0].Version, "name": "Reviewed", "owner": "NOC", "type": "Switch", "credential": "excluded"}}, "Reviewed bounds", "unknown-field"},
	} {
		response := f.postReviewBatch(test.items, test.reason, test.key)
		if response.Code != 400 {
			t.Fatal("invalid batch accepted", response.Code, response.Body.String())
		}
	}
	invalid := items[0]
	for _, change := range []func(){
		func() { invalid.Version = 0 },
		func() { invalid = items[0]; invalid.Name = "bad\x00name" },
		func() { invalid = items[0]; invalid.IP = "not-an-address" },
	} {
		change()
		if response := f.postReviewBatch([]InventoryReviewItem{invalid}, "Reviewed validation", "invalid"); response.Code != 400 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	if response := f.postReviewBatch(items[:50], "Reviewed first fifty devices", "fifty-devices"); response.Code != 200 || Num(decodeObject(t, response), "imported") != 50 {
		t.Fatal("valid fifty-device boundary failed", response.Code, response.Body.String())
	}
}
