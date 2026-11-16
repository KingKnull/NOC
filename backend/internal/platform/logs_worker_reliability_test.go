package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

type logReliabilityBackend struct {
	*logTestBackend
	writes     int
	batchSizes []int
	searches   []logintel.SearchRequest
	writeHook  func(context.Context, []logintel.Event) error
	searchHook func(context.Context, logintel.SearchRequest) (logintel.SearchResult, error)
	ambiguous  bool
}

func (b *logReliabilityBackend) Write(ctx context.Context, events []logintel.Event) error {
	b.writes++
	b.batchSizes = append(b.batchSizes, len(events))
	if b.writeHook != nil {
		if err := b.writeHook(ctx, events); err != nil {
			return err
		}
	}
	if err := b.logTestBackend.Write(ctx, events); err != nil {
		return err
	}
	if b.ambiguous {
		return errors.New("commit succeeded; response interrupted")
	}
	return nil
}
func (b *logReliabilityBackend) Search(ctx context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
	b.searches = append(b.searches, req)
	if b.searchHook != nil {
		return b.searchHook(ctx, req)
	}
	return b.logTestBackend.Search(ctx, req)
}
func logReliabilityRecord(t *testing.T, f *fixture, kind, id string) Object {
	t.Helper()
	var record Object
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { var err error; record, err = tx.logGet(context.Background(), kind, id); return err })
	if err != nil {
		t.Fatal(err)
	}
	return record
}
func logReliabilityChange(t *testing.T, f *fixture, kind, id string, change func(Object)) {
	t.Helper()
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		record, err := tx.logGet(context.Background(), kind, id)
		if err != nil {
			return err
		}
		change(record)
		return tx.logRuntimePut(context.Background(), kind, record, Num(record, "version"))
	})
	if err != nil {
		t.Fatal(err)
	}
}
func logReliabilityRule(t *testing.T, f *fixture, source Object) Object {
	t.Helper()
	reviewer, _ := logsReviewer(t, f)
	id := ID()
	rule := logintel.Rule{ID: id, Name: "Worker reliability test", Description: "Deterministic threshold", WorkspaceID: CoreWorkspace, Site: Str(source, "site"), Version: 1, Status: "draft", Type: "count", Query: "", Threshold: 1, GroupBy: []string{"hostname"}, WindowSeconds: 120, IntervalSeconds: 60, Severity: "warning", CreateIncident: false}
	record := Object{}
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		record = NewObject(tx.now, Object{"id": id, "site": rule.Site, "name": rule.Name, "created_by": f.user.ID, "approved_by": reviewer.ID, "state": "enabled", "definition_sha256": logintel.RuleHash(rule), "due_at": Stamp(tx.now), "activated_at": Stamp(tx.now)})
		record["id"] = id
		rule.Status = "enabled"
		record["definition"] = rule
		return tx.logPut(context.Background(), "rule", record, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	return record
}
func logReliabilityStage(t *testing.T, f *fixture, source Object, raw string, at time.Time, publish bool) string {
	t.Helper()
	id := ID()
	event, err := logintel.Normalize([]byte(raw), logintel.NormalizeOptions{EventID: id, WorkspaceID: CoreWorkspace, Site: Str(source, "site"), SourceID: Str(source, "id"), SourceName: Str(source, "name"), SourceType: Str(source, "source_type"), AssetID: Str(source, "asset_id"), ReceivedAt: at.Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if publish {
		if _, _, err = f.s.Logs.Journal.Put(context.Background(), event); err != nil {
			t.Fatal(err)
		}
	}
	err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		receipt := NewObject(at.Add(-time.Minute), Object{"site": event.Site, "source_id": event.SourceID, "payload_sha256": event.RawSHA256, "source_version": Num(source, "version"), "state": "staged", "due_at": Stamp(at.Add(-time.Minute)), "attempts": 0})
		receipt["id"] = id
		return tx.logPut(context.Background(), "receipt", receipt, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLogWorkerBatchAndAmbiguousStorageRetry(t *testing.T) {
	f, base := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	backend := &logReliabilityBackend{logTestBackend: base, ambiguous: true}
	f.s.Logs.Backend = backend
	inputs := []Object{}
	for i := 0; i < 25; i++ {
		inputs = append(inputs, Object{"event_id": fmt.Sprint(i), "raw_message": "worker failure"})
	}
	w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": inputs})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if backend.writes != 2 || backend.batchSizes[0] != logReceiptBatchSize || backend.batchSizes[1] != 5 || len(base.events) != 25 {
		t.Fatal(backend.writes, backend.batchSizes, len(base.events))
	}
	for _, event := range base.events {
		receipt := logReliabilityRecord(t, f, "receipt", event.EventID)
		if Str(receipt, "state") != "accepted" || Str(receipt, "last_error") != "storage_write_unconfirmed" {
			t.Fatal(receipt)
		}
		if _, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, event.EventID); err != nil {
			t.Fatal("accepted original lost", err)
		}
	}
	backend.ambiguous = false
	now = now.Add(time.Minute)
	for i := 0; i < 2; i++ {
		if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
			t.Fatal(err)
		}
	}
	if backend.writes != 4 || len(base.events) != 25 || f.s.Logs.Indexed.Load() != 25 {
		t.Fatal(backend.writes, len(base.events), f.s.Logs.Indexed.Load())
	}
}

func TestLogWorkerStagedRestartReconcilesBeforeIndexing(t *testing.T) {
	f, base := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	id := logReliabilityStage(t, f, source, "Failed password for alice from 192.0.2.9", now, true)
	backend := &logReliabilityBackend{logTestBackend: base}
	backend.writeHook = func(context.Context, []logintel.Event) error {
		record := logReliabilityRecord(t, f, "receipt", id)
		if record["acceptance_committed"] != true || Str(record, "accepted_at") == "" {
			t.Fatal("indexing before acceptance", record)
		}
		found := false
		f.store.mu.Lock()
		for _, entry := range f.store.mem.Audit[CoreWorkspace] {
			if Str(entry, "action") == "logs.accepted" {
				found = true
			}
		}
		f.store.mu.Unlock()
		if !found {
			t.Fatal("acceptance audit not committed before indexing")
		}
		return nil
	}
	f.s.Logs.Backend = backend
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if Str(logReliabilityRecord(t, f, "receipt", id), "state") != "indexed" || backend.writes != 1 {
		t.Fatal("restart did not reconcile")
	}
}

func TestLogWorkerQuarantinesMissingCorruptAndUnapprovedOriginals(t *testing.T) {
	for _, failure := range []string{"missing", "corrupt", "source_disabled", "author_revoked"} {
		t.Run(failure, func(t *testing.T) {
			f, backend := newLogsFixture(t)
			source, _ := enabledLogSource(t, f)
			now := time.Now().UTC()
			f.store.Clock = func() time.Time { return now }
			directory := filepath.Join(t.TempDir(), "journal")
			journal, err := logintel.NewJournal(logintel.JournalOptions{Directory: directory, Key: bytes.Repeat([]byte{9}, 32), MaxBytes: 16 << 20, MaxEvents: 100})
			if err != nil {
				t.Fatal(err)
			}
			f.s.Logs.Journal = journal
			id := logReliabilityStage(t, f, source, "integrity event", now, failure != "missing")
			switch failure {
			case "corrupt":
				if err := os.WriteFile(filepath.Join(directory, CoreWorkspace, id+".log"), []byte("corrupt"), 0600); err != nil {
					t.Fatal(err)
				}
			case "source_disabled":
				logReliabilityChange(t, f, "source", Str(source, "id"), func(record Object) { record["state"] = "disabled" })
			case "author_revoked":
				f.auth.mu.Lock()
				user := f.auth.Users[f.user.ID]
				user.Active = false
				f.auth.Users[f.user.ID] = user
				f.auth.mu.Unlock()
			}
			if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
				t.Fatal(err)
			}
			record := logReliabilityRecord(t, f, "receipt", id)
			if Str(record, "state") != "quarantined" || len(backend.events) != 0 {
				t.Fatal(record, len(backend.events))
			}
			now = now.Add(time.Hour)
			if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
				t.Fatal(err)
			}
			if Num(logReliabilityRecord(t, f, "receipt", id), "attempts") != 1 {
				t.Fatal("quarantined receipt retried")
			}
		})
	}
}

func TestLogWorkerDoesNotQuarantineLiveStaging(t *testing.T) {
	f, _ := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	id := logReliabilityStage(t, f, source, "not published yet", now, false)
	logReliabilityChange(t, f, "receipt", id, func(record Object) { record["created_at"] = Stamp(now) })
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if Str(logReliabilityRecord(t, f, "receipt", id), "state") != "staged" {
		t.Fatal("raced live publisher")
	}
}

func TestLogWorkerExpiredOrSupersededClaimCannotCommit(t *testing.T) {
	for _, mode := range []string{"expired", "superseded", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			f, base := newLogsFixture(t)
			source, token := enabledLogSource(t, f)
			now := time.Now().UTC()
			f.store.Clock = func() time.Time { return now }
			w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "event_id": "fence", "raw_message": "fenced event"})
			if w.Code != 202 {
				t.Fatal(w.Code, w.Body.String())
			}
			id := logEventID(CoreWorkspace, Str(source, "id"), "fence")
			backend := &logReliabilityBackend{logTestBackend: base}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			backend.writeHook = func(context.Context, []logintel.Event) error {
				switch mode {
				case "expired":
					now = now.Add(logClaimDuration + time.Second)
				case "superseded":
					logReliabilityChange(t, f, "receipt", id, func(record Object) { setLogClaim(record, ID(), now) })
				case "interrupted":
					cancel()
				}
				return nil
			}
			f.s.Logs.Backend = backend
			err := f.s.logCycle(ctx, CoreWorkspace)
			if mode != "interrupted" && err != nil {
				t.Fatal(err)
			}
			if Str(logReliabilityRecord(t, f, "receipt", id), "state") != "indexing" || f.s.Logs.Indexed.Load() != 0 {
				t.Fatal("stale worker committed")
			}
			if _, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id); err != nil {
				t.Fatal(err)
			}
			backend.writeHook = nil
			now = now.Add(time.Minute)
			if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
				t.Fatal(err)
			}
			if Str(logReliabilityRecord(t, f, "receipt", id), "state") != "indexed" {
				t.Fatal("expired claim not recoverable")
			}
		})
	}
}

func TestLogRuleCheckpointsResumeFailedWindowsAndSkipCompleted(t *testing.T) {
	f, base := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	now := time.Now().UTC().Truncate(time.Minute)
	f.store.Clock = func() time.Time { return now }
	rule := logReliabilityRule(t, f, source)
	backend := &logReliabilityBackend{logTestBackend: base}
	f.s.Logs.Backend = backend
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, rule); err != nil {
		t.Fatal(err)
	}
	first := logReliabilityRecord(t, f, "rule", Str(rule, "id"))
	if Str(first, "last_window_end") != Stamp(now) || len(backend.searches) != 1 {
		t.Fatal(first, backend.searches)
	}
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, first); err != nil {
		t.Fatal(err)
	}
	if len(backend.searches) != 1 {
		t.Fatal("completed window replayed")
	}
	now = now.Add(3 * time.Minute)
	base.fail = true
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, first); err != nil {
		t.Fatal(err)
	}
	failed := logReliabilityRecord(t, f, "rule", Str(rule, "id"))
	if Str(failed, "last_window_end") != Str(first, "last_window_end") || Str(failed, "pending_window_end") != Stamp(now.Add(-2*time.Minute)) || Str(failed, "execution_state") != "incomplete" {
		t.Fatal(failed)
	}
	base.fail = false
	now = now.Add(time.Minute)
	backend.searches = nil
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, failed); err != nil {
		t.Fatal(err)
	}
	finished := logReliabilityRecord(t, f, "rule", Str(rule, "id"))
	if Str(finished, "last_window_end") != Stamp(now) || len(backend.searches) != 4 {
		t.Fatal(finished, len(backend.searches))
	}
	for i, req := range backend.searches {
		if !req.To.Equal(now.Add(time.Duration(i-3) * time.Minute)) {
			t.Fatal("window gap", req)
		}
	}
}

func TestLogRuleFirstFailedWindowSurvivesRestart(t *testing.T) {
	f, base := newLogsFixture(t)
	source, _ := enabledLogSource(t, f)
	now := time.Now().UTC().Truncate(time.Minute)
	f.store.Clock = func() time.Time { return now }
	rule := logReliabilityRule(t, f, source)
	backend := &logReliabilityBackend{logTestBackend: base}
	f.s.Logs.Backend = backend
	base.fail = true
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, rule); err != nil {
		t.Fatal(err)
	}
	failed := logReliabilityRecord(t, f, "rule", Str(rule, "id"))
	if Str(failed, "pending_window_end") != Stamp(now) || Str(failed, "last_window_end") != "" {
		t.Fatal(failed)
	}
	now = now.Add(3 * time.Minute)
	base.fail = false
	backend.searches = nil
	if err := f.s.executeLogRule(context.Background(), CoreWorkspace, failed); err != nil {
		t.Fatal(err)
	}
	if len(backend.searches) != 4 || !backend.searches[0].To.Equal(now.Add(-3*time.Minute)) {
		t.Fatal("first failed window skipped", backend.searches)
	}
}

func TestLogRuleAuthorityOrLeaseChangeRejectsCommit(t *testing.T) {
	for _, mode := range []string{"author_revoked", "reviewer_revoked", "lease_expired", "definition_changed"} {
		t.Run(mode, func(t *testing.T) {
			f, base := newLogsFixture(t)
			source, _ := enabledLogSource(t, f)
			now := time.Now().UTC().Truncate(time.Minute)
			f.store.Clock = func() time.Time { return now }
			rule := logReliabilityRule(t, f, source)
			backend := &logReliabilityBackend{logTestBackend: base}
			backend.searchHook = func(ctx context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
				switch mode {
				case "author_revoked", "reviewer_revoked":
					id := f.user.ID
					if mode == "reviewer_revoked" {
						id = Str(rule, "approved_by")
					}
					f.auth.mu.Lock()
					user := f.auth.Users[id]
					user.Active = false
					f.auth.Users[id] = user
					f.auth.mu.Unlock()
				case "lease_expired":
					now = now.Add(logClaimDuration + time.Second)
				case "definition_changed":
					logReliabilityChange(t, f, "rule", Str(rule, "id"), func(record Object) { record["definition"] = Object{"name": "changed"} })
				}
				return base.Search(ctx, req)
			}
			f.s.Logs.Backend = backend
			if err := f.s.executeLogRule(context.Background(), CoreWorkspace, rule); err == nil {
				t.Fatal("unfenced rule commit accepted")
			}
			if Str(logReliabilityRecord(t, f, "rule", Str(rule, "id")), "last_window_end") != "" {
				t.Fatal("stale checkpoint committed")
			}
		})
	}
}

func TestLogWindowRejectsCursorCyclesAndSnapshotChanges(t *testing.T) {
	for _, mode := range []string{"cursor_cycle", "snapshot_changed", "incomplete"} {
		t.Run(mode, func(t *testing.T) {
			f, base := newLogsFixture(t)
			now := time.Now().UTC()
			f.store.Clock = func() time.Time { return now }
			backend := &logReliabilityBackend{logTestBackend: base}
			backend.searchHook = func(_ context.Context, req logintel.SearchRequest) (logintel.SearchResult, error) {
				page := logintel.SearchResult{Events: []logintel.Event{}, AsOf: req.AsOf, NextCursor: "a"}
				if req.Cursor == "a" {
					page.NextCursor = "b"
				}
				if mode == "snapshot_changed" && req.Cursor != "" {
					page.AsOf = req.AsOf.Add(time.Second)
				}
				if mode == "incomplete" {
					page.NextCursor = ""
				}
				return page, nil
			}
			f.s.Logs.Backend = backend
			if _, err := f.s.logWindow(context.Background(), Membership{ID: CoreWorkspace}, now.Add(-time.Hour), now); err == nil {
				t.Fatal("incomplete search considered complete")
			}
		})
	}
}

func TestLogHistorySlidingWindowsCooldownAndWorkBudget(t *testing.T) {
	start := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	rule := logintel.Rule{ID: ID(), Name: "Historical count", Version: 1, Status: "draft", WorkspaceID: CoreWorkspace, Type: "count", Threshold: 1, WindowSeconds: 120, IntervalSeconds: 60, CooldownSeconds: 180, Severity: "warning", GroupBy: []string{"hostname"}}
	events := []logintel.Event{}
	for i := 0; i < 6; i++ {
		at := start.Add(time.Duration(i)*time.Minute + 30*time.Second)
		events = append(events, logintel.Event{EventID: ID(), WorkspaceID: CoreWorkspace, Hostname: "server01", Timestamp: at, ReceivedTimestamp: at, Message: "error"})
	}
	result, err := evaluateLogHistory(context.Background(), rule, events, start, start.Add(6*time.Minute), []string{})
	if err != nil || result.Windows != 6 || len(result.Detections) != 2 || result.CooldownSuppressed != 4 {
		t.Fatal(result, err)
	}
	rule.IntervalSeconds = 1
	if _, err := evaluateLogHistory(context.Background(), rule, nil, start, start.Add(24*time.Hour), nil); !errors.Is(err, logintel.ErrRuleBudget) {
		t.Fatal("unbounded historical work", err)
	}
}
