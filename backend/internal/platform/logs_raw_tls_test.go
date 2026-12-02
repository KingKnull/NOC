package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/logintel"
)

// Exercise the actual deployment binding and durable acceptance, rather than
// just the transport. All identities/stores here are disposable fixtures.
func TestRawTLSBindingEnforcesSourcePeerAndCertificate(t *testing.T) {
	trust := sentinelTrust(t)
	dir := t.TempDir()
	leaf := func(name string, usage x509.ExtKeyUsage, serial int64) (tls.Certificate, string, string) {
		t.Helper()
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		cert := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{usage}, KeyUsage: x509.KeyUsageDigitalSignature, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
		der, err := x509.CreateCertificate(rand.Reader, cert, trust.cert, pub, trust.key)
		if err != nil {
			t.Fatal(err)
		}
		pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		cp, kp := filepath.Join(dir, name+".pem"), filepath.Join(dir, name+"-key.pem")
		if err := os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pkcs8}), 0600); err != nil {
			t.Fatal(err)
		}
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, cp, kp
	}
	_, serverCert, serverKey := leaf("server", x509.ExtKeyUsageServerAuth, 2)
	client, _, _ := leaf("client", x509.ExtKeyUsageClientAuth, 3)
	roots := x509.NewCertPool()
	roots.AddCert(trust.cert)
	digest := sha256.Sum256(client.Certificate[0])
	for _, scenario := range []string{"accepted", "wrong pin", "wrong peer", "foreign workspace", "disabled source"} {
		t.Run(scenario, func(t *testing.T) {
			f, _ := newLogsFixture(t)
			source, _ := enabledLogSource(t, f)
			reserved, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			addr := reserved.Addr().String()
			_ = reserved.Close()
			binding := logListenerBinding{WorkspaceID: CoreWorkspace, SourceID: Str(source, "id"), Network: "tls-raw", Address: addr, Framing: "newline", PeerCIDRs: []string{"127.0.0.1/32"}, CertificateSHA256: hex.EncodeToString(digest[:]), CertificateFile: serverCert, KeyFile: serverKey, ClientCAFile: trust.capath}
			switch scenario {
			case "wrong pin":
				binding.CertificateSHA256 = strings.Repeat("0", 64)
			case "wrong peer":
				binding.PeerCIDRs = []string{"192.0.2.0/24"}
			case "foreign workspace":
				binding.WorkspaceID = ID()
			case "disabled source":
				err = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
					source["state"] = "disabled"
					return tx.logPut(context.Background(), "source", source, Num(source, "version"))
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			config := filepath.Join(t.TempDir(), "listeners.json")
			if err := os.WriteFile(config, Marshal([]logListenerBinding{binding}), 0600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("NOC_LOGS_LISTENERS_FILE", config)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if err := f.s.StartLogServices(ctx); err != nil {
				t.Fatal(err)
			}
			connection, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", addr, &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, Certificates: []tls.Certificate{client}})
			if err != nil {
				t.Fatal(err)
			}
			_, err = connection.Write([]byte("\n2026 bound raw original\n\nafter blank\n"))
			if err != nil {
				t.Fatal(err)
			}
			_ = connection.Close()
			var receipts []Object
			deadline := time.Now().Add(300 * time.Millisecond)
			for time.Now().Before(deadline) {
				err = f.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
					var e error
					receipts, e = tx.logPage(ctx, "receipt", "", "", Membership{ID: CoreWorkspace}, 100)
					return e
				})
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "accepted" && len(receipts) == 2 {
					// A staged receipt is visible before Journal.Put publishes its
					// original. Wait for the existing acceptance fence, not merely
					// the row count, before reading the two protected originals.
					if Str(receipts[0], "state") == "accepted" && Str(receipts[1], "state") == "accepted" {
						break
					}
				}
				time.Sleep(time.Millisecond)
			}
			if scenario != "accepted" {
				if len(receipts) != 0 {
					t.Fatal("unbound identity reached durable acceptance")
				}
				return
			}
			if len(receipts) != 2 {
				t.Fatalf("want two originals, got %d", len(receipts))
			}
			originals := map[string]bool{}
			for _, receipt := range receipts {
				if Str(receipt, "state") != "accepted" {
					t.Fatalf("original acceptance incomplete: %s", Str(receipt, "state"))
				}
				e, err := f.s.Logs.Journal.Get(ctx, logintel.Scope{WorkspaceID: CoreWorkspace}, Str(receipt, "id"))
				if err != nil {
					t.Fatal(err)
				}
				raw, err := base64.StdEncoding.DecodeString(e.RawBase64)
				if err != nil || e.SourceID != Str(source, "id") || e.AssetID != Str(source, "asset_id") || e.Site != Str(source, "site") {
					t.Fatal("source/original identity lost", err)
				}
				originals[string(raw)] = true
			}
			if !originals["2026 bound raw original"] || !originals["after blank"] {
				t.Fatal("raw original bytes changed", originals)
			}
		})
	}
}
