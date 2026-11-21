package logintel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRFC6587FramingBoundaries(t *testing.T) {
	fixtures := []struct {
		input, mode, want string
		limit             int
		bad               bool
	}{
		{"5 hello5 world", "auto", "hello", 32, false},
		{"12 line1\nline2!", "octet-counted", "line1\nline2!", 32, false},
		{"<34>line\r\n", "auto", "<34>line", 32, false},
		{"0 ", "auto", "", 32, true},
		{"01 x", "auto", "", 32, true},
		{"9999999999 x", "auto", "", 32, true},
		{"33 " + strings.Repeat("x", 33), "auto", "", 32, true},
		{"5 hey", "auto", "", 32, true},
		{"text without final newline", "newline", "", 32, true},
		{strings.Repeat("x", 34) + "\n", "newline", "", 32, true},
	}
	for _, f := range fixtures {
		t.Run(f.input, func(t *testing.T) {
			message, err := readSyslogFrame(bufio.NewReader(strings.NewReader(f.input)), f.mode, f.limit)
			if f.bad {
				if err == nil {
					t.Fatal("malformed frame accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(message) != f.want {
				t.Fatalf("want %q got %q", f.want, message)
			}
		})
	}
	r := bufio.NewReader(strings.NewReader("5 hello5 world"))
	first, err := readSyslogFrame(r, "auto", 32)
	if err != nil {
		t.Fatal(err)
	}
	second, err := readSyslogFrame(r, "auto", 32)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != "hello" || string(second) != "world" {
		t.Fatal("concatenated frames merged")
	}
	if _, err = readSyslogFrame(r, "auto", 32); !errors.Is(err, io.EOF) {
		t.Fatalf("want clean EOF: %v", err)
	}
}

func TestSyslogUDPAndTCPIngestion(t *testing.T) {
	for _, network := range []string{"udp", "tcp"} {
		t.Run(network, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			got := make(chan []byte, 4)
			peers := make(chan Peer, 4)
			l, err := StartListener(ctx, ListenerOptions{Network: network, Address: "127.0.0.1:0", MaxMessageBytes: 64, IdleTimeout: time.Second}, func(_ context.Context, raw []byte, peer Peer) error { got <- raw; peers <- peer; return nil })
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			c, err := net.DialTimeout(network, l.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			message := []byte("<34>Jan  1 00:00:00 host app: actual test event")
			wire := message
			if network == "tcp" {
				wire = []byte(fmt.Sprintf("%d %s", len(message), message))
			}
			if _, err = c.Write(wire); err != nil {
				t.Fatal(err)
			}
			select {
			case actual := <-got:
				if !bytes.Equal(actual, message) {
					t.Fatal("transport changed message")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("listener failed to ingest")
			}
			peer := <-peers
			if peer.IP != "127.0.0.1" || peer.Transport != network {
				t.Fatalf("invalid peer provenance %+v", peer)
			}
			_ = c.Close()
			_ = l.Close()
			l.Wait()
			if stats := l.Stats(); stats.Received != 1 || stats.Accepted != 1 {
				t.Fatalf("incorrect actual ingestion statistics %+v", stats)
			}
		})
	}
}

func TestSyslogUDPRejectsTruncatedPrefix(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := make(chan struct{}, 1)
	l, err := StartListener(ctx, ListenerOptions{Network: "udp", Address: "127.0.0.1:0", MaxMessageBytes: 16}, func(context.Context, []byte, Peer) error { called <- struct{}{}; return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("udp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err = c.Write(bytes.Repeat([]byte{'x'}, 1024)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for l.Stats().Received == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if stats := l.Stats(); stats.Received != 1 || stats.Oversized != 1 || stats.Rejected != 1 {
		t.Fatalf("truncated datagram wasn't rejected: %+v", stats)
	}
	select {
	case <-called:
		t.Fatal("truncated prefix reached ingestion")
	default:
	}
}

func logTLSCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "syslog-test"}, DNSNames: []string{"localhost"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, pool
}

func TestSyslogTLSClientIdentityAndOctetFraming(t *testing.T) {
	certificate, pool := logTLSCertificate(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan Peer, 1)
	l, err := StartListener(ctx, ListenerOptions{Network: "tls", Address: "127.0.0.1:0", IdleTimeout: time.Second, TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, MinVersion: tls.VersionTLS12}}, func(_ context.Context, message []byte, peer Peer) error {
		if string(message) != "<34>tls\nmultiline" {
			return errors.New("message mismatch")
		}
		got <- peer
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	dialer := &net.Dialer{Timeout: time.Second}
	c, err := tls.DialWithDialer(dialer, "tcp", l.Addr().String(), &tls.Config{Certificates: []tls.Certificate{certificate}, RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	message := "<34>tls\nmultiline"
	if _, err = fmt.Fprintf(c, "%d %s", len(message), message); err != nil {
		t.Fatal(err)
	}
	select {
	case peer := <-got:
		if peer.CertificateSHA256 == "" || peer.Transport != "tls" {
			t.Fatalf("missing certificate provenance: %+v", peer)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("TLS ingestion failed")
	}
	_ = c.Close()
	_ = l.Close()
	l.Wait()
}

func TestRawTLSNewlineRequiresMutualIdentityAndPreservesSyslog(t *testing.T) {
	certificate, pool := logTLSCertificate(t)
	base := ListenerOptions{Network: "tls-raw", Address: "127.0.0.1:0", Framing: "newline", MaxMessageBytes: 64, IdleTimeout: time.Second,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool, MinVersion: tls.VersionTLS12}}
	for _, change := range []string{"syslog newline", "implicit framing", "unverified client", "missing CA"} {
		t.Run(change, func(t *testing.T) {
			opts := base
			opts.TLSConfig = base.TLSConfig.Clone()
			switch change {
			case "syslog newline":
				opts.Network = "tls"
			case "implicit framing":
				opts.Framing = ""
			case "unverified client":
				opts.TLSConfig.ClientAuth = tls.NoClientCert
			case "missing CA":
				opts.TLSConfig.ClientCAs = nil
			}
			if _, err := StartListener(context.Background(), opts, func(context.Context, []byte, Peer) error { return nil }); err == nil {
				t.Fatal("unsafe framing or identity accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got := make(chan string, 3)
	l, err := StartListener(ctx, base, func(_ context.Context, raw []byte, peer Peer) error {
		if peer.CertificateSHA256 == "" || peer.Transport != "tls-raw" {
			return errors.New("missing raw-TLS identity")
		}
		got <- string(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client := &tls.Config{Certificates: []tls.Certificate{certificate}, RootCAs: pool, ServerName: "localhost", MinVersion: tls.VersionTLS12}
	c, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", l.Addr().String(), client)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = io.WriteString(c, "\n2026 raw event\n\n\r\nsecond event\n"); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2026 raw event", "second event"} {
		select {
		case value := <-got:
			if value != want {
				t.Fatalf("raw frame changed: %q", value)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("raw event not received")
		}
	}
	_, _ = io.WriteString(c, strings.Repeat("x", 65536)+"\n\nafter oversized\n")
	select {
	case value := <-got:
		if value != "after oversized" {
			t.Fatalf("raw stream failed to resynchronize: %q", value)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("valid line after oversized raw record lost")
	}
	_ = c.Close()
	deadline := time.Now().Add(2 * time.Second)
	for l.Stats().Oversized == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if stats := l.Stats(); stats.Accepted != 3 || stats.Oversized != 1 {
		t.Fatalf("partial oversized acceptance: %+v", stats)
	}
	without := client.Clone()
	without.Certificates = nil
	if bad, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", l.Addr().String(), without); err == nil {
		_ = bad.SetDeadline(time.Now().Add(time.Second))
		_, _ = io.WriteString(bad, "unauthorized\n")
		_, _ = bad.Read(make([]byte, 1))
		_ = bad.Close()
	}
	if l.Stats().Accepted != 3 {
		t.Fatal("anonymous TLS client accepted")
	}
}

func TestSyslogListenerConfigurationAndCallbackFailure(t *testing.T) {
	if _, err := StartListener(context.Background(), ListenerOptions{Network: "tls"}, func(context.Context, []byte, Peer) error { return nil }); err == nil {
		t.Fatal("TLS listener accepted missing certificates")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, err := StartListener(ctx, ListenerOptions{Network: "tcp", Address: "127.0.0.1:0", MaxConnections: 1, IdleTimeout: time.Second}, func(context.Context, []byte, Peer) error { return errors.New("backend unavailable") })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err = c.Write([]byte("5 hello")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for l.Stats().Rejected == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if stats := l.Stats(); stats.Rejected != 1 || stats.Accepted != 0 {
		t.Fatalf("failed acceptance counted successful: %+v", stats)
	}
}
