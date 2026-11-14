package platform

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestNativeListenerDisabledAndPartialConfiguration(t *testing.T) {
	runtime, err := sentinelRuntimeForConfig(Config{})
	if err != nil || runtime != nil {
		t.Fatalf("omitted native config must stay disabled: %v", err)
	}
	for _, cfg := range []Config{{SentinelAddr: "127.0.0.1:9443"}, {SentinelCAKeyFile: "unused"}, {SentinelStorageKeyFile: "unused"}} {
		if _, err := sentinelRuntimeForConfig(cfg); err == nil {
			t.Fatal("partial native trust must fail startup")
		}
	}
}

func TestNativeListenerCredentialFilesBoundedRegularAndPrivate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "key")
	if err := os.WriteFile(path, []byte("test-only credential"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSentinelTLSFile(path, true); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := readSentinelTLSFile(path, true); err == nil {
		t.Fatal("public private key admitted")
	}
	if _, err := readSentinelTLSFile(dir, false); err == nil {
		t.Fatal("directory credential admitted")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readSentinelTLSFile(link, false); err == nil {
		t.Fatal("symlink credential admitted")
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { _, err := readSentinelTLSFile(fifo, true); finished <- err }()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("FIFO credential admitted")
		}
	case <-time.After(time.Second):
		t.Fatal("FIFO credential blocked startup")
	}
}

func TestNativeListenerServerLeafUsageAndValidity(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg := Config{SentinelServerCertFile: filepath.Join(dir, "server.pem"), SentinelServerKeyFile: filepath.Join(dir, "key.pem")}
	if err := os.WriteFile(cfg.SentinelServerKeyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []struct {
		name        string
		usages      []x509.ExtKeyUsage
		expired, ca bool
		valid       bool
	}{
		{"server", []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, false, false, true},
		{"client", []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, false, false, false},
		{"unrestricted", nil, false, false, false},
		{"expired", []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, true, false, false},
		{"ca", []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, false, true, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			now := time.Now()
			until := now.Add(time.Hour)
			if scenario.expired {
				until = now.Add(-time.Minute)
			}
			leaf := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: until, ExtKeyUsage: scenario.usages, IsCA: scenario.ca, BasicConstraintsValid: true}
			der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, public, private)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cfg.SentinelServerCertFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644); err != nil {
				t.Fatal(err)
			}
			_, err = sentinelServerCertificate(cfg)
			if (err == nil) != scenario.valid {
				t.Fatalf("valid=%v error=%v", scenario.valid, err)
			}
		})
	}
}

func TestNativeListenerActualTLSBoundary(t *testing.T) {
	f := newFixture(t)
	trust := sentinelTrust(t)
	f.s.Sentinel = trust.runtime
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(22), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, leaf, trust.cert, public, trust.key)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f.s.Config.SentinelServerCertFile = filepath.Join(dir, "server.pem")
	f.s.Config.SentinelServerKeyFile = filepath.Join(dir, "key.pem")
	if err = os.WriteFile(f.s.Config.SentinelServerCertFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(f.s.Config.SentinelServerKeyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	native, err := f.s.NativeSentinelHTTPServer()
	if err != nil {
		t.Fatal(err)
	}
	if native.TLSConfig.MinVersion != tls.VersionTLS13 || native.TLSConfig.ClientAuth != tls.VerifyClientCertIfGiven {
		t.Fatal("native TLS trust policy differs")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- native.ServeTLS(listener, "", "") }()
	t.Cleanup(func() {
		_ = native.Close()
		if err := <-done; err != http.ErrServerClosed {
			t.Errorf("listener stopped: %v", err)
		}
	})
	pool := x509.NewCertPool()
	pool.AddCert(trust.cert)
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS13}}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 3 * time.Second}
	for _, request := range []struct {
		path   string
		status int
	}{
		{"/health/live", 404}, {"/api/v1/me", 404},
		{"/api/v1/sentinel/" + CoreWorkspace + "/agents/10000000-0000-4000-8000-000000000001/configuration", 401},
	} {
		r, err := http.NewRequestWithContext(context.Background(), "GET", "https://"+listener.Addr().String()+request.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Client-Certificate", "fixture-proxy-identity")
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != request.status {
			t.Fatalf("%s status=%d", request.path, response.StatusCode)
		}
		if response.TLS == nil || response.TLS.Version != tls.VersionTLS13 {
			t.Fatal("actual request lacked TLS1.3")
		}
	}
	plain := httptest.NewRecorder()
	native.Handler.ServeHTTP(plain, httptest.NewRequest("POST", "/api/v1/sentinel/"+CoreWorkspace+"/enroll", nil))
	if plain.Code != 404 {
		t.Fatal("native wrapper admitted plaintext enrollment")
	}
}
