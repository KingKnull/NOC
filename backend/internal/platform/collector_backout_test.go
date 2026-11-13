package platform

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/collectorauth"
)

func backoutPath(f *fixture, action string) string { return authorityPath(f, "backout-"+action) }
func backoutRow(t *testing.T, f *fixture) Object {
	t.Helper()
	return decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
}

func backoutFixture(t *testing.T) (*fixture, Object, Object, Object, ed25519.PrivateKey, time.Time, string) {
	t.Helper()
	f, row, body, key, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	claim := signedHostBody(t, source, key, now)
	if response := f.do("POST", authorityPath(f, "claim"), claim, Num(source, "source_version"), true); response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	row = reportRepair(t, f, backoutRow(t, f))
	original, _ := collectorauth.ParsePlan(Str(source, "plan_json"))
	var challenge collectorauth.Challenge
	_ = json.Unmarshal([]byte(Str(source, "challenge_json")), &challenge)
	plan := collectorauth.BackoutPlan{Format: "collector-backout-plan-v1", QuarantineAuthorityID: Str(source, "id"), RepairID: Str(source, "repair_id"), QuarantinePlanSHA256: Str(source, "plan_sha256"), QuarantineJournalSHA256: strings.Repeat("a", 64), QuarantineReportSHA256: Str(monitoringProfile(monitoringProfile(row, "collector_repair"), "execution"), "execution_sha256"), ArchiveSHA256: original.ArchiveSHA256, ManifestSHA256: original.ManifestSHA256, SelectionSHA256: original.SelectionSHA256, ConfigurationSHA256: original.ConfigurationSHA256, FenceNonce: challenge.FenceNonce, FenceSHA256: challenge.FenceSHA256, OriginalInode: [2]uint64{1, 10}, CurrentInode: [2]uint64{1, 11}, OriginalNativeSHA256: strings.Repeat("a", 64), CurrentTreeSHA256: strings.Repeat("b", 64), CurrentSnapshotSHA256: strings.Repeat("c", 64), RestoreAction: "restore_original_keep_fenced", DuplicateDeliveryStatus: "unverified", CustodyReference: "Independent full-original restoration review; duplicate delivery remains unknown"}
	propose := Object{"repair_id": Str(source, "repair_id"), "plan_json": string(Marshal(plan)), "reason": "Restore full originals and preserve actual current artifacts; no replay"}
	challenge.ID = ID()
	challenge.Operation = "backout"
	body = Object{"repair_id": Str(source, "repair_id"), "plan_sha256": HashToken(Str(propose, "plan_json")), "challenge_json": string(Marshal(challenge))}
	reviewer := f.coverage(t)
	return f, row, propose, body, key, now, reviewer
}

func approvedBackout(t *testing.T) (*fixture, Object, Object, ed25519.PrivateKey, time.Time, string) {
	t.Helper()
	f, row, proposal, body, key, now, reviewer := backoutFixture(t)
	response := f.do("POST", backoutPath(f, "propose"), proposal, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	row = backoutRow(t, f)
	restore := f.asUser(t, reviewer)
	response = f.do("POST", backoutPath(f, "approve"), Object{"repair_id": body["repair_id"], "plan_sha256": body["plan_sha256"], "restoration_acceptance": "All original records return under fences; delivered duplicates and rejected records are independently reviewed before any restart"}, Num(row, "version"), true)
	restore()
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return f, backoutRow(t, f), body, key, now, reviewer
}

func TestCollectorBackoutIndependentApprovalClaimAndReportKeepBothFences(t *testing.T) {
	f, row, body, key, now, _ := approvedBackout(t)
	before := Num(row, "collector_repair_generation")
	repair := monitoringProfile(row, "collector_repair")
	originalReport := Clone(monitoringProfile(repair, "execution"))
	originalProposal := Clone(monitoringProfile(repair, "proposal"))
	response := f.do("POST", backoutPath(f, "authority"), body, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	source := decodeObject(t, response)
	if Str(source, "operation") != "backout" || Str(source, "released_by") != "" {
		t.Fatal("backout confused with release")
	}
	claimBody := signedHostBody(t, source, key, now)
	response = f.do("POST", backoutPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	claim := decodeObject(t, response)
	snapshot := collectorDomainSnapshot(t, f)
	response = f.do("POST", backoutPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if response.Code != 200 || !bytes.Equal(Marshal(claim), Marshal(decodeObject(t, response))) || !bytes.Equal(snapshot, collectorDomainSnapshot(t, f)) {
		t.Fatal("claim retry renewed/mutated backout")
	}
	claimBody["claim_nonce"] = ID()
	if response = f.do("POST", backoutPath(f, "claim"), claimBody, Num(source, "source_version"), true); response.Code == 200 {
		t.Fatal("second one-use claim succeeded")
	}
	row = backoutRow(t, f)
	response = f.do("POST", backoutPath(f, "report"), Object{"repair_id": body["repair_id"], "plan_sha256": body["plan_sha256"], "report_sha256": strings.Repeat("a", 64), "report_evidence": "Exact host backout receipt; operator report only"}, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	row = backoutRow(t, f)
	repair = monitoringProfile(row, "collector_repair")
	if !collectorRepairFenced(row) || Num(row, "collector_repair_generation") != before || !bytes.Equal(Marshal(monitoringProfile(repair, "execution")), Marshal(originalReport)) || !bytes.Equal(Marshal(monitoringProfile(repair, "proposal")), Marshal(originalProposal)) || Str(monitoringProfile(monitoringProfile(repair, "backout"), "report"), "verification_status") != "operator_report_only" {
		t.Fatal("backout released admission or rewrote original evidence")
	}
	release := repairPlanBody(row)
	release["execution_sha256"] = Str(originalReport, "execution_sha256")
	release["release_review"] = "Old release must remain invalid"
	if response = f.do("POST", authorityPath(f, "release"), release, Num(row, "version"), true); response.Code == 200 {
		t.Fatal("old loss approval released restored originals")
	}
}

func TestCollectorBackoutOriginalBindingAndIndependentApprovalCannotBeSubstituted(t *testing.T) {
	for _, scenario := range []string{"wrong original ID", "wrong report", "changed plan", "same inode", "boolean inode", "duplicate", "self approve", "foreign reviewer", "stale version", "null backout"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, proposal, body, _, _, reviewer := backoutFixture(t)
			if scenario == "wrong original ID" || scenario == "wrong report" || scenario == "changed plan" || scenario == "same inode" || scenario == "boolean inode" {
				var plan Object
				_ = json.Unmarshal([]byte(Str(proposal, "plan_json")), &plan)
				switch scenario {
				case "wrong original ID":
					plan["quarantine_authority_id"] = ID()
				case "wrong report":
					plan["quarantine_report_sha256"] = strings.Repeat("b", 64)
				case "changed plan":
					plan["archive_sha256"] = strings.Repeat("b", 64)
				case "same inode":
					plan["current_inode"] = plan["original_inode"]
				case "boolean inode":
					plan["original_inode"] = []any{1, true}
				}
				proposal["plan_json"] = string(Marshal(plan))
			}
			if scenario == "null backout" {
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					current, _ := tx.Get(context.Background(), "connectors", f.connector)
					repair := monitoringProfile(current, "collector_repair")
					repair["backout"] = nil
					current["collector_repair"] = repair
					return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
				})
				row = backoutRow(t, f)
			}
			if scenario == "self approve" || scenario == "foreign reviewer" {
				response := f.do("POST", backoutPath(f, "propose"), proposal, Num(row, "version"), true)
				if response.Code != 200 {
					t.Fatal(response.Code, response.Body.String())
				}
				row = backoutRow(t, f)
				if scenario == "foreign reviewer" {
					f.auth.mu.Lock()
					f.auth.Memberships[reviewer][0].Sites = []string{"foreign"}
					f.auth.mu.Unlock()
					restore := f.asUser(t, reviewer)
					defer restore()
				}
				before := collectorDomainSnapshot(t, f)
				response = f.do("POST", backoutPath(f, "approve"), Object{"repair_id": body["repair_id"], "plan_sha256": body["plan_sha256"], "restoration_acceptance": "No self approval"}, Num(row, "version"), true)
				if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
					t.Fatal("unsafe approval mutated domain", response.Code)
				}
				return
			}
			before := collectorDomainSnapshot(t, f)
			version := Num(row, "version")
			if scenario == "stale version" {
				version--
			}
			var response *httptest.ResponseRecorder
			if scenario == "duplicate" {
				raw := strings.Replace(string(Marshal(proposal)), "\"repair_id\":", "\"repair_id\":\""+ID()+"\",\"repair_id\":", 1)
				request := httptest.NewRequest("POST", backoutPath(f, "propose"), strings.NewReader(raw))
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Origin", "http://noc.test")
				request.Header.Set("X-CSRF-Token", f.user.CSRF)
				request.Header.Set("If-Match", fmt.Sprint(version))
				request.AddCookie(f.cookie)
				response = httptest.NewRecorder()
				f.s.ServeHTTP(response, request)
			} else {
				response = f.do("POST", backoutPath(f, "propose"), proposal, version, true)
			}
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("unsafe backout plan mutated domain", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorBackoutWithdrawnCurrentAuthorityAndExpiredClaimsDoNotRenew(t *testing.T) {
	for _, scenario := range []string{"reviewer role", "proposer site", "credential rotated", "installation changed", "source expired", "claim expired", "malformed claim", "foreign operation"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, body, key, now, reviewer := approvedBackout(t)
			response := f.do("POST", backoutPath(f, "authority"), body, Num(row, "version"), true)
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			source := decodeObject(t, response)
			signed := signedHostBody(t, source, key, now)
			if scenario == "claim expired" || scenario == "malformed claim" {
				response = f.do("POST", backoutPath(f, "claim"), signed, Num(source, "source_version"), true)
				if response.Code != 200 {
					t.Fatal(response.Code, response.Body.String())
				}
			}
			switch scenario {
			case "reviewer role":
				f.auth.mu.Lock()
				f.auth.Memberships[reviewer][0].Role = "engineer"
				f.auth.mu.Unlock()
			case "proposer site":
				f.auth.mu.Lock()
				f.auth.Memberships[f.user.ID][0].Sites = []string{"foreign"}
				f.auth.mu.Unlock()
			case "credential rotated":
				f.s.mu.Lock()
				entry := f.s.credential[f.connector]
				entry.Hash = strings.Repeat("a", 64)
				f.s.credential[f.connector] = entry
				f.s.mu.Unlock()
			case "installation changed":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { tx.mem.InstallationID = ID(); return nil })
			case "source expired":
				f.store.Clock = func() time.Time { return now.Add(collectorauth.Lifetime) }
			case "claim expired":
				f.store.Clock = func() time.Time { return now.Add(collectorauth.ClaimLifetime) }
			case "malformed claim":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					current, _ := tx.Get(context.Background(), "connectors", f.connector)
					repair := monitoringProfile(current, "collector_repair")
					backout := monitoringProfile(repair, "backout")
					backout["host_claim"] = nil
					repair["backout"] = backout
					current["collector_repair"] = repair
					return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
				})
			case "foreign operation":
				signed["signed_json"] = strings.Replace(Str(signed, "signed_json"), "noc.collector-repair-authority-v1", "noc.other-authority", 1)
				signed["signed_sha256"] = HashToken(Str(signed, "signed_json"))
			}
			before := collectorDomainSnapshot(t, f)
			response = f.do("POST", backoutPath(f, "claim"), signed, Num(source, "source_version"), true)
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("withdrawn/invalid authority renewed backout", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorBackoutConcurrentClaimsHaveOneWinner(t *testing.T) {
	f, row, body, key, now, _ := approvedBackout(t)
	response := f.do("POST", backoutPath(f, "authority"), body, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	source := decodeObject(t, response)
	first := signedHostBody(t, source, key, now)
	second := Clone(first)
	second["claim_nonce"] = ID()
	results := make(chan int, 2)
	for _, body := range []Object{first, second} {
		go func(body Object) {
			results <- f.do("POST", backoutPath(f, "claim"), body, Num(source, "source_version"), true).Code
		}(body)
	}
	a, b := <-results, <-results
	if !((a == 200 && b == 412) || (b == 200 && a == 412)) {
		t.Fatal("multiple claim winners", a, b)
	}
}

func TestCollectorBackoutReauthenticatesAfterBodyRead(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site", "csrf", "version"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, proposal, _, _, _, _ := backoutFixture(t)
			reader := &collectorReviewBody{Reader: bytes.NewReader(Marshal(proposal)), hook: func() {
				if scenario == "logout" {
					_ = f.auth.Logout(context.Background(), f.cookie.Value)
				} else if scenario == "role" || scenario == "site" {
					f.auth.mu.Lock()
					defer f.auth.mu.Unlock()
					if scenario == "role" {
						f.auth.Memberships[f.user.ID][0].Role = "viewer"
					} else {
						f.auth.Memberships[f.user.ID][0].Sites = []string{"foreign"}
					}
				}
			}}
			request := httptest.NewRequest("POST", backoutPath(f, "propose"), io.NopCloser(reader))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Origin", "http://noc.test")
			request.AddCookie(f.cookie)
			if scenario != "csrf" {
				request.Header.Set("X-CSRF-Token", f.user.CSRF)
			}
			if scenario != "version" {
				request.Header.Set("If-Match", fmt.Sprint(Num(row, "version")))
			}
			before := collectorDomainSnapshot(t, f)
			response := httptest.NewRecorder()
			f.s.ServeHTTP(response, request)
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("revoked identity authorized backout", response.Code)
			}
		})
	}
}

func TestCollectorBackoutProposalRejectsInFlightAdmissionAfterStoreWrite(t *testing.T) {
	f, row, proposal, _, _, now, _ := backoutFixture(t)
	row = releaseRepair(t, f, row)
	token := Token()
	f.s.mu.Lock()
	credential := f.s.credential[f.connector]
	credential.Hash = HashToken(token)
	f.s.credential[f.connector] = credential
	f.s.mu.Unlock()
	definition := monitoringProfile(row, "collector_config")
	var after []byte
	store := &testTelemetryStore{WriteHook: func() {
		response := f.do("POST", backoutPath(f, "propose"), proposal, Num(row, "version"), true)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		after = collectorDomainSnapshot(t, f)
	}}
	f.s.Telemetry = store
	response := f.sendTelegraf(token, telegrafPayload(definition, now, true))
	if response.Code != 412 || store.Writes != 1 || len(store.Samples) == 0 || !bytes.Equal(after, collectorDomainSnapshot(t, f)) {
		t.Fatal("old admission published operational recovery after backout fence", response.Code, response.Body.String())
	}
}

func claimedBackoutForRetry(t *testing.T) (*fixture, Object, Object, Object, ed25519.PrivateKey, time.Time, string) {
	t.Helper()
	f, row, challenge, key, now, reviewer := approvedBackout(t)
	response := f.do("POST", backoutPath(f, "authority"), challenge, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	source := decodeObject(t, response)
	signed := signedHostBody(t, source, key, now)
	response = f.do("POST", backoutPath(f, "claim"), signed, Num(source, "source_version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	claim := decodeObject(t, response)
	f.store.Clock = func() time.Time { return now.Add(40 * time.Second) }
	return f, source, claim, challenge, key, now, reviewer
}

func backoutRetryBody(t *testing.T, source, claim Object, observed time.Time) Object {
	t.Helper()
	plan, err := collectorauth.ParseBackoutPlan(Str(source, "plan_json"))
	if err != nil {
		t.Fatal(err)
	}
	e := collectorauth.BackoutRetryEvidence{Format: "collector-backout-retry-evidence-v1", AuthorityID: Str(source, "id"), RepairID: Str(source, "repair_id"), PlanSHA256: Str(source, "plan_sha256"), ClaimNonce: Str(claim, "claim_nonce"), PriorClaimSHA256: HashToken(string(Marshal(claim))), SignedSHA256: Str(claim, "signed_sha256"), ConfigurationSHA256: plan.ConfigurationSHA256, FenceNonce: plan.FenceNonce, FenceSHA256: plan.FenceSHA256, OriginalInode: plan.OriginalInode, CurrentInode: plan.CurrentInode, CurrentTreeSHA256: plan.CurrentTreeSHA256, CurrentSnapshotSHA256: plan.CurrentSnapshotSHA256, Outcome: "backout_not_observed_keep_fenced", ObservedAt: Stamp(observed)}
	raw := string(Marshal(e))
	return Object{"repair_id": source["repair_id"], "plan_sha256": source["plan_sha256"], "authority_id": source["id"], "claim_nonce": claim["claim_nonce"], "evidence_json": raw, "evidence_sha256": HashToken(raw)}
}

func TestCollectorBackoutReviewedRetryRetainsHistoryAndUsesNewSignedAuthority(t *testing.T) {
	f, source, claim, challenge, key, now, reviewer := claimedBackoutForRetry(t)
	original := Clone(source)
	oldClaim := Clone(claim)
	for attempt := 1; attempt <= 2; attempt++ {
		when := now.Add(time.Duration(attempt) * 40 * time.Second)
		f.store.Clock = func() time.Time { return when }
		row := backoutRow(t, f)
		body := backoutRetryBody(t, source, claim, when)
		restore := f.asUser(t, reviewer)
		response := f.do("POST", backoutPath(f, "claim-review"), body, Num(row, "version"), true)
		restore()
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		review := decodeObject(t, response)
		if Str(review, "verification_status") != "operator_report_only" || Str(review, "decision_authority") != "fresh_backout_capture_only" {
			t.Fatal(review)
		}
		row = backoutRow(t, f)
		previous := Clone(source)
		var c collectorauth.Challenge
		_ = json.Unmarshal([]byte(Str(challenge, "challenge_json")), &c)
		c.ID = ID()
		c.CreatedAt = Stamp(when)
		c.ExpiresAt = Stamp(when.Add(collectorauth.Lifetime))
		challenge["challenge_json"] = string(Marshal(c))
		response = f.do("POST", backoutPath(f, "authority"), challenge, Num(row, "version"), true)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		source = decodeObject(t, response)
		if Str(source, "id") == Str(previous, "id") || Str(source, "plan_json") != Str(original, "plan_json") || !bytesEqualObject(source["backout_retry"], review) {
			t.Fatal("retry not independently bound", source)
		}
		// The original consumed signature never becomes claimable again.
		before := collectorDomainSnapshot(t, f)
		response = f.do("POST", backoutPath(f, "claim"), signedHostBody(t, previous, key, when.Add(-40*time.Second)), Num(previous, "source_version"), true)
		if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
			t.Fatal("old claim resurrected")
		}
		signed := signedHostBody(t, source, key, when)
		response = f.do("POST", backoutPath(f, "claim"), signed, Num(source, "source_version"), true)
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		claim = decodeObject(t, response)
		row = backoutRow(t, f)
		backout := monitoringProfile(monitoringProfile(row, "collector_repair"), "backout")
		if len(monitoringProfile(backout, "attempt_history")) != attempt || !collectorRepairFenced(row) {
			t.Fatal("history/fence lost", backout)
		}
		history := monitoringProfile(backout, "attempt_history")
		if !bytesEqualObject(monitoringProfile(history, Str(original, "id"))["claim"], oldClaim) {
			t.Fatal("original claim overwritten")
		}
	}
}

func TestCollectorBackoutRetryReviewRejectsChangedAuthorityOrObservation(t *testing.T) {
	for _, scenario := range []string{"requester", "executor", "before expiry", "wrong claim", "wrong hash", "wrong snapshot", "committed", "future", "before claim expiry", "installation", "credential", "reviewer site", "null claim", "missing field"} {
		t.Run(scenario, func(t *testing.T) {
			f, source, claim, _, _, now, reviewer := claimedBackoutForRetry(t)
			body := backoutRetryBody(t, source, claim, now.Add(40*time.Second))
			var e Object
			_ = json.Unmarshal([]byte(Str(body, "evidence_json")), &e)
			switch scenario {
			case "before expiry":
				f.store.Clock = func() time.Time { return now.Add(time.Second) }
			case "wrong claim":
				body["claim_nonce"] = ID()
			case "wrong hash":
				body["evidence_sha256"] = strings.Repeat("a", 64)
			case "wrong snapshot":
				e["current_snapshot_sha256"] = strings.Repeat("f", 64)
			case "committed":
				e["outcome"] = "backout_commit_observed"
			case "future":
				e["observed_at"] = Stamp(now.Add(time.Hour))
			case "before claim expiry":
				e["observed_at"] = Stamp(now)
			case "installation":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { tx.mem.InstallationID = ID(); return nil })
			case "credential":
				f.s.mu.Lock()
				entry := f.s.credential[f.connector]
				entry.Hash = strings.Repeat("f", 64)
				f.s.credential[f.connector] = entry
				f.s.mu.Unlock()
			case "reviewer site":
				f.auth.mu.Lock()
				f.auth.Memberships[reviewer][0].Sites = []string{"foreign"}
				f.auth.mu.Unlock()
			case "null claim":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					row, _ := tx.Get(context.Background(), "connectors", f.connector)
					repair := monitoringProfile(row, "collector_repair")
					backout := monitoringProfile(repair, "backout")
					backout["host_claim"] = nil
					repair["backout"] = backout
					row["collector_repair"] = repair
					return tx.Put(context.Background(), "connectors", row, Num(row, "version"))
				})
			case "missing field":
				delete(e, "current_inode")
			}
			if scenario == "wrong snapshot" || scenario == "committed" || scenario == "future" || scenario == "before claim expiry" || scenario == "missing field" {
				body["evidence_json"] = string(Marshal(e))
				body["evidence_sha256"] = HashToken(Str(body, "evidence_json"))
			}
			row := backoutRow(t, f)
			before := collectorDomainSnapshot(t, f)
			if scenario != "requester" && scenario != "executor" {
				restore := f.asUser(t, reviewer)
				defer restore()
			}
			response := f.do("POST", backoutPath(f, "claim-review"), body, Num(row, "version"), true)
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("unsafe retry review changed domain", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorBackoutRetryReviewerWithdrawalBlocksCaptureAndCachedClaim(t *testing.T) {
	for _, point := range []string{"capture", "claim", "cached claim"} {
		t.Run(point, func(t *testing.T) {
			f, source, claim, challenge, key, now, _ := claimedBackoutForRetry(t)
			reviewer := f.coverage(t)
			restore := f.asUser(t, reviewer)
			row := backoutRow(t, f)
			response := f.do("POST", backoutPath(f, "claim-review"), backoutRetryBody(t, source, claim, now.Add(40*time.Second)), Num(row, "version"), true)
			restore()
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			row = backoutRow(t, f)
			var signed Object
			if point != "capture" {
				response = f.do("POST", backoutPath(f, "authority"), challenge, Num(row, "version"), true)
				if response.Code != 200 {
					t.Fatal(response.Code, response.Body.String())
				}
				source = decodeObject(t, response)
				signed = signedHostBody(t, source, key, now.Add(40*time.Second))
				if point == "cached claim" {
					response = f.do("POST", backoutPath(f, "claim"), signed, Num(source, "source_version"), true)
					if response.Code != 200 {
						t.Fatal(response.Code, response.Body.String())
					}
				}
			}
			f.auth.mu.Lock()
			f.auth.Memberships[reviewer][0].Role = "engineer"
			f.auth.mu.Unlock()
			before := collectorDomainSnapshot(t, f)
			if point == "capture" {
				response = f.do("POST", backoutPath(f, "authority"), challenge, Num(row, "version"), true)
			} else {
				response = f.do("POST", backoutPath(f, "claim"), signed, Num(source, "source_version"), true)
			}
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("withdrawn review renewed authority", response.Code, response.Body.String())
			}
		})
	}
}
