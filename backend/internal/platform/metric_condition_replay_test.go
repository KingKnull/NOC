package platform

import (
	"bytes"
	"context"
	"testing"
	"time"
)

// rejectionEvidence returns the recorded rejection reasons for one rule, keyed by
// the rejected sample's identity hash, plus the rejected-audit count.
func rejectionEvidence(t *testing.T, f *fixture, ruleKey string) (map[string]string, int) {
	t.Helper()
	out := map[string]string{}
	count := 0
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for _, entry := range tx.mem.Audit[CoreWorkspace] {
			if Str(entry, "action") != "condition.evidence_rejected" {
				continue
			}
			// The payload has been through a JSON round-trip, so it is a plain
			// map rather than an Object: asserting to Object would silently make
			// every entry look like a different rule.
			data, _ := entry["data"].(map[string]interface{})
			if Str(Object(data), "rule_key") != ruleKey {
				continue
			}
			count++
			out[Str(Object(data), "sample_hash")] = Str(Object(data), "reason")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return out, count
}

func conditionState(t *testing.T, f *fixture, key string) Object {
	t.Helper()
	source := conditionSource(t, f)
	return metricState(monitoringProfile(source, "condition_states")[key])
}

// TestTEL021DelayedAndDuplicateSamplesAreRecorded covers the acceptance contract
// for TEL-021 on the live ingest path rather than only inside the backtest: a
// delayed sample and a duplicate replay are both *recorded as rejected* instead of
// vanishing. A dropped sample and a sample that never arrived are different facts,
// and before this change the live path answered 204 with no evidence at all for
// either, so an operator could not tell them apart.
//
// The evidence is the audit trail, not sampled state: `trust_state` is a verdict
// about the evidence the detector is relying on, so a rejected transport sample
// must not overwrite it.
func TestTEL021DelayedAndDuplicateSamplesAreRecorded(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())

	// Accept a sample at the policy's own approved_at, then advance the accepted
	// watermark so a later arrival can be genuinely out of order.
	conditionSend(t, f, source, token, now, 0, 15)
	newest := now.Add(90 * time.Second)
	*now = newest
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 12)); r.Code != 204 {
		t.Fatal("current sample refused", r.Code, r.Body.String())
	}
	accepted := conditionState(t, f, "cpu_idle")
	if Str(accepted, "trust_state") != "current" {
		t.Fatalf("ordered sample not trusted: %q", Str(accepted, "trust_state"))
	}

	// A delayed sample: older than the accepted watermark but still inside the
	// policy window, so it is evaluable evidence that arrived too late.
	delayed := now.Add(-60 * time.Second)
	if r := f.sendTelegraf(token, conditionBatch(source, delayed, 5)); r.Code != 204 {
		t.Fatal("delayed sample refused by transport", r.Code, r.Body.String())
	}
	// The detector's verdict about the evidence it relies on must be unchanged: a
	// late arrival is not new evidence about being trustworthy.
	if state := conditionState(t, f, "cpu_idle"); !bytes.Equal(Marshal(accepted), Marshal(state)) {
		t.Fatalf("delayed sample changed sampled state: %q -> %q", Str(accepted, "trust_state"), Str(state, "trust_state"))
	}

	// An exact replay of evidence already accepted must be recorded too, and must
	// leave sampled state byte for byte identical.
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 12)); r.Code != 204 {
		t.Fatal("replay refused by transport", r.Code, r.Body.String())
	}
	if state := conditionState(t, f, "cpu_idle"); !bytes.Equal(Marshal(accepted), Marshal(state)) {
		t.Fatal("duplicate replay changed sampled state")
	}

	rejected, count := rejectionEvidence(t, f, "cpu_idle")
	if count != 2 {
		t.Fatalf("want one audit record per rejected sample, got %d: %v", count, rejected)
	}
	reasons := map[string]bool{}
	for _, reason := range rejected {
		reasons[reason] = true
	}
	if !reasons["out_of_order"] || !reasons["exact_replay"] {
		t.Fatalf("delayed and replayed samples were not distinguished in audit: %v", rejected)
	}
}

// TestTEL021ReplayCannotClearUncertainty proves a replay cannot erase a recorded
// refusal. The sample is refused once and recorded once; the retry is de-duplicated
// rather than dropped, so a collector retrying a rejected batch cannot grow the
// audit without bound while the refusal itself stays visible.
func TestTEL021ReplayCannotClearUncertainty(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())
	uncertain := conditionBatch(source, *now, 5)
	uncertain.Metrics[0].Tags["unexpected_resource"] = "other"
	if r := f.sendTelegraf(token, uncertain); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	refused := conditionState(t, f, "cpu_idle")
	if Str(refused, "trust_state") != "unsupported_identity_tags" {
		t.Fatalf("unexpected identity tags were trusted: %q", Str(refused, "trust_state"))
	}
	if r := f.sendTelegraf(token, uncertain); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	if state := conditionState(t, f, "cpu_idle"); Str(state, "trust_state") != "unsupported_identity_tags" {
		t.Fatal("replay removed uncertainty")
	}
	if state := conditionState(t, f, "cpu_idle"); !bytes.Equal(Marshal(refused), Marshal(state)) {
		t.Fatal("replay changed sampled state")
	}
	if _, count := rejectionEvidence(t, f, "cpu_idle"); count != 1 {
		t.Fatalf("a retried refusal was recorded %d times, want 1", count)
	}
}

// TestTEL021StaleEvidenceCannotClearOccurrence covers the second half of the
// acceptance line: stale evidence cannot clear a current occurrence. A breach is
// fired, then a clear-valued sample arrives late; the occurrence must survive it.
func TestTEL021StaleEvidenceCannotClearOccurrence(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())
	// Fire: value 5 is below the fire threshold of 10 for longer than 120 s.
	breachAt := *now
	if r := f.sendTelegraf(token, conditionBatch(source, breachAt, 5)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	*now = breachAt.Add(130 * time.Second)
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 5)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	state := conditionState(t, f, "cpu_idle")
	if Str(state, "phase") != "firing" || Str(state, "alert_id") == "" {
		t.Fatalf("sustained breach did not fire: phase=%q", Str(state, "phase"))
	}
	alertID := Str(state, "alert_id")

	// A clear-valued sample arrives late, from before the newest accepted sample.
	// Accepting it would end an occurrence using evidence about a moment that has
	// already been superseded.
	if r := f.sendTelegraf(token, conditionBatch(source, breachAt.Add(100*time.Second), 90)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	state = conditionState(t, f, "cpu_idle")
	if Str(state, "alert_id") != alertID || Str(state, "phase") != "firing" {
		t.Fatalf("stale evidence cleared the occurrence: alert_id=%q phase=%q", Str(state, "alert_id"), Str(state, "phase"))
	}
	alerts := conditionAlerts(t, f)
	if len(alerts) != 1 || Str(alerts[0], "state") == "recovered" {
		t.Fatalf("stale evidence resolved the alert: %v", alerts)
	}
	rejected, count := rejectionEvidence(t, f, "cpu_idle")
	if count != 1 {
		t.Fatalf("the late clear-valued sample was not recorded: %v", rejected)
	}
}

// TestTEL021ReplaySurvivesRestart proves replays stay refused when the process is
// replaced: the accepted evidence is persisted, so a restart cannot be used to
// re-admit a duplicate or a delayed sample - and the replay is recorded again
// rather than becoming invisible.
func TestTEL021ReplaySurvivesRestart(t *testing.T) {
	f, source, token, now := conditionFixture(t, numericRule())
	conditionSend(t, f, source, token, now, 0, 15)
	*now = now.Add(90 * time.Second)
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 12)); r.Code != 204 {
		t.Fatal(r.Code, r.Body.String())
	}
	before := conditionState(t, f, "cpu_idle")
	acceptedAt, acceptedHash := Str(before, "last_sample_at"), Str(before, "last_sample_hash")

	// Restart: build a new server over the same store, exactly as a process
	// replacement would, and route requests through it. The memory store keeps
	// connector credentials and the telemetry adapter in server-local fields (the
	// durable Postgres credential path lives in connector_credentials and is
	// covered by the live tests), so those two are carried across as a real restart
	// would; all detector state has to be rebuilt from the store itself.
	previous := f.s
	previous.mu.Lock()
	credential := previous.credential[f.connector]
	previous.mu.Unlock()
	server, err := NewServer(context.Background(), Config{Dev: true, AuthMode: "local", PublicURL: "http://noc.test"}, f.store, f.auth)
	if err != nil {
		t.Fatal(err)
	}
	server.mu.Lock()
	server.credential[f.connector] = credential
	server.mu.Unlock()
	server.Telemetry = previous.Telemetry
	f.s = server
	defer func() { f.s = previous }()

	// Replay the already-accepted sample, then deliver a delayed one.
	if r := f.sendTelegraf(token, conditionBatch(source, *now, 12)); r.Code != 204 {
		t.Fatal("replay after restart refused by transport", r.Code, r.Body.String())
	}
	if r := f.sendTelegraf(token, conditionBatch(source, now.Add(-60*time.Second), 5)); r.Code != 204 {
		t.Fatal("delayed sample after restart refused by transport", r.Code, r.Body.String())
	}
	if state := conditionState(t, f, "cpu_idle"); !bytes.Equal(Marshal(before), Marshal(state)) {
		t.Fatalf("restart replay disturbed accepted evidence: %q -> %q", acceptedAt, Str(conditionState(t, f, "cpu_idle"), "last_sample_at"))
	}
	if got := Str(conditionState(t, f, "cpu_idle"), "last_sample_at"); got != acceptedAt || Str(conditionState(t, f, "cpu_idle"), "last_sample_hash") != acceptedHash {
		t.Fatalf("restart lost accepted evidence: %q", got)
	}
	rejected, count := rejectionEvidence(t, f, "cpu_idle")
	if count != 2 {
		t.Fatalf("replay or delay after restart was admitted silently: %v", rejected)
	}
	reasons := map[string]bool{}
	for _, reason := range rejected {
		reasons[reason] = true
	}
	if !reasons["exact_replay"] || !reasons["out_of_order"] {
		t.Fatalf("replay and delay after restart were not distinguished: %v", rejected)
	}
}
