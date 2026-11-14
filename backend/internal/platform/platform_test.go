package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type fixture struct {
	s                *Server
	store            *Store
	auth             *Auth
	user             Principal
	cookie           *http.Cookie
	asset, connector string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	store := NewMemory()
	auth := NewAuth(store)
	cfg := Config{Dev: true, Seed: true, AuthMode: "local", PublicURL: "http://noc.test", BootstrapUsername: "operator@local", BootstrapPassword: "unit-test-credentials-only"}
	if err := Bootstrap(context.Background(), cfg, store, auth); err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(context.Background(), cfg, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	if err = Seed(context.Background(), server); err != nil {
		t.Fatal(err)
	}
	f := &fixture{s: server, store: store, auth: auth}
	result := f.do("POST", "/auth/login", Object{"username": cfg.BootstrapUsername, "password": cfg.BootstrapPassword}, 0, false)
	if result.Code != 200 {
		t.Fatal(result.Body.String())
	}
	if err = json.Unmarshal(result.Body.Bytes(), &f.user); err != nil {
		t.Fatal(err)
	}
	f.cookie = result.Result().Cookies()[0]
	_ = store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, _ := tx.All(context.Background(), "assets")
		f.asset = Str(rows[0], "id")
		connections, _ := tx.All(context.Background(), "connectors")
		f.connector = Str(connections[0], "id")
		return nil
	})
	return f
}
func (f *fixture) do(method, path string, body any, version int64, authenticated bool) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://noc.test")
	if authenticated {
		r.AddCookie(f.cookie)
		r.Header.Set("X-CSRF-Token", f.user.CSRF)
	}
	if version > 0 {
		r.Header.Set("If-Match", fmt.Sprint(version))
	}
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func decodeObject(t *testing.T, w *httptest.ResponseRecorder) Object {
	t.Helper()
	var o Object
	if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	return o
}
func (f *fixture) event(occurrence, state string, version int64) Event {
	return Event{SchemaVersion: 1, SourceEventID: ID(), SourceAssetID: "lab:host:1", ConditionKey: "test:link", OccurrenceID: occurrence, State: state, StateVersion: &version, OccurredAt: time.Now(), Severity: "critical", Summary: "Test link condition", Evidence: Object{"check": "test"}}
}
func (f *fixture) apply(t *testing.T, e Event) Receipt {
	t.Helper()
	receipt, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, e)
	if err != nil {
		t.Fatal(err)
	}
	job, err := f.store.Claim(context.Background(), CoreWorkspace, "test", 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.store.Process(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	return receipt
}
func (t *Tx) mustCount(ctx context.Context, table string) int {
	rows, _ := t.All(ctx, table)
	return len(rows)
}

func TestHTTPFailureToIncidentRecoveryAndAudit(t *testing.T) {
	f := newFixture(t)
	e := f.event("cycle-one", "firing", 1)
	f.apply(t, e)
	var alert Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		alert, _ = tx.Find(context.Background(), "alerts", Object{"occurrence_id": "cycle-one"})
		return nil
	})
	base := "/api/v1/workspaces/" + CoreWorkspace
	response := f.do("POST", base+"/alerts/"+Str(alert, "id")+"/acknowledge", Object{}, Num(alert, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	incidentResponse := f.do("POST", base+"/incidents", Object{"summary": "Core connectivity failure", "priority": "P1", "alert_id": Str(alert, "id")}, 0, true)
	if incidentResponse.Code != 201 {
		t.Fatal(incidentResponse.Code, incidentResponse.Body.String())
	}
	incident := decodeObject(t, incidentResponse)
	for _, state := range []string{"investigating", "monitoring", "resolved", "closed"} {
		response = f.do("POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": state, "evidence": "Independent reachability and service validation passed."}, Num(incident, "version"), true)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		incident = decodeObject(t, response)
	}
	recovery := f.event("cycle-one", "recovered", 2)
	f.apply(t, recovery)
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		stored, _ := tx.Get(context.Background(), "incidents", Str(incident, "id"))
		if Str(stored, "state") != "closed" {
			t.Fatal("recovery changed incident closure")
		}
		storedAlert, _ := tx.Get(context.Background(), "alerts", Str(alert, "id"))
		if Str(storedAlert, "state") != "recovered" {
			t.Fatal("recovery not applied")
		}
		return nil
	})
	audit := f.do("GET", base+"/audit", nil, 0, true)
	if audit.Code != 200 || !strings.Contains(audit.Body.String(), "incidents.transition") || !strings.Contains(audit.Body.String(), "alert.recovered") {
		t.Fatal("audit evidence missing", audit.Body.String())
	}
}
func TestRepeatedDeliveryAndConcurrentDedup(t *testing.T) {
	f := newFixture(t)
	event := f.event("duplicate", "firing", 1)
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, event)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	count := 0
	f.store.mu.Lock()
	for _, r := range f.store.mem.Receipts {
		if r.EventID == event.SourceEventID {
			count++
		}
	}
	f.store.mu.Unlock()
	if count != 1 {
		t.Fatalf("got %d receipts", count)
	}
	changed := event
	changed.Summary = "Changed immutable content"
	if _, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, changed); !errors.Is(err, ErrConflict) {
		t.Fatal("conflicting source identity was accepted")
	}
}
func TestOlderTransitionDoesNotRegressAndOldRecoveryCannotResolveNewCycle(t *testing.T) {
	f := newFixture(t)
	f.apply(t, f.event("old", "firing", 1))
	f.apply(t, f.event("new", "firing", 1))
	f.apply(t, f.event("old", "recovered", 2))
	f.apply(t, f.event("old", "firing", 1))
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		old, _ := tx.Find(context.Background(), "alerts", Object{"occurrence_id": "old"})
		newer, _ := tx.Find(context.Background(), "alerts", Object{"occurrence_id": "new"})
		if Str(old, "state") != "recovered" || Str(newer, "state") != "firing" {
			t.Fatal("occurrence state regressed")
		}
		return nil
	})
}
func TestStaleLeaseCannotCommitAfterTakeover(t *testing.T) {
	f := newFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	_, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, f.event("lease", "firing", 1))
	if err != nil {
		t.Fatal(err)
	}
	old, err := f.store.Claim(context.Background(), CoreWorkspace, "old-worker", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Second)
	fresh, err := f.store.Claim(context.Background(), CoreWorkspace, "new-worker", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if old.ID != fresh.ID || fresh.Generation <= old.Generation {
		t.Fatal("lease generation not advanced")
	}
	if err = f.store.Process(context.Background(), old); !errors.Is(err, ErrConflict) {
		t.Fatal("stale worker committed", err)
	}
	if err = f.store.Process(context.Background(), fresh); err != nil {
		t.Fatal(err)
	}
}
func TestTransactionRollbackIncludesAuditAndCursor(t *testing.T) {
	f := newFixture(t)
	var before int64
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { before = tx.mem.Cursor[CoreWorkspace]; return nil })
	id := ID()
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		o := NewObject(tx.now, Object{"name": "Should roll back"})
		o["id"] = id
		_ = tx.Put(context.Background(), "services", o, 0)
		_ = tx.Audit(context.Background(), "test", "should.rollback", id, nil)
		_ = tx.Change(context.Background(), "services", id, "")
		return ErrConflict
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatal(err)
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		if _, err := tx.Get(context.Background(), "services", id); !errors.Is(err, ErrNotFound) {
			t.Fatal("resource survived rollback")
		}
		if tx.mem.Cursor[CoreWorkspace] != before {
			t.Fatal("cursor survived rollback")
		}
		for _, r := range tx.mem.Audit[CoreWorkspace] {
			if Str(r, "action") == "should.rollback" {
				t.Fatal("audit survived rollback")
			}
		}
		return nil
	})
}
func TestWorkspaceAndSiteIsolationAcrossCollectionsAndDetail(t *testing.T) {
	f := newFixture(t)
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID] = []Membership{{CoreWorkspace, "Core network", "operator", []string{"Tripoli DC"}, "active"}}
	f.auth.mu.Unlock()
	foreign := f.do("GET", "/api/v1/workspaces/"+LabWorkspace+"/snapshot", nil, 0, true)
	if foreign.Code != 404 {
		t.Fatal("foreign workspace accessible")
	}
	snapshot := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/snapshot", nil, 0, true)
	if snapshot.Code != 200 || strings.Contains(snapshot.Body.String(), "Benghazi edge") || strings.Contains(snapshot.Body.String(), "Misrata hub") {
		t.Fatal("site scope leak", snapshot.Body.String())
	}
	collection := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/assets?limit=1", nil, 0, true)
	if collection.Code != 200 || strings.Contains(collection.Body.String(), "Benghazi edge") {
		t.Fatal("collection scope leak")
	}
}
func TestRestrictedNotesFilteredInReadsMutationResponsesAndHandovers(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace
	response := f.do("POST", base+"/incidents", Object{"summary": "Test incident", "priority": "P2", "site": "Tripoli DC"}, 0, true)
	incident := decodeObject(t, response)
	response = f.do("POST", base+"/incidents/"+Str(incident, "id")+"/note", Object{"body": "restricted-secret-context", "audience": "restricted"}, Num(incident, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	incident = decodeObject(t, response)
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID] = []Membership{{CoreWorkspace, "Core network", "operator", nil, "active"}}
	f.auth.mu.Unlock()
	for _, path := range []string{base + "/snapshot", base + "/incidents", base + "/incidents/" + Str(incident, "id")} {
		read := f.do("GET", path, nil, 0, true)
		if read.Code != 200 || strings.Contains(read.Body.String(), "restricted-secret-context") {
			t.Fatal("restricted note leaked", path, read.Body.String())
		}
	}
	changed := f.do("POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": "investigating"}, Num(incident, "version"), true)
	if changed.Code != 200 || strings.Contains(changed.Body.String(), "restricted-secret-context") {
		t.Fatal("mutation response leaked restricted note", changed.Body.String())
	}
	handover := f.do("POST", base+"/handovers", Object{"name": "Shift", "summary": "Current operations", "site": "Tripoli DC"}, 0, true)
	if handover.Code != 201 || strings.Contains(handover.Body.String(), "restricted-secret-context") {
		t.Fatal("handover leaked restricted note", handover.Body.String())
	}
}
func TestPermissionsCSRFRevocationAndSessionCookie(t *testing.T) {
	f := newFixture(t)
	if !f.cookie.HttpOnly || f.cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("session cookie policy missing")
	}
	r := httptest.NewRequest("POST", "/api/v1/workspaces/"+CoreWorkspace+"/services", strings.NewReader(`{"name":"Bad","owner":"test"}`))
	r.AddCookie(f.cookie)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("CSRF missing accepted")
	}
	f.auth.mu.Lock()
	f.auth.Memberships[f.user.ID] = []Membership{{CoreWorkspace, "Core network", "viewer", nil, "active"}}
	f.auth.mu.Unlock()
	w = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/services", Object{"name": "No", "owner": "test"}, 0, true)
	if w.Code != 403 {
		t.Fatal("viewer mutation accepted")
	}
	_ = f.auth.Logout(context.Background(), f.cookie.Value)
	w = f.do("GET", "/api/v1/me", nil, 0, true)
	if w.Code != 401 {
		t.Fatal("revoked session accepted")
	}
}
func TestMaintenanceAbsoluteExpiryWithoutSweeperAndSelfApprovalDenied(t *testing.T) {
	f := newFixture(t)
	var asset Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, _ = tx.Find(context.Background(), "assets", Object{"source_id": "lab:host:1"})
		return nil
	})
	now := time.Now()
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance", Object{"name": "Window", "asset_id": Str(asset, "id"), "starts_at": Stamp(now.Add(-time.Minute)), "ends_at": Stamp(now.Add(time.Minute)), "reason": "Approved test"}, 0, true)
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	window := decodeObject(t, response)
	self := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/maintenance/"+Str(window, "id")+"/approve", Object{}, Num(window, "version"), true)
	if self.Code != 403 || !json.Valid(self.Body.Bytes()) {
		t.Fatal("self approval accepted or response written twice", self.Body.String())
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		window["state"] = "approved"
		return tx.Put(context.Background(), "maintenance", window, Num(window, "version"))
	})
	f.apply(t, f.event("window-test", "firing", 1))
	var alert Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		alert, _ = tx.Find(context.Background(), "alerts", Object{"occurrence_id": "window-test"})
		if Str(alert, "routing") != "maintenance_suppressed" {
			t.Fatal("maintenance not matched")
		}
		return nil
	})
	f.store.Clock = func() time.Time { return now.Add(2 * time.Minute) }
	read := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/alerts/"+Str(alert, "id"), nil, 0, true)
	if read.Code != 200 || Str(decodeObject(t, read), "routing") != "active" {
		t.Fatal("expired window still suppressed", read.Body.String())
	}
}
func TestUnknownMappingMissingOrderAndFutureClockQuarantine(t *testing.T) {
	f := newFixture(t)
	unknown := f.event("unknown", "firing", 1)
	unknown.SourceAssetID = "does-not-exist"
	receipt := f.apply(t, unknown)
	f.store.mu.Lock()
	stored := f.store.mem.Receipts[receipt.ID]
	f.store.mu.Unlock()
	if stored.Status != "quarantined" {
		t.Fatal("unknown asset not quarantined")
	}
	missing := f.event("missing-order", "firing", 1)
	missing.StateVersion = nil
	receipt = f.apply(t, missing)
	f.store.mu.Lock()
	stored = f.store.mem.Receipts[receipt.ID]
	f.store.mu.Unlock()
	if stored.Status != "quarantined" {
		t.Fatal("unproven ordering applied")
	}
	future := f.event("future", "firing", 1)
	future.OccurredAt = time.Now().Add(time.Hour)
	receipt, err := f.store.Accept(context.Background(), CoreWorkspace, f.connector, future)
	if err != nil || receipt.Status != "quarantined" {
		t.Fatal("future event not quarantined")
	}
}
func TestForeignStreamCursorRejectedWithoutOpeningStream(t *testing.T) {
	f := newFixture(t)
	response := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/stream?cursor="+LabWorkspace+":1", nil, 0, true)
	if response.Code != 400 {
		t.Fatal("foreign cursor accepted")
	}
}
func TestIngestCredentialBindingEnvelopeLimitsAndSafeEvidence(t *testing.T) {
	f := newFixture(t)
	token := Token()
	f.s.credential[f.connector] = struct{ WS, Hash string }{CoreWorkspace, HashToken(token)}
	event := f.event("ingest", "firing", 1)
	event.Evidence = Object{"password": "must-not-persist", "check": "reachability"}
	r := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/events", bytes.NewReader(Marshal(Object{"events": []Event{event}})))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	if w.Code != 202 || strings.Contains(w.Body.String(), token) {
		t.Fatal("ingest failed or leaked credential")
	}
	f.store.mu.Lock()
	for _, receipt := range f.store.mem.Receipts {
		if strings.Contains(string(Marshal(receipt.Event)), "must-not-persist") {
			t.Fatal("secret evidence persisted")
		}
	}
	f.store.mu.Unlock()
	oversized := httptest.NewRequest("POST", "/api/v1/ingest/"+f.connector+"/events", strings.NewReader(string(Marshal(Object{"events": []Event{event}}))+strings.Repeat(" ", 300000)))
	oversized.Header.Set("Authorization", "Bearer "+token)
	oversized.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	f.s.ServeHTTP(w, oversized)
	if w.Code != 400 {
		t.Fatal("oversized request accepted")
	}
}
func TestOptimisticVersionAndValidationEvidenceRequired(t *testing.T) {
	f := newFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace
	response := f.do("POST", base+"/incidents", Object{"summary": "Test", "priority": "P2", "site": "Tripoli DC"}, 0, true)
	incident := decodeObject(t, response)
	first := f.do("POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": "investigating"}, 1, true)
	if first.Code != 200 {
		t.Fatal(first.Body.String())
	}
	stale := f.do("POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": "monitoring"}, 1, true)
	if stale.Code != 412 {
		t.Fatal("stale edit not rejected")
	}
	second := f.do("POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": "monitoring"}, 2, true)
	if second.Code != 200 {
		t.Fatal(second.Body.String())
	}
	missing := f.do("POST", base+"/incidents/"+Str(incident, "id")+"/transition", Object{"state": "resolved"}, 3, true)
	if missing.Code != 400 {
		t.Fatal("restoration without evidence accepted")
	}
}
func TestNativePasswordModeRefusedOutsideDevelopment(t *testing.T) {
	store := NewMemory()
	_, err := NewServer(context.Background(), Config{AuthMode: "local"}, store, NewAuth(store))
	if err == nil {
		t.Fatal("development password profile enabled in production")
	}
}
func TestNoCrossConnectorAssetAttribution(t *testing.T) {
	f := newFixture(t)
	var id string
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		connector := NewObject(tx.now, Object{"name": "Different source"})
		id = Str(connector, "id")
		return tx.Put(context.Background(), "connectors", connector, 0)
	})
	receipt, err := f.store.Accept(context.Background(), CoreWorkspace, id, f.event("foreign-source", "firing", 1))
	if err != nil {
		t.Fatal(err)
	}
	job, err := f.store.Claim(context.Background(), CoreWorkspace, "test", 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.store.Process(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	stored := f.store.mem.Receipts[receipt.ID]
	f.store.mu.Unlock()
	if stored.Status != "quarantined" {
		t.Fatal("different connector impersonated source asset")
	}
}

func TestBcryptCredentialsNeverReturned(t *testing.T) {
	f := newFixture(t)
	response := f.do("GET", "/api/v1/me", nil, 0, true)
	if strings.Contains(response.Body.String(), "password") || strings.Contains(response.Body.String(), "$2a$") {
		t.Fatal("credential leaked")
	}
}
