package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"noc.local/platform/internal/topology"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSNMPCredentialJSONBoundaries(t *testing.T) {
	valid := `{"edge":{"kind":"v2c","community":"fixture-community","revision":"r1","grants":[{"workspace_id":"` + CoreWorkspace + `","site":"Tripoli DC","targets":["192.0.2.10:161"]}]}}`
	var pretty any
	if err := json.Unmarshal([]byte(valid), &pretty); err != nil {
		t.Fatal(err)
	}
	formatted, _ := json.MarshalIndent(pretty, "", "  ")
	for name, raw := range map[string]string{"formatted": string(formatted) + "\n", "CRLF": strings.ReplaceAll(string(formatted), "\n", "\r\n") + "\r\n"} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseSNMPSecrets(raw); err != nil {
				t.Fatalf("valid JSON formatting rejected: %v", err)
			}
		})
	}
	invalid := map[string]string{
		"duplicate-reference": `{"edge":{"kind":"v2c","community":"fixture-community"},"edge":{"kind":"v2c","community":"different-community"}}`,
		"escaped-duplicate":   `{"edge":{"kind":"v2c","community":"fixture-community","communit\u0079":"different-community"}}`,
		"duplicate-kind":      `{"edge":{"kind":"v2c","kind":"v2c","community":"fixture-community"}}`,
		"huge-whitespace":     strings.Repeat(" ", 64*1024+1),
		"invalid-utf8":        strings.Replace(valid, "fixture", string([]byte{0xff}), 1),
		"duplicate-grant-key": strings.Replace(valid, `"site":"Tripoli DC"`, `"site":"Tripoli DC","site":"Tripoli DC"`, 1),
		"extra-document":      valid + " {}",
		"missing-grants":      strings.Replace(valid, `,"grants":[{"workspace_id":"`+CoreWorkspace+`","site":"Tripoli DC","targets":["192.0.2.10:161"]}]`, "", 1),
		"wildcard-site":       strings.Replace(valid, "Tripoli DC", "*", 1),
		"hostname":            strings.Replace(valid, "192.0.2.10:161", "device.example:161", 1),
		"missing-port":        strings.Replace(valid, "192.0.2.10:161", "192.0.2.10", 1),
		"mapped-address":      strings.Replace(valid, "192.0.2.10:161", "[::ffff:192.0.2.10]:161", 1),
		"multicast":           strings.Replace(valid, "192.0.2.10:161", "224.0.0.1:161", 1),
		"zero-port":           strings.Replace(valid, "192.0.2.10:161", "192.0.2.10:0", 1),
		"duplicate-target":    strings.Replace(valid, `"192.0.2.10:161"`, `"192.0.2.10:161","192.0.2.10:161"`, 1),
		"case-alias":          strings.Replace(valid, `"site"`, `"Site"`, 1),
		"empty-revision":      strings.Replace(valid, `"r1"`, `""`, 1),
		"null-revision":       strings.Replace(valid, `"r1"`, `null`, 1),
	}
	for name, raw := range invalid {
		t.Run(name, func(t *testing.T) {
			if _, err := parseSNMPSecrets(raw); err == nil {
				t.Fatal("unsafe provisioning accepted")
			}
		})
	}
}

func TestSNMPCredentialFileRejectsUnsafeObjects(t *testing.T) {
	t.Setenv("NOC_SNMP_CREDENTIALS", "")
	dir := snmpPrivateFixtureDir(t)
	safe := filepath.Join(dir, "secret.json")
	if err := os.WriteFile(safe, []byte(`{"edge":{"kind":"v2c","community":"fixture-community"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	symlink := filepath.Join(dir, "linked.json")
	if err := os.Symlink(safe, symlink); err != nil {
		t.Fatal(err)
	}
	public := filepath.Join(dir, "public.json")
	if err := os.WriteFile(public, []byte(`{"edge":{"kind":"v2c","community":"fixture-community"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"symlink": symlink, "public": public, "directory": dir} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("NOC_SNMP_CREDENTIALS_FILE", path)
			if _, err := snmpSecretsFromEnv(); err == nil {
				t.Fatal("unsafe credential file accepted")
			}
		})
	}
}

// Permit only the controlled agent endpoints known to this test fixture.
func snmpPermitFixtureTargets(f *topologyFixture, targets []string) {
	secret := f.s.snmpSecrets["test-v2c"]
	for _, target := range targets {
		present := false
		for _, existing := range secret.Grants[0].Targets {
			if existing == target {
				present = true
			}
		}
		if !present {
			secret.Grants[0].Targets = append(secret.Grants[0].Targets, target)
		}
	}
	f.s.snmpSecrets["test-v2c"] = secret
}

func TestSNMPCredentialGrantVisibilityAndProposalDenials(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp"
	secret := f.s.snmpSecrets["test-v2c"]
	foreign := secret
	foreign.Grants = []snmpCredentialGrant{{WorkspaceID: LabWorkspace, Site: "Tripoli DC", Targets: []string{"192.0.2.10:161"}}}
	hidden := secret
	hidden.Grants = []snmpCredentialGrant{{WorkspaceID: CoreWorkspace, Site: "Other site", Targets: []string{"192.0.2.10:161"}}}
	f.s.snmpSecrets["foreign"] = foreign
	f.s.snmpSecrets["other-site"] = hidden
	f.s.snmpSecrets["legacy"] = snmpSecret{Kind: "v2c", Community: "fixture-legacy-community"}
	// Apply the same site restriction to current database-backed membership that
	// Store.With rechecks; initial scope alone is not the assertion under test.
	f.auth.mu.Lock()
	for i := range f.auth.Memberships[f.user.ID] {
		if f.auth.Memberships[f.user.ID][i].ID == CoreWorkspace {
			f.auth.Memberships[f.user.ID][i].Sites = []string{"Tripoli DC"}
		}
	}
	f.auth.mu.Unlock()
	r := f.do("GET", base+"/credentials", nil, 0, true)
	if r.Code != 200 || strings.Contains(r.Body.String(), "foreign") || strings.Contains(r.Body.String(), "other-site") || strings.Contains(r.Body.String(), "legacy") || !strings.Contains(r.Body.String(), `"credential_revision":"r1"`) {
		t.Fatalf("credential visibility: %d %s", r.Code, r.Body.String())
	}
	snmpNoSecrets(t, "scoped-list", r.Body.String())
	for _, name := range []string{"foreign", "other-site", "legacy", "missing", "wrong-port", "wrong-target", "wrong-revision", "no-revision"} {
		t.Run(name, func(t *testing.T) {
			body := snmpPlanBody(f.Profile, []string{"192.0.2.10:161"}, "test-v2c", 100)
			c := body["config"].(Object)
			switch name {
			case "wrong-port":
				c["targets"] = []string{"192.0.2.10:162"}
			case "wrong-target":
				c["targets"] = []string{"192.0.2.99:161"}
			case "wrong-revision":
				c["credential_revision"] = "r2"
			case "no-revision":
				delete(c, "credential_revision")
			default:
				c["credential_ref"] = name
			}
			r := f.keyed(base+"/plans", body, 0, "credential-denial-"+name)
			if r.Code != 400 {
				t.Fatalf("ungranted proposal accepted: %d %s", r.Code, r.Body.String())
			}
		})
	}
}

func TestSNMPCredentialRotationApprovalAndHistoricalPins(t *testing.T) {
	snmpEnv(t)
	f := newTopologyFixture(t)
	base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp/plans"
	r := f.keyed(base, snmpPlanBody(f.Profile, []string{"192.0.2.10:161"}, "test-v2c", 100), 0, "old-revision")
	if r.Code != 201 {
		t.Fatal(r.Code, r.Body.String())
	}
	plan := decodeObject(t, r)
	secret := f.s.snmpSecrets["test-v2c"]
	secret.Revision = "r2"
	f.s.snmpSecrets["test-v2c"] = secret
	restore := f.asUser(t, f.coverage(t))
	r = f.do("POST", base+"/"+Str(plan, "id")+"/approve", Object{"reason": "Rotation must invalidate old proposed pin"}, Num(plan, "version"), true)
	restore()
	if r.Code != 412 {
		t.Fatal("stale revision approved", r.Code, r.Body.String())
	}
	// Historical unpinned configs retain byte-for-byte old hash shape and reads.
	cfg, err := snmpConfig(plan)
	if err != nil {
		t.Fatal(err)
	}
	cfg.CredentialRevision = ""
	legacy := Clone(plan)
	legacy["id"], legacy["config"], legacy["config_hash"] = ID(), cfg, HashToken(string(Marshal(cfg)))
	if strings.Contains(string(Marshal(cfg)), "credential_revision") {
		t.Fatal("legacy hash shape changed")
	}
	if err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.discoveryPut(context.Background(), "snmp_plans", legacy, 0) }); err != nil {
		t.Fatal(err)
	}
	r = f.do("GET", base+"/"+Str(legacy, "id"), nil, 0, true)
	if r.Code != 200 {
		t.Fatal("legacy read", r.Code, r.Body.String())
	}
	restore = f.asUser(t, f.coverage(t))
	r = f.do("POST", base+"/"+Str(legacy, "id")+"/approve", Object{"reason": "No implicit adoption of new credentials"}, Num(legacy, "version"), true)
	restore()
	if r.Code != 412 {
		t.Fatal("legacy pin approved", r.Code, r.Body.String())
	}
}

func TestSNMPCredentialGrantFencesStartsAndPublication(t *testing.T) {
	for _, stage := range []string{"before-start", "before-datagram", "before-publication"} {
		t.Run(stage, func(t *testing.T) {
			snmpEnv(t)
			f := newTopologyFixture(t)
			plan := snmpExecutionApprovedPlan(t, f, []string{"192.0.2.10:161"}, "grant-fence")
			rotate := func() {
				secret := f.s.snmpSecrets["test-v2c"]
				secret.Revision = "r2"
				f.s.snmpSecrets["test-v2c"] = secret
			}
			called := 0
			f.s.collectSNMP = func(ctx context.Context, rc snmpRunConfig) snmpCollection {
				called++
				if snmpCredentialAccesses(t, f) != 1 {
					t.Fatal("collection began without exactly one committed credential-access audit")
				}
				if stage == "before-datagram" {
					rotate()
					if err := rc.Authorize(ctx); err == nil {
						t.Fatal("rotated credential passed per-datagram authority")
					}
				}
				if stage == "before-publication" {
					secret := f.s.snmpSecrets["test-v2c"]
					secret.Grants = nil
					f.s.snmpSecrets["test-v2c"] = secret
				}
				return snmpCollection{StartedAt: time.Now().UTC(), CompletedAt: time.Now().UTC(), LocalChassis: rc.LocalChassis, Agents: []snmpAgentResult{{Agent: rc.Targets[0], State: "collected", Found: 1, Observed: []topology.Observation{snmpFakeRow("Gi0/1")}}}}
			}
			if stage == "before-start" {
				rotate()
			}
			base := "/api/v1/workspaces/" + CoreWorkspace + "/snmp/plans/" + Str(plan, "id") + "/runs"
			r := f.keyed(base, Object{"reason": "Controlled credential authority change"}, Num(plan, "version"), "grant-run")
			if stage == "before-start" {
				if r.Code != 412 || called != 0 || snmpCredentialAccesses(t, f) != 0 {
					t.Fatalf("stale grant started: %d calls=%d", r.Code, called)
				}
			} else {
				if r.Code != 200 || called != 1 || Str(decodeObject(t, r), "state") != "authorization_changed" {
					t.Fatal(r.Code, r.Body.String(), called)
				}
				r = f.keyed(base, Object{"reason": "Controlled credential authority change"}, Num(plan, "version"), "grant-run")
				if r.Code != 200 || called != 1 || snmpCredentialAccesses(t, f) != 1 {
					t.Fatal("replay re-acquired credentials", r.Code, called)
				}
			}
			if batches, links := snmpCounts(t, f); batches != 0 || links != 0 {
				t.Fatalf("ungranted run published: %d %d", batches, links)
			}
			snmpNoSecrets(t, "grant-fence", r.Body.String())
		})
	}
}

func snmpCredentialAccesses(t *testing.T, f *topologyFixture) int {
	t.Helper()
	count := 0
	err := f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		rows := tx.mem.Audit[tx.WS]
		for _, row := range rows {
			snmpNoSecrets(t, "credential-audit", string(Marshal(row)))
			if Str(row, "action") == "snmp.credential.accessed" {
				count++
				data := snmpObject(t, row["data"])
				if Str(data, "credential_ref") != "test-v2c" || Str(data, "credential_revision") != "r1" || Str(data, "plan_id") == "" || Str(row, "resource_id") == "" {
					t.Fatal("incomplete acquisition provenance", row)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// Go test relocates TMPDIR into the group-writable checkout. Use an owned
// private OS-temp directory so positive filesystem cases meet the real policy.
func snmpPrivateFixtureDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "anie-snmp-credentials-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func TestSNMPCredentialProfileLimitsAndSerialization(t *testing.T) {
	entry := func() Object {
		return Object{"kind": "v2c", "community": "fixture-community", "revision": "r1", "grants": []Object{{"workspace_id": CoreWorkspace, "site": "Tripoli DC", "targets": []string{"192.0.2.10:161", "[2001:db8::1]:161"}}}}
	}
	valid := string(Marshal(Object{"edge": entry()}))
	if _, err := parseSNMPSecrets(valid + strings.Repeat(" ", snmpCredentialBytes-len(valid))); err != nil {
		t.Fatal("exact envelope bound rejected", err)
	}
	for _, which := range []string{"grant-count", "target-count", "duplicate-grant", "field-type", "unknown-field", "null-target", "broadcast", "profile-count"} {
		t.Run(which, func(t *testing.T) {
			e := entry()
			g := e["grants"].([]Object)[0]
			envelope := Object{"edge": e}
			switch which {
			case "grant-count":
				grants := []Object{}
				for i := 0; i < 17; i++ {
					grants = append(grants, Object{"workspace_id": CoreWorkspace, "site": fmt.Sprint("site", i), "targets": []string{"192.0.2.10:161"}})
				}
				e["grants"] = grants
			case "target-count":
				targets := []string{}
				for i := 1; i <= 65; i++ {
					targets = append(targets, fmt.Sprintf("192.0.2.%d:161", i))
				}
				g["targets"] = targets
			case "duplicate-grant":
				e["grants"] = []Object{g, g}
			case "field-type":
				e["community"] = 12345678
			case "unknown-field":
				e["Community"] = "fixture-community"
			case "null-target":
				g["targets"] = []any{nil}
			case "broadcast":
				g["targets"] = []string{"255.255.255.255:161"}
			case "profile-count":
				for i := 1; i <= 16; i++ {
					envelope[fmt.Sprint("edge", i)] = entry()
				}
			}
			if _, err := parseSNMPSecrets(string(Marshal(envelope))); err == nil {
				t.Fatal("invalid profile bounds/type accepted")
			}
		})
	}
	secrets, err := parseSNMPSecrets(snmpTestSecrets)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range secrets {
		for _, out := range []string{string(Marshal(secret)), fmt.Sprintf("%v", secret), fmt.Sprintf("%#v", secret)} {
			snmpNoSecrets(t, "secret serialization", out)
			if strings.Contains(out, "mon-user") {
				t.Fatal("private username serialized")
			}
		}
	}
}
