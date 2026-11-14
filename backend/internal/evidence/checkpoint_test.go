package evidence

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
)

func eid(n int) string { return fmt.Sprintf("70000000-0000-4000-8000-%012d", n) }
func fixturePayload(t *testing.T) Payload {
	t.Helper()
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	d := Record{"data_owner_id": eid(2), "effective_at": now.Format(time.RFC3339), "inventory_payload_days": 1, "monitoring_evidence_days": 730, "operational_evidence_days": 730, "audit_days": 1095, "backup_days": 30}
	raw, _ := Canonical(d)
	policy := Record{"id": eid(3), "version": 2, "state": "approved", "definition": d, "definition_hash": Hash(raw), "requester_id": eid(1), "approved_by": eid(2)}
	manifest := Record{"operation": "inventory_payload_compaction", "policy_id": eid(3), "policy_version": 2, "policy_definition_hash": Hash(raw), "created_at": now.Format(time.RFC3339), "expires_at": now.Add(30 * time.Minute).Format(time.RFC3339), "cutoff": now.Add(-24 * time.Hour).Format(time.RFC3339), "snapshots": []Record{{"snapshot_id": eid(5), "connector_id": eid(6), "state": "completed", "completed_at": now.Add(-48 * time.Hour).Format(time.RFC3339), "batches": []Record{{"batch_index": 0, "payload_hash": Hash([]byte("original source batch")), "item_count": 2}}}}, "batch_count": 1, "item_count": 2}
	raw, _ = Canonical(manifest)
	run := Record{"id": eid(4), "version": 3, "state": "executed", "requester_id": eid(1), "approved_by": eid(2), "approved_hash": Hash(raw), "policy_id": eid(3), "policy_version": 2, "manifest": manifest, "manifest_hash": Hash(raw), "ledger_id": eid(7)}
	ledger := Record{"id": eid(7), "sequence": 1, "run_id": eid(4), "manifest_hash": Hash(raw), "executed_by": eid(2), "executed_at": now.Format(time.RFC3339), "batch_count": 1, "item_count": 2, "previous_hash": "", "ledger_hash": Hash([]byte("1:" + eid(9) + ":" + eid(4) + ":" + Hash(raw) + ":" + eid(2) + ":")), "operation": "inventory_payload_compaction"}
	for _, r := range []Record{policy, run} {
		r["created_at"] = now.Format(time.RFC3339)
		r["updated_at"] = now.Format(time.RFC3339)
		r["reason"] = "Reviewed evidence"
	}
	policy["name"] = "Retention"
	policy["approved_at"] = now.Format(time.RFC3339)
	run["approved_at"] = now.Format(time.RFC3339)
	run["executed_at"] = now.Format(time.RFC3339)
	run["execution_reason"] = "Approved historical cleanup"
	p := Payload{SchemaVersion: 1, DatabaseSchema: 18, InstallationID: eid(8), CaptureID: eid(10), CapturedAt: now.Format(time.RFC3339), CapturedBy: eid(1), Reason: "Reviewed retained evidence", SourceCursor: 20, Workspace: Workspace{ID: eid(9), Name: "Local network", State: "suspended", Version: 2}, Members: []Member{{UserID: eid(1), IdentityHash: Hash([]byte("identity-1")), Active: true, Role: "admin", Sites: []string{}}, {UserID: eid(2), IdentityHash: Hash([]byte("identity-2")), Active: true, Role: "admin", Sites: []string{}}}, Credentials: []Credential{{ConnectorID: eid(6), Active: false}}, Policies: []Record{policy}, Runs: []Record{run}, Ledger: []Record{ledger}, Holds: []Record{}, History: []Record{}}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	return p
}
func clonedPayload(t *testing.T, p Payload) Payload {
	raw, _ := json.Marshal(p)
	var out Payload
	if err := Strict(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func signedFixture(t *testing.T) (Verified, ed25519.PublicKey, []byte) {
	t.Helper()
	p := fixturePayload(t)
	source, err := NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	at, _ := time.Parse(time.RFC3339, p.CapturedAt)
	raw, err := Seal(source, priv, at)
	if err != nil {
		t.Fatal(err)
	}
	v, err := Verify(raw, pub, Hash(raw), at)
	if err != nil {
		t.Fatal(err)
	}
	return v, pub, raw
}
func TestCheckpointSeparateTrustPinAndTamperRejection(t *testing.T) {
	v, pub, raw := signedFixture(t)
	at, _ := time.Parse(time.RFC3339, v.Payload.CapturedAt)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := Verify(raw, other, Hash(raw), at); err == nil {
		t.Fatal("wrong trust key accepted")
	}
	if _, err := Verify(raw, pub, strings.Repeat("a", 64), at); err == nil {
		t.Fatal("independent digest omitted")
	}
	var envelope Envelope
	_ = Strict(raw, &envelope)
	envelope.SignedAt = at.Add(time.Second).Format(time.RFC3339)
	changed, _ := json.Marshal(envelope)
	if _, err := Verify(changed, pub, Hash(changed), at); err == nil {
		t.Fatal("signature context tamper accepted")
	}
	payload := clonedPayload(t, v.Payload)
	payload.Reason = "altered"
	envelope.Payload, _ = json.Marshal(payload)
	changed, _ = json.Marshal(envelope)
	if _, err := Verify(changed, pub, Hash(changed), at); err == nil {
		t.Fatal("payload tamper accepted")
	}
	if _, err := Verify(raw, pub, Hash(raw), at.Add(-time.Hour)); err == nil {
		t.Fatal("future checkpoint accepted")
	}
}
func TestCheckpointRejectsAmbiguousOrUnsupportedEvidence(t *testing.T) {
	for _, raw := range []string{`{"schema_version":1,"schema_version":2}`, `{"x":{"same":1,"same":2}}`, `{} {}`, `[] true`} {
		var value any
		if Strict([]byte(raw), &value) == nil {
			t.Fatal("ambiguous JSON accepted", raw)
		}
	}
	p := fixturePayload(t)
	p.Policies[0]["credential_token"] = "do not export"
	if p.Validate() == nil {
		t.Fatal("unrecognized credential body accepted")
	}
	p = fixturePayload(t)
	p.History = []Record{{"id": eid(11), "sequence": 2, "actor_id": eid(1), "recorded_at": p.CapturedAt}}
	if p.Validate() == nil {
		t.Fatal("partial history accepted")
	}
	p = fixturePayload(t)
	p.Ledger = nil
	if p.Validate() == nil {
		t.Fatal("executed run without ledger accepted")
	}
	p = fixturePayload(t)
	p.Ledger[0]["previous_hash"] = strings.Repeat("a", 64)
	if p.Validate() == nil {
		t.Fatal("chain discontinuity accepted")
	}
}
func TestCheckpointCanonicalRoundTripBoundsAndExactProofs(t *testing.T) {
	p := fixturePayload(t)
	source, err := NewSource(p)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.MarshalIndent(source, "", "  ")
	read, err := ParseSource(raw)
	if err != nil || read.PayloadSHA256 != source.PayloadSHA256 {
		t.Fatal("canonical round trip", err)
	}
	p = clonedPayload(t, p)
	b := array(array(nested(p.Runs[0], "manifest"), "snapshots")[0], "batches")[0]
	b["batch_index"] = json.Number("0.5")
	snap := array(nested(p.Runs[0], "manifest"), "snapshots")
	snap[0]["batches"] = []Record{b}
	nested(p.Runs[0], "manifest")["snapshots"] = snap
	if p.Validate() == nil {
		t.Fatal("fractional batch identity accepted")
	}
	p = fixturePayload(t)
	p.Members = make([]Member, MaxRecords+1)
	if p.Validate() == nil {
		t.Fatal("partial/budget checkpoint accepted")
	}
	var generic any
	if Strict(make([]byte, MaxBytes+1), &generic) == nil {
		t.Fatal("unbounded evidence accepted")
	}
}
func TestEvidenceAtomicPrivateWriteAndSymlinkRejection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "checkpoint.json")
	if err := Write(path, []byte("checkpoint")); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	if Write(path, []byte("overwrite")) == nil {
		t.Fatal("evidence overwrite accepted")
	}
	raw, _ := os.ReadFile(path)
	if string(raw) != "checkpoint" {
		t.Fatal("overwrite changed evidence")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(link); err == nil {
		t.Fatal("symlink checkpoint accepted")
	}
}
func targetFixture(v Verified) Target {
	return Target{DatabaseSchema: 18, InstallationID: v.Payload.InstallationID, WorkspaceID: v.Payload.Workspace.ID, WorkspaceState: "suspended", Cursor: 10, Members: append([]Member{}, v.Payload.Members...), Credentials: []Credential{{ConnectorID: eid(6), Active: true}}, Policies: []Record{}, Holds: []Record{}, Runs: []Record{}, Ledger: []Record{}, Batches: []Batch{{SnapshotID: eid(5), ConnectorID: eid(6), Index: 0, PayloadHash: Hash([]byte("original source batch")), ItemCount: 2}}, Targets: map[string][]string{}}
}

func TestRecoveryAuthenticatedProvenanceAndExplicitSchemaBridge(t *testing.T) {
	v, _, _ := signedFixture(t)
	raw, err := v.AuthenticatedCheckpoint()
	if err != nil || Hash(raw) != v.EnvelopeSHA256 {
		t.Fatal("original checkpoint lost", err)
	}
	raw[0] = '!'
	if _, err := v.AuthenticatedCheckpoint(); err != nil {
		t.Fatal("caller changed retained signed bytes", err)
	}
	fabricated := Verified{Payload: v.Payload, PayloadSHA256: v.PayloadSHA256, EnvelopeSHA256: v.EnvelopeSHA256, KeyID: v.KeyID, SignedAt: v.SignedAt}
	if _, err := fabricated.AuthenticatedCheckpoint(); err == nil {
		t.Fatal("fabricated provenance accepted")
	}
	target := targetFixture(v)
	target.DatabaseSchema = 19
	if plan, err := BuildPlan(v, target); err != nil || !plan.Compatible {
		t.Fatal("explicit 018 to 019 bridge rejected", err, plan)
	}
	target.DatabaseSchema = dbschema.Current + 1
	if _, err := BuildPlan(v, target); err == nil {
		t.Fatal("unknown schema bridge accepted")
	}
	v.Payload.Reason = "Changed signed statement"
	canonical, _ := Canonical(v.Payload)
	v.PayloadSHA256 = Hash(canonical)
	if _, err := v.AuthenticatedCheckpoint(); err == nil {
		t.Fatal("changed metadata retained signature provenance")
	}
}
func TestRecoveryPlanExactDeletionProofNoMutationsAndScopeIntersection(t *testing.T) {
	v, _, _ := signedFixture(t)
	target := targetFixture(v)
	v.Payload.Members[1].Role = "operator"
	v.Payload.Members[1].Sites = []string{"east"}
	raw, _ := Canonical(v.Payload)
	v.PayloadSHA256 = Hash(raw)
	target.Members[1].Sites = []string{"east", "west"}
	before, _ := Canonical(target)
	plan, err := BuildPlan(v, target)
	after, _ := Canonical(target)
	if err != nil || !plan.Compatible || plan.ApplySupported || plan.Mode != "dry_run_only" || string(before) != string(after) {
		t.Fatal("not a read-only plan", plan, err)
	}
	kinds := map[string]Action{}
	for _, a := range plan.Actions {
		kinds[a.Kind] = a
	}
	if kinds["reapply_inventory_compaction"].RunID != eid(4) || kinds["restrict_membership"].Role != "operator" || len(kinds["restrict_membership"].SiteScope) != 1 || kinds["revoke_restored_credential"].ID != eid(6) {
		t.Fatal(plan)
	}
	target.Members[1].IdentityHash = Hash([]byte("reused user id"))
	plan, err = BuildPlan(v, target)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range plan.Actions {
		if a.Kind == "revoke_membership" && a.ID == eid(2) {
			found = true
		}
	}
	if !found {
		t.Fatal("identity mismatch retained access")
	}
}

func TestRecoveryPlanRetainedHistoryPrefixRejectsChangesDuplicatesAndGaps(t *testing.T) {
	v, _, _ := signedFixture(t)
	for i := 1; i <= 2; i++ {
		v.Payload.History = append(v.Payload.History, Record{"id": eid(20 + i), "sequence": i, "actor_id": eid(2), "actor": "Independent owner", "action": "run.executed", "resource_id": eid(4), "resource_version": 3, "recorded_at": v.Payload.CapturedAt, "state": "executed"})
	}
	raw, _ := Canonical(v.Payload)
	v.PayloadSHA256 = Hash(raw)
	target := targetFixture(v)
	target.History = []Record{v.Payload.History[0]}
	if plan, err := BuildPlan(v, target); err != nil || !plan.Compatible {
		t.Fatal("exact history prefix rejected", err, plan)
	}
	for _, rows := range [][]Record{
		{v.Payload.History[1]},
		{v.Payload.History[0], v.Payload.History[0]},
		{{"id": eid(21), "sequence": 1, "actor_id": eid(1), "actor": "Changed owner", "action": "run.executed", "resource_id": eid(4), "resource_version": 3, "recorded_at": v.Payload.CapturedAt, "state": "executed"}},
	} {
		target.History = rows
		if plan, err := BuildPlan(v, target); err != nil || plan.Compatible {
			t.Fatal("changed/gapped/duplicate history accepted", err, plan)
		}
	}
}
func TestRecoveryPlanRejectsWrongDomainChangedProofNewerTargetAndMissingHolds(t *testing.T) {
	v, _, _ := signedFixture(t)
	target := targetFixture(v)
	target.Policies = clonedPayload(t, v.Payload).Policies
	target.Policies[0]["version"] = 1
	nested(target.Policies[0], "definition")["inventory_payload_days"] = 2
	changed, err := BuildPlan(v, target)
	if err != nil || changed.Compatible {
		t.Fatal("older restored definition tampered under an unchanged stored hash", changed, err)
	}
	target = targetFixture(v)
	target.InstallationID = eid(99)
	if _, err := BuildPlan(v, target); err == nil {
		t.Fatal("wrong installation accepted")
	}
	target = targetFixture(v)
	target.Batches[0].PayloadHash = Hash([]byte("changed source body"))
	target.Cursor = 21
	target.WorkspaceState = "active"
	plan, err := BuildPlan(v, target)
	if err != nil || plan.Compatible || len(plan.Blockers) != 3 {
		t.Fatal(plan, err)
	}
	target = targetFixture(v)
	v.Payload.Holds = []Record{{"id": eid(12), "version": 1, "target_kind": "asset", "target_id": eid(13), "state": "active", "placed_by": eid(1), "created_at": v.Payload.CapturedAt, "updated_at": v.Payload.CapturedAt, "placed_at": v.Payload.CapturedAt, "reason": "Preserve", "case_ref": "CASE-13"}}
	raw, _ := Canonical(v.Payload)
	v.PayloadSHA256 = Hash(raw)
	plan, err = BuildPlan(v, target)
	if err != nil || plan.Compatible || len(plan.Blockers) != 1 {
		t.Fatal("missing held target", plan, err)
	}
}
func TestRecoveryPlanRecognizesAbsenceAndAppliedLedgerAndRejectsGaps(t *testing.T) {
	v, _, _ := signedFixture(t)
	target := targetFixture(v)
	target.Batches = nil
	plan, err := BuildPlan(v, target)
	if err != nil || !plan.Compatible || plan.AbsentDeletedBatches != 1 {
		t.Fatal(plan, err)
	}
	target = targetFixture(v)
	target.Batches[0].CompactedRunID = eid(4)
	target.Policies = v.Payload.Policies
	target.Runs = v.Payload.Runs
	target.Ledger = v.Payload.Ledger
	plan, err = BuildPlan(v, target)
	if err != nil || !plan.Compatible || plan.AlreadyCompactedBatches != 1 {
		t.Fatal(plan, err)
	}
	target.Ledger = append(target.Ledger, target.Ledger[0])
	plan, err = BuildPlan(v, target)
	if err != nil || plan.Compatible {
		t.Fatal("duplicate/gapped restored ledger accepted", plan, err)
	}
}
