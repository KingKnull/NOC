package sentinel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/spoolpublish"
)

// Certificate/storage fixture only. Its local receipt is explicitly not proof
// of an actual server activation; platform tests separately exercise that API.
func renewalPublicationFixture(t *testing.T, expired bool) (*tlsFixture, *Identity, pendingRenewal) {
	t.Helper()
	f := newTLSFixture(t)
	if _, err := Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
		t.Fatal(err)
	}
	i, err := LoadIdentity(f.config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { i.Close() })
	agent, _ := url.Parse(AgentURI(i.Enrollment.AgentID))
	workspace, _ := url.Parse(WorkspaceURI(i.Enrollment.WorkspaceID))
	issue := func(key ed25519.PrivateKey, serial int64, before, after time.Time) (string, *x509.Certificate) {
		template := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: before, NotAfter: after, URIs: []*url.URL{agent, workspace}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
		der, e := x509.CreateCertificate(rand.Reader, template, f.ca, key.Public(), f.key)
		if e != nil {
			t.Fatal(e)
		}
		leaf, e := x509.ParseCertificate(der)
		if e != nil {
			t.Fatal(e)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), leaf
	}
	if expired {
		raw, e := os.ReadFile(filepath.Join(f.config.IdentityDirectory, "identity.json"))
		if e != nil {
			t.Fatal(e)
		}
		var bundle identityBundle
		if e = DecodeStrictJSON(raw, &bundle, 64<<10); e != nil {
			t.Fatal(e)
		}
		oldPEM, old := issue(i.Certificate.PrivateKey.(ed25519.PrivateKey), 91, time.Now().Add(-time.Hour), time.Now().Add(-time.Minute))
		bundle.Enrollment.CertificatePEM, bundle.Enrollment.ExpiresAt = oldPEM, old.NotAfter
		raw, e = json.Marshal(bundle)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "identity.json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
		historical, e := historicalIdentity(bundle, f.config)
		if e != nil {
			t.Fatal(e)
		}
		historical.directory, historical.lock = i.directory, i.lock
		*i = *historical
	}
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM, leaf := issue(key, 92, time.Now().Add(-time.Minute), time.Now().Add(time.Hour))
	enrollment := i.Enrollment
	enrollment.CertificatePEM, enrollment.ExpiresAt = certPEM, leaf.NotAfter
	p := pendingRenewal{Format: 1, Origin: f.config.Origin, AgentID: i.Enrollment.AgentID, WorkspaceID: i.Enrollment.WorkspaceID, PrivateKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), Request: RenewalRequest{ProtocolVersion: 1, RequestID: testSource, PreviousSHA256: i.CertificateSHA256, CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csr}))}}
	if expired {
		// Model the exact retained intent written while the prior certificate
		// was still current. Production initial publication refuses expiry.
		raw, e := json.Marshal(p)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "renewal.json"), raw, 0600); e != nil {
			t.Fatal(e)
		}
	} else if err = saveRenewal(i.directory, f.config, i, p, false); err != nil {
		t.Fatal(err)
	}
	p.Issuance = &RenewalResponse{RequestID: p.Request.RequestID, PreviousSHA256: p.Request.PreviousSHA256, Generation: "2", State: "pending", CaptureCertificates: []string{i.CertificateSHA256, PayloadSHA256(leaf.Raw)}, Identity: enrollment}
	return f, i, p
}

func renewalFixtureReceipt(t *testing.T, f *tlsFixture, i *Identity, p pendingRenewal) pendingRenewal {
	t.Helper()
	next, _, err := p.candidate(f.config, i)
	if err != nil {
		t.Fatal(err)
	}
	p.Activation = &RenewalActivationResponse{RequestID: p.Request.RequestID, AgentID: p.AgentID, Generation: next.Generation(), CertificateSHA256: next.CertificateSHA256, State: "active"}
	return p
}

func stageRenewalFixture(t *testing.T, f *tlsFixture, i *Identity, p pendingRenewal, target string, raw []byte) *spoolpublish.Candidate {
	t.Helper()
	limit := 128 << 10
	if target == "identity.json" {
		limit = 64 << 10
	}
	prior, err := spoolpublish.ReadPrivate(i.directory, target, limit)
	if err != nil {
		t.Fatal(err)
	}
	key, binding, err := p.publicationAuthority(f.config, i)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := spoolpublish.Prepare(i.directory, target, prior, raw, key, binding, limit)
	if err != nil {
		t.Fatal(err)
	}
	return candidate
}

func TestRenewalPublicationValidRecoveryAndDuplicate(t *testing.T) {
	for _, mode := range []string{"issuance", "activation", "identity"} {
		for _, expired := range []bool{false, true} {
			for _, duplicate := range []bool{false, true} {
				t.Run(mode+"_expired_"+map[bool]string{false: "false", true: "true"}[expired]+"_duplicate_"+map[bool]string{false: "false", true: "true"}[duplicate], func(t *testing.T) {
					f, i, p := renewalPublicationFixture(t, expired)
					old := i.CertificateSHA256
					target := "renewal.json"
					if mode != "issuance" {
						if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
							t.Fatal(err)
						}
						p = renewalFixtureReceipt(t, f, i, p)
					}
					if mode == "identity" {
						if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
							t.Fatal(err)
						}
						target = "identity.json"
					}
					var raw []byte
					if mode == "identity" {
						_, bundle, err := p.candidate(f.config, i)
						if err != nil {
							t.Fatal(err)
						}
						raw, err = json.Marshal(bundle)
						if err != nil {
							t.Fatal(err)
						}
					} else {
						raw, _ = json.Marshal(p)
					}
					candidate := stageRenewalFixture(t, f, i, p, target, raw)
					if duplicate {
						if err := os.WriteFile(filepath.Join(f.config.IdentityDirectory, target), raw, 0600); err != nil {
							t.Fatal(err)
						}
					}
					before := checkpointSnapshot(t, f.config.IdentityDirectory)
					i.Close()
					current, err := LoadIdentity(f.config)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { current.Close() })
					if mode == "identity" {
						if current.CertificateSHA256 == old || current.Generation() != "2" || !current.AcceptsCapture(old) {
							t.Fatal("activated manifest/history missing")
						}
					} else {
						if current.CertificateSHA256 != old || current.Current() == expired {
							t.Fatal("issuance/receipt advanced manifest or expired authority")
						}
					}
					if _, err := os.Lstat(filepath.Join(f.config.IdentityDirectory, candidate.Name())); !os.IsNotExist(err) {
						t.Fatal("candidate not reconciled", err)
					}
					pending, err := readRenewal(current.directory)
					if err != nil {
						t.Fatal(err)
					}
					if !sameIssuance(pending.Issuance, p.Issuance) || pending.Request != p.Request || pending.PrivateKeyPEM != p.PrivateKeyPEM {
						t.Fatal("durable intent/issuance changed")
					}
					if mode != "issuance" && (pending.Activation == nil || *pending.Activation != *p.Activation) {
						t.Fatal("activation receipt changed")
					}
					if mode == "identity" && !bytes.Equal(raw, mustReadRenewalFile(t, current.directory, "identity.json", 64<<10)) {
						t.Fatal("manifest changed")
					}
					if before["renewal.json"] == "" {
						t.Fatal("prior key evidence missing")
					}
					current.Close()
					stable := checkpointSnapshot(t, f.config.IdentityDirectory)
					current, err = LoadIdentity(f.config)
					if err != nil {
						t.Fatal(err)
					}
					current.Close()
					if !reflect.DeepEqual(stable, checkpointSnapshot(t, f.config.IdentityDirectory)) {
						t.Fatal("second restart changed state")
					}
				})
			}
		}
	}
}

func mustReadRenewalFile(t *testing.T, dir *os.File, name string, limit int) []byte {
	t.Helper()
	raw, err := spoolpublish.ReadPrivate(dir, name, limit)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRenewalPublicationRejectsAuthenticatedInvalidOwnerState(t *testing.T) {
	for _, mode := range []string{"unactivated", "request", "key", "generation", "issuer", "asset", "history", "time", "receipt", "origin", "rollback", "truncated", "public", "hardlink", "symlink", "unknown", "multiple", "wrong_mac"} {
		t.Run(mode, func(t *testing.T) {
			f, i, p := renewalPublicationFixture(t, false)
			if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
				t.Fatal(err)
			}
			if mode != "unactivated" {
				p = renewalFixtureReceipt(t, f, i, p)
				if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
					t.Fatal(err)
				}
			}
			_, bundle, err := p.candidate(f.config, i)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "request":
				p.Request.RequestID = testAsset
			case "key":
				bundle.PrivateKeyPEM = "invalid"
			case "generation":
				bundle.Enrollment.ConfigRevision = "2"
			case "issuer":
				bundle.Enrollment.IssuingCAPEM = "invalid"
			case "asset":
				bundle.Enrollment.AssetID = testSource
			case "history":
				bundle.CaptureCertificates = []string{bundle.CaptureCertificates[1]}
			case "time":
				bundle.RenewedAt = time.Time{}
			case "receipt":
				p.Activation.State = "pending"
				raw, _ := json.Marshal(p)
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "renewal.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "origin":
				bundle.Origin = "https://foreign.invalid"
			case "rollback":
				raw := mustReadRenewalFile(t, i.directory, "identity.json", 64<<10)
				if err = DecodeStrictJSON(raw, &bundle, 64<<10); err != nil {
					t.Fatal(err)
				}
			}
			raw, _ := json.Marshal(bundle)
			// A request mismatch changes the persisted intent after a correctly bound
			// candidate is prepared, rather than granting that new request authority.
			authority := p
			if mode == "request" {
				authority.Request.RequestID = testSource
			}
			if mode == "receipt" {
				authority.Activation = nil
			}
			candidate := stageRenewalFixture(t, f, i, authority, "identity.json", raw)
			path := filepath.Join(f.config.IdentityDirectory, candidate.Name())
			switch mode {
			case "request":
				changed, _ := json.Marshal(p)
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "renewal.json"), changed, 0600); err != nil {
					t.Fatal(err)
				}
			case "truncated":
				if err = os.WriteFile(path, raw[:len(raw)/2], 0600); err != nil {
					t.Fatal(err)
				}
			case "public":
				if err = os.Chmod(path, 0644); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err = os.Link(path, filepath.Join(t.TempDir(), "outside")); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				outside := filepath.Join(t.TempDir(), "outside")
				if err = os.Rename(path, outside); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(outside, path); err != nil {
					t.Fatal(err)
				}
			case "unknown":
				if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, ".state-legacy.tmp"), []byte("retained unknown"), 0600); err != nil {
					t.Fatal(err)
				}
			case "multiple":
				if err = os.WriteFile(path+"-other", raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "wrong_mac":
				name := candidate.Name()
				name = name[:len(name)-1] + map[bool]string{true: "0", false: "1"}[strings.HasSuffix(name, "1")]
				if err = os.Rename(path, filepath.Join(f.config.IdentityDirectory, name)); err != nil {
					t.Fatal(err)
				}
			}
			before := checkpointSnapshot(t, f.config.IdentityDirectory)
			i.Close()
			current, err := LoadIdentity(f.config)
			if err == nil {
				current.Close()
				t.Fatal("invalid owner candidate admitted")
			}
			if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
				t.Fatal("failed inspection mutated evidence")
			}
		})
	}
}

func mustMarshalRenewal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
