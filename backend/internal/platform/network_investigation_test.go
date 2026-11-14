package platform

import (
	"context"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
	"noc.local/platform/internal/networkintel"
)

func enabledNetworkSource(t *testing.T, f *fixture, engine string, now time.Time) (Object, string, networkintel.Profile) {
	t.Helper()
	var asset Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { asset, _ = tx.Get(context.Background(), "assets", f.asset); return nil })
	p := networkintel.Profile{SensorID: "local-sensor", RunID: "original-run", EngineVersion: "pilot", PolicySHA256: strings.Repeat("a", 64), Mode: "offline", Assets: []string{f.asset}, Paths: []string{"original generated PCAP"}, From: Stamp(now.Add(-time.Hour)), To: Stamp(now.Add(time.Minute)), FreshnessSeconds: 180}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/logs/sources"
	w := f.do("POST", path, Object{"name": "Original " + engine + " pilot", "source_type": engine, "site": Str(asset, "site"), "asset_id": f.asset, "timezone": "UTC", "network_profile": p}, 0, true)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	source := decodeObject(t, w)
	token := Str(source, "credential_token")
	reviewer, cookie := logsReviewer(t, f)
	w = logDoAs(f, reviewer, cookie, "POST", path+"/"+Str(source, "id")+"/enable", Object{"reason": "Independent offline metadata review"}, Num(source, "version"))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return decodeObject(t, w), token, p
}
func netRecord(p networkintel.Profile, kind string, now time.Time) networkintel.Record {
	r := networkintel.Record{NativeSHA256: strings.Repeat("b", 64), SchemaVersion: 1, ProfileHash: networkintel.Hash(p), Kind: kind, ObservedAt: Stamp(now.Add(-5 * time.Second)), UID: "C-local", Src: "192.0.2.5", Dst: "192.0.2.10", SrcPort: "50100", DstPort: "443", Protocol: "tcp"}
	switch kind {
	case "conn":
		r.Fields = map[string]string{"orig_bytes": "9007199254740993", "resp_bytes": "1", "orig_packets": "2", "resp_packets": "2", "duration_ms": "1000", "conn_state": "SF"}
	case "tls":
		r.Fields = map[string]string{"version": "TLSv12", "server_name": "pilot.test"}
	case "alert":
		r.Fields = map[string]string{"signature": "Original benign marker", "signature_id": "9900001", "rev": "1", "severity": "3", "action": "allowed"}
	}
	return r
}
func ingestNetworkTest(t *testing.T, f *fixture, source Object, token, id string, r networkintel.Record) Object {
	t.Helper()
	w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []Object{{"event_id": id, "event": r}}})
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	return objectRows(decodeObject(t, w), "items")[0]
}
func networkQueryTest(t *testing.T, f *fixture, source Object, q string) Object {
	t.Helper()
	w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/network/sources/"+Str(source, "id")+q, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return decodeObject(t, w)
}
func TestNetworkDurableMetadataJoinsReplayAndWindow(t *testing.T) {
	f, _ := newLogsFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source, token, p := enabledNetworkSource(t, f, "zeek", now)
	c := netRecord(p, "conn", now)
	a := ingestNetworkTest(t, f, source, token, "conn", c)
	b := ingestNetworkTest(t, f, source, token, "tls", netRecord(p, "tls", now))
	if ingestNetworkTest(t, f, source, token, "conn", c)["duplicate"] != true {
		t.Fatal("replay not retained")
	}
	s := networkQueryTest(t, f, source, "")
	if Num(s, "total") != 2 || len(objectRows(s, "joins")) != 1 || Str(monitoringProfile(s, "coverage"), "loss_state") != "unknown" {
		t.Fatal(s)
	}
	if Str(objectRows(s, "joins")[0], "connection_receipt") != Str(a, "receipt_id") || Str(objectRows(s, "joins")[0], "metadata_receipt") != Str(b, "receipt_id") {
		t.Fatal("receipt identity lost")
	}
	if Num(networkQueryTest(t, f, source, "?window=15m&to="+now.Add(-10*time.Minute).Format(time.RFC3339)), "total") != 0 {
		t.Fatal("window ignored")
	}
	changed := c
	changed.Fields = map[string]string{"orig_bytes": "9", "resp_bytes": "1", "orig_packets": "2", "resp_packets": "2", "duration_ms": "1000", "conn_state": "SF"}
	w := logIngestTest(f, token, Object{"source_id": Str(source, "id"), "events": []Object{{"event_id": "conn", "event": changed}}})
	if w.Code != 207 || Str(objectRows(decodeObject(t, w), "items")[0], "code") != "identity_conflict" {
		t.Fatal("changed replay accepted", w.Body.String())
	}
	bad := netRecord(p, "tls", now)
	bad.SrcPort = "50101"
	ingestNetworkTest(t, f, source, token, "wrong-tuple", bad)
	if len(objectRows(networkQueryTest(t, f, source, ""), "joins")) != 1 {
		t.Fatal("UID alone joined")
	}
	// Independent approval revocation removes current attribution and admission.
	f.auth.mu.Lock()
	f.auth.Memberships[Str(source, "approved_by")][0].Sites = []string{"foreign"}
	f.auth.mu.Unlock()
	w = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/network/sources/"+Str(source, "id"), nil, 0, true)
	if w.Code != 404 {
		t.Fatal("revoked source exposed", w.Code)
	}
}
func TestNetworkPointFindingOwnedLifecycleWithoutOperationalEffects(t *testing.T) {
	f, _ := newLogsFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source, token, p := enabledNetworkSource(t, f, "suricata", now)
	receipt := ingestNetworkTest(t, f, source, token, "alert", netRecord(p, "alert", now))
	snap := networkQueryTest(t, f, source, "")
	findings := objectRows(snap, "findings")
	if len(findings) != 1 {
		t.Fatal(snap)
	}
	finding := findings[0]
	id := Str(finding, "id")
	for _, kind := range []string{"alerts", "notifications"} {
		var rows []Object
		_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { rows, _ = tx.All(context.Background(), kind); return nil })
		for _, row := range rows {
			if Str(row, "origin") == "network_point" || Str(row, "log_detection_id") == id {
				t.Fatal("automatic effects", kind, rows)
			}
		}
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/network/findings/" + id + "/"
	if w := f.do("POST", path+"close", Object{"reason": "premature"}, Num(finding, "version"), true); w.Code != 412 {
		t.Fatal("uninvestigated close", w.Code)
	}
	for _, action := range []string{"acknowledge", "investigate", "disposition", "close"} {
		body := Object{"reason": "Original benign exercise reviewed"}
		if action == "disposition" {
			body["disposition"] = "benign"
		}
		w := f.do("POST", path+action, body, Num(finding, "version"), true)
		if w.Code != 200 {
			t.Fatal(action, w.Code, w.Body.String())
		}
		finding = decodeObject(t, w)
	}
	if Str(finding, "state") != "closed" || len(objectRows(finding, "timeline")) != 4 || Str(finding, "receipt_id") != Str(receipt, "receipt_id") {
		t.Fatal(finding)
	}
	if w := f.do("POST", path+"acknowledge", Object{"reason": "rewrite"}, Num(finding, "version"), true); w.Code != 412 {
		t.Fatal("terminal lifecycle overwritten")
	}
	if w := f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/logs/detections/"+id, nil, 0, true); w.Code != 404 {
		t.Fatal("network authority bypass")
	}
}
func TestNetworkStagedReceiptRecoveryAndAdmissionBudget(t *testing.T) {
	f, b := newLogsFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source, _, p := enabledNetworkSource(t, f, "suricata", now)
	r := netRecord(p, "alert", now)
	raw := Marshal(r)
	id := logEventID(CoreWorkspace, Str(source, "id"), "staged-original")
	e, err := logintel.Normalize(raw, logintel.NormalizeOptions{EventID: id, WorkspaceID: CoreWorkspace, Site: Str(source, "site"), SourceID: Str(source, "id"), SourceName: Str(source, "name"), SourceType: "suricata", AssetID: f.asset, ReceivedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.s.Logs.Journal.Put(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		receipt := NewObject(now.Add(-time.Minute), Object{"id": id, "site": Str(source, "site"), "source_id": Str(source, "id"), "payload_sha256": HashToken(string(raw)), "state": "staged", "due_at": Stamp(now.Add(-time.Minute)), "source_version": Num(source, "version"), "network_record": r, "network_sha256": networkintel.Hash(r)})
		receipt["id"] = id
		return tx.logPut(context.Background(), "receipt", receipt, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	var receipt Object
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { receipt, _ = tx.logGet(context.Background(), "receipt", id); return nil })
	b.fail = true
	if err = f.s.indexLogReceipt(context.Background(), CoreWorkspace, receipt); err != nil {
		t.Fatal(err)
	}
	s := networkQueryTest(t, f, source, "")
	if len(objectRows(s, "findings")) != 1 {
		t.Fatal("recovered acceptance lost finding", s)
	}
	if err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		for i := 1; i < networkintel.RecordLimit; i++ {
			o := NewObject(now, Object{"source_id": Str(source, "id"), "site": Str(source, "site"), "state": "staged"})
			if err := tx.logPut(context.Background(), "receipt", o, 0); err != nil {
				return err
			}
		}
		return tx.stageNetworkRecord(context.Background(), source, Object{}, raw)
	}); err != logintel.ErrCapacity {
		t.Fatal("unbounded network admission", err)
	}
}

func TestNetworkResponseSharedAssetWithoutProbeAndMappingRevocation(t *testing.T) {
	f, _ := newLogsFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	source, token, p := enabledNetworkSource(t, f, "zeek", now)
	ingestNetworkTest(t, f, source, token, "conn", netRecord(p, "conn", now))
	var alert Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, e := tx.Get(context.Background(), "assets", f.asset)
		if e != nil {
			return e
		}
		alert = NewObject(now, Object{"summary": "Original network metadata fixture", "asset_id": f.asset, "site": Str(asset, "site"), "state": "firing", "severity": "warning"})
		return tx.Put(context.Background(), "alerts", alert, 0)
	}); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/" + Str(alert, "id") + "/network"
	w := f.do("GET", path, nil, 0, true)
	if w.Code != 200 {
		t.Fatal("metadata without active probe unavailable", w.Code, w.Body.String())
	}
	snapshot := decodeObject(t, w)
	if len(objectRows(snapshot, "sensors")) != 1 || len(objectRows(snapshot, "service_history")) != 0 {
		t.Fatal(snapshot)
	}
	for _, q := range []string{"?window=7d", "?window=1h&window=24h", "?to=2999-01-01T00:00:00Z", "?asset_id=foreign"} {
		if r := f.do("GET", path+q, nil, 0, true); r.Code != 400 {
			t.Fatal("unbounded query accepted", q, r.Code)
		}
	}
	// Retained originals remain in custody, while current mapping/site changes
	// remove their attribution from the incident view.
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		asset, e := tx.Get(context.Background(), "assets", f.asset)
		if e != nil {
			return e
		}
		asset["site"] = "foreign site"
		return tx.Put(context.Background(), "assets", asset, Num(asset, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	w = f.do("GET", path, nil, 0, true)
	if w.Code != 200 || len(objectRows(decodeObject(t, w), "sensors")) != 0 {
		t.Fatal("stale mapping attribution retained", w.Code, w.Body.String())
	}
}

func TestNetworkRestrictedLinkReasonAndReferenceRemainScoped(t *testing.T) {
	f, _ := newLogsFixture(t)
	var incident Object
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		incident = NewObject(tx.now, Object{"site": "Tripoli DC", "summary": "Restricted original fixture"})
		if e := tx.Put(context.Background(), "incidents", incident, 0); e != nil {
			return e
		}
		finding := Object{"site": "Tripoli DC", "incident_links": []Object{{"incident_id": Str(incident, "id"), "audience": "restricted"}}, "timeline": []Object{{"action": "link-incident", "audience": "restricted", "reason": "restricted link narrative"}, {"action": "acknowledge", "audience": "operational", "reason": "public receipt review"}}}
		m := Membership{ID: CoreWorkspace, Role: "operator", State: "active", Sites: []string{"Tripoli DC"}}
		public, e := tx.publicNetworkFinding(context.Background(), finding, m)
		if e != nil {
			return e
		}
		if len(objectRows(public, "incident_links")) != 0 || len(objectRows(public, "timeline")) != 1 || strings.Contains(string(Marshal(public)), "restricted link narrative") {
			t.Fatal("restricted finding link/history exposed", public)
		}
		m.Role = "lead"
		public, e = tx.publicNetworkFinding(context.Background(), finding, m)
		if e != nil {
			return e
		}
		if len(objectRows(public, "incident_links")) != 1 || len(objectRows(public, "timeline")) != 2 {
			t.Fatal("current review authority lost", public)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNetworkFlowResponseRequiresReviewedAssetMappingAndSharedWindow(t *testing.T) {
	f, source, token, now := flowFixture(t)
	w := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/assets", Object{"name": "Original observed service", "source_id": "lab:observed:service", "connector_id": f.connector, "site": Str(source, "site"), "type": "network"}, 0, true)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	asset := decodeObject(t, w)
	var alert Object
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		alert = NewObject(*now, Object{"summary": "Original flow mapping exercise", "asset_id": Str(asset, "id"), "site": Str(asset, "site"), "state": "firing", "severity": "warning"})
		return tx.Put(context.Background(), "alerts", alert, 0)
	}); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/alerts/" + Str(alert, "id") + "/network"
	w = f.do("GET", path, nil, 0, true)
	if w.Code != 200 || len(objectRows(decodeObject(t, w), "flows")) != 0 {
		t.Fatal("same-site collector inferred an asset mapping", w.Code, w.Body.String())
	}
	settings := flowSettings()
	settings["observed_asset_ids"] = Str(asset, "id")
	source = conditionAction(t, f, source, "collector-propose", Object{"template": "flow_ipfix", "asset_id": f.asset, "settings_json": string(Marshal(settings)), "max_age_seconds": "180", "reason": "Explicit original service observation mapping"})
	source = approveTelegraf(t, f, source)
	if w = sendFlow(f, token, flowMetric(monitoringProfile(source, "collector_config"), *now, 1, 9007199254740993)); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = f.do("GET", path, nil, 0, true)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	snapshot := decodeObject(t, w)
	flows := objectRows(snapshot, "flows")
	if len(flows) != 1 || Str(flows[0], "bytes") != "9007199254740993" || Str(flows[0], "from") != Str(snapshot, "from") || Str(flows[0], "to") != Str(snapshot, "to") {
		t.Fatal("mapped exact flow/shared window missing", snapshot)
	}
	w = f.do("GET", path+"?window=15m&to="+now.Add(-time.Minute).Format(time.RFC3339Nano), nil, 0, true)
	if w.Code != 200 || Num(objectRows(decodeObject(t, w), "flows")[0], "records") != 0 {
		t.Fatal("historical flow window ignored", w.Code, w.Body.String())
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		a, e := tx.Get(context.Background(), "assets", Str(asset, "id"))
		if e != nil {
			return e
		}
		a["site"] = "foreign site"
		return tx.Put(context.Background(), "assets", a, Num(a, "version"))
	}); err != nil {
		t.Fatal(err)
	}
	w = f.do("GET", path, nil, 0, true)
	if w.Code != 200 || len(objectRows(decodeObject(t, w), "flows")) != 0 {
		t.Fatal("revoked observation mapping exposed", w.Code, w.Body.String())
	}
}
