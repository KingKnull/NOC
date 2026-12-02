//go:build linux

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSNMPCredentialPrivateFileBoundaries(t *testing.T) {
	t.Setenv("NOC_SNMP_CREDENTIALS", "")
	dir := snmpPrivateFixtureDir(t)
	file := filepath.Join(dir, "credentials.json")
	raw := snmpTestSecrets + "\n"
	if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", file)
	got, err := snmpSecretsFromEnv()
	if err != nil || len(got) != 2 {
		t.Fatal("private formatted file", err)
	}
	for _, mode := range []os.FileMode{0400, 0600} {
		if err := os.Chmod(file, mode); err != nil {
			t.Fatal(err)
		}
		if _, err := snmpSecretsFromEnv(); err != nil {
			t.Fatalf("private mode %o rejected: %v", mode, err)
		}
	}
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0640, 0604, 0700, os.ModeSetuid | 0600, os.ModeSetgid | 0600} {
		t.Run(mode.String(), func(t *testing.T) {
			if err := os.Chmod(file, mode); err != nil {
				t.Fatal(err)
			}
			defer os.Chmod(file, 0600)
			if _, err := snmpSecretsFromEnv(); err == nil {
				t.Fatal("unsafe file mode accepted")
			}
		})
	}
	link := filepath.Join(dir, "hardlink.json")
	if err := os.Link(file, link); err != nil {
		t.Fatal(err)
	}
	if _, err := snmpSecretsFromEnv(); err == nil {
		t.Fatal("multiply linked secret accepted")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", fifo)
	start := time.Now()
	if err := LoadSecretEnv(); err != nil {
		t.Fatal("generic startup must not open a SNMP FIFO", err)
	}
	if os.Getenv("NOC_SNMP_CREDENTIALS") != "" {
		t.Fatal("generic startup copied SNMP data")
	}
	if _, err := snmpSecretsFromEnv(); err == nil {
		t.Fatal("FIFO accepted")
	}
	if time.Since(start) > time.Second {
		t.Fatal("FIFO open blocked")
	}
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", file)
	if err := os.Truncate(file, 1<<30); err != nil {
		t.Fatal(err)
	}
	if _, err := snmpSecretsFromEnv(); err == nil {
		t.Fatal("large sparse file accepted")
	}
	if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0755, 0770} {
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
		_, err := snmpSecretsFromEnv()
		if err != nil && strings.Contains(err.Error(), dir) {
			t.Fatal("startup error disclosed path")
		}
		if err == nil {
			t.Fatal("nonprivate parent accepted")
		}
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	parent := snmpPrivateFixtureDir(t)
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", filepath.Join(alias, "credentials.json"))
	if _, err := snmpSecretsFromEnv(); err == nil {
		t.Fatal("symlinked ancestor accepted")
	}
	t.Setenv("NOC_SNMP_CREDENTIALS_FILE", file)
	t.Setenv("NOC_SNMP_CREDENTIALS", snmpTestSecrets)
	if _, err := snmpSecretsFromEnv(); err == nil {
		t.Fatal("ambiguous provisioning accepted")
	}
}

func TestSNMPCredentialOwnershipChecks(t *testing.T) {
	euid := uint32(os.Geteuid())
	if !snmpTrustedOwner(&syscall.Stat_t{Uid: euid}) || !snmpTrustedOwner(&syscall.Stat_t{Uid: 0}) || snmpTrustedOwner(&syscall.Stat_t{Uid: euid + 1}) {
		t.Fatal("owner allowlist differs")
	}
	if euid != 0 {
		t.Skip("actual foreign-owner chown requires root; owner predicate verified")
	}
	dir := snmpPrivateFixtureDir(t)
	file := filepath.Join(dir, "secret.json")
	if err := os.WriteFile(file, []byte(snmpTestSecrets), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(file, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	defer os.Chown(file, 0, 0)
	if _, err := readSNMPCredentialFile(file); err == nil {
		t.Fatal("foreign-owned file accepted")
	}
	if err := os.Chown(file, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Chown(dir, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	defer os.Chown(dir, 0, 0)
	if _, err := readSNMPCredentialFile(file); err == nil {
		t.Fatal("foreign-owned directory accepted")
	}
}
