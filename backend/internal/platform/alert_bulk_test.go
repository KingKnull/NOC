package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func triageItems(rows ...Object) []AlertTriageItem {
	items := []AlertTriageItem{}
	for _, row := range rows {
		items = append(items, AlertTriageItem{Str(row, "id"), Num(row, "version")})
	}
	return items
}
func triageBody(operation string, items []AlertTriageItem, owner string) Object {
	body := Object{"operation": operation, "items": items, "reason": "Shift operator reviewed this explicit alert selection"}
	if owner != "" {
		body["owner_id"] = owner
	}
	return body
}
func triageResults(t *testing.T, result Object) []Object {
	t.Helper()
	var items []Object
	if err := json.Unmarshal(Marshal(result["items"]), &items); err != nil {
		t.Fatal(err)
	}
	return items
}

const triagePath = "/api/v1/workspaces/" + CoreWorkspace + "/alerts/bulk-triage"

func TestAlertBatchMixedOutcomesPreserveOwnerDeadlineAndFrozenRetry(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	first, stale, recovered, hidden := responseAlert(t, f), responseAlert(t, f), responseAlert(t, f), responseAlert(t, f)
	var page Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		first["owner_id"], first["owner"] = secondary, "Secondary Operator"
		if err := tx.Put(context.Background(), "alerts", first, Num(first, "version")); err != nil {
			return err
		}
		recovered["state"] = "recovered"
		if err := tx.Put(context.Background(), "alerts", recovered, Num(recovered, "version")); err != nil {
			return err
		}
		hidden["site"] = "Hidden site"
		if err := tx.Put(context.Background(), "alerts", hidden, Num(hidden, "version")); err != nil {
			return err
		}
		page = notificationIntent(tx.now, first)
		return tx.Put(context.Background(), "notifications", page, 0)
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	items := triageItems(first, stale, recovered, hidden)
	items[1].Version++
	items = append(items, AlertTriageItem{ID(), 1})
	body := triageBody("acknowledge", items, "")
	response := f.keyed(triagePath, body, 0, "mixed-outcomes")
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	result := decodeObject(t, response)
	if Num(result, "applied") != 1 || Num(result, "conflicts") != 2 || Num(result, "unavailable") != 2 {
		t.Fatal(result)
	}
	outcomes := triageResults(t, result)
	if Str(outcomes[0], "owner_id") != secondary || outcomes[0]["acknowledged"] != true {
		t.Fatal("eligible owner was replaced", outcomes[0])
	}
	if len(outcomes[3]) != 4 || Str(outcomes[3], "status") != "unavailable" {
		t.Fatal("hidden metadata exported", outcomes[3])
	}
	notice := readPage(t, f, Str(page, "id"))
	if Str(notice, "ack_state") != "acknowledged" || Str(notice, "ack_deadline_at") != Str(page, "ack_deadline_at") || Str(notice, "delivery_state") != Str(page, "delivery_state") {
		t.Fatal("paging evidence changed", notice)
	}
	retry := f.keyed(triagePath, body, 0, "mixed-outcomes")
	if retry.Code != 200 {
		t.Fatal(retry.Body.String())
	}
	replay := decodeObject(t, retry)
	if replay["replayed"] != true || Str(replay, "batch_id") != Str(result, "batch_id") || string(Marshal(replay["items"])) != string(Marshal(result["items"])) {
		t.Fatal("retry changed frozen outcomes", replay)
	}
	body["reason"] = "Changed review"
	if changed := f.keyed(triagePath, body, 0, "mixed-outcomes"); changed.Code != 409 {
		t.Fatal("identity reused with changed content", changed.Code)
	}
}

func TestAlertBatchAssignmentChecksPerSiteEligibilityAndKeepsEngagementSeparate(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	a, b := responseAlert(t, f), responseAlert(t, f)
	f.auth.mu.Lock()
	f.auth.Memberships[secondary][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	var page Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		b["site"] = "Benghazi"
		if err := tx.Put(context.Background(), "alerts", b, Num(b, "version")); err != nil {
			return err
		}
		page = notificationIntent(tx.now, a)
		return tx.Put(context.Background(), "notifications", page, 0)
	}); err != nil {
		t.Fatal(err)
	}
	body := triageBody("assign-owner", triageItems(a, b), secondary)
	response := f.keyed(triagePath, body, 0, "per-site-owner")
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	result := decodeObject(t, response)
	if Num(result, "applied") != 1 || Num(result, "unavailable") != 1 {
		t.Fatal(result)
	}
	notice := readPage(t, f, Str(page, "id"))
	if Str(notice, "ack_state") == "acknowledged" || Str(notice, "ack_deadline_at") != Str(page, "ack_deadline_at") {
		t.Fatal("assignment fabricated engagement", notice)
	}
	outcome := triageResults(t, result)[0]
	if outcome["acknowledged"] == true || Str(outcome, "owner_id") != secondary {
		t.Fatal(outcome)
	}
	f.auth.mu.Lock()
	f.auth.Users[secondary] = User{ID: secondary, Active: false}
	f.auth.mu.Unlock()
	replay := f.keyed(triagePath, body, 0, "per-site-owner")
	if replay.Code != 200 || Num(decodeObject(t, replay), "applied") != 0 {
		t.Fatal("revoked target retained cached assignment controls", replay.Body.String())
	}
}

func TestAlertBatchOperatorHandoffCannotAssignUnownedForeignResponse(t *testing.T) {
	f := newFixture(t)
	secondary := f.coverage(t)
	a, b := responseAlert(t, f), responseAlert(t, f)
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "operator"
	f.auth.mu.Unlock()
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		a["owner_id"], a["owner"] = f.user.ID, f.user.Name
		return tx.Put(context.Background(), "alerts", a, Num(a, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	body := triageBody("assign-owner", triageItems(a, b), secondary)
	response := f.keyed(triagePath, body, 0, "my-handoff")
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	original := decodeObject(t, response)
	if Num(original, "applied") != 1 || Num(original, "unavailable") != 1 {
		t.Fatal("operator assigned unowned foreign response", original)
	}
	replay := f.keyed(triagePath, body, 0, "my-handoff")
	if replay.Code != 200 || Num(decodeObject(t, replay), "applied") != 1 {
		t.Fatal("owner handoff could not be retried", replay.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Role = "viewer"
	f.auth.mu.Unlock()
	if denied := f.keyed(triagePath, body, 0, "my-handoff"); denied.Code != 403 {
		t.Fatal("revoked actor replayed batch", denied.Code)
	}
}

func TestAlertBatchReplayRedactsMovedRecordsAndCannotExecuteInPausedWorkspace(t *testing.T) {
	f := newFixture(t)
	a := responseAlert(t, f)
	body := triageBody("acknowledge", triageItems(a), "")
	if r := f.keyed(triagePath, body, 0, "moved-record"); r.Code != 200 {
		t.Fatal(r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
	f.auth.mu.Unlock()
	r := f.keyed(triagePath, body, 0, "moved-record")
	result := decodeObject(t, r)
	if r.Code != 200 || Num(result, "applied") != 0 || Num(result, "unavailable") != 1 || strings.Contains(r.Body.String(), "owner_id") {
		t.Fatal("cached response escaped new site scope", r.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { tx.mem.Workspaces[CoreWorkspace]["state"] = "suspended"; return nil }); err != nil {
		t.Fatal(err)
	}
	r = f.keyed(triagePath, body, 0, "moved-record")
	if r.Code != 404 && r.Code != 503 {
		t.Fatal("paused workspace replayed a mutation", r.Code)
	}
}

func TestAlertBatchConcurrentRetriesProduceOneCommitAndBatchAudit(t *testing.T) {
	f := newFixture(t)
	a, b := responseAlert(t, f), responseAlert(t, f)
	body := triageBody("acknowledge", triageItems(a, b), "")
	var wg sync.WaitGroup
	results := make(chan Object, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.keyed(triagePath, body, 0, "concurrent-triage")
			if r.Code != 200 {
				t.Error(r.Code, r.Body.String())
				return
			}
			var result Object
			if err := json.Unmarshal(r.Body.Bytes(), &result); err != nil {
				t.Error(err)
				return
			}
			results <- result
		}()
	}
	wg.Wait()
	close(results)
	identity := ""
	for result := range results {
		if Num(result, "applied") != 2 {
			t.Fatal(result)
		}
		if identity != "" && identity != Str(result, "batch_id") {
			t.Fatal("retry produced another batch")
		}
		identity = Str(result, "batch_id")
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, row := range []Object{a, b} {
			current, err := tx.Get(context.Background(), "alerts", Str(row, "id"))
			if err != nil {
				return err
			}
			if Num(current, "version") != 2 {
				t.Fatal("duplicate acknowledgement", current)
			}
		}
		count := 0
		for _, entry := range tx.mem.Audit[CoreWorkspace] {
			if Str(entry, "action") == "alerts.batch_triage" {
				count++
			}
		}
		if count != 1 {
			t.Fatal("duplicate batch audit", count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAlertBatchRejectsInvalidEnvelopeAndRequiresCSRF(t *testing.T) {
	f := newFixture(t)
	a := responseAlert(t, f)
	items := triageItems(a)
	large := []AlertTriageItem{}
	for i := 0; i < 51; i++ {
		large = append(large, AlertTriageItem{ID(), 1})
	}
	for _, body := range []Object{
		triageBody("acknowledge", nil, ""), triageBody("acknowledge", large, ""), triageBody("acknowledge", append(items, items...), ""), triageBody("acknowledge", []AlertTriageItem{{a["id"].(string), 0}}, ""), triageBody("delete", items, ""), triageBody("assign-owner", items, ""), triageBody("acknowledge", items, f.user.ID), {"operation": "acknowledge", "items": items, "reason": ""}, {"operation": "acknowledge", "items": items, "reason": "review", "unexpected": "field"},
	} {
		if r := f.keyed(triagePath, body, 0, "invalid-batch"); r.Code != 400 {
			t.Fatal("invalid selection accepted", body, r.Code, r.Body.String())
		}
	}
	if r := f.keyed(triagePath, triageBody("acknowledge", items, ""), 0, ""); r.Code != 400 {
		t.Fatal("batch missing stable retry identity", r.Code)
	}
	if r := f.do("POST", triagePath, triageBody("acknowledge", items, ""), 0, false); r.Code != 401 {
		t.Fatal("unauthenticated batch", r.Code)
	}
	request := httptest.NewRequest("POST", triagePath, bytes.NewReader(Marshal(triageBody("acknowledge", items, ""))))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://noc.test")
	request.AddCookie(f.cookie)
	response := httptest.NewRecorder()
	f.s.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal("session without CSRF submitted batch", response.Code)
	}
}

func TestAlertBatchUsesAlertSiteScopeAndKeepsForeignPageEvidence(t *testing.T) {
	f := newFixture(t)
	a, forged := responseAlert(t, f), responseAlert(t, f)
	var page Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		forged["site"], forged["record_type"] = "", "service"
		if err := tx.Put(context.Background(), "alerts", forged, Num(forged, "version")); err != nil {
			return err
		}
		page = notificationIntent(tx.now, a)
		page["site"] = "Hidden site"
		return tx.Put(context.Background(), "notifications", page, 0)
	}); err != nil {
		t.Fatal(err)
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID][0].Sites = []string{"Tripoli DC"}
	f.auth.mu.Unlock()
	response := f.keyed(triagePath, triageBody("acknowledge", triageItems(a, forged), ""), 0, "table-scope")
	result := decodeObject(t, response)
	if response.Code != 200 || Num(result, "applied") != 1 || Num(result, "unavailable") != 1 {
		t.Fatal("alert acquired catalogue privileges", result)
	}
	if notice := readPage(t, f, Str(page, "id")); Str(notice, "ack_state") == "acknowledged" {
		t.Fatal("operator touched foreign-site paging evidence", notice)
	}
}

func TestAlertBatchSavepointRestoresItemWritesAndOuterRollback(t *testing.T) {
	f := newFixture(t)
	a := responseAlert(t, f)
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		before := string(Marshal(tx.mem))
		err := tx.triageSavepoint(context.Background(), func() error {
			row, err := tx.Get(context.Background(), "alerts", Str(a, "id"))
			if err != nil {
				return err
			}
			if err = tx.acknowledgeResponseAlert(context.Background(), row, f.user); err != nil {
				return err
			}
			if err = tx.Put(context.Background(), "alerts", row, Num(row, "version")); err != nil {
				return err
			}
			if err = tx.Audit(context.Background(), f.user.Name, "rollback-item", Str(row, "id"), Object{}); err != nil {
				return err
			}
			return ErrConflict
		})
		if err != ErrConflict || before != string(Marshal(tx.mem)) {
			t.Fatal("rejected item left writes behind")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	before := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	fail := errors.New("simulated unavailable audit store")
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		return tx.triageSavepoint(context.Background(), func() error {
			row, e := tx.Get(context.Background(), "alerts", Str(a, "id"))
			if e != nil {
				return e
			}
			if e = tx.acknowledgeResponseAlert(context.Background(), row, f.user); e != nil {
				return e
			}
			if e = tx.Put(context.Background(), "alerts", row, Num(row, "version")); e != nil {
				return e
			}
			return fail
		})
	})
	if err != fail {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	after := string(Marshal(f.store.mem))
	f.store.mu.Unlock()
	if before != after {
		t.Fatal("dependency failure committed partial batch state")
	}
}
