package platform

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func repairFixture(t *testing.T) (*fixture, Object, string) {
	t.Helper()
	f, source, token := telegrafFixture(t)
	proposal := Object{"template": "host_linux", "asset_id": f.asset, "settings_json": "{}", "max_age_seconds": "180", "buffer_mode": "disk", "buffer_evidence": "Synthetic storage/restart evidence only", "reason": "Repair fixture"}
	source = decodeObject(t, f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-propose", proposal, Num(source, "version"), true))
	source = approveTelegraf(t, f, source)
	return f, source, token
}

func repairAction(t *testing.T, f *fixture, source Object, action string, body Object, other bool) Object {
	t.Helper()
	if other {
		restore := f.asUser(t, f.coverage(t))
		defer restore()
	}
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-"+action, body, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(action, response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}

func fenceRepair(t *testing.T, f *fixture, source Object) Object {
	return repairAction(t, f, source, "fence", Object{"collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "reason": "Preserve rejected backlog"}, false)
}

func quarantinePlan(selected bool) string {
	q, r, disposition := 2, 0, "quarantine_all"
	if selected {
		q, r, disposition = 1, 1, "quarantine_selected"
	}
	return string(Marshal(collectorQuarantinePlan{Format: "collector-quarantine-plan-v1", ArchiveSHA256: strings.Repeat("a", 64), ManifestSHA256: strings.Repeat("b", 64), ConfigurationSHA256: strings.Repeat("c", 64), LocalFenceSHA256: strings.Repeat("d", 64), SelectionSHA256: strings.Repeat("e", 64), NativeRecordCount: 2, QuarantineRecordCount: q, ReplayRecordCount: r, Disposition: disposition, CustodyReference: "private-evidence-fixture"}))
}

func proposeRepair(t *testing.T, f *fixture, source Object) Object {
	return repairAction(t, f, source, "propose", Object{"repair_id": Str(monitoringProfile(source, "collector_repair"), "id"), "plan_json": quarantinePlan(true), "reason": "Retain originals and review exact selection"}, false)
}

func repairPlanBody(source Object) Object {
	repair := monitoringProfile(source, "collector_repair")
	return Object{"repair_id": Str(repair, "id"), "plan_sha256": Str(monitoringProfile(repair, "proposal"), "plan_sha256")}
}

func approveRepair(t *testing.T, f *fixture, source Object) Object {
	body := repairPlanBody(source)
	body["loss_acceptance"] = "One quarantined record is retained but will not be admitted"
	return repairAction(t, f, source, "approve", body, true)
}

func reportRepair(t *testing.T, f *fixture, source Object) Object {
	body := repairPlanBody(source)
	body["execution_sha256"], body["execution_evidence"] = strings.Repeat("f", 64), "Local execution is a report, not host verification"
	return repairAction(t, f, source, "execution", body, false)
}

func releaseRepair(t *testing.T, f *fixture, source Object) Object {
	body := repairPlanBody(source)
	body["execution_sha256"], body["release_review"] = strings.Repeat("f", 64), "Retained spool and local restart controls reviewed separately"
	return repairAction(t, f, source, "release", body, true)
}

func TestCollectorRepairFenceRejectsIngressButPermitsReadOnlyReview(t *testing.T) {
	f, source, token := repairFixture(t)
	source = fenceRepair(t, f, source)
	before := collectorDomainSnapshot(t, f)
	store := &testTelemetryStore{}
	f.s.Telemetry = store
	definition := monitoringProfile(source, "collector_config")
	batch := telegrafPayload(definition, time.Now(), true)
	if response := f.sendTelegraf(token, batch); response.Code != 412 || store.Writes != 0 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("fenced collector admitted telemetry or changed state", response.Code, response.Body.String())
	}
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/replay-review", Object{"collector_definition_hash": Str(definition, "definition_hash"), "batch_json": string(Marshal(batch))}, 0, true)
	if response.Code != 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("fenced read-only review unavailable or mutating", response.Code, response.Body.String())
	}
	response = f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/telemetry", nil, 0, true)
	if response.Code != 200 || Str(decodeObject(t, response), "heartbeat_status") != "repair_fenced" {
		t.Fatal("fence invisible to collector evidence", response.Code, response.Body.String())
	}
}

func TestCollectorRepairFenceAndReleaseDuringStoreWriteRejectsOldAdmission(t *testing.T) {
	for _, release := range []bool{false, true} {
		t.Run(fmt.Sprint(release), func(t *testing.T) {
			f, source, token := repairFixture(t)
			now := time.Now()
			f.store.Clock = func() time.Time { return now }
			definition := monitoringProfile(source, "collector_config")
			var after []byte
			store := &testTelemetryStore{WriteHook: func() {
				source = fenceRepair(t, f, source)
				if release {
					source = repairAction(t, f, source, "cancel", Object{"repair_id": Str(monitoringProfile(source, "collector_repair"), "id"), "no_change_sha256": strings.Repeat("d", 64), "reason": "No local changes; cancel admission fence"}, true)
				}
				after = collectorDomainSnapshot(t, f)
			}}
			f.s.Telemetry = store
			if response := f.sendTelegraf(token, telegrafPayload(definition, now, true)); response.Code != 412 || store.Writes != 1 || len(store.Samples) == 0 || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
				t.Fatal("pre-fence request published operational evidence after fence/release", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorRepairApprovalsReleaseAndOriginalSourceEvidence(t *testing.T) {
	f, source, token := repairFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	f.s.Telemetry = &testTelemetryStore{}
	definition := monitoringProfile(source, "collector_config")
	old := telegrafPayload(definition, now, true)
	if response := f.sendTelegraf(token, old); response.Code != 204 {
		t.Fatal(response.Code)
	}
	source = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	now = now.Add(time.Second)
	source = proposeRepair(t, f, fenceRepair(t, f, source))
	body := repairPlanBody(source)
	body["loss_acceptance"] = "Reviewed loss"
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-approve", body, Num(source, "version"), true)
	if response.Code != 403 {
		t.Fatal("self approval allowed", response.Code, response.Body.String())
	}
	source = approveRepair(t, f, source)
	bad := repairPlanBody(source)
	bad["execution_sha256"], bad["release_review"] = strings.Repeat("f", 64), "Missing report"
	restore := f.asUser(t, f.coverage(t))
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-release", bad, Num(source, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("release without report", response.Code)
	}
	source = reportRepair(t, f, source)
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-release", bad, Num(source, "version"), true)
	if response.Code != 403 {
		t.Fatal("executor self release", response.Code)
	}
	now = now.Add(time.Second)
	source = releaseRepair(t, f, source)
	if collectorRepairFenced(source) || Str(monitoringProfile(source, "collector_repair"), "state") != "awaiting_source_evidence" {
		t.Fatal(source)
	}
	for _, batch := range []TelegrafBatch{old, telegrafPayload(definition, now.Add(time.Second), true)} {
		if response := f.sendTelegraf(token, batch); response.Code != 204 {
			t.Fatal(response.Code, response.Body.String())
		}
	}
	source = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	if Str(monitoringProfile(source, "collector_repair"), "state") != "awaiting_source_evidence" {
		t.Fatal("old replay/future clocks proved restart", source)
	}
	now = now.Add(2 * time.Second)
	if response := f.sendTelegraf(token, telegrafPayload(definition, now, false)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	source = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	if Str(monitoringProfile(source, "collector_repair"), "state") != "awaiting_source_evidence" {
		t.Fatal("one stream completed restart", source)
	}
	now = now.Add(time.Second)
	if response := f.sendTelegraf(token, telegrafPayload(definition, now, true)); response.Code != 204 {
		t.Fatal(response.Code, response.Body.String())
	}
	source = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	repair := monitoringProfile(source, "collector_repair")
	if Str(repair, "state") != "post_release_streams_observed" || Str(repair, "service_recovery_status") != "unverified" || Str(repair, "local_queue_status") != "unverified" {
		t.Fatal("restart confused with recovery", repair)
	}
	before := collectorDomainSnapshot(t, f)
	batch := telegrafPayload(definition, now, true)
	var reserved []byte
	store := f.s.Telemetry.(*testTelemetryStore)
	store.WriteHook = func() { reserved = collectorReservationSnapshot(t, f, before, batch, store) }
	if response := f.sendTelegraf(token, batch); response.Code != 204 || len(reserved) == 0 || !bytes.Equal(reserved, collectorDomainSnapshot(t, f)) {
		t.Fatal("duplicate post-repair receipt mutated evidence")
	}
}

func TestCollectorRepairBindingRefreshKeepsFenceAndInvalidatesPriorDecision(t *testing.T) {
	f, source, _ := repairFixture(t)
	source = approveRepair(t, f, proposeRepair(t, f, fenceRepair(t, f, source)))
	old := repairPlanBody(source)
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/rotate-credential", Object{}, Num(source, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code)
	}
	source = decodeObject(t, response)
	if !collectorRepairFenced(source) {
		t.Fatal("credential rotation removed fence")
	}
	old["execution_sha256"], old["execution_evidence"] = strings.Repeat("f", 64), "Stale approval"
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-execution", old, Num(source, "version"), true)
	if response.Code != 412 {
		t.Fatal("old credential-bound plan accepted", response.Code)
	}
	source = repairAction(t, f, source, "refresh", Object{"repair_id": Str(monitoringProfile(source, "collector_repair"), "id"), "collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "reason": "Rebase reviewed rotated credential"}, false)
	repair := monitoringProfile(source, "collector_repair")
	if !collectorRepairFenced(source) || len(monitoringProfile(repair, "approval")) != 0 || repair["changes_possible"] != true {
		t.Fatal("refresh lost prior risk or fence", repair)
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		found := false
		for _, entry := range tx.mem.Audit[CoreWorkspace] {
			if Str(entry, "action") != "collector-repair-refresh" {
				continue
			}
			data := monitoringProfile(entry, "data")
			previous := monitoringProfile(data, "previous_repair")
			if Str(monitoringProfile(previous, "proposal"), "plan_sha256") != Str(old, "plan_sha256") || len(monitoringProfile(previous, "approval")) == 0 || data["request"] != nil {
				t.Fatal("refresh failed to retain exact prior approval without request-body duplication", data)
			}
			found = true
		}
		if !found {
			t.Fatal("missing retained refresh audit")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	restore := f.asUser(t, f.coverage(t))
	response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-cancel", Object{"repair_id": Str(repair, "id"), "no_change_sha256": strings.Repeat("a", 64), "reason": "Cannot cancel previously approved changes"}, Num(source, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("refresh laundered approval into no-change cancellation", response.Code)
	}
}

func TestCollectorRepairCurrentActorsAndCachedApprovalRemainAuthoritative(t *testing.T) {
	for _, scenario := range []string{"proposer withdrawn", "approver role withdrawn", "executor site withdrawn", "cached approval"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, _ := repairFixture(t)
			source = proposeRepair(t, f, fenceRepair(t, f, source))
			proposer := f.user.ID
			approver := f.coverage(t)
			restore := f.asUser(t, approver)
			body := repairPlanBody(source)
			body["loss_acceptance"] = "Reviewed quarantine selection"
			path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/collector-repair-approve"
			version := Num(source, "version")
			response := f.keyed(path, body, version, "repair-approval")
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			source = decodeObject(t, response)
			restore()
			if scenario != "cached approval" {
				source = reportRepair(t, f, source)
			}
			f.auth.mu.Lock()
			switch scenario {
			case "proposer withdrawn", "cached approval":
				user := f.auth.Users[proposer]
				user.Active = false
				f.auth.Users[proposer] = user
			case "approver role withdrawn":
				f.auth.Memberships[approver][0].Role = "engineer"
			case "executor site withdrawn":
				f.auth.Memberships[proposer][0].Sites = []string{"Benghazi"}
			}
			f.auth.mu.Unlock()
			if scenario == "cached approval" {
				restore = f.asUser(t, approver)
				before := collectorDomainSnapshot(t, f)
				response = f.keyed(path, body, version, "repair-approval")
				if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
					t.Fatal("cached approval survived proposer withdrawal", response.Code)
				}
				restore()
			} else {
				restore = f.asUser(t, f.coverage(t))
				body = repairPlanBody(source)
				body["execution_sha256"], body["release_review"] = strings.Repeat("f", 64), "Independent release"
				before := collectorDomainSnapshot(t, f)
				response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-release", body, Num(source, "version"), true)
				if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
					t.Fatal("withdrawn retained authority released fence", response.Code)
				}
				restore()
			}
		})
	}
}

func TestCollectorRepairBodyVersionAndCSRFGuardsDoNotMutate(t *testing.T) {
	f, source, _ := repairFixture(t)
	valid := string(Marshal(Object{"collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "reason": "Fence and preserve"}))
	for _, scenario := range []string{"duplicate", "unknown", "oversized", "csrf", "version"} {
		raw := valid
		switch scenario {
		case "duplicate":
			raw = strings.Replace(raw, `"reason":"Fence and preserve"`, `"reason":"Fence and preserve","reason":"Other"`, 1)
		case "unknown":
			raw = strings.TrimSuffix(raw, "}") + `,"unfence":true}`
		case "oversized":
			raw = strings.Repeat(" ", 65537)
		}
		request := httptest.NewRequest("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-fence", strings.NewReader(raw))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://noc.test")
		request.AddCookie(f.cookie)
		if scenario != "csrf" {
			request.Header.Set("X-CSRF-Token", f.user.CSRF)
		}
		if scenario != "version" {
			request.Header.Set("If-Match", fmt.Sprint(Num(source, "version")))
		}
		before := collectorDomainSnapshot(t, f)
		response := httptest.NewRecorder()
		f.s.ServeHTTP(response, request)
		if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
			t.Fatal(scenario, response.Code, response.Body.String())
		}
	}
}

func TestCollectorRepairExpiredApprovalCannotReleaseAndCanBeReviewedAgain(t *testing.T) {
	f, source, _ := repairFixture(t)
	now := time.Now()
	f.store.Clock = func() time.Time { return now }
	source = reportRepair(t, f, approveRepair(t, f, proposeRepair(t, f, fenceRepair(t, f, source))))
	now = now.Add(time.Hour)
	body := repairPlanBody(source)
	body["execution_sha256"], body["release_review"] = strings.Repeat("f", 64), "Expired review"
	restore := f.asUser(t, f.coverage(t))
	response := f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-release", body, Num(source, "version"), true)
	restore()
	if response.Code != 412 {
		t.Fatal("expired approval released fence", response.Code)
	}
	source = releaseRepair(t, f, approveRepair(t, f, source))
	if collectorRepairFenced(source) {
		t.Fatal("fresh independent review could not release")
	}
}

func TestCollectorRepairChangedBindingBlocksReleaseAndCachedApproval(t *testing.T) {
	for _, change := range []string{"profile", "source asset", "site", "configuration", "cached profile"} {
		t.Run(change, func(t *testing.T) {
			f, source, _ := repairFixture(t)
			source = proposeRepair(t, f, fenceRepair(t, f, source))
			approver := f.coverage(t)
			body := repairPlanBody(source)
			body["loss_acceptance"] = "Review exact binding"
			version := Num(source, "version")
			restore := f.asUser(t, approver)
			path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/collector-repair-approve"
			response := f.keyed(path, body, version, "bound-repair-approval")
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			source = decodeObject(t, response)
			restore()
			if change != "cached profile" {
				source = reportRepair(t, f, source)
			}
			if change == "configuration" {
				source = approveTelegraf(t, f, proposeTelegraf(t, f, source))
			} else if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				asset, err := tx.Get(context.Background(), "assets", f.asset)
				if err != nil {
					return err
				}
				switch change {
				case "profile", "cached profile":
					profile := monitoringProfile(asset, "monitoring_profile")
					profile["revision"] = Num(profile, "revision") + 1
					asset["monitoring_profile"] = profile
				case "source asset":
					asset["source_id"] = "changed-local-identity"
				case "site":
					asset["site"] = "Benghazi"
					current, err := tx.Get(context.Background(), "connectors", f.connector)
					if err != nil {
						return err
					}
					current["site"] = "Benghazi"
					if err := tx.Put(context.Background(), "connectors", current, Num(current, "version")); err != nil {
						return err
					}
					source = current
				}
				return tx.Put(context.Background(), "assets", asset, Num(asset, "version"))
			}); err != nil {
				t.Fatal(err)
			}
			restore = f.asUser(t, approver)
			before := collectorDomainSnapshot(t, f)
			if change == "cached profile" {
				response = f.keyed(path, body, version, "bound-repair-approval")
			} else {
				body = repairPlanBody(source)
				body["execution_sha256"], body["release_review"] = strings.Repeat("f", 64), "Must reject changed binding"
				response = f.do("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-release", body, Num(source, "version"), true)
			}
			if response.Code != 412 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("changed binding escaped repair fence", change, response.Code, response.Body.String())
			}
			restore()
		})
	}
}

func TestCollectorRepairRejectsAmbiguousIncompleteAndContradictoryPlans(t *testing.T) {
	valid := quarantinePlan(true)
	if _, err := parseCollectorQuarantinePlan(valid); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{strings.Replace(valid, `"native_record_count":2`, `"native_record_count":2,"native_record_count":2`, 1), strings.Replace(valid, `"native_record_count":2,`, "", 1), strings.Replace(valid, `"native_record_count":2`, `"native_record_count":null`, 1), strings.Replace(valid, `"native_record_count":2`, `"native_record_count":3`, 1), strings.Replace(valid, `"quarantine_record_count":1`, `"quarantine_record_count":100001`, 1), strings.Replace(valid, `"quarantine_selected"`, `"quarantine_all"`, 1), valid + "{}", strings.Replace(valid, `"selection_sha256"`, `"Selection_SHA256"`, 1)} {
		if _, err := parseCollectorQuarantinePlan(raw); err == nil {
			t.Fatal("ambiguous/contradictory plan accepted", raw)
		}
	}
	for _, source := range []Object{{"collector_repair": nil}, {"collector_repair": Object{}}, {"collector_repair": Object{"state": "unknown", "admission_fenced": false}}} {
		if !collectorRepairFenced(source) {
			t.Fatal("malformed repair removed fence")
		}
	}
}

func TestCollectorRepairRechecksSessionAndRoleAfterReadingRequest(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, _ := repairFixture(t)
			body := Marshal(Object{"collector_definition_hash": Str(monitoringProfile(source, "collector_config"), "definition_hash"), "reason": "Fence before repair"})
			var after []byte
			reader := &collectorReviewBody{Reader: bytes.NewReader(body), hook: func() {
				if scenario == "logout" {
					if err := f.auth.Logout(context.Background(), f.cookie.Value); err != nil {
						t.Fatal(err)
					}
				} else {
					f.auth.mu.Lock()
					if scenario == "role" {
						f.auth.Memberships[f.user.ID][0].Role = "viewer"
					} else {
						f.auth.Memberships[f.user.ID][0].Sites = []string{"Benghazi"}
					}
					f.auth.mu.Unlock()
				}
				after = collectorDomainSnapshot(t, f)
			}}
			request := httptest.NewRequest("POST", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector+"/collector-repair-fence", io.NopCloser(reader))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", "http://noc.test")
			request.Header.Set("If-Match", fmt.Sprint(Num(source, "version")))
			request.Header.Set("X-CSRF-Token", f.user.CSRF)
			request.AddCookie(f.cookie)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			if response.Code == 200 || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
				t.Fatal("withdrawn repair authority committed fence", response.Code, response.Body.String())
			}
		})
	}
}
