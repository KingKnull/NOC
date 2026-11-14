package platform

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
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
