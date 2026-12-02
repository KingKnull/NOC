package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All three executable entrypoints call LoadSecretEnv. SNMP file provisioning
// must stay under its dedicated private/bounded owner instead of becoming a
// second generic environment source before NewServer can enforce that policy.
func TestSNMPCredentialExecutableBootstrapDelegatesPrivateFiles(t *testing.T) {
	for _, name := range []string{"private", "above-generic-limit", "public", "missing"} {
		t.Run(name, func(t *testing.T) {
			dir := snmpPrivateFixtureDir(t)
			path := filepath.Join(dir, "credentials.json")
			raw := snmpTestSecrets + "\n"
			mode := os.FileMode(0600)
			if name == "above-generic-limit" {
				raw = "{" + strings.Repeat(" ", 12*1024) + raw[1:]
			}
			if name == "public" {
				mode = 0644
			}
			if name != "missing" {
				if err := os.WriteFile(path, []byte(raw), mode); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("NOC_SNMP_CREDENTIALS", "")
			t.Setenv("NOC_SNMP_CREDENTIALS_FILE", path)
			if err := LoadSecretEnv(); err != nil {
				t.Fatalf("SNMP file must reach its dedicated owner unchanged: %v", err)
			}
			if os.Getenv("NOC_SNMP_CREDENTIALS") != "" {
				t.Fatal("generic executable bootstrap copied SNMP file material into the environment")
			}
			profiles, err := snmpSecretsFromEnv()
			if name == "private" || name == "above-generic-limit" {
				if err != nil || len(profiles) != 2 {
					t.Fatal("valid private file failed after executable bootstrap", err)
				}
			} else if err == nil {
				t.Fatal("dedicated file policy did not reject unsafe/unavailable provisioning")
			}
		})
	}
}
