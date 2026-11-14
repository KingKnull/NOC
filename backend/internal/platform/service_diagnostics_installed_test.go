package platform

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Opt-in native collector contract test. The only lab substitutions in the
// approved render are an ephemeral DNS port, a temporary CA file, and a file
// output instead of operational ingress. No host config/services are changed.
func TestServiceProbeInstalledTelegrafContract(t *testing.T) {
	if os.Getenv("NOC_SERVICE_PROBE_INSTALLED_TEST") != "1" {
		t.Skip("set NOC_SERVICE_PROBE_INSTALLED_TEST=1 for controlled local sockets and installed Telegraf")
	}
	collectorBinary, err := exec.LookPath("telegraf")
	if err != nil {
		t.Fatal(err)
	}
	version, err := exec.Command(collectorBinary, "--version").CombinedOutput()
	if err != nil || !strings.Contains(string(version), "Telegraf 1.40.3 ") {
		t.Fatalf("requires reviewed Telegraf 1.40.3: %s %v", version, err)
	}
	dir := t.TempDir()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost lab"}, DNSNames: []string{"localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(90 * 24 * time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	caPath := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(caPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	var httpStatus atomic.Int32
	httpStatus.Store(200)
	web := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(int(httpStatus.Load()))
		_, _ = w.Write([]byte("controlled local fixture"))
	}))
	web.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, MinVersion: tls.VersionTLS12}
	web.StartTLS()
	defer web.Close()
	_, port, err := net.SplitHostPort(web.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	dns, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer dns.Close()
	var dnsCode atomic.Uint32
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, err := dns.ReadFrom(buf)
			if err != nil {
				return
			}
			if n < 17 {
				continue
			}
			question := 12
			for question < n && buf[question] != 0 {
				question += int(buf[question]) + 1
			}
			question += 5
			if question > n {
				continue
			}
			reply := append([]byte{}, buf[:question]...)
			binary.BigEndian.PutUint16(reply[2:4], 0x8180|uint16(dnsCode.Load()))
			binary.BigEndian.PutUint16(reply[6:8], 0)
			binary.BigEndian.PutUint16(reply[8:10], 0)
			binary.BigEndian.PutUint16(reply[10:12], 0)
			if dnsCode.Load() == 0 {
				binary.BigEndian.PutUint16(reply[6:8], 1)
				reply = append(reply, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
			}
			_, _ = dns.WriteTo(reply, addr)
		}
	}()
	_, dnsPort, _ := net.SplitHostPort(dns.LocalAddr().String())
	for _, scenario := range []struct {
		name   string
		rcode  uint32
		status int32
		trust  string
		want   map[string]string
	}{
		{"success", 0, 200, "local", map[string]string{"dns": "noerror", "tcp": "connected", "tls": "verified", "http": "expected_status"}},
		{"response_errors", 2, 503, "local", map[string]string{"dns": "dns_response_error", "tcp": "connected", "tls": "verified", "http": "unexpected_status"}},
		{"untrusted_certificate", 0, 200, "system", map[string]string{"dns": "noerror", "tcp": "connected", "tls": "verification_failed", "http": "request_failed"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dnsCode.Store(scenario.rcode)
			httpStatus.Store(scenario.status)
			settings := serviceProbeSettings()
			settings["url"] = "https://localhost:" + port + "/health"
			settings["resolver"] = "127.0.0.1"
			settings["tls_trust"] = scenario.trust
			definition := Object{"template": "probe_service", "revision": 1, "settings": settings, "definition_hash": strings.Repeat("a", 64)}
			config := renderTelegraf("http://127.0.0.1", Object{"id": "fixture"}, definition, true)
			config = strings.Replace(config, "  port = 53\n", "  port = "+dnsPort+"\n", 1)
			config = strings.ReplaceAll(config, "/etc/telegraf/service-ca.pem", caPath)
			out := filepath.Join(dir, scenario.name+".json")
			config = strings.Split(config, "[[outputs.http]]")[0] + "[[outputs.file]]\n  files = [" + strconv.Quote(out) + "]\n  data_format = \"json\"\n  json_timestamp_units = \"1ns\"\n  use_batch_format = true\n"
			configPath := filepath.Join(dir, scenario.name+".conf")
			if err := os.WriteFile(configPath, []byte(config), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
			defer cancel()
			logs, err := exec.CommandContext(ctx, collectorBinary, "--config", configPath, "--once").CombinedOutput()
			if err != nil {
				t.Fatalf("native collection failed: %v\n%s", err, logs)
			}
			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err, string(logs))
			}
			batch := TelegrafBatch{}
			if err := json.Unmarshal(raw, &batch); err != nil {
				t.Fatalf("native JSON: %v\n%s", err, raw)
			}
			seen := map[string]bool{}
			for _, metric := range batch.Metrics {
				if strings.HasPrefix(metric.Name, "internal_") {
					continue
				}
				probe, err := serviceProbeMetric(metric, definition)
				if err != nil {
					t.Fatalf("native fields/tags rejected: %v\n%s", err, Marshal(metric))
				}
				stage := Str(probe, "stage")
				if seen[stage] {
					t.Fatal("multiple identities for stage", stage)
				}
				seen[stage] = true
				outcome, _ := probeOutcome(stage, monitoringProfile(probe, "fields"), settings, time.Unix(0, metric.Timestamp), time.Now())
				if outcome != scenario.want[stage] {
					t.Fatalf("%s = %s, want %s; %s", stage, outcome, scenario.want[stage], Marshal(metric))
				}
			}
			if len(seen) != 4 {
				t.Fatalf("missing native probe stage: %v\n%s\n%s", seen, raw, logs)
			}
		})
	}
}
