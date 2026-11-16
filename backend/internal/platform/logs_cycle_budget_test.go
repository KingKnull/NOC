package platform

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/logintel"
)

func logCycleBacklog(t *testing.T, f *fixture, source Object, token string, count int) {
	t.Helper()
	for start := 0; start < count; start += 25 {
		items := []Object{}
		for n := start; n < min(start+25, count); n++ {
			items = append(items, Object{"event_id": fmt.Sprint(n), "raw_message": "labelled bounded worker development event"})
		}
		w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": items})
		if w.Code != 202 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestLogCycleDrainsBoundedMultipleBatchesAndLeavesBacklog(t *testing.T) {
	f, base := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	logCycleBacklog(t, f, source, token, 100)
	backend := &logReliabilityBackend{logTestBackend: base}
	f.s.Logs.Backend = backend
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if len(base.events) != 80 || backend.writes != 4 {
		t.Fatal("cycle did not progress beyond20 while preserving80 bound", len(base.events), backend.writes)
	}
	for _, size := range backend.batchSizes {
		if size > 20 {
			t.Fatal("individual batch unbounded", size)
		}
	}
	var pending int
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows, err := tx.logPage(context.Background(), "receipt", "accepted", "", Membership{}, 200)
		pending = len(rows)
		return err
	}); err != nil || pending != 20 {
		t.Fatal("remaining backlog lost", pending, err)
	}
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil || len(base.events) != 100 {
		t.Fatal("follow-up cycle failed", len(base.events), err)
	}
}

func TestLogCycleRechecksRevokedSourceAcrossFollowupBatches(t *testing.T) {
	x := newEnrolledLogsFixture(t)
	f := x.f
	base := f.s.Logs.Backend.(*logTestBackend)
	raw := []byte{}
	for n := 0; n < 60; n++ {
		raw = append(raw, []byte(fmt.Sprintf("labelled native development event %d\n", n))...)
	}
	if err := os.WriteFile(x.path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	queue, err := logcollector.Open(x.options)
	if err != nil {
		t.Fatal(err)
	}
	defer queue.Close()
	reader, err := logcollector.NewFileReader(queue, x.local.Logs.Files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if n, err := reader.Poll(context.Background(), time.Now(), 100); err != nil || n != 60 {
		t.Fatal("native original capture", n, err)
	}
	events, err := queue.Pending(100)
	if err != nil || len(events) != 60 {
		t.Fatal(err, len(events))
	}
	for start := 0; start < len(events); start += 8 {
		if ack, err := x.client.SendLogs(context.Background(), events[start:min(start+8, len(events))]); err != nil || len(ack) != min(8, len(events)-start) {
			t.Fatal("native original acceptance", len(ack), err)
		}
	}
	backend := &logReliabilityBackend{logTestBackend: base}
	backend.writeHook = func(context.Context, []logintel.Event) error {
		logReliabilityChange(t, f, "source", x.options.SourceID, func(row Object) { row["state"] = "disabled" })
		return nil
	}
	f.s.Logs.Backend = backend
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if backend.writes != 1 || f.s.Logs.Indexed.Load() != 0 {
		t.Fatal("revoked source accepted later batch", backend.writes, f.s.Logs.Indexed.Load())
	}
	for _, event := range events {
		id := logEventID(CoreWorkspace, x.options.SourceID, event.EventID)
		r := logReliabilityRecord(t, f, "receipt", id)
		if Str(r, "state") != "quarantined" {
			t.Fatal("revoked receipt not quarantined", event.EventID, r)
		}
		if _, err := f.s.Logs.Journal.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id); err != nil {
			t.Fatal("revocation lost original", err)
		}
	}
}

func TestLogCycleIndexDeadlineStillLetsDueRuleRun(t *testing.T) {
	f, base := newLogsFixture(t)
	source, token := enabledLogSource(t, f)
	logCycleBacklog(t, f, source, token, 40)
	rule := logReliabilityRule(t, f, source)
	backend := &logReliabilityBackend{logTestBackend: base}
	backend.writeHook = func(ctx context.Context, _ []logintel.Event) error { <-ctx.Done(); return ctx.Err() }
	f.s.Logs.Backend = backend
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	if err := f.s.logCycle(ctx, CoreWorkspace); err == nil {
		t.Fatal("exhausted indexing budget reported success")
	}
	if ctx.Err() != nil || time.Since(start) > 12*time.Second || backend.writes != 1 || len(backend.searches) != 1 {
		t.Fatal("index consumed rule deadline or attempted another batch", ctx.Err(), time.Since(start), backend.writes, len(backend.searches))
	}
	if Str(logReliabilityRecord(t, f, "rule", Str(rule, "id")), "last_window_end") == "" {
		t.Fatal("due rule made no progress after index timeout")
	}
	if f.s.Logs.Indexed.Load() != 0 {
		t.Fatal("unconfirmed indexing counted as complete")
	}
}
