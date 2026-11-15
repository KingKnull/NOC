package platform

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

const exportTestBase = "/api/v1/workspaces/" + CoreWorkspace + "/logs/exports"

func newExportFixture(t *testing.T) (*fixture, Object, string, time.Time) {
	t.Helper()
	f, _ := newLogsFixture(t)
	_, pattern := f.s.mux.Handler(httptest.NewRequest("POST", exportTestBase, nil))
	if pattern != "POST /api/v1/workspaces/{ws}/logs/exports" {
		f.s.registerLogExportRoutes()
	}
	now := time.Now().UTC().Truncate(time.Second)
	f.store.Clock = func() time.Time { return now }
	source, token := enabledLogSource(t, f)
	return f, source, token, now
}
func exportDo(f *fixture, method, path string, body any, key string, version int64) *httptest.ResponseRecorder {
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://noc.test")
	r.Header.Set("X-CSRF-Token", f.user.CSRF)
	r.Header.Set("Idempotency-Key", key)
	r.AddCookie(f.cookie)
	if version > 0 {
		r.Header.Set("If-Match", fmt.Sprint(version))
	}
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	return w
}
func exportRequest(now time.Time, format string) Object {
	return Object{"q": "service", "from": now.Add(-time.Hour).Format(time.RFC3339Nano), "to": now.Add(time.Minute).Format(time.RFC3339Nano), "format": format, "reason": "Review complete service failure census"}
}
func exportIngest(t *testing.T, f *fixture, source Object, token, id, message string, at time.Time) string {
	t.Helper()
	event := Object{"timestamp": at.Format(time.RFC3339Nano), "message": message, "password": "nested-secret", "extra": Object{"token": "nested-token", "raw_base64": "source-secret-original"}}
	w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": id, "raw_message": string(Marshal(event))})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	return logEventID(CoreWorkspace, Str(source, "id"), id)
}
func exportCreate(t *testing.T, f *fixture, input Object, key string) Object {
	t.Helper()
	w := exportDo(f, "POST", exportTestBase, input, key, 0)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	job := decodeObject(t, w)
	if Str(job, "state") != "queued" || w.Header().Get("Location") == "" {
		t.Fatal("job was not durably queued", job)
	}
	return job
}
func exportJob(t *testing.T, f *fixture, id string) Object {
	t.Helper()
	var row Object
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		row, err = tx.logGet(context.Background(), "export", id)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func TestLogExportFrozenCensusIncludesUnindexedInputsAndDistinctMessages(t *testing.T) {
	f, source, token, now := newExportFixture(t)
	one := exportIngest(t, f, source, token, "one", "service failed password=first-secret", now.Add(-20*time.Second))
	two := exportIngest(t, f, source, token, "two", "service failed password=first-secret", now.Add(-10*time.Second))
	job := exportCreate(t, f, exportRequest(now, "json"), "frozen-job")
	if Num(job, "expected_input_count") != 2 {
		t.Fatal(job)
	}
	// A receipt accepted after job creation, even with an earlier event time,
	// cannot enter the committed census. Backend visibility is irrelevant.
	exportIngest(t, f, source, token, "late", "service late but old event", now.Add(-30*time.Second))
	f.s.Logs.Backend.(*logTestBackend).fail = true
	if err := f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	stored := exportJob(t, f, Str(job, "id"))
	if Str(stored, "state") != "completed" || Num(stored, "matched_event_count") != 2 || Num(stored, "processed_input_count") != 2 {
		t.Fatal(stored)
	}
	w := exportDo(f, "GET", exportTestBase+"/"+Str(job, "id")+"/download", nil, "", 0)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var artifact struct {
		Manifest logExportManifest `json:"manifest"`
		Events   []Object          `json:"events"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &artifact); err != nil {
		t.Fatal(err)
	}
	if artifact.Manifest.Completeness != "complete" || artifact.Manifest.InputCount != 2 || len(artifact.Events) != 2 || Str(artifact.Events[0], "event_id") != one || Str(artifact.Events[1], "event_id") != two {
		t.Fatal(artifact)
	}
	for _, secret := range []string{"first-secret", "nested-secret", "nested-token", "source-secret-original", "raw_base64", "raw_message", "ingestion_metadata"} {
		if bytes.Contains(w.Body.Bytes(), []byte(secret)) {
			t.Fatalf("protected value %q reached export", secret)
		}
	}
	if w.Header().Get("X-Content-SHA256") != HashToken(w.Body.String()) {
		t.Fatal("download digest mismatch")
	}
}

func TestLogExportIdempotentCreationRechecksCurrentAuthority(t *testing.T) {
	f, _, _, now := newExportFixture(t)
	input := exportRequest(now, "json")
	job := exportCreate(t, f, input, "stable-identity")
	retry := exportDo(f, "POST", exportTestBase, input, "stable-identity", 0)
	if retry.Code != 202 || Str(decodeObject(t, retry), "id") != Str(job, "id") {
		t.Fatal(retry.Code, retry.Body.String())
	}
	changed := Clone(input)
	changed["q"] = "other"
	conflict := exportDo(f, "POST", exportTestBase, changed, "stable-identity", 0)
	if conflict.Code != 409 {
		t.Fatal(conflict.Code, conflict.Body.String())
	}
	f.auth.mu.Lock()
	for i, m := range f.auth.Memberships[f.user.ID] {
		if m.ID == CoreWorkspace {
			m.Sites = []string{"reduced-scope"}
			f.auth.Memberships[f.user.ID][i] = m
		}
	}
	f.auth.mu.Unlock()
	denied := exportDo(f, "POST", exportTestBase, input, "stable-identity", 0)
	if denied.Code != 404 {
		t.Fatal("cached job leaked after scope change", denied.Code, denied.Body.String())
	}
	if err := f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if Str(exportJob(t, f, Str(job, "id")), "state") != "revoked" {
		t.Fatal("worker ignored creator authority revocation")
	}
}

func TestLogExportOwnerIsolationAndJobAlias(t *testing.T) {
	f, _, _, now := newExportFixture(t)
	job := exportCreate(t, f, exportRequest(now, "json"), "owned-job")
	path := exportTestBase + "/" + Str(job, "id")
	alias := exportDo(f, "GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/jobs/"+Str(job, "id"), nil, "", 0)
	if alias.Code != 200 || Str(decodeObject(t, alias), "id") != Str(job, "id") {
		t.Fatal(alias.Code, alias.Body.String())
	}
	reviewer, cookie := logsReviewer(t, f)
	foreign := logDoAs(f, reviewer, cookie, "GET", path, nil, 0)
	if foreign.Code != 404 {
		t.Fatal("another owner could read export", foreign.Code, foreign.Body.String())
	}
	listed := logDoAs(f, reviewer, cookie, "GET", exportTestBase, nil, 0)
	if listed.Code != 200 || bytes.Contains(listed.Body.Bytes(), []byte(Str(job, "id"))) {
		t.Fatal("another owner could discover export", listed.Code, listed.Body.String())
	}
	own := exportDo(f, "GET", exportTestBase, nil, "", 0)
	if own.Code != 200 || !bytes.Contains(own.Body.Bytes(), []byte(Str(job, "id"))) {
		t.Fatal(own.Code, own.Body.String())
	}
}

func TestLogExportCancellationFencesClaimAndRevokesCompletedDownload(t *testing.T) {
	f, source, token, now := newExportFixture(t)
	exportIngest(t, f, source, token, "one", "service failed", now.Add(-time.Second))
	job := exportCreate(t, f, exportRequest(now, "json"), "cancel-job")
	claim, err := f.s.claimLogExport(context.Background(), CoreWorkspace)
	if err != nil || claim == nil {
		t.Fatal(claim, err)
	}
	cancelPath := exportTestBase + "/" + Str(job, "id") + "/cancel"
	body := Object{"reason": "Review cancelled"}
	cancelled := exportDo(f, "POST", cancelPath, body, "cancel-once", Num(claim, "version"))
	if cancelled.Code != 200 {
		t.Fatal(cancelled.Code, cancelled.Body.String())
	}
	if err = f.s.runClaimedLogExport(context.Background(), CoreWorkspace, claim); !errors.Is(err, ErrConflict) {
		t.Fatal("cancelled worker finalized", err)
	}
	retry := exportDo(f, "POST", cancelPath, body, "cancel-once", Num(claim, "version"))
	if retry.Code != 200 || Str(decodeObject(t, retry), "state") != "cancelled" {
		t.Fatal(retry.Code, retry.Body.String())
	}
	if _, err = f.s.Logs.Journal.ReadExport(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, Str(job, "id")); !errors.Is(err, logintel.ErrEventNotFound) {
		t.Fatal("cancelled job published artifact", err)
	}
	second := exportCreate(t, f, exportRequest(now, "json"), "completed-then-cancelled")
	if err = f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	completed := exportJob(t, f, Str(second, "id"))
	w := exportDo(f, "POST", exportTestBase+"/"+Str(second, "id")+"/cancel", body, "cancel-complete", Num(completed, "version"))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	down := exportDo(f, "GET", exportTestBase+"/"+Str(second, "id")+"/download", nil, "", 0)
	if down.Code != 404 {
		t.Fatal("cancelled artifact remained downloadable", down.Code)
	}
}

func TestLogExportStaleLeaseCannotPublishAfterTakeover(t *testing.T) {
	f, source, token, now := newExportFixture(t)
	exportIngest(t, f, source, token, "one", "service failed", now.Add(-time.Second))
	job := exportCreate(t, f, exportRequest(now, "json"), "takeover")
	first, err := f.s.claimLogExport(context.Background(), CoreWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	f.store.Clock = func() time.Time { return now.Add(logExportLease + time.Second) }
	second, err := f.s.claimLogExport(context.Background(), CoreWorkspace)
	if err != nil || second == nil || Str(first, "lease_token") == Str(second, "lease_token") {
		t.Fatal(first, second, err)
	}
	if err = f.s.runClaimedLogExport(context.Background(), CoreWorkspace, first); !errors.Is(err, ErrConflict) {
		t.Fatal("stale worker could finalize", err)
	}
	if err = f.s.runClaimedLogExport(context.Background(), CoreWorkspace, second); err != nil {
		t.Fatal(err)
	}
	final := exportJob(t, f, Str(job, "id"))
	if Str(final, "state") != "completed" || Num(final, "attempts") != 2 || Num(final, "matched_event_count") != 1 {
		t.Fatal(final)
	}
}

func TestLogExportMissingOrConflictingCensusNeverCompletes(t *testing.T) {
	for _, fault := range []string{"missing", "changed_hash"} {
		t.Run(fault, func(t *testing.T) {
			f, source, token, now := newExportFixture(t)
			id := exportIngest(t, f, source, token, "one", "service failed", now.Add(-time.Second))
			job := exportCreate(t, f, exportRequest(now, "json"), "failed-input")
			if fault == "missing" {
				if err := f.s.Logs.Journal.Delete(context.Background(), CoreWorkspace, id); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					receipt, err := tx.logGet(context.Background(), "receipt", id)
					if err != nil {
						return err
					}
					receipt["payload_sha256"] = HashToken("changed")
					return tx.logRuntimePut(context.Background(), "receipt", receipt, Num(receipt, "version"))
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
				t.Fatal(err)
			}
			row := exportJob(t, f, Str(job, "id"))
			if Str(row, "state") != "failed" || Str(row, "artifact_sha256") != "" {
				t.Fatal("incomplete inputs became complete", row)
			}
			w := exportDo(f, "GET", exportTestBase+"/"+Str(job, "id")+"/download", nil, "", 0)
			if w.Code != 404 {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}

func TestLogExportBudgetAndDuplicateKeyInputRejectBeforeAcceptance(t *testing.T) {
	f, _, _, now := newExportFixture(t)
	missingKey := exportDo(f, "POST", exportTestBase, exportRequest(now, "json"), "", 0)
	if missingKey.Code != 400 {
		t.Fatal(missingKey.Code)
	}
	raw := `{"q":"service","q":"other","from":"` + now.Add(-time.Hour).Format(time.RFC3339Nano) + `","to":"` + now.Format(time.RFC3339Nano) + `","format":"json","reason":"duplicate"}`
	r := httptest.NewRequest("POST", exportTestBase, strings.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "http://noc.test")
	r.Header.Set("X-CSRF-Token", f.user.CSRF)
	r.Header.Set("Idempotency-Key", "duplicate-fields")
	r.AddCookie(f.cookie)
	w := httptest.NewRecorder()
	f.s.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("duplicate keys accepted", w.Code, w.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < logExportMaxInputs+1; i++ {
			row := NewObject(tx.now, Object{"site": "budget-site", "state": "accepted"})
			if err := tx.logPut(context.Background(), "receipt", row, 0); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	budget := exportDo(f, "POST", exportTestBase, exportRequest(now, "json"), "over-budget", 0)
	if budget.Code != 429 {
		t.Fatal("oversized census accepted or truncated", budget.Code, budget.Body.String())
	}
}

func TestLogExportCSVRetainsManifestAndEscapesFormulas(t *testing.T) {
	f, source, token, now := newExportFixture(t)
	exportIngest(t, f, source, token, "one", "=service+1", now.Add(-time.Second))
	job := exportCreate(t, f, exportRequest(now, "csv"), "csv-export")
	if err := f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	w := exportDo(f, "GET", exportTestBase+"/"+Str(job, "id")+"/download", nil, "", 0)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	rows, err := csv.NewReader(bytes.NewReader(w.Body.Bytes())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[1][0] != "manifest" || rows[2][0] != "event" || rows[2][10] != "'=service+1" {
		t.Fatal(rows)
	}
	var manifest logExportManifest
	if json.Unmarshal([]byte(rows[1][1]), &manifest) != nil || manifest.Completeness != "complete" || manifest.EventCount != 1 {
		t.Fatal(rows[1])
	}
}

func TestLogExportExpiredAndCorruptArtifactsCannotDownload(t *testing.T) {
	f, source, token, now := newExportFixture(t)
	// Use a known disposable private journal directory for actual ciphertext
	// corruption rather than mocking the protected storage behavior.
	directory := filepath.Join(t.TempDir(), "journal")
	journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: directory, Key: bytes.Repeat([]byte{7}, 32), MaxBytes: 16 << 20, MaxEvents: 1000})
	if err != nil {
		t.Fatal(err)
	}
	f.s.Logs.Journal = journal
	exportIngest(t, f, source, token, "one", "service failed", now.Add(-time.Second))
	job := exportCreate(t, f, exportRequest(now, "json"), "protected-artifact")
	if err = f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, ".exports", CoreWorkspace, Str(job, "id")+".export")
	ciphertext, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte("service failed")) {
		t.Fatal("artifact stored in plaintext")
	}
	ciphertext[len(ciphertext)-1] ^= 0xff
	if err = os.WriteFile(path, ciphertext, 0600); err != nil {
		t.Fatal(err)
	}
	w := exportDo(f, "GET", exportTestBase+"/"+Str(job, "id")+"/download", nil, "", 0)
	if w.Code != 503 {
		t.Fatal("corrupt artifact released", w.Code, w.Body.String())
	}
	f.store.Clock = func() time.Time { return now.Add(logExportLifetime + time.Second) }
	expired := exportDo(f, "GET", exportTestBase+"/"+Str(job, "id")+"/download", nil, "", 0)
	if expired.Code != 404 {
		t.Fatal("expired artifact released", expired.Code)
	}
}

type revokeExportWriter struct {
	*httptest.ResponseRecorder
	revoke func()
	writes int
}

func (w *revokeExportWriter) Write(data []byte) (int, error) {
	n, err := w.ResponseRecorder.Write(data)
	w.writes++
	if w.writes == 1 {
		w.revoke()
	}
	return n, err
}
func TestLogExportDownloadStopsWhenAuthorityRevokesMidStream(t *testing.T) {
	f, source, token, now := newExportFixture(t)
	// Each input stays under the 64 KiB admission bound. Multiple valid
	// records make the exported artifact span more than one transport chunk.
	message := "service " + strings.Repeat("x", 60000)
	for i := 0; i < 5; i++ {
		exportIngest(t, f, source, token, fmt.Sprintf("chunk-%d", i), message, now.Add(time.Duration(i-6)*time.Second))
	}
	job := exportCreate(t, f, exportRequest(now, "json"), "stream-revoke")
	if err := f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", exportTestBase+"/"+Str(job, "id")+"/download", nil)
	r.AddCookie(f.cookie)
	w := &revokeExportWriter{ResponseRecorder: httptest.NewRecorder(), revoke: func() {
		f.auth.mu.Lock()
		user := f.auth.Users[f.user.ID]
		user.Active = false
		f.auth.Users[f.user.ID] = user
		f.auth.mu.Unlock()
	}}
	f.s.ServeHTTP(w, r)
	declared, _ := strconv.Atoi(w.Header().Get("Content-Length"))
	if w.Code != 200 || w.writes != 1 || w.Body.Len() >= declared || w.Body.Len() != 256<<10 {
		t.Fatal("stream did not stop with incomplete transport body", w.Code, w.writes, w.Body.Len(), declared)
	}
}

func TestLogExportDownloadStopsWhenOriginatingSessionEndsMidStream(t *testing.T) {
	for _, change := range []string{"logout", "expired", "replacement_session"} {
		t.Run(change, func(t *testing.T) {
			f, source, token, now := newExportFixture(t)
			message := "service " + strings.Repeat("x", 60000)
			for i := 0; i < 5; i++ {
				exportIngest(t, f, source, token, fmt.Sprintf("session-chunk-%d", i), message, now.Add(time.Duration(i-6)*time.Second))
			}
			job := exportCreate(t, f, exportRequest(now, "json"), "session-stream-revoke")
			if err := f.s.logExportCycle(context.Background(), CoreWorkspace); err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest("GET", exportTestBase+"/"+Str(job, "id")+"/download", nil)
			r.AddCookie(f.cookie)
			w := &revokeExportWriter{ResponseRecorder: httptest.NewRecorder(), revoke: func() {
				if change == "expired" {
					f.auth.mu.Lock()
					hash := HashToken(f.cookie.Value)
					session := f.auth.Sessions[hash]
					session.Expires = time.Now().Add(-time.Second)
					f.auth.Sessions[hash] = session
					f.auth.mu.Unlock()
					return
				}
				if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
					t.Fatal(err)
				}
				if change == "replacement_session" {
					f.auth.mu.Lock()
					user := f.auth.Users[f.user.ID]
					f.auth.mu.Unlock()
					if _, _, err := f.auth.CreateSession(context.Background(), user); err != nil {
						t.Fatal(err)
					}
				}
			}}
			f.s.ServeHTTP(w, r)
			declared, _ := strconv.Atoi(w.Header().Get("Content-Length"))
			if w.Code != 200 || w.writes != 1 || w.Body.Len() >= declared || w.Body.Len() != 256<<10 {
				t.Fatal("ended originating session retained download authority", w.Code, w.writes, w.Body.Len(), declared)
			}
		})
	}
}
