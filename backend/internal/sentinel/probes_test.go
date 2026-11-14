package sentinel

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type dnsFixture struct {
	udp                 net.PacketConn
	tcp                 net.Listener
	rcode               atomic.Uint32
	truncate, drop      atomic.Bool
	queries, tcpQueries atomic.Int32
}

func dnsResponseFixture(query []byte, rcode uint16) []byte {
	raw := append([]byte(nil), query...)
	raw[2] = 0x81
	raw[3] = 0x80 | byte(rcode)
	if rcode == 0 {
		binary.BigEndian.PutUint16(raw[6:8], 1)
		raw = append(raw, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
	}
	return raw
}
func newDNSFixture(t *testing.T) *dnsFixture {
	t.Helper()
	udp, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tcp, err := net.Listen("tcp4", udp.LocalAddr().String())
	if err != nil {
		udp.Close()
		t.Fatal(err)
	}
	f := &dnsFixture{udp: udp, tcp: tcp}
	t.Cleanup(func() { udp.Close(); tcp.Close() })
	go func() {
		raw := make([]byte, 512)
		for {
			n, peer, err := udp.ReadFrom(raw)
			if err != nil {
				return
			}
			f.queries.Add(1)
			if f.drop.Load() {
				continue
			}
			reply := dnsResponseFixture(raw[:n], uint16(f.rcode.Load()))
			if f.truncate.Load() {
				reply[2] |= 2
			}
			udp.WriteTo(reply, peer)
		}
	}()
	go func() {
		for {
			conn, err := tcp.Accept()
			if err != nil {
				return
			}
			f.tcpQueries.Add(1)
			conn.SetDeadline(time.Now().Add(time.Second))
			var size [2]byte
			_, err = io.ReadFull(conn, size[:])
			if err == nil {
				raw := make([]byte, binary.BigEndian.Uint16(size[:]))
				_, err = io.ReadFull(conn, raw)
				if err == nil {
					reply := dnsResponseFixture(raw, uint16(f.rcode.Load()))
					binary.BigEndian.PutUint16(size[:], uint16(len(reply)))
					conn.Write(append(size[:], reply...))
				}
			}
			conn.Close()
		}
	}()
	return f
}
func probeConfigFor(target ProbeTarget, address string) ProbeConfig {
	c := DefaultProbeConfig()
	c.Enabled = true
	c.Targets = []ProbeTarget{target}
	c.AllowedHosts = []string{target.Host}
	if address != "" {
		c.AllowedAddresses = []string{address}
	}
	if target.Resolver != "" {
		c.AllowedResolvers = []string{target.Resolver}
	}
	c.normalize()
	return c
}
func openProbeCollector(t *testing.T, cfg ProbeConfig) *ProbeCollector {
	t.Helper()
	c, err := NewProbeCollector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}
func TestDNSSelectedResolverResponseFallbackAndTimeout(t *testing.T) {
	f := newDNSFixture(t)
	target := ProbeTarget{ID: "selected_dns", Kind: "dns", Host: "service.test", Resolver: f.udp.LocalAddr().String(), ExpectedIPs: []string{"127.0.0.1"}}
	c := openProbeCollector(t, probeConfigFor(target, ""))
	r, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if findMeasurement(t, r, "probe.dns_rcode", nil).Value != "0" || findMeasurement(t, r, "probe.dns_expected_match", nil).Value != "1" {
		t.Fatal("DNS actual reply not retained")
	}
	f.rcode.Store(3)
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.dns_rcode", nil).Value != "3" || findMeasurement(t, r, "probe.dns_expected_match", nil).Value != "0" {
		t.Fatal("NXDOMAIN invented success")
	}
	f.rcode.Store(0)
	f.truncate.Store(true)
	r, err = c.Collect(context.Background())
	if err != nil || f.tcpQueries.Load() < 1 || findMeasurement(t, r, "probe.dns_answers", nil).Value != "1" {
		t.Fatal("bounded same-resolver TCP fallback failed")
	}
	f.drop.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err = querySelectedDNS(ctx, f.udp.LocalAddr().String(), "service.test", "A")
	if err == nil {
		t.Fatal("missing DNS response invented")
	}
}
func TestDNSWireIdentityCompressionAndMalformedBounds(t *testing.T) {
	query, id, err := dnsQueryWire("service.test", "A")
	if err != nil {
		t.Fatal(err)
	}
	valid := dnsResponseFixture(query, 0)
	parsed, err := parseDNSProbe(valid, id, "service.test", "A")
	if err != nil || len(parsed.addresses) != 1 {
		t.Fatal("valid bounded DNS response failed")
	}
	for _, change := range []func([]byte){func(r []byte) { r[0] ^= 1 }, func(r []byte) { r[4] = 1 }, func(r []byte) { r[len(query)] = 0xc0; r[len(query)+1] = byte(len(query)) }, func(r []byte) { r[len(r)-5] = 20 }, func(r []byte) { r[12] = 255 }, func(r []byte) { r[2] |= 2 }} {
		raw := append([]byte(nil), valid...)
		change(raw)
		if _, err = parseDNSProbe(raw, id, "service.test", "A"); err == nil {
			t.Fatal("malformed DNS wire accepted")
		}
	}
	if _, err = parseDNSProbe(valid, id, "different.test", "A"); err == nil {
		t.Fatal("wrong question accepted")
	}
	if _, err = parseDNSProbe(valid, id, "service.test", "AAAA"); err == nil {
		t.Fatal("wrong record type accepted")
	}
	for size := 0; size < 256; size++ {
		raw := make([]byte, size)
		rand.Read(raw)
		_, _, _ = dnsWireName(raw, 0)
		_, _ = parseDNSProbe(raw, id, "service.test", "A")
	}
}

func TestDNSAAAAAndContainedAliasResolution(t *testing.T) {
	query, id, err := dnsQueryWire("service.test", "AAAA")
	if err != nil {
		t.Fatal(err)
	}
	reply := append([]byte(nil), query...)
	reply[2] = 0x81
	reply[3] = 0x80
	reply[7] = 1
	ip := netip.MustParseAddr("::1").As16()
	reply = append(reply, 0xc0, 0x0c, 0, 28, 0, 1, 0, 0, 0, 60, 0, 16)
	reply = append(reply, ip[:]...)
	parsed, err := parseDNSProbe(reply, id, "service.test", "AAAA")
	if err != nil || len(parsed.addresses) != 1 || parsed.addresses[0].String() != "::1" {
		t.Fatal("AAAA exact address failed")
	}
	query, id, err = dnsQueryWire("service.test", "A")
	if err != nil {
		t.Fatal(err)
	}
	reply = append([]byte(nil), query...)
	reply[2] = 0x81
	reply[3] = 0x80
	reply[7] = 2
	alias := []byte{5, 'a', 'l', 'i', 'a', 's', 4, 't', 'e', 's', 't', 0}
	reply = append(reply, 0xc0, 0x0c, 0, 5, 0, 1, 0, 0, 0, 60, 0, byte(len(alias)))
	reply = append(reply, alias...)
	reply = append(reply, alias...)
	reply = append(reply, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
	parsed, err = parseDNSProbe(reply, id, "service.test", "A")
	if err != nil || len(parsed.addresses) != 1 || parsed.addresses[0].String() != "127.0.0.1" {
		t.Fatal("contained CNAME chain failed")
	}
}
func TestTCPProbeRealConnectionRefusalAndRebindingFence(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	var accepted atomic.Int32
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			conn.Close()
		}
	}()
	address := netip.MustParseAddrPort(listener.Addr().String())
	target := ProbeTarget{ID: "tcp_service", Kind: "tcp", Host: "127.0.0.1", Port: address.Port()}
	c := openProbeCollector(t, probeConfigFor(target, address.String()))
	r, err := c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.tcp_connected", nil).Value != "1" {
		t.Fatal("actual TCP connection failed")
	}
	listener.Close()
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.tcp_connected", nil).Value != "0" || findCapability(t, r, "probe.tcp_service").Code != "connection_refused" {
		t.Fatal("refusal not accurately observed")
	}
	target = ProbeTarget{ID: "rebind", Kind: "tcp", Host: "service.test", Port: address.Port(), Resolver: "127.0.0.1:53", AllowedIPs: []string{"127.0.0.1"}}
	cfg := probeConfigFor(target, address.String())
	cfg.AllowedAddresses = append(cfg.AllowedAddresses, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.2"), address.Port()).String())
	c = openProbeCollector(t, cfg)
	c.query = func(context.Context, string, string, string) (dnsProbeResult, error) {
		return dnsProbeResult{addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("127.0.0.2")}}, nil
	}
	before := accepted.Load()
	r, err = c.Collect(context.Background())
	if err != nil || findCapability(t, r, "probe.rebind").Code != "resolved_address_not_allowed" || accepted.Load() != before {
		t.Fatal("per-host rebind fence bypassed by globally approved address")
	}
}

type webProbeFixture struct {
	server    *httptest.Server
	caPEM     string
	status    atomic.Int32
	bodyBytes atomic.Int32
	redirect  atomic.Bool
	requests  atomic.Int32
}

func newWebProbeFixture(t *testing.T) *webProbeFixture {
	t.Helper()
	ca, key, caPEM := testCA(t)
	pub, serverKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(500), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, cert, ca, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	f := &webProbeFixture{caPEM: caPEM}
	f.status.Store(200)
	f.bodyBytes.Store(20)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("probe exported credentials or changed method")
		}
		if f.redirect.Load() {
			w.Header().Set("Location", "https://unapproved.test/private")
			w.WriteHeader(302)
			return
		}
		w.WriteHeader(int(f.status.Load()))
		io.WriteString(w, strings.Repeat("x", int(f.bodyBytes.Load())))
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: serverKey}}}
	server.StartTLS()
	f.server = server
	t.Cleanup(server.Close)
	return f
}
func TestTLSAndHTTPSCertificateStatusRedirectAndBodyBounds(t *testing.T) {
	f := newWebProbeFixture(t)
	address := netip.MustParseAddrPort(f.server.Listener.Addr().String())
	target := ProbeTarget{ID: "certificate", Kind: "tls", Host: "127.0.0.1", Port: address.Port(), TLSTrust: "pinned", CAPEM: f.caPEM}
	c := openProbeCollector(t, probeConfigFor(target, address.String()))
	r, err := c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.tls_verified", nil).Value != "1" || findMeasurement(t, r, "probe.certificate_warning", nil).Value != "1" {
		t.Fatal("verified certificate evidence missing")
	}
	if len(findMeasurement(t, r, "probe.certificate_not_after", nil).Labels["certificate_sha256"]) != 64 {
		t.Fatal("certificate identity absent")
	}
	target.ID = "https_health"
	target.Kind = "https"
	target.Path = "/health"
	cfg := probeConfigFor(target, address.String())
	cfg.MaxResponseBytes = 4096
	c = openProbeCollector(t, cfg)
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.http_status", nil).Value != "200" || findMeasurement(t, r, "probe.http_expected_match", nil).Value != "1" {
		t.Fatal("HTTP actual status missing")
	}
	f.status.Store(503)
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.http_status", nil).Value != "503" || findMeasurement(t, r, "probe.http_expected_match", nil).Value != "0" {
		t.Fatal("unexpected HTTP status fake success")
	}
	f.redirect.Store(true)
	before := f.requests.Load()
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.http_status", nil).Value != "302" || f.requests.Load() != before+1 {
		t.Fatal("redirect followed or lost observed response")
	}
	f.redirect.Store(false)
	f.status.Store(200)
	f.bodyBytes.Store(8192)
	r, err = c.Collect(context.Background())
	if err != nil || findCapability(t, r, "probe.https_health").Code != "response_budget_exceeded" {
		t.Fatal("body bound bypassed")
	}
	target.ID = "untrusted"
	target.Kind = "tls"
	target.Path = ""
	target.TLSTrust = "system"
	target.CAPEM = ""
	c = openProbeCollector(t, probeConfigFor(target, address.String()))
	r, err = c.Collect(context.Background())
	if err != nil || findMeasurement(t, r, "probe.tls_verified", nil).Value != "0" || findCapability(t, r, "probe.untrusted").Code != "tls_verification_failed" {
		t.Fatal("untrusted TLS certificate accepted")
	}
}
func TestProbeConfigurationCompatibilityAndBoundaryNegatives(t *testing.T) {
	cfg, hash, err := ParseConfig([]byte(minimalConfig))
	if err != nil || cfg.Probes != nil || hash != "c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda" {
		t.Fatal("probe omission changed legacy hash")
	}
	raw := minimalConfig + "probes:\n  enabled: true\n  allowed_hosts: [127.0.0.1]\n  allowed_addresses: ['127.0.0.1:443']\n  targets: [{id: health, kind: https, host: 127.0.0.1}]\n"
	cfg, hash, err = ParseConfig([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	managed, err := ManagedYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, roundtrip, err := ParseManagedConfig(managed)
	if err != nil || hash != roundtrip {
		t.Fatal("probe managed normalization changed hash")
	}
	for _, change := range []func(*ProbeConfig){func(c *ProbeConfig) { c.AllowedHosts = nil }, func(c *ProbeConfig) { c.AllowedAddresses = nil }, func(c *ProbeConfig) {
		c.Targets[0].Host = "169.254.169.254"
		c.AllowedHosts = []string{"169.254.169.254"}
	}, func(c *ProbeConfig) { c.Targets[0].Path = "/health?token=secret" }, func(c *ProbeConfig) { c.Targets[0].TLSTrust = "skip_verify" }, func(c *ProbeConfig) { c.AllowedAddresses = []string{"0.0.0.0:443"} }, func(c *ProbeConfig) { c.Targets[0].Host = "example.test"; c.AllowedHosts = []string{"example.test"} }, func(c *ProbeConfig) { c.MaxTargets = 0 }} {
		copy := *cfg.Probes
		copy.Targets = append([]ProbeTarget(nil), copy.Targets...)
		change(&copy)
		if copy.Validate() == nil {
			t.Fatal("unsafe scope accepted")
		}
	}
	for _, section := range []string{"probes: null\n", "probes: {enabled: yes}\n", "probes: {shell: whoami}\n", "probes: {targets: [{id: a, port: '443'}]}\n", "probes: {targets: [{id: a, port: 0}]}\n", "probes: {targets: [{id: a, expected_http_status: 0}]}\n"} {
		if _, _, err := ParseConfig([]byte(minimalConfig + section)); err == nil {
			t.Fatal("invalid probe YAML accepted")
		}
	}
}
func TestProbeRealQueueClientAndDaemonIntegration(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.Close()
		}
	}()
	address := netip.MustParseAddrPort(listener.Addr().String())
	probe := probeConfigFor(ProbeTarget{ID: "tcp_fixture", Kind: "tcp", Host: "127.0.0.1", Port: address.Port()}, address.String())
	local, _, err := ParseConfig([]byte(minimalConfig))
	if err != nil {
		t.Fatal(err)
	}
	local.System.Enabled = false
	local.Probes = &probe
	managed, err := ManagedYAML(local)
	if err != nil {
		t.Fatal(err)
	}
	_, hash, err := ParseManagedConfig(managed)
	if err != nil {
		t.Fatal(err)
	}
	f := newTLSFixture(t)
	f.mu.Lock()
	f.managed = string(managed)
	f.managedHash = hash
	f.mu.Unlock()
	if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
		t.Fatal(err)
	}
	local.ControlPlane = &f.config
	queue := queueTestConfig(t)
	queue.MaxBytes = 8 << 20
	queue.ReserveBytes = 1 << 20
	local.Queue = &queue
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunEnrolled(ctx, local, nil) }()
	observed := false
	deadline := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		for _, raw := range f.samples {
			var request SampleRequest
			if DecodeStrictJSON(raw, &request, MaxSampleBytes) == nil && request.Sample.Collector == "probes" {
				observed = true
			}
		}
		f.mu.Unlock()
		if observed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if !observed {
		t.Fatal("probe did not traverse actual daemon/queue/mTLS receipt")
	}
	i, err := LoadIdentity(f.config)
	if err != nil {
		t.Fatal(err)
	}
	defer i.Close()
	outbox, err := OpenOutbox(queue, i.Enrollment.AgentID, i.CertificateSHA256)
	if err != nil {
		t.Fatal(err)
	}
	defer outbox.Close()
	// Canceling at the receiver's arrival may interrupt its receipt. A retained
	// event must replay identically and drain only on explicit matching receipt.
	if pending, err := outbox.Next(); err != nil {
		t.Fatal(err)
	} else if pending != nil {
		client, err := NewClient(f.config, i)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		receipt, err := client.Send(context.Background(), pending)
		if err != nil {
			t.Fatal(err)
		}
		if err = outbox.Acknowledge(pending, receipt); err != nil {
			t.Fatal(err)
		}
	}
	if outbox.Stats().Events != 0 {
		t.Fatal("matching durable receipt did not drain probe record")
	}
}
