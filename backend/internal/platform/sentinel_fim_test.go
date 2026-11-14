package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

// All paths and file observations in this file are explicitly synthetic local
// fixtures. These tests neither read nor mutate the named host files.
const fimTestManaged = "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nfile_integrity:\n  enabled: true\n  files:\n    - {id: atlas-config, path: /etc/aether/atlas.conf}\n    - {id: atlas-unit, path: /etc/systemd/system/aether.service}\n"

type fimEndpointFixture struct {
	f                *fixture
	client           *sentinel.Client
	queue            *sentinel.RecordOutbox
	agent, hash      string
	policy, approver string
	reviewer         Principal
	cookie           *http.Cookie
}

func fimEndpoint(t *testing.T) *fimEndpointFixture {
	t.Helper()
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	var asset Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		var err error
		asset, err = tx.Get(context.Background(), "assets", f.asset)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/enrollments"
	r := f.keyed(base, Object{"asset_id": f.asset, "site": asset["site"], "hostname": "fim-fixture-host", "configuration_yaml": fimTestManaged}, 0, ID())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	proposal := decodeObject(t, r)
	approver := f.coverage(t)
	restore := f.asUser(t, approver)
	r = f.do("POST", base+"/"+Str(proposal, "id")+"/approve", Object{}, 0, true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	cfg := sentinelEndpointConfig(t, host, trust)
	tokenPath := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokenPath, []byte(Str(decodeObject(t, r), "enrollment_token")), 0600); err != nil {
		t.Fatal(err)
	}
	enrolled, err := sentinel.Enroll(context.Background(), cfg, tokenPath, "fim-fixture-host")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := sentinel.LoadIdentity(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { identity.Close() })
	client, err := sentinel.NewClient(cfg, identity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	q, err := sentinel.OpenOutbox(sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "samples"), MaxBytes: 16 << 20, MaxEvents: 32, ReserveBytes: 1 << 20}, enrolled.AgentID, identity.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	records, err := sentinel.OpenRecordOutbox(sentinel.QueueConfig{Directory: filepath.Join(t.TempDir(), "records"), MaxBytes: 16 << 20, MaxEvents: 32, ReserveBytes: 1 << 20}, enrolled.AgentID, q.ProducerID(), identity.CertificateSHA256, identity.History())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { records.Close() })
	managed, _, err := sentinel.ParseManagedConfig([]byte(fimTestManaged))
	if err != nil {
		t.Fatal(err)
	}
	reviewer, cookie := logsReviewer(t, f)
	return &fimEndpointFixture{f: f, client: client, queue: records, agent: enrolled.AgentID, hash: enrolled.ConfigSHA256, policy: managed.FileIntegrity.ScopeSHA256(), approver: approver, reviewer: reviewer, cookie: cookie}
}

func fimTestFiles() []sentinelrecords.FIMEntry {
	return []sentinelrecords.FIMEntry{
		{ID: "atlas-config", Path: "/etc/aether/atlas.conf", State: "present", ParentDevice: "1", ParentInode: "2", Device: "1", Inode: "3", Size: "20", UID: "0", GID: "0", LinkCount: "1", Mode: "0644", ModifiedAt: "2026-11-15T00:00:00Z", ChangedAt: "2026-11-15T00:00:00Z", SHA256: strings.Repeat("a", 64)},
		{ID: "atlas-unit", Path: "/etc/systemd/system/aether.service", State: "present", ParentDevice: "1", ParentInode: "4", Device: "1", Inode: "5", Size: "40", UID: "0", GID: "0", LinkCount: "1", Mode: "0644", ModifiedAt: "2026-11-15T00:00:00Z", ChangedAt: "2026-11-15T00:00:00Z", SHA256: strings.Repeat("b", 64)},
	}
}

func fimTestMissing(file sentinelrecords.FIMEntry) sentinelrecords.FIMEntry {
	return sentinelrecords.FIMEntry{ID: file.ID, Path: file.Path, State: "missing", ParentDevice: file.ParentDevice, ParentInode: file.ParentInode}
}

func fimTestSnapshot(policy string, files []sentinelrecords.FIMEntry) sentinelrecords.FileIntegritySnapshot {
	snapshot := sentinelrecords.FileIntegritySnapshot{HashAlgorithm: "sha256", PolicySHA256: policy, State: "complete", Files: files}
	snapshot.SourceGeneration = sentinelrecords.FileIntegrityGeneration(snapshot)
	return snapshot
}

func (x *fimEndpointFixture) base() string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + x.agent
}

func (x *fimEndpointFixture) send(t *testing.T, snapshot sentinelrecords.FileIntegritySnapshot, at time.Time) (sentinelrecords.Request, *sentinel.PendingRecord, sentinelrecords.Receipt) {
	t.Helper()
	ctx := context.Background()
	request, err := x.queue.Enqueue(ctx, sentinelrecords.Request{ConfigRevision: "1", ConfigSHA256: x.hash, ObservedAt: at, FileIntegrity: &snapshot})
	if err != nil {
		t.Fatal(err)
	}
	pending, err := x.queue.Peek()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := x.client.SendRecord(ctx, pending)
	if err != nil {
		t.Fatal(err)
	}
	if err = x.queue.Ack(receipt); err != nil {
		t.Fatal(err)
	}
	return request, pending, receipt
}

func (x *fimEndpointFixture) review(t *testing.T, id, reason string, expectedVersion int64, status int) Object {
	t.Helper()
	r := logDoAs(x.f, x.reviewer, x.cookie, "POST", x.base()+"/file-integrity/"+id+"/baseline", Object{"expected_version": expectedVersion, "reason": reason}, 0)
	if r.Code != status {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func (x *fimEndpointFixture) read(t *testing.T, id string) Object {
	t.Helper()
	r := x.f.do("GET", x.base()+"/file-integrity/"+id, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	return decodeObject(t, r)
}

func fimTestComparison(t *testing.T, detail Object, state, reason, basis string) []fimChange {
	t.Helper()
	var comparison struct {
		Baseline string      `json:"baseline_snapshot_id"`
		State    string      `json:"state"`
		Reason   string      `json:"reason"`
		Changes  []fimChange `json:"changes"`
	}
	if err := json.Unmarshal(Marshal(detail["comparison"]), &comparison); err != nil || comparison.State != state || comparison.Reason != reason || comparison.Baseline != basis || comparison.Changes == nil {
		t.Fatal("comparison contract differs", err, comparison)
	}
	return comparison.Changes
}

func TestSentinelFIMTLSOriginalBaselineComparisonAndOrdering(t *testing.T) {
	x := fimEndpoint(t)
	ctx := context.Background()
	at := time.Now().UTC()
	first, pending, receipt := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), at)
	if replay, err := x.client.SendRecord(ctx, pending); err != nil || replay != receipt {
		t.Fatal("FIM exact receipt replay changed", err)
	}
	original, err := x.f.s.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, x.agent, first.EventID, receipt.SHA256)
	if err != nil || !bytes.Equal(original, pending.Canonical) || bytes.Contains(original, []byte(`"software"`)) {
		t.Fatal("FIM protected original differs or includes software", err)
	}
	initial := x.review(t, first.EventID, "Review first bounded observation", 1, 200)
	if Str(initial, "baseline_snapshot_id") != first.EventID || len(fimTestComparison(t, initial, "not_available", "baseline_missing", "")) != 0 {
		t.Fatal("initial baseline invented comparison")
	}
	files := fimTestFiles()
	files[0].Inode, files[0].SHA256, files[0].Mode = "10", strings.Repeat("c", 64), "0600"
	files[1] = fimTestMissing(files[1])
	second, _, _ := x.send(t, fimTestSnapshot(x.policy, files), at.Add(time.Second))
	detail := x.read(t, second.EventID)
	changes := fimTestComparison(t, detail, "available", "", first.EventID)
	if len(changes) != 2 || !reflect.DeepEqual(changes[0].Kinds, []string{"replaced", "content_changed", "metadata_changed"}) || !reflect.DeepEqual(changes[1].Kinds, []string{"missing"}) || changes[1].Before.State != "present" || changes[1].After.State != "missing" {
		t.Fatal("complete comparison differs", changes)
	}
	list := x.f.do("GET", x.base()+"/file-integrity", nil, 0, true)
	if list.Code != 200 || Str(decodeObject(t, list), "baseline_snapshot_id") != first.EventID {
		t.Fatal("ingestion automatically changed baseline", list.Body.String())
	}
	reviewed := x.review(t, second.EventID, " Review stable-parent changes ", 1, 200)
	replayed := x.review(t, second.EventID, "Review stable-parent changes", 1, 200)
	if !bytes.Equal(Marshal(reviewed), Marshal(replayed)) {
		t.Fatal("lost baseline reply reconciliation mutated evidence")
	}
	if len(fimTestComparison(t, x.read(t, first.EventID), "not_available", "baseline_missing", "")) != 0 {
		t.Fatal("historical first baseline followed current pointer")
	}
	// A later independent baseline may compare to the second but must not
	// rewrite the immutable comparison basis of either earlier review.
	files[1] = fimTestFiles()[1]
	third, _, _ := x.send(t, fimTestSnapshot(x.policy, files), at.Add(2*time.Second))
	changes = fimTestComparison(t, x.review(t, third.EventID, "Review reappeared file", 1, 200), "available", "", second.EventID)
	if len(changes) != 1 || !reflect.DeepEqual(changes[0].Kinds, []string{"created"}) {
		t.Fatal("missing-to-present observation differs", changes)
	}
	if len(fimTestComparison(t, x.read(t, second.EventID), "available", "", first.EventID)) != 2 {
		t.Fatal("historical comparison was rebased")
	}
	x.review(t, second.EventID, "Review stable-parent changes", 1, 412)
	for _, observed := range []time.Time{at.Add(time.Millisecond), at.Add(2 * time.Second)} {
		old, _, _ := x.send(t, fimTestSnapshot(x.policy, files), observed)
		x.review(t, old.EventID, "Do not regress baseline time", 1, 412)
	}
	if err = x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		pointer, e := tx.fimPointer(ctx, x.agent)
		if e != nil {
			return e
		}
		row, e := tx.sentinelGet(ctx, "sentinel_fim_snapshots", second.EventID)
		if e != nil {
			return e
		}
		if Num(pointer, "version") != 3 || Str(pointer, "snapshot_id") != third.EventID || Num(row, "version") != 2 {
			t.Fatal("retry or stale review changed versions", pointer, row)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSentinelFIMPartialParentAndPolicyDoNotInferMissing(t *testing.T) {
	x := fimEndpoint(t)
	at := time.Now().UTC()
	first, _, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), at)
	x.review(t, first.EventID, "Review initial bounded observation", 1, 200)
	files := fimTestFiles()
	files[0] = sentinelrecords.FIMEntry{ID: files[0].ID, Path: files[0].Path, State: "unstable", Reason: "source_changed", ParentDevice: "1", ParentInode: "2"}
	files[1] = fimTestMissing(files[1])
	partial := fimTestSnapshot(x.policy, files)
	partial.State, partial.Reason, partial.SourceGeneration = "partial", "source_changed", ""
	request, _, _ := x.send(t, partial, at.Add(time.Second))
	if len(fimTestComparison(t, x.read(t, request.EventID), "not_available", "incomplete_snapshot", first.EventID)) != 0 {
		t.Fatal("partial observation inferred missing")
	}
	x.review(t, request.EventID, "Incomplete source cannot become baseline", 1, 400)
	files = fimTestFiles()
	files[0].ParentInode = "100"
	files[1] = fimTestMissing(files[1])
	changedParent, _, _ := x.send(t, fimTestSnapshot(x.policy, files), at.Add(2*time.Second))
	if len(fimTestComparison(t, x.read(t, changedParent.EventID), "not_available", "parent_changed", first.EventID)) != 0 {
		t.Fatal("changed parent inferred missing")
	}
	// Deliberate review can establish a new parent baseline; it cannot certify
	// the suppressed historical comparison or silently identify removals.
	x.review(t, changedParent.EventID, "Explicit review of changed parent identity", 1, 200)
	base := x.base()
	changed := strings.Replace(strings.Replace(fimTestManaged, "revision: 1", "revision: 2", 1), "/etc/aether/atlas.conf", "/etc/aether/atlas-new.conf", 1)
	r := x.f.keyed(base+"/configurations", Object{"configuration_yaml": changed}, 0, ID())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	restore := x.f.asUser(t, x.approver)
	r = x.f.do("POST", base+"/configurations/2/approve", Object{}, 0, true)
	restore()
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	// Current policy admission fences retained old records and retries while
	// authorized operators can still inspect their protected observations.
	x.review(t, changedParent.EventID, "Explicit review of changed parent identity", 1, 401)
	x.read(t, first.EventID)
	managed, hash, err := sentinel.ParseManagedConfig([]byte(changed))
	if err != nil {
		t.Fatal(err)
	}
	files[0].Path = "/etc/aether/atlas-new.conf"
	snapshot := fimTestSnapshot(managed.FileIntegrity.ScopeSHA256(), files)
	queued, err := x.queue.Enqueue(context.Background(), sentinelrecords.Request{ConfigRevision: "2", ConfigSHA256: hash, ObservedAt: at.Add(3 * time.Second), FileIntegrity: &snapshot})
	if err != nil {
		t.Fatal(err)
	}
	if delivered, e := x.client.DeliverRecord(context.Background(), x.queue); e != nil || !delivered {
		t.Fatal("new policy delivery failed", e)
	}
	if len(fimTestComparison(t, x.read(t, queued.EventID), "not_available", "scope_changed", changedParent.EventID)) != 0 {
		t.Fatal("changed policy inferred missing")
	}
	x.review(t, queued.EventID, "Explicitly review new policy scope", 1, 200)
}

func TestFIMComparisonKindsAndConservativeBoundaries(t *testing.T) {
	policy := strings.Repeat("d", 64)
	for _, test := range []struct {
		name   string
		change func(*sentinelrecords.FIMEntry)
		kinds  []string
	}{
		{"unchanged", func(*sentinelrecords.FIMEntry) {}, []string{}},
		{"device", func(e *sentinelrecords.FIMEntry) { e.Device = "99" }, []string{"replaced"}},
		{"inode", func(e *sentinelrecords.FIMEntry) { e.Inode = "99" }, []string{"replaced"}},
		{"content", func(e *sentinelrecords.FIMEntry) { e.SHA256 = strings.Repeat("f", 64) }, []string{"content_changed"}},
		{"mode", func(e *sentinelrecords.FIMEntry) { e.Mode = "0600" }, []string{"metadata_changed"}},
		{"uid", func(e *sentinelrecords.FIMEntry) { e.UID = "99" }, []string{"metadata_changed"}},
		{"gid", func(e *sentinelrecords.FIMEntry) { e.GID = "99" }, []string{"metadata_changed"}},
		{"links", func(e *sentinelrecords.FIMEntry) { e.LinkCount = "2" }, []string{"metadata_changed"}},
		{"size", func(e *sentinelrecords.FIMEntry) { e.Size = "0" }, []string{"metadata_changed"}},
		{"mtime", func(e *sentinelrecords.FIMEntry) { e.ModifiedAt = "2026-11-15T00:00:01Z" }, []string{"metadata_changed"}},
		{"ctime", func(e *sentinelrecords.FIMEntry) { e.ChangedAt = "2026-11-15T00:00:01Z" }, []string{"metadata_changed"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before, after := fimTestFiles(), fimTestFiles()
			test.change(&after[0])
			comparison := fimComparison(fimTestSnapshot(policy, before), fimTestSnapshot(policy, after))
			changes := comparison["changes"].([]fimChange)
			if Str(comparison, "state") != "available" || len(test.kinds) == 0 && len(changes) != 0 || len(test.kinds) != 0 && (len(changes) != 1 || !reflect.DeepEqual(changes[0].Kinds, test.kinds)) {
				t.Fatal("file comparison differs", comparison)
			}
		})
	}
	for _, test := range []struct {
		name, reason string
		change       func(*sentinelrecords.FileIntegritySnapshot)
	}{
		{"policy", "scope_changed", func(s *sentinelrecords.FileIntegritySnapshot) { s.PolicySHA256 = strings.Repeat("e", 64) }},
		{"path", "scope_changed", func(s *sentinelrecords.FileIntegritySnapshot) { s.Files[0].Path += ".new" }},
		{"id", "scope_changed", func(s *sentinelrecords.FileIntegritySnapshot) { s.Files[0].ID = "new-config" }},
		{"scope_count", "scope_changed", func(s *sentinelrecords.FileIntegritySnapshot) { s.Files = s.Files[:1] }},
		{"parent_device", "parent_changed", func(s *sentinelrecords.FileIntegritySnapshot) { s.Files[1].ParentDevice = "99" }},
		{"parent_inode", "parent_changed", func(s *sentinelrecords.FileIntegritySnapshot) { s.Files[1].ParentInode = "99" }},
		{"unavailable", "incomplete_snapshot", func(s *sentinelrecords.FileIntegritySnapshot) {
			s.State, s.Reason, s.Files = "unavailable", "source_unavailable", []sentinelrecords.FIMEntry{}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := fimTestSnapshot(policy, fimTestFiles())
			after := fimTestSnapshot(policy, fimTestFiles())
			after.Files[0] = fimTestMissing(after.Files[0])
			test.change(&after)
			after.SourceGeneration = sentinelrecords.FileIntegrityGeneration(after)
			comparison := fimComparison(before, after)
			if Str(comparison, "state") != "not_available" || Str(comparison, "reason") != test.reason || len(comparison["changes"].([]fimChange)) != 0 {
				t.Fatal("uncertain comparison inferred missing", comparison)
			}
		})
	}
	before, after := fimTestFiles(), fimTestFiles()
	before[0], after[0] = fimTestMissing(before[0]), fimTestMissing(after[0])
	after[0], after[1] = after[1], after[0]
	comparison := fimComparison(fimTestSnapshot(policy, before), fimTestSnapshot(policy, after))
	if Str(comparison, "state") != "available" || len(comparison["changes"].([]fimChange)) != 0 {
		t.Fatal("ordering or two missing observations invented changes", comparison)
	}
}

func TestSentinelFIMReviewRequiresCurrentIndependentActorsAndCSRF(t *testing.T) {
	x := fimEndpoint(t)
	request, _, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), time.Now().UTC())
	path := x.base() + "/file-integrity/" + request.EventID + "/baseline"
	body := Object{"expected_version": 1, "reason": "Review current authority"}
	if r := x.f.do("POST", path, body, 0, true); r.Code != 403 {
		t.Fatal("configuration proposer self-reviewed", r.Code, r.Body.String())
	}
	restore := x.f.asUser(t, x.approver)
	r := x.f.do("POST", path, body, 0, true)
	restore()
	if r.Code != 403 {
		t.Fatal("configuration approver self-reviewed", r.Code, r.Body.String())
	}
	for _, invalid := range []Object{
		{"expected_version": 0, "reason": "version missing"},
		{"expected_version": 1, "reason": ""},
		{"expected_version": 1, "reason": "  "},
		{"expected_version": 1, "reason": "nul\x00reason"},
		{"expected_version": 1, "reason": strings.Repeat("x", 4001)},
		{"expected_version": 1, "reason": "extra request", "approve_everything": true},
	} {
		r = logDoAs(x.f, x.reviewer, x.cookie, "POST", path, invalid, 0)
		if r.Code != 400 {
			t.Fatal("invalid review accepted", r.Code, r.Body.String())
		}
	}
	noCSRF := httptest.NewRequest("POST", path, bytes.NewReader(Marshal(body)))
	noCSRF.Header.Set("Origin", "http://noc.test")
	noCSRF.AddCookie(x.cookie)
	response := httptest.NewRecorder()
	x.f.s.ServeHTTP(response, noCSRF)
	if response.Code != 403 {
		t.Fatal("review without CSRF accepted", response.Code)
	}
	for _, test := range []struct {
		name, actor, role, site string
		status                  int
	}{
		{"reviewer_role", x.reviewer.ID, "operator", "", 403},
		{"reviewer_site", x.reviewer.ID, "", "Foreign site", 404},
		{"proposer_role", x.f.user.ID, "viewer", "", 404},
		{"proposer_site", x.f.user.ID, "", "Foreign site", 404},
		{"approver_role", x.approver, "engineer", "", 404},
		{"approver_site", x.approver, "", "Foreign site", 404},
	} {
		t.Run(test.name, func(t *testing.T) {
			x.f.auth.mu.Lock()
			old := x.f.auth.Memberships[test.actor][0]
			changed := old
			if test.role != "" {
				changed.Role = test.role
			}
			if test.site != "" {
				changed.Sites = []string{test.site}
			}
			x.f.auth.Memberships[test.actor][0] = changed
			x.f.auth.mu.Unlock()
			x.review(t, request.EventID, "Review current authority", 1, test.status)
			x.f.auth.mu.Lock()
			x.f.auth.Memberships[test.actor][0] = old
			x.f.auth.mu.Unlock()
		})
	}
	other, cookie := logsReviewer(t, x.f)
	x.review(t, request.EventID, "Review current authority", 1, 200)
	if r = logDoAs(x.f, other, cookie, "POST", path, body, 0); r.Code != 412 {
		t.Fatal("other actor reconciled someone else's approval", r.Code, r.Body.String())
	}
	x.review(t, request.EventID, "Changed review reason", 1, 412)
	x.review(t, request.EventID, "Review current authority", 2, 412)
}

func TestSentinelFIMDisabledPolicyAndRevocationRetainReadableEvidence(t *testing.T) {
	for _, mode := range []string{"policy_disabled", "agent_revoked", "source_disabled"} {
		t.Run(mode, func(t *testing.T) {
			x := fimEndpoint(t)
			ctx := context.Background()
			request, pending, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), time.Now().UTC())
			if mode == "policy_disabled" {
				disabled := "schema_version: 1\nrevision: 2\nsystem: {enabled: false}\nfile_integrity: {enabled: false}\n"
				r := x.f.keyed(x.base()+"/configurations", Object{"configuration_yaml": disabled}, 0, ID())
				if r.Code != 201 {
					t.Fatal(r.Code, r.Body.String())
				}
				restore := x.f.asUser(t, x.approver)
				r = x.f.do("POST", x.base()+"/configurations/2/approve", Object{}, 0, true)
				restore()
				if r.Code != 200 {
					t.Fatal(r.Code, r.Body.String())
				}
			} else if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
				agent, e := tx.sentinelGet(ctx, "sentinel_agents", x.agent)
				if e != nil {
					return e
				}
				if mode == "agent_revoked" {
					version := Num(agent, "version")
					agent["state"], agent["source_state"] = "revoked", "revoked"
					return tx.sentinelPut(ctx, "sentinel_agents", agent, version)
				}
				source, e := tx.Get(ctx, "connectors", Str(agent, "source_id"))
				if e != nil {
					return e
				}
				version := Num(source, "version")
				source["state"] = "disabled"
				return tx.Put(ctx, "connectors", source, version)
			}); err != nil {
				t.Fatal(err)
			}
			x.review(t, request.EventID, "Unavailable capture authority cannot approve", 1, 401)
			if _, err := x.client.SendRecord(ctx, pending); err == nil {
				t.Fatal("inactive capture authority obtained retained receipt")
			}
			x.read(t, request.EventID)
			r := x.f.do("GET", x.base()+"/file-integrity", nil, 0, true)
			if r.Code != 200 || Str(decodeObject(t, r), "baseline_snapshot_id") != "" {
				t.Fatal("failed review advanced pointer or hid evidence", r.Code)
			}
		})
	}
}

func TestSentinelFIMOriginalRejectsAlteredSnapshotMetadata(t *testing.T) {
	x := fimEndpoint(t)
	ctx := context.Background()
	request, _, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), time.Now().UTC())
	var row Object
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		row, err = tx.sentinelGet(ctx, "sentinel_fim_snapshots", request.EventID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		field string
		value any
	}{
		{"config_revision", "2"}, {"config_sha256", strings.Repeat("f", 64)},
		{"observed_at", Stamp(request.ObservedAt.Add(time.Nanosecond))}, {"file_count", 1},
		{"hash_algorithm", "sha512"}, {"policy_sha256", strings.Repeat("f", 64)},
		{"source_generation", strings.Repeat("f", 64)}, {"collection_state", "partial"},
		{"reason", "invented_error"},
	} {
		t.Run(test.field, func(t *testing.T) {
			altered := Clone(row)
			altered[test.field] = test.value
			if _, err := x.f.s.fimOriginal(ctx, altered); err == nil {
				t.Fatal("altered snapshot metadata accepted", test.field)
			}
		})
	}
	if _, err := x.f.s.fimOriginal(ctx, row); err != nil {
		t.Fatal("intact protected original rejected", err)
	}
}

func TestSentinelFIMBaselinePointerFailureRollsBackReviewAuditAndChanges(t *testing.T) {
	x := fimEndpoint(t)
	ctx := context.Background()
	request, _, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), time.Now().UTC())
	var audit, changes int
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		// Deliberately exhaust only the in-memory fixture's pointer capacity.
		// Actual SQL deferred-commit failure has separate installed coverage.
		for range sentinelLimits["sentinel_fim_baselines"] {
			pointer := NewObject(tx.now, Object{"agent_id": ID(), "snapshot_id": ID()})
			if err := tx.sentinelPut(ctx, "sentinel_fim_baselines", pointer, 0); err != nil {
				return err
			}
		}
		audit, changes = len(tx.mem.Audit[CoreWorkspace]), len(tx.mem.Changes[CoreWorkspace])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	x.review(t, request.EventID, "Failed pointer write must preserve review state", 1, 422)
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, err := tx.sentinelGet(ctx, "sentinel_fim_snapshots", request.EventID)
		if err != nil {
			return err
		}
		pointer, err := tx.fimPointer(ctx, x.agent)
		if err != nil {
			return err
		}
		if Str(row, "state") != "pending" || Num(row, "version") != 1 || Str(row, "reviewed_by") != "" || pointer != nil || len(tx.mem.Audit[CoreWorkspace]) != audit || len(tx.mem.Changes[CoreWorkspace]) != changes {
			t.Fatal("failed baseline pointer committed partial review", row, pointer)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFIMSummariesTimestampOrderingBoundsAndIsolation(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	agent := ID()
	at := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := range 18 {
			row := NewObject(tx.now, Object{"agent_id": agent, "received_at": Stamp(at.Add(time.Duration(i) * time.Nanosecond))})
			if err := tx.sentinelPut(ctx, "sentinel_fim_snapshots", row, 0); err != nil {
				return err
			}
		}
		foreignAgent := NewObject(tx.now, Object{"agent_id": ID(), "received_at": Stamp(at.Add(time.Hour))})
		if err := tx.sentinelPut(ctx, "sentinel_fim_snapshots", foreignAgent, 0); err != nil {
			return err
		}
		rows, err := tx.fimSummaries(ctx, agent)
		if err != nil {
			return err
		}
		if len(rows) != 16 || Str(rows[0], "received_at") != Stamp(at.Add(17*time.Nanosecond)) || Str(rows[15], "received_at") != Stamp(at.Add(2*time.Nanosecond)) {
			t.Fatal("latest summaries ordered text or crossed agent boundary", rows)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.With(ctx, LabWorkspace, func(tx *Tx) error {
		rows, err := tx.fimSummaries(ctx, agent)
		if err == nil && (rows == nil || len(rows) != 0) {
			t.Fatal("summaries crossed workspace boundary or omitted empty array", rows)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSentinelFIMConcurrentReviewsPreserveOneBaselineCommit(t *testing.T) {
	x := fimEndpoint(t)
	ctx := context.Background()
	request, _, _ := x.send(t, fimTestSnapshot(x.policy, fimTestFiles()), time.Now().UTC())
	other, otherCookie := logsReviewer(t, x.f)
	var audit, changes int
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		audit, changes = len(tx.mem.Audit[CoreWorkspace]), len(tx.mem.Changes[CoreWorkspace])
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	var done sync.WaitGroup
	for _, actor := range []struct {
		principal Principal
		cookie    *http.Cookie
	}{{x.reviewer, x.cookie}, {other, otherCookie}} {
		done.Add(1)
		go func() {
			defer done.Done()
			<-start
			responses <- logDoAs(x.f, actor.principal, actor.cookie, "POST", x.base()+"/file-integrity/"+request.EventID+"/baseline", Object{"expected_version": 1, "reason": "Concurrent independent review"}, 0)
		}()
	}
	close(start)
	done.Wait()
	close(responses)
	accepted, conflicted := 0, 0
	for response := range responses {
		switch response.Code {
		case 200:
			accepted++
		case 412:
			conflicted++
		default:
			t.Fatal("concurrent review failed unexpectedly", response.Code, response.Body.String())
		}
	}
	if accepted != 1 || conflicted != 1 {
		t.Fatal("competing reviewers shared an approval", accepted, conflicted)
	}
	if err := x.f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_fim_snapshots", request.EventID)
		if e != nil {
			return e
		}
		pointer, e := tx.fimPointer(ctx, x.agent)
		if e != nil {
			return e
		}
		if Num(row, "version") != 2 || Num(pointer, "version") != 1 || Str(pointer, "snapshot_id") != request.EventID || Str(row, "reviewed_by") != Str(pointer, "reviewed_by") || len(tx.mem.Audit[CoreWorkspace]) != audit+2 || len(tx.mem.Changes[CoreWorkspace]) != changes+2 {
			t.Fatal("competing reviewers produced multiple or partial commits", row, pointer)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
