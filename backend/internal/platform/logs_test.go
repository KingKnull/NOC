package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"noc.local/platform/internal/logintel"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"
)

// This backend is a fault-injection test fixture; production uses VictoriaLogs.
type logTestBackend struct {
	mu     sync.Mutex
	events map[string]logintel.Event
	fail   bool
}

func (b *logTestBackend) Write(ctx context.Context, events []logintel.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail {
		return errors.New("injected storage outage")
	}
	for _, e := range events {
		b.events[e.WorkspaceID+"/"+e.EventID] = e
	}
	return nil
}
func (b *logTestBackend) Search(ctx context.Context, r logintel.SearchRequest) (logintel.SearchResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail {
		return logintel.SearchResult{}, errors.New("injected storage outage")
	}
	q, err := logintel.ParseQuery(r.Query)
	if err != nil {
		return logintel.SearchResult{}, err
	}
	events := []logintel.Event{}
	for _, e := range b.events {
		if e.WorkspaceID != r.Scope.WorkspaceID || e.Timestamp.Before(r.From) || !e.Timestamp.Before(r.To) || !q.Match(e, r.CaseSensitive) {
			continue
		}
		allowed := len(r.Scope.Sites) == 0
		for _, site := range r.Scope.Sites {
			if e.Site == site {
				allowed = true
			}
		}
		if allowed {
			events = append(events, e)
		}
	}
	sort.Slice(events, func(i, j int) bool { return events[i].EventID < events[j].EventID })
	start := 0
	if r.Cursor != "" {
		fmt.Sscan(r.Cursor, &start)
	}
	end := min(len(events), start+r.Limit)
	page := logintel.SearchResult{Events: events[start:end], Count: len(events), CountExact: true, Complete: end == len(events), AsOf: r.AsOf}
	if end < len(events) {
		page.NextCursor = fmt.Sprint(end)
	}
	return page, nil
}
func (b *logTestBackend) Get(ctx context.Context, s logintel.Scope, id string) (logintel.Event, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e, ok := b.events[s.WorkspaceID+"/"+id]
	if !ok {
		return e, logintel.ErrEventNotFound
	}
	if len(s.Sites) > 0 {
		allowed := false
		for _, site := range s.Sites {
			if e.Site == site {
				allowed = true
			}
		}
		if !allowed {
			return logintel.Event{}, logintel.ErrEventNotFound
		}
	}
	return e, nil
}
func (b *logTestBackend) Health(context.Context) logintel.BackendHealth {
	return logintel.BackendHealth{Backend: "fault-injection-test-fixture", Available: !b.fail}
}
func newLogsFixture(t *testing.T) (*fixture, *logTestBackend) {
	t.Helper()
	t.Setenv("NOC_LOGS_URL", "")
	f := newFixture(t)
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: filepath.Join(t.TempDir(), "spool"), Key: bytes.Repeat([]byte{9}, 32), MaxBytes: 16 << 20, MaxEvents: 1000})
	if err != nil {
		t.Fatal(err)
	}
	backend := &logTestBackend{events: map[string]logintel.Event{}}
	f.s.Logs = &LogRuntime{Backend: backend, Journal: journal}
	return f, backend
}
func logsReviewer(t *testing.T, f *fixture) (Principal, *http.Cookie) {
	t.Helper()
	id := ID()
	user := User{ID: id, Name: "Independent reviewer", Username: "reviewer-test", Issuer: "local", Active: true}
	f.auth.mu.Lock()
	f.auth.Users[id] = user
	f.auth.Memberships[id] = []Membership{{ID: CoreWorkspace, Name: "Core", Role: "lead", State: "active", Sites: []string{}}}
	f.auth.mu.Unlock()
	token, session, err := f.auth.CreateSession(context.Background(), user)
	if err != nil {
		t.Fatal(err)
	}
	return Principal{ID: id, Name: user.Name, CSRF: session.CSRF}, &http.Cookie{Name: "noc_session", Value: token}
}
func logDoAs(f *fixture, p Principal, cookie *http.Cookie, method, path string, body any, version int64) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://noc.test")
	r.Header.Set("X-CSRF-Token", p.CSRF)
	r.AddCookie(cookie)
	if version > 0 {
		r.Header.Set("If-Match", fmt.Sprint(version))
	}
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func enabledLogSource(t *testing.T, f *fixture) (Object, string) {
	t.Helper()
	var asset Object
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		asset, err = tx.Get(context.Background(), "assets", f.asset)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/sources"
	w := f.do("POST", path, Object{"name": "Linux logs", "site": Str(asset, "site"), "asset_id": f.asset, "source_type": "linux", "timezone": "UTC"}, 0, true)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	source := decodeObject(t, w)
	token := Str(source, "credential_token")
	if token == "" {
		t.Fatal("source credential absent")
	}
	own := f.do("POST", path+"/"+Str(source, "id")+"/enable", Object{"reason": "self approval"}, Num(source, "version"), true)
	if own.Code != 403 {
		t.Fatal("self approval accepted", own.Code, own.Body.String())
	}
	reviewer, cookie := logsReviewer(t, f)
	w = logDoAs(f, reviewer, cookie, "POST", path+"/"+Str(source, "id")+"/enable", Object{"reason": "independent source review"}, Num(source, "version"))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return decodeObject(t, w), token
}
func logIngestTest(f *fixture, token string, body any) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest("POST", "/api/v1/logs/ingest/batch", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func TestLogIngestionDurablePartialRetryAndOriginal(t *testing.T) {
	f, b := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	payload := Object{"source_id": Str(source, "id"), "events": []Object{{"event_id": "producer-one", "raw_message": "Failed password for root from 192.0.2.2 password=secret"}, {"event_id": "bad", "raw_message": ""}}}
	w := logIngestTest(f, token, payload)
	if w.Code != 207 {
		t.Fatal(w.Code, w.Body.String())
	}
	result := decodeObject(t, w)
	if Num(result, "accepted") != 1 || Num(result, "rejected") != 1 {
		t.Fatal(result)
	}
	id := logEventID(CoreWorkspace, Str(source, "id"), "producer-one")
	original, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id)
	if err != nil || original.RawBase64 == "" {
		t.Fatal(original, err)
	}
	if len(b.events) != 0 {
		t.Fatal("acceptance incorrectly implies search visibility")
	}
	retry := logIngestTest(f, token, payload)
	if retry.Code != 207 {
		t.Fatal(retry.Code, retry.Body.String())
	}
	changed := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": "producer-one", "raw_message": "changed"})
	if changed.Code != 207 || !bytes.Contains(changed.Body.Bytes(), []byte("identity_conflict")) {
		t.Fatal(changed.Code, changed.Body.String())
	}
	if err = f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	stored := b.events[CoreWorkspace+"/"+id]
	if stored.RawBase64 != "" || stored.RawMessage != "" || bytes.Contains([]byte(stored.Message), []byte("password=secret")) {
		t.Fatal("original or secret reached search backend", stored)
	}
	detail := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/events/"+id, nil, 0, true)
	if detail.Code != 200 || bytes.Contains(detail.Body.Bytes(), []byte("password=secret")) {
		t.Fatal(detail.Code, detail.Body.String())
	}
}
func TestLogRetryRejectsMissingOriginalAndStorageOutage(t *testing.T) {
	f, b := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	body := Object{"source_id": Str(source, "id"), "event_id": "event", "raw_message": "service failed"}
	w := logIngestTest(f, token, body)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	b.fail = true
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	id := logEventID(CoreWorkspace, Str(source, "id"), "event")
	if err := f.s.Logs.Journal.Delete(context.Background(), CoreWorkspace, id); err != nil {
		t.Fatal(err)
	}
	w = logIngestTest(f, token, body)
	if w.Code == 202 {
		t.Fatal("missing original accepted as duplicate", w.Body.String())
	}
}
func TestLogSearchWindowEnumeratesMoreThanOnePage(t *testing.T) {
	f, b := newLogsFixture(t)
	now := time.Now()
	for i := 0; i < 501; i++ {
		id := ID()
		b.events[CoreWorkspace+"/"+id] = logintel.Event{EventID: id, WorkspaceID: CoreWorkspace, Site: "Tripoli", Timestamp: now, ReceivedTimestamp: now, Message: "failure"}
	}
	events, err := f.s.logWindow(context.Background(), Membership{ID: CoreWorkspace}, now.Add(-time.Hour), now.Add(time.Hour))
	if err != nil || len(events) != 501 {
		t.Fatal(len(events), err)
	}
}
func TestLogAuthenticationScopeAndQueryAbuse(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	w := logIngestTest(f, "wrong", Object{"source_id": Str(source, "id"), "event_id": "x", "raw_message": "x"})
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/search"
	if w = f.do("GET", path, nil, 0, false); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w = f.do("GET", path+"?q="+url.QueryEscape("hello | delete"), nil, 0, true); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": "distinct-1", "raw_message": "same"})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": "distinct-2", "raw_message": "same"})
	if w.Code != 202 {
		_, cause := f.s.acceptLog(context.Background(), CoreWorkspace, Str(source, "id"), HashToken(token), "192.0.2.1", LogInput{EventID: "distinct-2", RawMessage: "same"})
		t.Fatal(w.Code, w.Body.String(), cause)
	}
	usage, err := f.s.Logs.Journal.Usage(context.Background())
	if err != nil || usage.Events != 2 {
		t.Fatal(usage, err)
	}
}

func TestLogRuleIncidentAndEvidenceWorkflow(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	now := time.Now().UTC().Add(-2 * time.Minute)
	for _, producer := range []string{"ssh-1", "ssh-2"} {
		w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": producer, "event": Object{"timestamp": Stamp(now), "hostname": "server01", "message": "Failed password for alice from 192.0.2.9 port 22 ssh2"}})
		if w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	rule := logintel.Rule{ID: "ignored-client-id", Name: "Repeated SSH failures", Description: "Two failures on a host", Version: 1, Status: "draft", Type: "count", Query: "event.action:ssh_login AND event.outcome:failure", GroupBy: []string{"hostname"}, Threshold: 2, WindowSeconds: 600, IntervalSeconds: 60, CooldownSeconds: 3600, AllowedLatenessSeconds: 600, Severity: "critical", CreateIncident: true}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/logs"
	w := f.do("POST", base+"/rules", Object{"definition": rule, "site": Str(source, "site")}, 0, true)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	record := decodeObject(t, w)
	w = f.do("POST", base+"/rules/"+Str(record, "id")+"/test", Object{"from": Stamp(now.Add(-time.Minute)), "to": Stamp(now.Add(time.Minute))}, Num(record, "version"), true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	result := decodeObject(t, w)
	if result["complete"] != true {
		t.Fatal(result)
	}
	w = f.do("GET", base+"/rules/"+Str(record, "id"), nil, 0, true)
	record = decodeObject(t, w)
	reviewer, cookie := logsReviewer(t, f)
	w = logDoAs(f, reviewer, cookie, "POST", base+"/rules/"+Str(record, "id")+"/enable", Object{"reason": "reviewed historical test"}, Num(record, "version"))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	record = decodeObject(t, w)
	f.store.Clock = func() time.Time { return time.Now().Add(12 * time.Minute) }
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, record); err != nil {
		t.Fatal(err)
	}
	var incident Object
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		incident, err = tx.Find(context.Background(), "incidents", Object{"log_rule_id": Str(record, "id")})
		return err
	})
	if err != nil {
		t.Fatal("rule did not create incident", err)
	}
	id := logEventID(CoreWorkspace, Str(source, "id"), "ssh-1")
	w = f.do("POST", base+"/evidence", Object{"incident_id": Str(incident, "id"), "event_ids": []string{id}, "reason": "preserve authentication finding", "custody_reference": "case-test"}, 0, true)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	preserved := decodeObject(t, w)
	if err = f.s.Logs.Journal.Delete(context.Background(), CoreWorkspace, id); err != nil {
		t.Fatal(err)
	}
	w = f.do("GET", base+"/evidence/"+Str(preserved, "id")+"/download", nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	bundle, err := logintel.ParseEvidence(w.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = logintel.VerifyEvidence(bundle, Str(preserved, "manifest_sha256")); err != nil {
		t.Fatal(err)
	}
}
