package sentinel

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEnrollmentRefusesUnknownStateBeforeIssuance(t *testing.T) {
	for _, name := range []string{".state-legacy.tmp", "applied.yaml", "renewal.json"} {
		t.Run(name, func(t *testing.T) {
			f := newTLSFixture(t)
			if err := os.Mkdir(f.config.IdentityDirectory, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(f.config.IdentityDirectory, name), []byte("retained unknown state"), 0600); err != nil {
				t.Fatal(err)
			}
			// Pre-existing lock keeps the failed-inspection snapshot exact.
			if err := os.WriteFile(filepath.Join(f.config.IdentityDirectory, "instance.lock"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			before := checkpointSnapshot(t, f.config.IdentityDirectory)
			if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
				t.Error("unknown/orphan state admitted")
			}
			if after := checkpointSnapshot(t, f.config.IdentityDirectory); !reflect.DeepEqual(before, after) {
				t.Error("failed inspection changed retained files")
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.csr != "" {
				t.Error("unsafe state consumed enrollment token")
			}
		})
	}
}

func TestEnrollmentRetainsIntentWhenNamespaceChangesDuringIssuance(t *testing.T) {
	f := newTLSFixtureWithHandler(t, func(f *tlsFixture) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/enroll") {
				if err := os.WriteFile(filepath.Join(f.config.IdentityDirectory, ".state-interrupted.tmp"), []byte("explicit concurrent fixture"), 0600); err != nil {
					t.Error(err)
					w.WriteHeader(500)
					return
				}
			}
			f.handle(w, r)
		})
	})
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
		t.Fatal("changed namespace admitted issuance")
	}
	before := checkpointSnapshot(t, f.config.IdentityDirectory)
	if _, err := LoadIdentity(f.config); err == nil {
		t.Fatal("changed namespace admitted identity")
	}
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
		t.Fatal("changed namespace allowed another issuance")
	}
	if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
		t.Fatal("changed namespace reset intent")
	}
	if _, exists := before["identity.json"]; exists {
		t.Fatal("identity published despite unknown state")
	}
	pendingRaw, err := os.ReadFile(filepath.Join(f.config.IdentityDirectory, "pending.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p pendingEnrollment
	if err = DecodeStrictJSON(pendingRaw, &p, 16<<10); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.csr != p.Request.CSRPEM || f.issued.AgentID == "" {
		t.Fatal("original server issuance/CSR not retained")
	}
}

func TestInitialEnrollmentManifestRetainedIntent(t *testing.T) {
	for _, mode := range []string{"matching", "foreign_key", "foreign_workspace", "foreign_origin", "foreign_token", "bad_csr", "renewed", "applied", "renewal", "unknown", "hardlink", "symlink", "public", "truncated"} {
		t.Run(mode, func(t *testing.T) {
			f := newTLSFixture(t)
			f.setMode("enrollment-ambiguous")
			if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
				t.Fatal("ambiguous reply admitted")
			}
			pendingPath := filepath.Join(f.config.IdentityDirectory, "pending.json")
			pendingRaw, err := os.ReadFile(pendingPath)
			if err != nil {
				t.Fatal(err)
			}
			f.setMode("")
			if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
				t.Fatal(err)
			}
			identityPath := filepath.Join(f.config.IdentityDirectory, "identity.json")
			identityRaw, err := os.ReadFile(identityPath)
			if err != nil {
				t.Fatal(err)
			}
			var p pendingEnrollment
			if err = json.Unmarshal(pendingRaw, &p); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "foreign_key":
				p.PrivateKeyPEM = "different key"
			case "foreign_workspace":
				p.WorkspaceID = testAsset
			case "foreign_origin":
				p.Origin = "https://foreign.invalid"
			case "foreign_token":
				p.TokenSHA256 = "invalid"
			case "bad_csr":
				p.Request.CSRPEM = "invalid"
			case "renewed":
				var bundle identityBundle
				if err = json.Unmarshal(identityRaw, &bundle); err != nil {
					t.Fatal(err)
				}
				bundle.Format = 2
				bundle.CaptureCertificates = []string{PayloadSHA256(mustCertificateRaw(t, bundle.Enrollment.CertificatePEM))}
				bundle.RenewedAt = f.ca.NotBefore.UTC()
				identityRaw, err = json.Marshal(bundle)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(identityPath, identityRaw, 0600); err != nil {
					t.Fatal(err)
				}
			case "applied":
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "applied.yaml"), []byte(minimalConfig), 0600); err != nil {
					t.Fatal(err)
				}
			case "renewal":
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "renewal.json"), []byte(`{}`), 0600); err != nil {
					t.Fatal(err)
				}
			case "unknown":
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, ".state-unknown.tmp"), []byte("retained"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			pendingRaw, err = json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "truncated" {
				pendingRaw = pendingRaw[:len(pendingRaw)/2]
			}
			if err = os.WriteFile(pendingPath, pendingRaw, 0600); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "hardlink":
				if err = os.Link(pendingPath, filepath.Join(t.TempDir(), "outside")); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				outside := filepath.Join(t.TempDir(), "outside")
				if err = os.Rename(pendingPath, outside); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(outside, pendingPath); err != nil {
					t.Fatal(err)
				}
			case "public":
				if err = os.Chmod(pendingPath, 0644); err != nil {
					t.Fatal(err)
				}
			}
			before := checkpointSnapshot(t, f.config.IdentityDirectory)
			i, err := LoadIdentity(f.config)
			if mode != "matching" {
				if err == nil {
					i.Close()
					t.Fatal("invalid retained enrollment admitted")
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("failed reconciliation changed files")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err = i.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err = os.Lstat(pendingPath); !os.IsNotExist(err) {
				t.Fatal("matching pending intent not reconciled", err)
			}
			if raw, err := os.ReadFile(identityPath); err != nil || string(raw) != string(identityRaw) {
				t.Fatal("initial identity changed", err)
			}
			after := checkpointSnapshot(t, f.config.IdentityDirectory)
			i, err = LoadIdentity(f.config)
			if err != nil {
				t.Fatal(err)
			}
			i.Close()
			if !reflect.DeepEqual(after, checkpointSnapshot(t, f.config.IdentityDirectory)) {
				t.Fatal("second restart changed identity")
			}
		})
	}
}

func mustCertificateRaw(t *testing.T, raw string) []byte {
	t.Helper()
	certs, err := parseCertificates(raw)
	if err != nil {
		t.Fatal(err)
	}
	return certs[0].Raw
}

func TestPendingEnrollmentConflictBeforeNetwork(t *testing.T) {
	for _, mode := range []string{"token", "hostname", "workspace", "origin", "csr", "key", "version"} {
		t.Run(mode, func(t *testing.T) {
			f := newTLSFixture(t)
			f.setMode("enrollment-ambiguous")
			if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
				t.Fatal("ambiguous reply accepted")
			}
			path := filepath.Join(f.config.IdentityDirectory, "pending.json")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var p pendingEnrollment
			if err = json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "token":
				p.TokenSHA256 = strings.Repeat("0", 64)
			case "hostname":
				p.Request.Hostname = "foreign-host"
			case "workspace":
				p.WorkspaceID = testAsset
			case "origin":
				p.Origin = "https://foreign.invalid"
			case "csr":
				p.Request.CSRPEM += "trailing"
			case "key":
				p.PrivateKeyPEM += "trailing"
			case "version":
				p.Request.ProtocolVersion++
			}
			raw, err = json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			f.mu.Lock()
			f.csr = ""
			f.mode = ""
			f.mu.Unlock()
			before := checkpointSnapshot(t, f.config.IdentityDirectory)
			if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
				t.Fatal("conflicting pending state accepted")
			}
			if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
				t.Fatal("conflict changed files")
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.csr != "" {
				t.Fatal("conflicting intent reached server")
			}
		})
	}
}

func TestEnrollmentRejectsMismatchedPendingKeyBeforeIssuance(t *testing.T) {
	f := newTLSFixture(t)
	f.setMode("enrollment-ambiguous")
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
		t.Fatal("lost issuance reply reported success")
	}
	path := filepath.Join(f.config.IdentityDirectory, "pending.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var p pendingEnrollment
	if err = json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	p.PrivateKeyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	raw, err = json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.csr = ""
	f.issued = EnrollmentResponse{}
	f.mode = ""
	f.mu.Unlock()
	before := checkpointSnapshot(t, f.config.IdentityDirectory)
	if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
		t.Error("mismatched key/CSR admitted")
	}
	if after := checkpointSnapshot(t, f.config.IdentityDirectory); !reflect.DeepEqual(before, after) {
		t.Error("invalid intent changed files")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.csr != "" {
		t.Error("mismatched key reached enrollment server")
	}
}
