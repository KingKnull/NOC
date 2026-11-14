package platform

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

type networkUnavailableIndex struct{ *logTestBackend }

func (b networkUnavailableIndex) Get(context.Context, logintel.Scope, string) (logintel.Event, error) {
	return logintel.Event{}, logintel.ErrBackendUnavailable
}

type networkReplayAuthorityRace struct {
	logintel.Backend
	revoke func()
}

func (b networkReplayAuthorityRace) Get(context.Context, logintel.Scope, string) (logintel.Event, error) {
	b.revoke()
	return logintel.Event{}, logintel.ErrEventNotFound
}

func TestNetworkIndexedReplayRestoresMissingCopyAndPreservesFreshness(t *testing.T) {
	f, backend := newLogsFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source, token, profile := enabledNetworkSource(t, f, "zeek", now)
	r := netRecord(profile, "conn", now)
	item := ingestNetworkTest(t, f, source, token, "one", r)
	id := Str(item, "receipt_id")
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	var before Object
	f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		before, _ = tx.logGet(context.Background(), "source", Str(source, "id"))
		return nil
	})
	backend.mu.Lock()
	delete(backend.events, CoreWorkspace+"/"+id)
	backend.mu.Unlock()
	// Backend unavailability is ambiguous; it must not become a missing-copy
	// claim or prevent acknowledgment of the retained exact accepted original.
	f.s.Logs.Backend = networkUnavailableIndex{backend}
	item = ingestNetworkTest(t, f, source, token, "one", r)
	if Str(item, "state") != "indexed" || item["duplicate"] != true {
		t.Fatal("unavailable index altered receipt acceptance")
	}
	f.s.Logs.Backend = backend
	item = ingestNetworkTest(t, f, source, token, "one", r)
	if Str(item, "state") != "accepted" || item["duplicate"] != true || Str(item, "receipt_id") != id {
		t.Fatal("exact replay did not schedule missing copy")
	}
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	got, err := backend.Get(context.Background(), logintel.Scope{WorkspaceID: CoreWorkspace}, id)
	var fields Object
	_ = json.Unmarshal(Marshal(got.StructuredFields["fields"]), &fields)
	if err != nil || Str(fields, "orig_bytes") != "9007199254740993" {
		t.Fatal("missing copy not restored exactly", err)
	}
	f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		after, e := tx.logGet(context.Background(), "source", Str(source, "id"))
		if e != nil {
			return e
		}
		if Num(after, "received_events") != Num(before, "received_events") || Str(after, "last_received_at") != Str(before, "last_received_at") {
			t.Fatal("index repair advanced source freshness/count")
		}
		rows, e := tx.networkReceipts(context.Background(), Str(source, "id"))
		if e != nil {
			return e
		}
		if len(rows) != 1 || Str(rows[0], "state") != "indexed" {
			t.Fatal("repair duplicated receipt")
		}
		return nil
	})
}

func TestNetworkIndexReplayRechecksAuthorityAfterMissingReadback(t *testing.T) {
	f, backend := newLogsFixture(t)
	now := time.Now().UTC()
	source, token, profile := enabledNetworkSource(t, f, "zeek", now)
	r := netRecord(profile, "conn", now)
	item := ingestNetworkTest(t, f, source, token, "one", r)
	if err := f.s.logCycle(context.Background(), CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	f.s.Logs.Backend = networkReplayAuthorityRace{Backend: backend, revoke: func() {
		var current Object
		if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
			var e error
			current, e = tx.logGet(context.Background(), "source", Str(source, "id"))
			return e
		}); err != nil {
			t.Fatal(err)
		}
		w := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/logs/sources/"+Str(source, "id")+"/disable", Object{"reason": "Revoke during missing-index check"}, Num(current, "version"), true)
		if w.Code != 200 {
			t.Fatal("source revocation failed", w.Code)
		}
	}}
	w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []Object{{"event_id": "one", "event": r}}})
	if w.Code != 207 || Num(decodeObject(t, w), "accepted") != 0 {
		t.Fatal("revoked replay was accepted", w.Code)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		current, e := tx.logGet(context.Background(), "receipt", Str(item, "receipt_id"))
		if e != nil {
			return e
		}
		if Str(current, "state") != "indexed" {
			t.Fatal("revoked replay scheduled index repair")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
