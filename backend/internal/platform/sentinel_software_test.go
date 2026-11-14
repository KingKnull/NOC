package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinel"
	"noc.local/platform/internal/sentinelrecords"
)

const softwareTestManaged = "schema_version: 1\nrevision: 1\nsystem: {enabled: false}\nsoftware_inventory: {enabled: true}\n"

func softwareEndpoint(t *testing.T) (*fixture, *sentinel.Client, *sentinel.RecordOutbox, string, string, Principal, *http.Cookie) {
	t.Helper()
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	host := sentinelTLSHost(t, f.s, trust)
	var asset Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { var e error; asset, e = tx.Get(context.Background(), "assets", f.asset); return e }); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/enrollments"
	r := f.keyed(base, Object{"asset_id": f.asset, "site": asset["site"], "hostname": "software-lab-host", "configuration_yaml": softwareTestManaged}, 0, ID())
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
	token := Str(decodeObject(t, r), "enrollment_token")
	cfg := sentinelEndpointConfig(t, host, trust)
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	enrolled, err := sentinel.Enroll(context.Background(), cfg, path, "software-lab-host")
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
	reviewer, cookie := logsReviewer(t, f)
	return f, client, records, enrolled.AgentID, enrolled.ConfigSHA256, reviewer, cookie
}

func softwareRequest(hash string, packages []sentinelrecords.Package, at time.Time) sentinelrecords.Request {
	return sentinelrecords.Request{ConfigRevision: "1", ConfigSHA256: hash, ObservedAt: at, Software: sentinelrecords.SoftwareSnapshot{Manager: "dpkg", SourceID: "dpkg-status", SourceGeneration: strings.Repeat("a", 64), State: "complete", Packages: packages}}
}

func TestSentinelTypedSoftwareTLSOriginalReviewDeltaAndPartialNoRemoval(t *testing.T) {
	f, client, queue, agent, hash, reviewer, cookie := softwareEndpoint(t)
	ctx := context.Background()
	at := time.Now().UTC()
	packages := []sentinelrecords.Package{{Manager: "dpkg", Name: "openssl", Architecture: "amd64", Version: "3:3.0.1-1~deb12", Status: "installed"}, {Manager: "dpkg", Name: "openssl", Architecture: "arm64", Version: "3:3.0.1-1~deb12", Status: "installed"}}
	first, err := queue.Enqueue(ctx, softwareRequest(hash, packages, at))
	if err != nil {
		t.Fatal(err)
	}
	pending, err := queue.Peek()
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := client.SendRecord(ctx, pending)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := client.SendRecord(ctx, pending)
	if err != nil || replay != receipt {
		t.Fatal("exact typed receipt replay changed", err)
	}
	if err = queue.Ack(receipt); err != nil {
		t.Fatal(err)
	}
	original, err := f.s.Sentinel.Journal.GetRecord(ctx, CoreWorkspace, agent, first.EventID, receipt.SHA256)
	if err != nil || !bytes.Equal(original, pending.Canonical) || !bytes.Contains(original, []byte("3:3.0.1-1~deb12")) {
		t.Fatal("exact typed original missing", err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + agent + "/software"
	if r := f.do("POST", base+"/"+first.EventID+"/publish", Object{"expected_version": 1, "reason": "Review initial metadata"}, 0, true); r.Code != 403 {
		t.Fatal("configuration author self-reviewed snapshot", r.Code, r.Body.String())
	}
	publish := func(id string, expected int, reason string) Object {
		t.Helper()
		r := logDoAs(f, reviewer, cookie, "POST", base+"/"+id+"/publish", Object{"expected_version": 1, "reason": reason}, 0)
		if r.Code != expected {
			t.Fatal(r.Code, r.Body.String())
		}
		return decodeObject(t, r)
	}
	initial := publish(first.EventID, 200, "Review initial metadata")
	if Str(initial, "published_snapshot_id") != first.EventID {
		t.Fatal("publication pointer absent")
	}
	var delta softwareDelta
	if err = json.Unmarshal(Marshal(initial["delta"]), &delta); err != nil || len(delta.Added) != 2 || len(delta.Absent) != 0 || delta.BasisSnapshotID != "" {
		t.Fatal("initial observations invented comparison", err, delta)
	}
	packages[0].Version = "4:3.0.2-2"
	second, err := queue.Enqueue(ctx, softwareRequest(hash, packages[:1], at.Add(time.Second)))
	if err != nil {
		t.Fatal(err)
	}
	if delivered, e := client.DeliverRecord(ctx, queue); e != nil || !delivered {
		t.Fatal("second typed delivery failed", e)
	}
	current := publish(second.EventID, 200, "Review exact package change")
	if err = json.Unmarshal(Marshal(current["delta"]), &delta); err != nil || len(delta.Changed) != 1 || len(delta.Absent) != 1 || delta.Absent[0].Architecture != "arm64" || delta.BasisSnapshotID != first.EventID {
		t.Fatal("complete same-scope delta differs", err, delta)
	}
	partialRequest := softwareRequest(hash, []sentinelrecords.Package{}, at.Add(2*time.Second))
	partialRequest.Software.State = "partial"
	partialRequest.Software.Reason = "source_changed"
	partialRequest.Software.SourceGeneration = ""
	partial, err := queue.Enqueue(ctx, partialRequest)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.DeliverRecord(ctx, queue); err != nil {
		t.Fatal(err)
	}
	r := f.do("GET", base+"/"+partial.EventID, nil, 0, true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if err = json.Unmarshal(Marshal(decodeObject(t, r)["delta"]), &delta); err != nil || delta.State != "not_available" || len(delta.Absent) != 0 {
		t.Fatal("partial snapshot inferred removal", err, delta)
	}
	publish(partial.EventID, 400, "Incomplete source cannot replace baseline")
	publish(second.EventID, 200, "Review exact package change") // lost publication reply reconciliation
	r = f.do("GET", base, nil, 0, true)
	if r.Code != 200 || Str(decodeObject(t, r), "published_snapshot_id") != second.EventID {
		t.Fatal("partial capture changed published basis")
	}
}

func TestSentinelTypedSoftwareConflictCaptureAndRevocation(t *testing.T) {
	f, client, queue, agent, hash, _, _ := softwareEndpoint(t)
	ctx := context.Background()
	request := softwareRequest(hash, []sentinelrecords.Package{}, time.Now().UTC())
	accepted, err := queue.Enqueue(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := queue.Peek()
	receipt, err := client.SendRecord(ctx, pending)
	if err != nil {
		t.Fatal(err)
	}
	conflict := accepted
	conflict.Software.SourceGeneration = strings.Repeat("b", 64)
	raw, _ := sentinelrecords.Canonical(conflict)
	foreign := &sentinel.PendingRecord{Request: conflict, Canonical: raw, SHA256: sentinelrecords.Hash(raw)}
	if _, err = client.SendRecord(ctx, foreign); err == nil {
		t.Fatal("changed exact event accepted")
	}
	if err = queue.Ack(receipt); err != nil {
		t.Fatal(err)
	}
	request.CertificateSHA256 = strings.Repeat("c", 64)
	if _, err = queue.Enqueue(ctx, request); err == nil {
		t.Fatal("unrelated capture fingerprint allowed")
	}
	request.CertificateSHA256 = ""
	if err = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.sentinelGet(ctx, "sentinel_agents", agent)
		if e != nil {
			return e
		}
		version := Num(row, "version")
		row["state"], row["source_state"] = "revoked", "revoked"
		return tx.sentinelPut(ctx, "sentinel_agents", row, version)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = queue.Enqueue(ctx, request); err != nil {
		t.Fatal(err)
	}
	pending, _ = queue.Peek()
	if _, err = client.SendRecord(ctx, pending); err == nil {
		t.Fatal("revoked source accepts typed original")
	}
	if queue.Stats().Events != 1 {
		t.Fatal("revoked delivery dropped original")
	}
}

func TestSentinelTypedSoftwareCurrentDisabledScopeRetainsPendingOriginal(t *testing.T) {
	f, client, queue, agent, hash, reviewer, cookie := softwareEndpoint(t)
	ctx := context.Background()
	first, err := queue.Enqueue(ctx, softwareRequest(hash, []sentinelrecords.Package{}, time.Now().UTC()))
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := queue.Peek()
	if _, err = client.SendRecord(ctx, pending); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + agent
	disabled := "schema_version: 1\nrevision: 2\nsystem: {enabled: false}\nsoftware_inventory: {enabled: false}\n"
	r := f.keyed(base+"/configurations", Object{"configuration_yaml": disabled}, 0, ID())
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	r = logDoAs(f, reviewer, cookie, "POST", base+"/configurations/2/approve", Object{}, 0)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if _, err = client.SendRecord(ctx, pending); err == nil {
		t.Fatal("disabled current scope replayed an old receipt")
	}
	if queue.Stats().Events != 1 {
		t.Fatal("disabled source dropped unacknowledged original")
	}
	r = logDoAs(f, reviewer, cookie, "POST", base+"/software/"+first.EventID+"/publish", Object{"expected_version": 1, "reason": "Disabled source cannot publish"}, 0)
	if r.Code != 401 {
		t.Fatal("disabled current scope allowed publication", r.Code, r.Body.String())
	}
	r = f.do("GET", base+"/software/"+first.EventID, nil, 0, true)
	if r.Code != 200 {
		t.Fatal("disabled source hid retained evidence", r.Code, r.Body.String())
	}
}

func TestSoftwareDiffScopeChangeDoesNotInventAbsence(t *testing.T) {
	p := sentinelrecords.Package{Manager: "dpkg", Name: "openssl", Architecture: "amd64", Version: "1", Status: "installed"}
	d := softwareDiff(sentinelrecords.SoftwareSnapshot{State: "complete", Packages: []sentinelrecords.Package{}}, sentinelrecords.SoftwareSnapshot{State: "complete", Packages: []sentinelrecords.Package{p}}, ID(), false)
	if d.State != "not_available" || d.Reason != "scope_changed" || len(d.Absent) != 0 {
		t.Fatal("changed source scope inferred removal")
	}
}
