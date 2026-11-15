package sentinel

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/spoolpublish"
)

func fixtureApproval(t *testing.T, f *tlsFixture, i *Identity, revision string) ConfigurationResponse {
	t.Helper()
	raw := strings.Replace(minimalConfig, "revision: 1", "revision: "+revision, 1)
	_, hash, err := ParseManagedConfig([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	response, err := SignApprovedConfiguration(ConfigurationResponse{AgentID: i.Enrollment.AgentID, Revision: revision, SHA256: hash, ConfigurationYAML: raw}, i.Enrollment, f.ca, f.key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return response
}
func cloneApproval(r ConfigurationResponse) ConfigurationResponse {
	a := *r.Approval
	r.Approval = &a
	return r
}
func TestApprovedConfigurationAlgorithmsAndBinding(t *testing.T) {
	f := newTLSFixture(t)
	c, i := f.enrolledClient(t)
	defer c.Close()
	defer i.Close()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, signer := range map[string]crypto.Signer{"ed25519": f.key, "rsa": rsaKey, "p256": p256, "p384": p384} {
		t.Run(name, func(t *testing.T) {
			now := time.Now().UTC()
			template := *f.ca
			template.SignatureAlgorithm = x509.UnknownSignatureAlgorithm
			template.PublicKey = signer.Public()
			der, err := x509.CreateCertificate(rand.Reader, &template, &template, signer.Public(), signer)
			if err != nil {
				t.Fatal(err)
			}
			issuer, err := x509.ParseCertificate(der)
			if err != nil {
				t.Fatal(err)
			}
			leaf := *i.Certificate.Leaf
			leaf.SignatureAlgorithm = x509.UnknownSignatureAlgorithm
			leaf.SerialNumber = big.NewInt(77)
			der, err = x509.CreateCertificate(rand.Reader, &leaf, issuer, leaf.PublicKey, signer)
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := x509.ParseCertificate(der)
			if err != nil {
				t.Fatal(err)
			}
			owned := *i
			owned.Enrollment = i.Enrollment
			owned.Enrollment.IssuingCAPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: issuer.Raw}))
			owned.Certificate = i.Certificate
			owned.Certificate.Leaf = parsed
			r := fixtureApproval(t, f, i, "1")
			r.Approval = nil
			r, err = SignApprovedConfiguration(r, owned.Enrollment, issuer, signer, now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = VerifyApprovedConfiguration(r, &owned, now); err != nil {
				t.Fatal(err)
			}
			tests := map[string]func(*ConfigurationResponse){
				"unsigned":      func(r *ConfigurationResponse) { r.Approval = nil },
				"agent":         func(r *ConfigurationResponse) { r.Approval.AgentID = testSource },
				"workspace":     func(r *ConfigurationResponse) { r.Approval.WorkspaceID = testSource },
				"asset":         func(r *ConfigurationResponse) { r.Approval.AssetID = testSource },
				"source":        func(r *ConfigurationResponse) { r.Approval.SourceID = testAsset },
				"site":          func(r *ConfigurationResponse) { r.Approval.SiteID = "foreign-site" },
				"issuer":        func(r *ConfigurationResponse) { r.Approval.IssuerSHA256 = strings.Repeat("0", 64) },
				"revision":      func(r *ConfigurationResponse) { r.Approval.Revision = "2" },
				"hash":          func(r *ConfigurationResponse) { r.Approval.SHA256 = strings.Repeat("0", 64) },
				"yaml hash":     func(r *ConfigurationResponse) { r.Approval.YAMLSHA256 = strings.Repeat("0", 64) },
				"exact yaml":    func(r *ConfigurationResponse) { r.ConfigurationYAML += "# harmless normalization\n" },
				"format":        func(r *ConfigurationResponse) { r.Approval.Format = "other" },
				"algorithm":     func(r *ConfigurationResponse) { r.Approval.Algorithm = "none" },
				"future":        func(r *ConfigurationResponse) { r.Approval.SignedAt = now.Add(3 * time.Minute) },
				"before issuer": func(r *ConfigurationResponse) { r.Approval.SignedAt = issuer.NotBefore.Add(-time.Second) },
				"signature":     func(r *ConfigurationResponse) { r.Approval.Signature = "AAAA" },
			}
			for label, mutate := range tests {
				t.Run(label, func(t *testing.T) {
					bad := cloneApproval(r)
					mutate(&bad)
					if _, err := VerifyApprovedConfiguration(bad, &owned, now); err == nil {
						t.Fatal("invalid approval admitted")
					}
				})
			}
			future, err := SignApprovedConfiguration(r, owned.Enrollment, issuer, signer, now.Add(3*time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = VerifyApprovedConfiguration(future, &owned, now); err == nil {
				t.Fatal("signed future admitted")
			}
			owned.Enrollment.ConfigRevision = "2"
			if _, err = VerifyApprovedConfiguration(r, &owned, now); err == nil {
				t.Fatal("below enrollment revision admitted")
			}
		})
	}
}
func TestApprovedConfigurationLegacyOnlineAdoptionAndOfflineRefusal(t *testing.T) {
	for _, online := range []bool{true, false} {
		t.Run(map[bool]string{true: "online", false: "offline"}[online], func(t *testing.T) {
			f := newTLSFixture(t)
			c, i := f.enrolledClient(t)
			defer c.Close()
			defer i.Close()
			raw := []byte(minimalConfig)
			if err := anonymousPrivateWrite(i.directory, "applied.yaml", raw); err != nil {
				t.Fatal(err)
			}
			before := checkpointSnapshot(t, f.config.IdentityDirectory)
			if !online {
				f.server.Close()
			}
			state, cfg, err := c.startupConfiguration(context.Background())
			if !online {
				if err == nil {
					t.Fatal("unsigned offline fallback admitted")
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("offline refusal mutated state")
				}
				return
			}
			if err != nil || cfg.Revision != 1 || !state.legacy {
				t.Fatal(cfg, err)
			}
			if err = saveApprovedConfiguration(f.config, i, state.response, state.raw); err != nil {
				t.Fatal(err)
			}
			f.server.Close()
			state, cfg, err = c.startupConfiguration(context.Background())
			if err != nil || state.legacy || cfg.Revision != 1 {
				t.Fatal("signed offline restart failed", err)
			}
			// Old strict managed readers reject the signed envelope instead of guessing.
			if _, _, err = ParseManagedConfig(state.raw); err == nil {
				t.Fatal("old reader admitted signed cache")
			}
		})
	}
}
func TestApprovedConfigurationCandidateReadOnlyRecoveryAndFences(t *testing.T) {
	for _, mode := range []string{"replace", "duplicate", "legacy", "tampered", "wrong-key", "stale", "mixed-renewal", "local-policy"} {
		t.Run(mode, func(t *testing.T) {
			f := newTLSFixture(t)
			c, i := f.enrolledClient(t)
			defer c.Close()
			initial := fixtureApproval(t, f, i, "1")
			if mode == "legacy" {
				if err := anonymousPrivateWrite(i.directory, "applied.yaml", []byte(minimalConfig)); err != nil {
					t.Fatal(err)
				}
			} else if err := saveApprovedConfiguration(f.config, i, initial, nil); err != nil {
				t.Fatal(err)
			}
			prior, err := readPrivateAt(i.directory, "applied.yaml", MaxApprovedConfigurationBytes)
			if err != nil {
				t.Fatal(err)
			}
			revision := "2"
			if mode == "legacy" || mode == "stale" {
				revision = "1"
			}
			next := fixtureApproval(t, f, i, revision)
			if mode == "local-policy" {
				next.ConfigurationYAML = strings.Replace(minimalConfig, "revision: 1", "revision: 2", 1) + validLogs
				_, next.SHA256, err = ParseManagedConfig([]byte(next.ConfigurationYAML))
				if err != nil {
					t.Fatal(err)
				}
				next, err = SignApprovedConfiguration(next, i.Enrollment, f.ca, f.key, time.Now())
				if err != nil {
					t.Fatal(err)
				}
			}
			raw, err := approvedConfigurationBytes(next)
			if err != nil {
				t.Fatal(err)
			}
			key, binding, err := configurationPublicationAuthority(f.config, i)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "wrong-key" {
				key = make([]byte, 32)
			}
			candidate, err := spoolpublish.Prepare(i.directory, "applied.yaml", prior, raw, key, binding, MaxApprovedConfigurationBytes)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "duplicate" {
				if err = atomicPrivateWrite(i.directory, "applied.yaml", raw, true); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "tampered" {
				raw[len(raw)-2] ^= 1
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, candidate.Name()), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "mixed-renewal" {
				if err = anonymousPrivateWrite(i.directory, "renewal.json", []byte(`{}`)); err != nil {
					t.Fatal(err)
				}
			}
			before := checkpointSnapshot(t, f.config.IdentityDirectory)
			i.Close()
			loaded, err := LoadIdentity(f.config)
			invalid := mode == "tampered" || mode == "wrong-key" || mode == "stale" || mode == "mixed-renewal"
			if invalid {
				if err == nil {
					loaded.Close()
					t.Fatal("invalid candidate admitted")
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("refusal mutated state")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer loaded.Close()
			if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
				t.Fatal("identity loading promoted configuration")
			}
			cc, err := NewClient(f.config, loaded)
			if err != nil {
				t.Fatal(err)
			}
			defer cc.Close()
			if changed, err := cc.Renew(context.Background(), false); err != nil || changed {
				t.Fatal("no-op renewal consumed candidate", err)
			}
			if _, err := cc.Renew(context.Background(), true); err == nil {
				t.Fatal("forced renewal overlapped candidate")
			}
			state, _, err := cc.startupConfiguration(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if mode == "local-policy" {
				loaded.Close()
				local, _, err := ParseConfig([]byte(minimalConfig))
				if err != nil {
					t.Fatal(err)
				}
				local.ControlPlane = &f.config
				q := queueTestConfig(t)
				local.Queue = &q
				if err = RunEnrolled(context.Background(), local, nil); err == nil {
					t.Fatal("candidate activated without local log queue")
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("invalid local activation promoted candidate")
				}
				return
			}
			if err = saveApprovedConfiguration(f.config, loaded, state.response, state.raw); err != nil {
				t.Fatal(err)
			}
			final, _, err := cc.startupConfiguration(context.Background())
			if err != nil || final.candidate != nil || final.legacy || final.response.Revision != revision {
				t.Fatal("recovery failed", err)
			}
			preserved := checkpointSnapshot(t, f.config.IdentityDirectory)
			if err = saveApprovedConfiguration(f.config, loaded, initial, final.raw); revision == "2" && err == nil {
				t.Fatal("rollback admitted")
			}
			if !reflect.DeepEqual(preserved, checkpointSnapshot(t, f.config.IdentityDirectory)) {
				t.Fatal("rollback refusal changed files")
			}
		})
	}
}
func TestApprovedConfigurationClientRefusesUnsigned(t *testing.T) {
	f := newTLSFixture(t)
	c, i := f.enrolledClient(t)
	defer c.Close()
	defer i.Close()
	f.setMode("unsigned-configuration")
	if _, _, err := c.Configuration(context.Background()); err == nil {
		t.Fatal("unsigned response accepted")
	}
}

func TestApprovedConfigurationRetainedCacheAfterRenewalAdvancesDesiredRevision(t *testing.T) {
	// A component activation receipt exercises the actual local writers. It is
	// not independent evidence of server activation or installed SQL authority.
	f, i, pending := renewalPublicationFixture(t, false)
	first := fixtureApproval(t, f, i, "1")
	raw, err := approvedConfigurationBytes(first)
	if err != nil {
		t.Fatal(err)
	}
	if err = anonymousPrivateWrite(i.directory, "applied.yaml", raw); err != nil {
		t.Fatal(err)
	}
	second := fixtureApproval(t, f, i, "2")
	pending.Issuance.Identity.ConfigRevision = second.Revision
	pending.Issuance.Identity.ConfigSHA256 = second.SHA256
	if err = saveRenewal(i.directory, f.config, i, pending, true); err != nil {
		t.Fatal(err)
	}
	pending = renewalFixtureReceipt(t, f, i, pending)
	if err = saveRenewal(i.directory, f.config, i, pending, true); err != nil {
		t.Fatal(err)
	}
	_, bundle, err := pending.candidate(f.config, i)
	if err != nil {
		t.Fatal(err)
	}
	if err = saveActivatedIdentity(i.directory, f.config, i, pending, bundle); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(f.config.IdentityDirectory, "renewal.json")); err != nil {
		t.Fatal(err)
	}
	if err = i.directory.Sync(); err != nil {
		t.Fatal(err)
	}
	i.Close()
	current, err := LoadIdentity(f.config)
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	if current.Generation() != "2" || current.Enrollment.ConfigRevision != "2" {
		t.Fatal("renewed desired revision missing")
	}
	// Fresh initial selection keeps the advertised floor, while the exact
	// already-retained artifact must survive the independent key transition.
	if _, err = VerifyApprovedConfiguration(first, current, time.Now()); err == nil {
		t.Fatal("fresh selection bypassed renewed enrollment floor")
	}
	c, err := NewClient(f.config, current)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	f.server.Close()
	before := checkpointSnapshot(t, f.config.IdentityDirectory)
	state, cfg, err := c.startupConfiguration(context.Background())
	if err != nil || cfg.Revision != 1 || !reflect.DeepEqual(raw, state.raw) {
		t.Fatal("renewal invalidated retained approved configuration", err)
	}
	if err = saveApprovedConfiguration(f.config, current, state.response, state.raw); err != nil {
		t.Fatal("offline activation of retained cache failed", err)
	}
	if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
		t.Fatal("offline restart rewrote signed cache or identity")
	}
	if err = saveApprovedConfiguration(f.config, current, second, state.raw); err != nil {
		t.Fatal("subsequent approved configuration failed", err)
	}
	state, cfg, err = c.startupConfiguration(context.Background())
	if err != nil || cfg.Revision != 2 {
		t.Fatal("configuration did not advance after renewal", err)
	}
	before = checkpointSnapshot(t, f.config.IdentityDirectory)
	if err = saveApprovedConfiguration(f.config, current, first, state.raw); err == nil {
		t.Fatal("renewal enabled cache rollback")
	}
	if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
		t.Fatal("rollback refusal mutated renewed state")
	}
}
