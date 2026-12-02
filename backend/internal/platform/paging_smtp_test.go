package platform

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type capturedSMTPMessage struct {
	helo    string
	auth    string
	mail    string
	rcpt    []string
	headers string
	body    string
}

func testSMTPServerCert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		t.Fatal(err)
	}
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

func startTestSMTPServer(t *testing.T, mode string, requireAuth bool, cert tls.Certificate) (string, func() []capturedSMTPMessage) {
	t.Helper()
	var listener net.Listener
	var err error
	tlsCfg := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
	if mode == "smtps" {
		listener, err = tls.Listen("tcp", "127.0.0.1:0", tlsCfg)
	} else {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var messages []capturedSMTPMessage
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})
	go func() {
		defer close(done)
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_ = c.SetDeadline(time.Now().Add(5 * time.Second))
				r := bufio.NewReader(c)
				w := bufio.NewWriter(c)
				writeLine := func(line string) {
					_, _ = w.WriteString(line + "\r\n")
					_ = w.Flush()
				}
				writeLine("220 smtp.fixture.local ESMTP")
				var msg capturedSMTPMessage
				tlsActive := mode == "smtps"
				for {
					line, readErr := r.ReadString('\n')
					if readErr != nil {
						return
					}
					line = strings.TrimRight(line, "\r\n")
					upper := strings.ToUpper(line)
					switch {
					case strings.HasPrefix(upper, "EHLO "):
						msg.helo = strings.TrimSpace(line[5:])
						writeLine("250-smtp.fixture.local")
						if mode == "starttls" && !tlsActive {
							writeLine("250-STARTTLS")
						}
						if requireAuth && (tlsActive || mode == "plain") {
							writeLine("250 AUTH PLAIN")
						} else {
							writeLine("250 SIZE 10485760")
						}
					case upper == "STARTTLS":
						if mode != "starttls" {
							writeLine("454 TLS not available")
							continue
						}
						writeLine("220 Ready to start TLS")
						tlsConn := tls.Server(c, tlsCfg)
						if hsErr := tlsConn.Handshake(); hsErr != nil {
							return
						}
						c = tlsConn
						r = bufio.NewReader(c)
						w = bufio.NewWriter(c)
						tlsActive = true
					case strings.HasPrefix(upper, "AUTH PLAIN "):
						raw, decErr := base64.StdEncoding.DecodeString(strings.TrimSpace(line[11:]))
						if decErr != nil {
							writeLine("535 Invalid auth")
							continue
						}
						msg.auth = string(raw)
						writeLine("235 Authentication succeeded")
					case strings.HasPrefix(upper, "MAIL FROM:"):
						msg.mail = strings.Trim(strings.TrimSpace(line[10:]), "<>")
						writeLine("250 Ok")
					case strings.HasPrefix(upper, "RCPT TO:"):
						msg.rcpt = append(msg.rcpt, strings.Trim(strings.TrimSpace(line[8:]), "<>"))
						writeLine("250 Ok")
					case upper == "DATA":
						writeLine("354 End data with <CR><LF>.<CR><LF>")
						var payload strings.Builder
						for {
							dataLine, dataErr := r.ReadString('\n')
							if dataErr != nil {
								return
							}
							trimmed := strings.TrimRight(dataLine, "\r\n")
							if trimmed == "." {
								break
							}
							payload.WriteString(strings.TrimPrefix(trimmed, ".") + "\r\n")
						}
						parts := strings.SplitN(payload.String(), "\r\n\r\n", 2)
						msg.headers = parts[0]
						if len(parts) == 2 {
							msg.body = parts[1]
						}
						mu.Lock()
						messages = append(messages, msg)
						mu.Unlock()
						writeLine("250 Queued")
					case upper == "QUIT":
						writeLine("221 Bye")
						return
					default:
						writeLine("500 Unknown command")
					}
				}
			}(conn)
		}
	}()
	return listener.Addr().String(), func() []capturedSMTPMessage {
		mu.Lock()
		defer mu.Unlock()
		out := make([]capturedSMTPMessage, len(messages))
		copy(out, messages)
		return out
	}
}

func TestSMTPPagerValidationAndSSRFBounds(t *testing.T) {
	if _, err := NewSMTPPager(SMTPConfig{
		Host: "relay.unapproved.local", Port: 587, TLSMode: "starttls",
		From: "noc@example.local", To: []string{"oncall@example.local"}, AllowedHosts: []string{"relay.approved.local"},
	}); err == nil {
		t.Fatal("unapproved SMTP host accepted")
	}
	if _, err := NewSMTPPager(SMTPConfig{
		Host: "relay.approved.local", Port: 25, TLSMode: "plain_dev_loopback",
		From: "noc@example.local", To: []string{"oncall@example.local"}, AllowedHosts: []string{"relay.approved.local"}, Dev: false,
	}); err == nil {
		t.Fatal("plaintext non-dev SMTP accepted")
	}
	if _, err := NewSMTPPager(SMTPConfig{
		Host: "127.0.0.1", Port: 587, TLSMode: "starttls",
		From: "noc@example.local\r\nBcc:evil@attacker.local", To: []string{"oncall@example.local"}, AllowedHosts: []string{"127.0.0.1"},
	}); err == nil {
		t.Fatal("header injection in sender address accepted")
	}
}

func TestSMTPPagerSTARTTLSAndHeaderSanitization(t *testing.T) {
	cert, pool := testSMTPServerCert(t)
	addr, captured := startTestSMTPServer(t, "starttls", true, cert)
	host, portText, _ := net.SplitHostPort(addr)
	var port int
	for _, r := range portText {
		port = port*10 + int(r-'0')
	}
	pager, err := NewSMTPPager(SMTPConfig{
		Host:         host,
		Port:         port,
		TLSMode:      "starttls",
		From:         "noc@aether.local",
		To:           []string{"oncall@aether.local", "lead@aether.local"},
		Username:     "noc-pager",
		Password:     "super-secret-relay-pass",
		AllowedHosts: []string{"127.0.0.1"},
		TLSConfig:    &tls.Config{RootCAs: pool},
	})
	if err != nil {
		t.Fatal(err)
	}
	notice := Object{
		"id":                "99000000-0000-4000-8000-000000000001",
		"workspace_id":      CoreWorkspace,
		"alert_id":          "88000000-0000-4000-8000-000000000002",
		"channel":           "primary",
		"severity":          "critical",
		"site":              "Tripoli DC",
		"summary":           "Core link down\r\nBcc: leaked@evil.test",
		"recipient_id":      "op-1",
		"ack_deadline_at":   "2026-12-02T20:30:00Z",
		"primary_route":     "smtp-primary",
		"delivery_id":       "deliv-1",
		"delivery_revision": int64(2),
		"stage":             int64(1),
	}
	if err := pager.Send(context.Background(), notice); err != nil {
		t.Fatal(err)
	}
	msgs := captured()
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message, got %d", len(msgs))
	}
	if !strings.Contains(msgs[0].auth, "noc-pager\x00super-secret-relay-pass") {
		t.Fatal("missing expected SMTP AUTH PLAIN payload")
	}
	if strings.Contains(msgs[0].headers, "\nBcc:") || !strings.Contains(msgs[0].headers, "X-Aether-Delivery-Id: deliv-1") {
		t.Fatalf("unexpected headers: %s", msgs[0].headers)
	}
	if !strings.Contains(msgs[0].body, "SMTP gateway acceptance confirms mail relay handoff only") {
		t.Fatal("missing gateway-vs-human disclosure in body")
	}
}

func TestSMTPPagerSMTPSAndStartTLSRefusal(t *testing.T) {
	cert, pool := testSMTPServerCert(t)
	addr, captured := startTestSMTPServer(t, "smtps", false, cert)
	host, portText, _ := net.SplitHostPort(addr)
	var port int
	for _, r := range portText {
		port = port*10 + int(r-'0')
	}
	pager, err := NewSMTPPager(SMTPConfig{
		Host: host, Port: port, TLSMode: "smtps",
		From: "noc@aether.local", To: []string{"oncall@aether.local"},
		AllowedHosts: []string{"127.0.0.1"}, TLSConfig: &tls.Config{RootCAs: pool},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := pager.Send(context.Background(), Object{"id": "n-1", "summary": "Disk critical"}); err != nil {
		t.Fatal(err)
	}
	if len(captured()) != 1 {
		t.Fatal("SMTPS message not delivered")
	}

	plainAddr, _ := startTestSMTPServer(t, "plain", false, cert)
	_, plainPortText, _ := net.SplitHostPort(plainAddr)
	var plainPort int
	for _, r := range plainPortText {
		plainPort = plainPort*10 + int(r-'0')
	}
	strictPager, err := NewSMTPPager(SMTPConfig{
		Host: "127.0.0.1", Port: plainPort, TLSMode: "starttls",
		From: "noc@aether.local", To: []string{"oncall@aether.local"},
		AllowedHosts: []string{"127.0.0.1"}, TLSConfig: &tls.Config{RootCAs: pool},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := strictPager.Send(context.Background(), Object{"id": "n-2", "summary": "Should fail"}); err == nil {
		t.Fatal("STARTTLS succeeded against server without STARTTLS")
	}
}

func TestPagingFromEnvAndDispatchOneSMTP(t *testing.T) {
	t.Setenv("NOC_DEV_MODE", "1")
	t.Setenv("NOC_PAGING_URL", "http://127.0.0.1:9999/hook")
	t.Setenv("NOC_PAGING_TOKEN", strings.Repeat("t", 24))
	t.Setenv("NOC_PAGING_ALLOWED_HOSTS", "127.0.0.1")
	t.Setenv("NOC_PAGING_SMTP_HOST", "127.0.0.1")
	t.Setenv("NOC_PAGING_SMTP_ALLOWED_HOSTS", "127.0.0.1")
	t.Setenv("NOC_PAGING_SMTP_FROM", "noc@aether.local")
	t.Setenv("NOC_PAGING_SMTP_TO", "oncall@aether.local")
	if _, err := PagingFromEnv(); err == nil {
		t.Fatal("mixed webhook and SMTP configuration on primary channel accepted")
	}

	cert, _ := testSMTPServerCert(t)
	plainAddr, captured := startTestSMTPServer(t, "plain", false, cert)
	_, plainPortText, _ := net.SplitHostPort(plainAddr)
	t.Setenv("NOC_PAGING_URL", "")
	t.Setenv("NOC_PAGING_TOKEN", "")
	t.Setenv("NOC_PAGING_SMTP_PORT", plainPortText)
	t.Setenv("NOC_PAGING_SMTP_TLS_MODE", "plain_dev_loopback")
	pager, err := PagingFromEnv()
	if err != nil || pager == nil {
		t.Fatalf("expected SMTP pager from env, got err=%v", err)
	}
	if pagingRouteName(pager, "primary") != "local_smtp" {
		t.Fatalf("expected local_smtp route, got %s", pagingRouteName(pager, "primary"))
	}

	f := newFixture(t)
	f.coverage(t)
	if err := f.store.DispatchOne(context.Background(), CoreWorkspace, "smtp-worker", pager); err != nil {
		t.Fatal(err)
	}
	if len(captured()) != 1 {
		t.Fatalf("expected 1 dispatched SMTP notice, got %d", len(captured()))
	}
	_ = f.store.With(context.Background(), CoreWorkspace, func(tx *Tx) error {
		notices, err := tx.All(context.Background(), "notifications")
		if err != nil {
			return err
		}
		dispatched := 0
		for _, n := range notices {
			if Str(n, "route") == "local_smtp" && Str(n, "state") == "gateway_accepted" && Str(n, "ack_state") == "awaiting" {
				dispatched++
			}
		}
		if dispatched != 1 {
			t.Fatalf("expected 1 gateway_accepted local_smtp notice after SMTP dispatch, got %d in %+v", dispatched, notices)
		}
		return nil
	})
}
