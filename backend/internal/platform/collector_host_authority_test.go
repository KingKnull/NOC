package platform

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http/httptest"
	"noc.local/platform/internal/collectorauth"
	"noc.local/platform/internal/evidence"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func hostAuthorityFixture(t *testing.T) (*fixture, Object, Object, ed25519.PrivateKey, time.Time) {
	t.Helper()
	f, row, _ := repairFixture(t)
	now := time.Now().UTC()
	f.store.Clock = func() time.Time { return now }
	row = approveRepair(t, f, proposeRepair(t, f, fenceRepair(t, f, row)))
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	f.s.CollectorRepairPublicKey = public
	repair := monitoringProfile(row, "collector_repair")
	challenge := collectorauth.Challenge{Format: "collector-host-challenge-v1", ID: ID(), Operation: "quarantine", CollectorID: f.connector, Revision: Str(monitoringProfile(row, "collector_config"), "definition_hash"), ConfigurationSHA256: strings.Repeat("c", 64), BinarySHA256: strings.Repeat("a", 64), RepairID: Str(repair, "id"), FenceNonce: ID(), FenceSHA256: strings.Repeat("a", 64), FenceObservationSHA256: strings.Repeat("d", 64), BootID: ID(), Locks: collectorauth.Locks{Coordination: [2]uint64{1, 10}, Lease: [2]uint64{1, 11}}, CreatedAt: Stamp(now), ExpiresAt: Stamp(now.Add(collectorauth.Lifetime))}
	body := repairPlanBody(row)
	body["operation"] = "quarantine"
	body["challenge_json"] = string(Marshal(challenge))
	return f, row, body, key, now
}
func authorityPath(f *fixture, action string) string {
	return "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector + "/collector-repair-" + action
}
func captureHost(t *testing.T, f *fixture, row, body Object) Object {
	t.Helper()
	response := f.do("POST", authorityPath(f, "authority"), body, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	return decodeObject(t, response)
}
func signedHostBody(t *testing.T, source Object, key ed25519.PrivateKey, now time.Time) Object {
	t.Helper()
	raw, err := collectorauth.Seal(Marshal(source), key, now)
	if err != nil {
		t.Fatal(err)
	}
	return Object{"signed_json": string(raw), "signed_sha256": HashToken(string(raw)), "claim_nonce": ID()}
}
func TestCollectorHostAuthoritySignedClaimIsOneUseAndDoesNotExecute(t *testing.T) {
	f, row, body, key, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	claimBody := signedHostBody(t, source, key, now)
	response := f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	claim := decodeObject(t, response)
	if Str(claim, "host_execution_status") != "not_observed" || Str(claim, "local_fence_release_status") != "not_performed" {
		t.Fatal("claim confused with execution")
	}
	before := collectorDomainSnapshot(t, f)
	response = f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if response.Code != 200 || !bytes.Equal(Marshal(claim), Marshal(decodeObject(t, response))) || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("retry changed lease or state", response.Code)
	}
	claimBody["claim_nonce"] = ID()
	response = f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("same source claimed twice")
	}
	f.store.Clock = func() time.Time { return now.Add(collectorauth.ClaimLifetime) }
	claimBody["claim_nonce"] = Str(claim, "claim_nonce")
	response = f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if response.Code == 200 {
		t.Fatal("retry renewed expired claim")
	}
}
func TestCollectorHostAuthorityCaptureRetryDoesNotRenewSnapshot(t *testing.T) {
	f, row, body, _, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	before := collectorDomainSnapshot(t, f)
	f.store.Clock = func() time.Time { return now.Add(time.Second) }
	second := captureHost(t, f, row, body)
	if !bytes.Equal(Marshal(source), Marshal(second)) || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("capture retry changed source/deadline")
	}
}

func TestCollectorHostAuthorityConcurrentClaimsHaveOneWinner(t *testing.T) {
	f, row, body, key, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	first := signedHostBody(t, source, key, now)
	second := Clone(first)
	second["claim_nonce"] = ID()
	results := make(chan int, 2)
	for _, request := range []Object{first, second} {
		go func(body Object) {
			results <- f.do("POST", authorityPath(f, "claim"), body, Num(source, "source_version"), true).Code
		}(request)
	}
	a, b := <-results, <-results
	if !((a == 200 && b == 412) || (b == 200 && a == 412)) {
		t.Fatal("concurrent claim winners", a, b)
	}
}

func TestCollectorHostAuthorityMalformedRetainedStateCannotResetOneUseGuard(t *testing.T) {
	for _, field := range []string{"host_authorization", "host_claim"} {
		for _, value := range []any{nil, Object{"unexpected": "cannot reset"}} {
			f, row, body, _, _ := hostAuthorityFixture(t)
			err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
				current, _ := tx.Get(context.Background(), "connectors", f.connector)
				repair := monitoringProfile(current, "collector_repair")
				repair[field] = value
				current["collector_repair"] = repair
				return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
			})
			if err != nil {
				t.Fatal(err)
			}
			before := collectorDomainSnapshot(t, f)
			response := f.do("POST", authorityPath(f, "authority"), body, Num(row, "version")+1, true)
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("malformed retained guard reset", field, response.Code)
			}
		}
	}
}

func TestCollectorHostAuthoritySigningTrustStartupRequiresPinnedKeyID(t *testing.T) {
	f, _, _, _, _ := hostAuthorityFixture(t)
	path := filepath.Join(t.TempDir(), "public.pem")
	der, err := x509.MarshalPKIXPublicKey(f.s.CollectorRepairPublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0644); err != nil {
		t.Fatal(err)
	}
	cfg := f.s.Config
	cfg.CollectorRepairPublicKeyFile = path
	cfg.CollectorRepairPublicKeyID = evidence.Hash(f.s.CollectorRepairPublicKey)
	if _, err := NewServer(context.Background(), cfg, f.store, f.auth); err != nil {
		t.Fatal("reviewed key rejected", err)
	}
	cfg.CollectorRepairPublicKeyID = strings.Repeat("f", 64)
	if _, err := NewServer(context.Background(), cfg, f.store, f.auth); err == nil {
		t.Fatal("mismatched signing trust accepted")
	}
	cfg.CollectorRepairPublicKeyID = ""
	if _, err := NewServer(context.Background(), cfg, f.store, f.auth); err == nil {
		t.Fatal("unbound public key accepted")
	}
}
func TestCollectorHostAuthorityCurrentActorsAndCredentialAreRechecked(t *testing.T) {
	for _, scenario := range []string{"approver role", "proposer inactive", "requester site", "credential revoked", "credential changed", "profile changed", "approval renewed", "repair refreshed", "installation changed", "foreign signer"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, body, key, now := hostAuthorityFixture(t)
			source := captureHost(t, f, row, body)
			claimBody := signedHostBody(t, source, key, now)
			switch scenario {
			case "approver role":
				f.auth.mu.Lock()
				f.auth.Memberships[Str(source, "approver_id")][0].Role = "engineer"
				f.auth.mu.Unlock()
			case "proposer inactive":
				f.auth.mu.Lock()
				u := f.auth.Users[Str(source, "proposer_id")]
				u.Active = false
				f.auth.Users[u.ID] = u
				f.auth.mu.Unlock()
			case "requester site":
				f.auth.mu.Lock()
				f.auth.Memberships[f.user.ID][0].Sites = []string{"Foreign"}
				f.auth.mu.Unlock()
			case "credential revoked":
				f.s.mu.Lock()
				delete(f.s.credential, f.connector)
				f.s.mu.Unlock()
			case "credential changed":
				f.s.mu.Lock()
				entry := f.s.credential[f.connector]
				entry.Hash = strings.Repeat("a", 64)
				f.s.credential[f.connector] = entry
				f.s.mu.Unlock()
			case "profile changed":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					a, _ := tx.Get(context.Background(), "assets", f.asset)
					profile := monitoringProfile(a, "monitoring_profile")
					profile["qualification_note"] = "changed"
					a["monitoring_profile"] = profile
					return tx.Put(context.Background(), "assets", a, Num(a, "version"))
				})
			case "approval renewed":
				current := decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
				_ = approveRepair(t, f, current)
			case "repair refreshed":
				current := decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
				repair := monitoringProfile(current, "collector_repair")
				_ = repairAction(t, f, current, "refresh", Object{"repair_id": Str(repair, "id"), "collector_definition_hash": Str(monitoringProfile(current, "collector_config"), "definition_hash"), "reason": "invalidate host source"}, false)
			case "installation changed":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { tx.mem.InstallationID = ID(); return nil })
			case "foreign signer":
				_, wrong, _ := ed25519.GenerateKey(nil)
				claimBody = signedHostBody(t, source, wrong, now)
			}
			before := collectorDomainSnapshot(t, f)
			response := f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true)
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("stale authority claimed", response.Code, response.Body.String())
			}
		})
	}
}
func TestCollectorHostAuthorityRetainedActorsAlsoGateCachedClaim(t *testing.T) {
	f, row, body, key, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	claimBody := signedHostBody(t, source, key, now)
	if r := f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	f.auth.mu.Lock()
	f.auth.Memberships[Str(source, "approver_id")][0].Role = "engineer"
	f.auth.mu.Unlock()
	before := collectorDomainSnapshot(t, f)
	r := f.do("POST", authorityPath(f, "claim"), claimBody, Num(source, "source_version"), true)
	if r.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("cached claim restored withdrawn authority")
	}
}
func TestCollectorHostAuthorityReleaseRequiresCurrentIndependentReviewer(t *testing.T) {
	f, row, body, key, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	signed := signedHostBody(t, source, key, now)
	if r := f.do("POST", authorityPath(f, "claim"), signed, Num(source, "source_version"), true); r.Code != 200 {
		t.Fatal(r.Code)
	}
	row = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	row = releaseRepair(t, f, reportRepair(t, f, row))
	var challenge collectorauth.Challenge
	_ = json.Unmarshal([]byte(Str(body, "challenge_json")), &challenge)
	challenge.ID = ID()
	challenge.Operation = "release"
	body = repairPlanBody(row)
	body["operation"] = "release"
	body["challenge_json"] = string(Marshal(challenge))
	if r := f.do("POST", authorityPath(f, "authority"), body, Num(row, "version"), true); r.Code == 200 {
		t.Fatal("proposer signed release")
	}
	restore := f.asUser(t, Str(monitoringProfile(row, "collector_repair"), "released_by"))
	defer restore()
	released := captureHost(t, f, row, body)
	signed = signedHostBody(t, released, key, now)
	r := f.do("POST", authorityPath(f, "claim"), signed, Num(released, "source_version"), true)
	if r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	if Str(decodeObject(t, r), "local_fence_release_status") != "not_performed" {
		t.Fatal("API released local fence")
	}
}

func TestCollectorHostAuthorityReleaseAfterReviewDelayUsesFreshChallenge(t *testing.T) {
	f, row, body, key, initial := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	signed := signedHostBody(t, source, key, initial)
	if r := f.do("POST", authorityPath(f, "claim"), signed, Num(source, "source_version"), true); r.Code != 200 {
		t.Fatal(r.Code)
	}
	row = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	row = releaseRepair(t, f, reportRepair(t, f, row))
	now := initial.Add(10 * time.Minute)
	f.store.Clock = func() time.Time { return now }
	var challenge collectorauth.Challenge
	_ = json.Unmarshal([]byte(Str(body, "challenge_json")), &challenge)
	challenge.ID, challenge.Operation = ID(), "release"
	challenge.FenceObservationSHA256 = strings.Repeat("e", 64)
	challenge.CreatedAt, challenge.ExpiresAt = Stamp(now), Stamp(now.Add(collectorauth.Lifetime))
	body = repairPlanBody(row)
	body["operation"], body["challenge_json"] = "release", string(Marshal(challenge))
	restore := f.asUser(t, Str(monitoringProfile(row, "collector_repair"), "released_by"))
	defer restore()
	released := captureHost(t, f, row, body)
	if Str(released, "plan_sha256") != Str(source, "plan_sha256") || Str(released, "plan_json") != Str(source, "plan_json") {
		t.Fatal("release rewrote executed plan")
	}
	signed = signedHostBody(t, released, key, now)
	r := f.do("POST", authorityPath(f, "claim"), signed, Num(released, "source_version"), true)
	if r.Code != 200 || Str(decodeObject(t, r), "local_fence_release_status") != "not_performed" {
		t.Fatal("fresh release claim failed or claimed local execution", r.Code)
	}
}
func TestCollectorHostAuthorityReauthenticatesAfterBodyAndRejectsMalformedRequests(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site", "duplicate", "alias", "missing", "csrf", "version"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, body, _, _ := hostAuthorityFixture(t)
			raw := Marshal(body)
			if scenario == "duplicate" {
				raw = []byte(strings.Replace(string(raw), "\"operation\":\"quarantine\"", "\"operation\":\"quarantine\",\"operation\":\"quarantine\"", 1))
			}
			if scenario == "alias" {
				raw = []byte(strings.Replace(string(raw), "\"challenge_json\"", "\"Challenge_JSON\"", 1))
			}
			if scenario == "missing" {
				delete(body, "plan_sha256")
				raw = Marshal(body)
			}
			reader := &collectorReviewBody{Reader: bytes.NewReader(raw), hook: func() {
				if scenario == "logout" {
					_ = f.auth.Logout(context.Background(), f.cookie.Value)
				} else if scenario == "role" || scenario == "site" {
					f.auth.mu.Lock()
					if scenario == "role" {
						f.auth.Memberships[f.user.ID][0].Role = "viewer"
					} else {
						f.auth.Memberships[f.user.ID][0].Sites = []string{"Foreign"}
					}
					f.auth.mu.Unlock()
				}
			}}
			request := httptest.NewRequest("POST", authorityPath(f, "authority"), io.NopCloser(reader))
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
				t.Fatal("invalid request mutated authority", scenario, response.Code, response.Body.String())
			}
		})
	}
}

func claimedReleaseFixture(t *testing.T) (*fixture, Object, Object, Object, Object, ed25519.PrivateKey, time.Time, string) {
	t.Helper()
	f, row, body, key, now := hostAuthorityFixture(t)
	source := captureHost(t, f, row, body)
	signed := signedHostBody(t, source, key, now)
	if response := f.do("POST", authorityPath(f, "claim"), signed, Num(source, "source_version"), true); response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	path := "/api/v1/workspaces/" + CoreWorkspace + "/connectors/" + f.connector
	row = decodeObject(t, f.do("GET", path, nil, 0, true))
	row = releaseRepair(t, f, reportRepair(t, f, row))
	var challenge collectorauth.Challenge
	_ = json.Unmarshal([]byte(Str(body, "challenge_json")), &challenge)
	challenge.ID, challenge.Operation = ID(), "release"
	body = repairPlanBody(row)
	body["operation"], body["challenge_json"] = "release", string(Marshal(challenge))
	restore := f.asUser(t, Str(monitoringProfile(row, "collector_repair"), "released_by"))
	source = captureHost(t, f, row, body)
	signed = signedHostBody(t, source, key, now)
	response := f.do("POST", authorityPath(f, "claim"), signed, Num(source, "source_version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	claim := decodeObject(t, response)
	restore()
	row = decodeObject(t, f.do("GET", path, nil, 0, true))
	reviewer := f.coverage(t)
	review := Object{"repair_id": Str(source, "repair_id"), "plan_sha256": Str(source, "plan_sha256"), "execution_sha256": Str(source, "execution_sha256"), "authority_id": Str(source, "id"), "claim_nonce": Str(claim, "claim_nonce"), "review_evidence": "Exact private abort/inspection record reviewed; current restart block independently observed", "local_fence_release_status": "not_committed_block_verified"}
	review["review_sha256"] = HashToken(Str(review, "review_evidence"))
	return f, row, source, claim, review, key, now, reviewer
}

func freshReleaseBody(row Object, source Object, now time.Time) Object {
	var challenge collectorauth.Challenge
	_ = json.Unmarshal([]byte(Str(source, "challenge_json")), &challenge)
	challenge.ID = ID()
	challenge.CreatedAt = Stamp(now)
	challenge.ExpiresAt = Stamp(now.Add(collectorauth.Lifetime))
	body := repairPlanBody(row)
	body["operation"], body["challenge_json"] = "release", string(Marshal(challenge))
	return body
}

func TestCollectorHostAuthorityConsumedReleaseRequiresIndependentReviewAndRetainsHistory(t *testing.T) {
	f, row, source, claim, review, key, initial, reviewer := claimedReleaseFixture(t)
	now := initial.Add(31 * time.Second)
	f.store.Clock = func() time.Time { return now }
	restore := f.asUser(t, Str(source, "requested_by"))
	body := freshReleaseBody(row, source, now)
	before := collectorDomainSnapshot(t, f)
	if response := f.do("POST", authorityPath(f, "authority"), body, Num(row, "version"), true); response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("consumed release reset without review", response.Code)
	}
	restore()
	restore = f.asUser(t, reviewer)
	response := f.do("POST", authorityPath(f, "claim-review"), review, Num(row, "version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	accepted := decodeObject(t, response)
	restore()
	if Str(accepted, "verification_status") != "operator_report_only" || Str(accepted, "decision_authority") != "fresh_release_capture_only" {
		t.Fatal("review claimed host proof")
	}
	row = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	restore = f.asUser(t, Str(source, "requested_by"))
	defer restore()
	fresh := captureHost(t, f, row, body)
	if Str(fresh, "id") == Str(source, "id") || Str(fresh, "plan_json") != Str(source, "plan_json") || Str(fresh, "execution_sha256") != Str(source, "execution_sha256") {
		t.Fatal("fresh capture rewrote repaired source")
	}
	before = collectorDomainSnapshot(t, f)
	another := freshReleaseBody(row, source, now)
	if response = f.do("POST", authorityPath(f, "authority"), another, Num(fresh, "source_version"), true); response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("review silently renewed by second replacement capture")
	}
	if retry := captureHost(t, f, row, body); !bytes.Equal(Marshal(retry), Marshal(fresh)) {
		t.Fatal("exact capture retry changed replacement source")
	}
	signed := signedHostBody(t, fresh, key, now)
	response = f.do("POST", authorityPath(f, "claim"), signed, Num(fresh, "source_version"), true)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	row = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
	repair := monitoringProfile(row, "collector_repair")
	if !bytes.Equal(Marshal(monitoringProfile(monitoringProfile(repair, "host_claim_history"), Str(source, "id"))), Marshal(claim)) || !bytes.Equal(Marshal(monitoringProfile(repair, "previous_host_claim_review")), Marshal(accepted)) {
		t.Fatal("old claim/review erased")
	}
	before = collectorDomainSnapshot(t, f)
	oldSigned := signedHostBody(t, source, key, initial)
	if response = f.do("POST", authorityPath(f, "claim"), oldSigned, Num(source, "source_version"), true); response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
		t.Fatal("old signed source renewed after review")
	}
}

func TestCollectorHostAuthorityClaimReviewRejectsUnsafeOrUnboundAssertions(t *testing.T) {
	for _, scenario := range []string{"live claim", "same releaser", "same proposer", "wrong nonce", "wrong source", "wrong report", "wrong digest", "released", "missing", "null", "alias", "duplicate", "stale version", "revoked credential", "reviewer site", "installation changed"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, source, _, review, _, initial, reviewer := claimedReleaseFixture(t)
			now := initial.Add(31 * time.Second)
			if scenario == "live claim" {
				now = initial
			}
			f.store.Clock = func() time.Time { return now }
			actor := reviewer
			switch scenario {
			case "same releaser":
				actor = Str(source, "requested_by")
			case "same proposer":
				actor = Str(source, "proposer_id")
			case "wrong nonce":
				review["claim_nonce"] = ID()
			case "wrong source":
				review["authority_id"] = ID()
			case "wrong report":
				review["execution_sha256"] = strings.Repeat("a", 64)
			case "wrong digest":
				review["review_sha256"] = strings.Repeat("a", 64)
			case "released":
				review["local_fence_release_status"] = "released"
			case "missing":
				delete(review, "claim_nonce")
			case "null":
				review["claim_nonce"] = nil
			case "alias":
				review["Claim_Nonce"] = review["claim_nonce"]
				delete(review, "claim_nonce")
			case "revoked credential":
				f.s.mu.Lock()
				delete(f.s.credential, f.connector)
				f.s.mu.Unlock()
			case "reviewer site":
				f.auth.mu.Lock()
				f.auth.Memberships[reviewer][0].Sites = []string{"foreign"}
				f.auth.mu.Unlock()
			case "installation changed":
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { tx.mem.InstallationID = ID(); return nil })
			}
			restore := f.asUser(t, actor)
			defer restore()
			before := collectorDomainSnapshot(t, f)
			expected := Num(row, "version")
			if scenario == "stale version" {
				expected--
			}
			var response *httptest.ResponseRecorder
			if scenario == "duplicate" {
				raw := strings.Replace(string(Marshal(review)), "\"claim_nonce\":", "\"claim_nonce\":\""+ID()+"\",\"claim_nonce\":", 1)
				request := httptest.NewRequest("POST", authorityPath(f, "claim-review"), strings.NewReader(raw))
				request.Header.Set("Content-Type", "application/json")
				request.Header.Set("Origin", "http://noc.test")
				request.Header.Set("X-CSRF-Token", f.user.CSRF)
				request.Header.Set("If-Match", fmt.Sprint(expected))
				request.AddCookie(f.cookie)
				response = httptest.NewRecorder()
				f.s.ServeHTTP(response, request)
			} else {
				response = f.do("POST", authorityPath(f, "claim-review"), review, expected, true)
			}
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("unsafe review mutated domain", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorHostAuthorityClaimReviewWithdrawalAndMalformedStateGateFreshClaim(t *testing.T) {
	for _, scenario := range []string{"role before capture", "role before claim", "credential after review", "null review", "boolean version", "changed report"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, source, _, review, key, initial, reviewer := claimedReleaseFixture(t)
			now := initial.Add(31 * time.Second)
			f.store.Clock = func() time.Time { return now }
			restore := f.asUser(t, reviewer)
			response := f.do("POST", authorityPath(f, "claim-review"), review, Num(row, "version"), true)
			restore()
			if response.Code != 200 {
				t.Fatal(response.Code, response.Body.String())
			}
			row = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
			restore = f.asUser(t, Str(source, "requested_by"))
			defer restore()
			body := freshReleaseBody(row, source, now)
			var fresh Object
			if scenario == "role before claim" {
				fresh = captureHost(t, f, row, body)
			}
			if strings.HasPrefix(scenario, "role") {
				f.auth.mu.Lock()
				f.auth.Memberships[reviewer][0].Role = "engineer"
				f.auth.mu.Unlock()
			} else if scenario == "credential after review" {
				f.s.mu.Lock()
				entry := f.s.credential[f.connector]
				entry.Hash = strings.Repeat("a", 64)
				f.s.credential[f.connector] = entry
				f.s.mu.Unlock()
			} else {
				_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					current, _ := tx.Get(context.Background(), "connectors", f.connector)
					repair := monitoringProfile(current, "collector_repair")
					value := monitoringProfile(repair, "host_claim_review")
					if scenario == "null review" {
						repair["host_claim_review"] = nil
					} else if scenario == "boolean version" {
						value["reviewed_connector_version"] = true
					} else {
						value["execution_sha256"] = strings.Repeat("a", 64)
					}
					current["collector_repair"] = repair
					return tx.Put(context.Background(), "connectors", current, Num(current, "version"))
				})
				row = decodeObject(t, f.do("GET", "/api/v1/workspaces/"+CoreWorkspace+"/connectors/"+f.connector, nil, 0, true))
			}
			before := collectorDomainSnapshot(t, f)
			if scenario == "role before claim" {
				response = f.do("POST", authorityPath(f, "claim"), signedHostBody(t, fresh, key, now), Num(fresh, "source_version"), true)
			} else {
				response = f.do("POST", authorityPath(f, "authority"), body, Num(row, "version"), true)
			}
			if response.Code == 200 || !bytes.Equal(before, collectorDomainSnapshot(t, f)) {
				t.Fatal("withdrawn/malformed review admitted fresh claim", response.Code, response.Body.String())
			}
		})
	}
}

func TestCollectorHostAuthorityConcurrentClaimReviewsHaveOneWinner(t *testing.T) {
	f, row, _, _, review, _, initial, reviewer := claimedReleaseFixture(t)
	f.store.Clock = func() time.Time { return initial.Add(31 * time.Second) }
	restore := f.asUser(t, reviewer)
	defer restore()
	results := make(chan int, 2)
	for range 2 {
		go func() {
			results <- f.do("POST", authorityPath(f, "claim-review"), review, Num(row, "version"), true).Code
		}()
	}
	a, b := <-results, <-results
	if !((a == 200 && b == 412) || (b == 200 && a == 412)) {
		t.Fatal("concurrent reviews", a, b)
	}
}

func TestCollectorHostAuthorityClaimReviewRechecksSessionAfterBody(t *testing.T) {
	for _, scenario := range []string{"logout", "role", "site", "csrf", "version"} {
		t.Run(scenario, func(t *testing.T) {
			f, row, _, _, review, _, initial, reviewer := claimedReleaseFixture(t)
			f.store.Clock = func() time.Time { return initial.Add(31 * time.Second) }
			restore := f.asUser(t, reviewer)
			defer restore()
			reader := &collectorReviewBody{Reader: bytes.NewReader(Marshal(review)), hook: func() {
				if scenario == "logout" {
					_ = f.auth.Logout(context.Background(), f.cookie.Value)
				} else if scenario == "role" || scenario == "site" {
					f.auth.mu.Lock()
					defer f.auth.mu.Unlock()
					if scenario == "role" {
						f.auth.Memberships[reviewer][0].Role = "engineer"
					} else {
						f.auth.Memberships[reviewer][0].Sites = []string{"foreign"}
					}
				}
			}}
			request := httptest.NewRequest("POST", authorityPath(f, "claim-review"), io.NopCloser(reader))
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
				t.Fatal("review restored revoked session/permission", response.Code, response.Body.String())
			}
		})
	}
}
