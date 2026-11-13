package platform

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func (f *fixture) keyed(path string, body Object, version int64, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
	r.Header.Set("Origin", "http://noc.test")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-CSRF-Token", f.user.CSRF)
	r.Header.Set("Idempotency-Key", key)
	if version > 0 {
		r.Header.Set("If-Match", fmt.Sprint(version))
	}
	r.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func TestMutationRetriesAreAtomicAndRejectChangedPayload(t *testing.T) {
	f := newFixture(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents"
	body := Object{"summary": "WAN investigation", "priority": "P1", "site": "Tripoli DC"}
	first := f.keyed(path, body, 0, "create-once")
	second := f.keyed(path, body, 0, "create-once")
	if first.Code != 201 || second.Code != 201 || first.Body.String() != second.Body.String() {
		t.Fatal(first.Body.String(), second.Body.String())
	}
	body["summary"] = "changed"
	if result := f.keyed(path, body, 0, "create-once"); result.Code != 409 {
		t.Fatal(result.Code, result.Body.String())
	}
	incident := decodeObject(t, first)
	actionPath := path + "/" + Str(incident, "id") + "/transition"
	transition := Object{"state": "investigating", "evidence": "started triage"}
	first = f.keyed(actionPath, transition, 1, "transition-once")
	second = f.keyed(actionPath, transition, 1, "transition-once")
	if first.Code != 200 || second.Code != 200 || first.Body.String() != second.Body.String() {
		t.Fatal(first.Body.String(), second.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		records, err := tx.All(context.Background(), "incidents")
		if err != nil {
			return err
		}
		if len(records) != 1 || Num(records[0], "version") != 2 {
			t.Fatal("retry duplicated mutation")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// A replay is subject to the caller's current site authorization.
	f.auth.mu.Lock()
	f.auth.Memberships[BootstrapUser][0].Sites = []string{"Benghazi edge"}
	f.auth.mu.Unlock()
	if result := f.keyed(actionPath, transition, 1, "transition-once"); result.Code != 404 {
		t.Fatal("cached replay bypassed current site scope", result.Code)
	}
}
func TestConnectorCredentialOneTimeRotationAndRevocation(t *testing.T) {
	f := newFixture(t)
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors"
	body := Object{"name": "Site source", "kind": "lab", "site": "Tripoli DC"}
	first := f.keyed(path, body, 0, "connector-once")
	created := decodeObject(t, first)
	token := Str(created, "credential_token")
	id := Str(created, "id")
	if first.Code != 201 || len(token) < 24 {
		t.Fatal(first.Body.String())
	}
	second := f.keyed(path, body, 0, "connector-once")
	if strings.Contains(second.Body.String(), token) || strings.Contains(second.Body.String(), "credential_token") {
		t.Fatal("retry leaked one-time credential")
	}
	detail := f.do("GET", path+"/"+id, nil, 0, true)
	if strings.Contains(detail.Body.String(), token) {
		t.Fatal("resource retained plaintext")
	}
	rotation := f.keyed(path+"/"+id+"/rotate-credential", Object{}, 1, "rotate-once")
	next := Str(decodeObject(t, rotation), "credential_token")
	if rotation.Code != 200 || next == "" || next == token {
		t.Fatal(rotation.Body.String())
	}
	replay := f.keyed(path+"/"+id+"/rotate-credential", Object{}, 1, "rotate-once")
	if strings.Contains(replay.Body.String(), next) {
		t.Fatal("rotation retry retained plaintext")
	}
	ingress := func(credential string) int {
		req := httptest.NewRequest("POST", "/api/v1/ingest/"+id+"/events", bytes.NewReader(Marshal(Object{"events": []Event{f.event("rotate", "firing", 1)}})))
		req.Header.Set("Authorization", "Bearer "+credential)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, req)
		return w.Code
	}
	if ingress(token) != 401 || ingress(next) != 202 {
		t.Fatal("rotation did not revoke old credential")
	}
	disabled := f.keyed(path+"/"+id+"/disable", Object{}, 2, "disable-once")
	if disabled.Code != 200 || ingress(next) != 401 {
		t.Fatal("disabled connector still authenticated")
	}
}
func TestActionValidationAndLoginLimiter(t *testing.T) {
	f := newFixture(t)
	incident := decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/incidents", Object{"summary": "Test", "priority": "P2", "site": "Tripoli DC"}, 0, true))
	path := "/api/v1/workspaces/" + CoreWorkspace + "/incidents/" + Str(incident, "id") + "/transition"
	for _, body := range []Object{{"state": 12}, {"state": "investigating", "injected": true}, {"state": "investigating", "evidence": strings.Repeat("x", 16001)}} {
		if result := f.do("POST", path, body, 1, true); result.Code != 400 {
			t.Fatal(result.Code, result.Body.String())
		}
	}
	for i := 0; i < 11; i++ {
		r := httptest.NewRequest("POST", "/auth/login", bytes.NewReader([]byte("{}")))
		r.RemoteAddr = fmt.Sprintf("192.0.2.10:%d", 3000+i)
		r.Header.Set("Origin", "http://noc.test")
		w := httptest.NewRecorder()
		f.s.ServeHTTP(w, r)
		if i == 10 && w.Code != 429 {
			t.Fatal("changing source port bypassed login limit", w.Code)
		}
	}
}
func TestNestedEventEvidenceIsRedactedBeforePersistence(t *testing.T) {
	f := newFixture(t)
	event := f.event("nested-evidence", "firing", 1)
	event.Evidence = Object{"items": []any{Object{"password": "leaked", "value": "useful"}, map[string]any{"nested": []any{map[string]any{"token": "leaked"}}}}}
	receipt := f.apply(t, event)
	f.store.mu.Lock()
	stored := f.store.mem.Receipts[receipt.ID]
	f.store.mu.Unlock()
	if strings.Contains(string(Marshal(stored)), "leaked") {
		t.Fatal("nested evidence retained secret")
	}
}
