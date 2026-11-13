package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func retentionPath(section string) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/retention/" + section
}
func (f *fixture) retentionAdmin(t *testing.T) string {
	id := f.coverage(t)
	f.auth.mu.Lock()
	f.auth.Memberships[id][0].Role = "admin"
	f.auth.mu.Unlock()
	return id
}
func (f *fixture) retentionCreate(t *testing.T, section string, body Object) Object {
	t.Helper()
	r := f.keyed(retentionPath(section), body, 0, ID())
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func (f *fixture) retentionAct(t *testing.T, section string, row Object, action string) Object {
	t.Helper()
	hash := Str(row, "definition_hash")
	if section == "runs" {
		hash = Str(row, "manifest_hash")
	}
	if section == "holds" {
		hash = Str(row, "release_hash")
	}
	r := f.keyed(retentionPath(section)+"/"+Str(row, "id")+"/"+action, Object{"reason": "Reviewed local retention", "review_hash": hash}, Num(row, "version"), ID())
	if r.Code != 200 {
		t.Fatal(action, r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func retentionPolicyBody(owner string, at time.Time) Object {
	return Object{"name": "Local retention", "reason": "Data-owner review", "data_owner_id": owner, "effective_at": Stamp(at), "inventory_payload_days": "1", "monitoring_evidence_days": "730", "operational_evidence_days": "730", "audit_days": "1095", "backup_days": "30"}
}
func (f *fixture) retentionPolicy(t *testing.T, owner string, at time.Time) Object {
	row := f.retentionCreate(t, "policies", retentionPolicyBody(owner, at))
	restore := f.asUser(t, owner)
	row = f.retentionAct(t, "policies", row, "approve")
	restore()
	return row
}
func (f *fixture) oldRetentionInventory(t *testing.T, at time.Time) InventoryBatch {
	t.Helper()
	scope := f.inventorySource(t)
	f.store.Clock = func() time.Time { return at }
	first := inventoryFixture(scope, at, 2)[0]
	if _, err := f.store.AcceptInventory(context.Background(), CoreWorkspace, f.connector, first); err != nil {
		t.Fatal(err)
	}
	f.store.Clock = func() time.Time { return at.Add(48 * time.Hour) }
	second := inventoryFixture(scope, at.Add(48*time.Hour), 2)[0]
	if _, err := f.store.AcceptInventory(context.Background(), CoreWorkspace, f.connector, second); err != nil {
		t.Fatal(err)
	}
	return first
}
func (f *fixture) retentionRun(t *testing.T, id string) Object {
	return f.retentionCreate(t, "runs", Object{"snapshot_ids_json": string(Marshal([]string{id})), "reason": "Expired historical payload"})
}
func (f *fixture) readRetention(t *testing.T, section string) Object {
	t.Helper()
	r := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/retention?section="+section, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}
func TestRetentionPolicyIndependentOwnerAndStaleBase(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	owner := f.retentionAdmin(t)
	body := retentionPolicyBody(owner, now)
	first := f.retentionCreate(t, "policies", body)
	stale := f.retentionCreate(t, "policies", body)
	path := retentionPath("policies") + "/" + Str(first, "id") + "/approve"
	r := f.do("POST", path, Object{"reason": "self", "review_hash": Str(first, "definition_hash")}, 1, true)
	if r.Code != 403 {
		t.Fatal("self approval", r.Code)
	}
	restore := f.asUser(t, owner)
	f.retentionAct(t, "policies", first, "approve")
	r = f.do("POST", retentionPath("policies")+"/"+Str(stale, "id")+"/approve", Object{"reason": "stale", "review_hash": Str(stale, "definition_hash")}, 1, true)
	restore()
	if r.Code != 412 {
		t.Fatal("stale baseline approved", r.Code)
	}
	f.retentionPolicy(t, owner, now.Add(time.Hour))
	for _, bad := range []Object{{"inventory_payload_days": "0"}, {"audit_days": "1"}, {"backup_days": 30}, {"unknown": "x"}} {
		copy := Clone(body)
		for k, v := range bad {
			copy[k] = v
		}
		r = f.do("POST", retentionPath("policies"), copy, 0, true)
		if r.Code != 400 {
			t.Fatal("bad policy", r.Code, r.Body.String())
		}
	}
}
func TestRetentionCompactionPreservesReplayAndAtomicLedger(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	run := f.retentionRun(t, batch.SnapshotID)
	if strings.Contains(string(Marshal(run)), "Discovered switch") {
		t.Fatal("manifest contains source bodies")
	}
	restore := f.asUser(t, owner)
	run = f.retentionAct(t, "runs", run, "approve")
	run = f.retentionAct(t, "runs", run, "execute")
	restore()
	f.store.mu.Lock()
	body := Clone(f.store.mem.InventoryBatches[CoreWorkspace+":"+batch.SnapshotID][0])
	raw := Marshal(f.store.mem)
	var reopened MemoryState
	_ = json.Unmarshal(raw, &reopened)
	f.store.mem = &reopened
	f.store.mu.Unlock()
	if string(Marshal(body["items"])) != "[]" || Num(body, "original_item_count") != 2 {
		t.Fatal(body)
	}
	retry, err := f.store.AcceptInventory(context.Background(), CoreWorkspace, f.connector, batch)
	if err != nil || Str(retry, "disposition") != "duplicate" {
		t.Fatal("replay", retry, err)
	}
	changed := batch
	changed.Items = append([]InventoryItem{}, batch.Items...)
	changed.Items[0].Name = "changed"
	if _, err = f.store.AcceptInventory(context.Background(), CoreWorkspace, f.connector, changed); !errors.Is(err, ErrIdempotency) {
		t.Fatal("changed replay", err)
	}
	ledger := objectRows(f.readRetention(t, "ledger"), "items")
	if len(ledger) != 1 || Num(ledger[0], "item_count") != 2 || Str(ledger[0], "ledger_hash") != HashToken(fmt.Sprintf("1:%s:%s:%s:%s:", CoreWorkspace, Str(run, "id"), Str(run, "manifest_hash"), owner)) {
		t.Fatal(ledger)
	}
}
func TestRetentionHoldReleaseRemainsProtectiveUntilIndependentApproval(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	run := f.retentionRun(t, batch.SnapshotID)
	restore := f.asUser(t, owner)
	run = f.retentionAct(t, "runs", run, "approve")
	restore()
	hold := f.retentionCreate(t, "holds", Object{"target_kind": "inventory_snapshot", "target_id": batch.SnapshotID, "case_ref": "CASE-42", "reason": "Preserve"})
	for phase := 0; phase < 2; phase++ {
		restore = f.asUser(t, owner)
		r := f.do("POST", retentionPath("runs")+"/"+Str(run, "id")+"/execute", Object{"reason": "held"}, Num(run, "version"), true)
		restore()
		if r.Code != 412 {
			t.Fatal("held deletion", phase, r.Code)
		}
		if phase == 0 {
			hold = f.retentionAct(t, "holds", hold, "request-release")
		}
	}
	r := f.do("POST", retentionPath("holds")+"/"+Str(hold, "id")+"/release", Object{"reason": "self", "review_hash": Str(hold, "release_hash")}, Num(hold, "version"), true)
	if r.Code != 403 {
		t.Fatal("self release", r.Code)
	}
	restore = f.asUser(t, owner)
	f.retentionAct(t, "holds", hold, "release")
	f.retentionAct(t, "runs", run, "execute")
	restore()
}
func TestRetentionConcurrentRetryAndRevokedCachedAuthority(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	run := f.retentionRun(t, batch.SnapshotID)
	restore := f.asUser(t, owner)
	run = f.retentionAct(t, "runs", run, "approve")
	path := retentionPath("runs") + "/" + Str(run, "id") + "/execute"
	body := Object{"reason": "One cleanup"}
	key := ID()
	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); responses <- f.keyed(path, body, Num(run, "version"), key) }()
	}
	wg.Wait()
	close(responses)
	for r := range responses {
		if r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
	}
	if len(objectRows(f.readRetention(t, "ledger"), "items")) != 1 {
		t.Fatal("duplicate ledger")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "lead"
	f.auth.mu.Unlock()
	r := f.keyed(path, body, Num(run, "version"), key)
	restore()
	if r.Code != 403 {
		t.Fatal("revoked cache access", r.Code)
	}
}
func TestRetentionExpiredReviewAndArchiveFloor(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	now := at.Add(48 * time.Hour)
	f.retentionPolicy(t, owner, now)
	run := f.retentionRun(t, batch.SnapshotID)
	f.store.Clock = func() time.Time { return now.Add(31 * time.Minute) }
	restore := f.asUser(t, owner)
	r := f.do("POST", retentionPath("runs")+"/"+Str(run, "id")+"/approve", Object{"reason": "expired", "review_hash": Str(run, "manifest_hash")}, 1, true)
	restore()
	if r.Code != 412 {
		t.Fatal("expired", r.Code)
	}
	f.store.Clock = func() time.Time { return now }
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		tx.mem.Workspaces[CoreWorkspace]["retention_until"] = Stamp(now.Add(time.Hour))
		return nil
	})
	r = f.do("POST", retentionPath("runs"), Object{"reason": "floor", "snapshot_ids_json": string(Marshal([]string{batch.SnapshotID}))}, 0, true)
	if r.Code != 412 {
		t.Fatal("floor", r.Code)
	}
	for _, raw := range []string{"[]", "[\"bad\"]", string(Marshal([]string{batch.SnapshotID, batch.SnapshotID})), string(Marshal([]string{batch.SnapshotID})) + " {}"} {
		r = f.do("POST", retentionPath("runs"), Object{"reason": "bad", "snapshot_ids_json": raw}, 0, true)
		if r.Code != 400 {
			t.Fatal("bad cohort", r.Code, r.Body.String())
		}
	}
}
func TestRetentionBroadHoldInactiveControlAndAuditScope(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	f.retentionCreate(t, "holds", Object{"target_kind": "asset", "target_id": f.asset, "case_ref": "DEVICE-7", "reason": "Retain dependencies"})
	r := f.do("POST", retentionPath("runs"), Object{"snapshot_ids_json": string(Marshal([]string{batch.SnapshotID})), "reason": "Protected dependency"}, 0, true)
	if r.Code != 412 {
		t.Fatal("dependency hold", r.Code)
	}
	f.transitionWorkspace(t, "suspended", 1)
	f.retentionCreate(t, "holds", Object{"target_kind": "workspace", "target_id": CoreWorkspace, "case_ref": "INACTIVE-9", "reason": "Preserve inactive evidence"})
	r = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/assets", Object{"name": "paused"}, 0, true)
	if r.Code == 201 {
		t.Fatal("paused operations opened")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	restore := f.asUser(t, owner)
	r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/retention", nil, 0, true)
	restore()
	if r.Code != 403 {
		t.Fatal("site admin read", r.Code)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[owner][0].Role = "auditor"
	f.auth.Memberships[owner][0].Sites = nil
	f.auth.mu.Unlock()
	restore = f.asUser(t, owner)
	f.readRetention(t, "holds")
	r = f.do("POST", retentionPath("holds"), Object{"target_kind": "workspace", "target_id": CoreWorkspace, "case_ref": "A", "reason": "Auditor"}, 0, true)
	restore()
	if r.Code != 403 {
		t.Fatal("auditor wrote", r.Code)
	}
}

func TestRetentionFailedTransactionRollsBackBodiesRunAndLedger(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	run := f.retentionRun(t, batch.SnapshotID)
	restore := f.asUser(t, owner)
	run = f.retentionAct(t, "runs", run, "approve")
	restore()
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		row, err := tx.retentionGet(context.Background(), "retention_runs", Str(run, "id"))
		if err != nil {
			return err
		}
		_, err = tx.executeRetentionRun(context.Background(), Principal{ID: owner}, row, "Rollback verification")
		if err != nil {
			return err
		}
		return ErrConflict
	})
	if err != ErrConflict {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	b := Clone(f.store.mem.InventoryBatches[CoreWorkspace+":"+batch.SnapshotID][0])
	r := Clone(f.store.mem.Rows[CoreWorkspace]["retention_runs"][Str(run, "id")])
	n := len(f.store.mem.Rows[CoreWorkspace]["deletion_ledger"])
	f.store.mu.Unlock()
	if Str(b, "compacted_at") != "" || string(Marshal(b["items"])) == "[]" || Str(r, "state") != "approved" || n != 0 {
		t.Fatal("destructive partial commit", b, r, n)
	}
	restore = f.asUser(t, owner)
	f.retentionAct(t, "runs", run, "execute")
	restore()
}
func TestRetentionReferencedCohortChangesAndSequencePaging(t *testing.T) {
	f := newFixture(t)
	owner := f.retentionAdmin(t)
	at := time.Now().Add(-48 * time.Hour)
	batch := f.oldRetentionInventory(t, at)
	f.retentionPolicy(t, owner, at.Add(48*time.Hour))
	run := f.retentionRun(t, batch.SnapshotID)
	restore := f.asUser(t, owner)
	run = f.retentionAct(t, "runs", run, "approve")
	restore()
	ctx := context.Background()
	_ = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset, _ := tx.Get(ctx, "assets", f.asset)
		asset["inventory_snapshot_id"] = batch.SnapshotID
		return tx.Put(ctx, "assets", asset, Num(asset, "version"))
	})
	restore = f.asUser(t, owner)
	r := f.do("POST", retentionPath("runs")+"/"+Str(run, "id")+"/execute", Object{"reason": "Reference changed"}, Num(run, "version"), true)
	restore()
	if r.Code != 412 {
		t.Fatal("new live reference ignored", r.Code)
	}
	first := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/retention?section=history&limit=2", nil, 0, true)
	page := decodeObject(t, first)
	entries := objectRows(page, "items")
	if len(entries) != 2 || Str(page, "next_cursor") == "" {
		t.Fatal(page)
	}
	second := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/retention?section=history&limit=2&cursor="+Str(page, "next_cursor"), nil, 0, true)
	next := objectRows(decodeObject(t, second), "items")
	if len(next) == 0 || Num(next[0], "sequence") >= Num(entries[1], "sequence") {
		t.Fatal("history cursor repeats/skips order", entries, next)
	}
	f.auth.mu.Lock()
	f.auth.Users[owner] = User{ID: owner, Active: false}
	f.auth.mu.Unlock()
	restore = f.asUser(t, owner)
	r = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/retention?section=history", nil, 0, true)
	restore()
	if r.Code != 401 && r.Code != 404 {
		t.Fatal("inactive user retained controls", r.Code)
	}
}
