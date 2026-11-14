package sentinel

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const minimalConfig = "schema_version: 1\nrevision: 1\nsystem:\n  enabled: true\n"

func TestStrictYAMLConfiguration(t *testing.T) {
	cfg, hash, err := ParseConfig([]byte(minimalConfig))
	if err != nil || len(hash) != 64 || !cfg.System.Enabled || time.Duration(cfg.System.Interval) != 10*time.Second {
		t.Fatalf("valid configuration rejected: %+v %s %v", cfg, hash, err)
	}
	_, reordered, err := ParseConfig([]byte("revision: 1\nsystem: {enabled: true}\nschema_version: 1\n"))
	if err != nil || reordered != hash {
		t.Fatalf("semantic canonical hash changed: %s %s %v", hash, reordered, err)
	}
	cases := map[string]string{
		"unknown key":               minimalConfig + "automatic_success: true\n",
		"nested unknown":            "schema_version: 1\nrevision: 1\nsystem: {enabled: true, shell: whoami}\n",
		"duplicate root":            minimalConfig + "revision: 2\n",
		"duplicate nested":          "schema_version: 1\nrevision: 1\nsystem: {enabled: true, enabled: false}\n",
		"anchor":                    "schema_version: 1\nrevision: 1\nsystem: &default {enabled: true}\n",
		"alias":                     "schema_version: 1\nrevision: 1\nx: &x {enabled: true}\nsystem: *x\n",
		"merge key":                 "schema_version: 1\nrevision: 1\nsystem: {<<: {enabled: true}}\n",
		"custom tag":                "schema_version: 1\nrevision: 1\nsystem: !custom {enabled: true}\n",
		"null system":               "schema_version: 1\nrevision: 1\nsystem: null\n",
		"quoted schema":             "schema_version: '1'\nrevision: 1\n",
		"boolean coercion":          "schema_version: 1\nrevision: 1\nsystem: {enabled: yes}\n",
		"quoted bool":               "schema_version: 1\nrevision: 1\nsystem: {enabled: 'true'}\n",
		"duration without unit":     "schema_version: 1\nrevision: 1\nsystem: {interval: 10}\n",
		"fractional integer":        "schema_version: 1\nrevision: 1\nsystem: {max_cpus: 1.5}\n",
		"hex integer":               "schema_version: 1\nrevision: 0xff\n",
		"underscored integer":       "schema_version: 1\nrevision: 1_000\n",
		"multiple documents":        minimalConfig + "---\n" + minimalConfig,
		"no schema":                 "revision: 1\n",
		"unsupported schema":        "schema_version: 2\nrevision: 1\n",
		"zero revision":             "schema_version: 1\nrevision: 0\n",
		"interval bound":            "schema_version: 1\nrevision: 1\nsystem: {interval: 1ms}\n",
		"deadline bound":            "schema_version: 1\nrevision: 1\nsystem: {interval: 1s, timeout: 2s}\n",
		"collection bounds":         "schema_version: 1\nrevision: 1\nsystem: {max_read_bytes: 500000000}\n",
		"root escape":               "schema_version: 1\nrevision: 1\nsystem: {proc_root: /proc/../}\n",
		"relative root":             "schema_version: 1\nrevision: 1\nsystem: {proc_root: proc}\n",
		"arbitrary root":            "schema_version: 1\nrevision: 1\nsystem: {proc_root: /}\n",
		"filesystem scalar":         "schema_version: 1\nrevision: 1\nsystem: {filesystems: /}\n",
		"filesystem null":           "schema_version: 1\nrevision: 1\nsystem: {filesystems: null}\n",
		"filesystem numeric":        "schema_version: 1\nrevision: 1\nsystem: {filesystems: [1]}\n",
		"filesystem duplicate":      "schema_version: 1\nrevision: 1\nsystem: {filesystems: [/, /]}\n",
		"filesystem relative":       "schema_version: 1\nrevision: 1\nsystem: {filesystems: [tmp]}\n",
		"filesystem path traversal": "schema_version: 1\nrevision: 1\nsystem: {filesystems: [/tmp/../]}\n",
		"filesystem count limit":    "schema_version: 1\nrevision: 1\nsystem: {filesystems: [" + strings.Repeat("/, ", 32) + "/]}\n",
		"config budget":             strings.Repeat("#", MaxConfigBytes+1),
		"depth budget":              "schema_version: 1\nrevision: 1\nx: {a: {b: {c: {d: {e: {f: {g: {h: {i: 1}}}}}}}}}\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, _, err := ParseConfig([]byte(raw)); err == nil {
				t.Fatal("unsafe configuration accepted")
			}
		})
	}
}

func TestLoadConfigRejectsUnsafeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(minimalConfig), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.yaml")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadConfig(link); err == nil {
		t.Fatal("followed symlink")
	}
	if err := os.Chmod(path, 0666); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadConfig(path); err == nil {
		t.Fatal("accepted writable configuration")
	}
	fifo := filepath.Join(dir, "fifo.yaml")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadConfig(fifo); err == nil {
		t.Fatal("accepted FIFO")
	}
}

func TestExampleConfigLoads(t *testing.T) {
	examplePath := filepath.Join("..", "..", "..", "docs", "sentinel", "example.yaml")
	raw, err := os.ReadFile(examplePath)
	if err != nil {
		t.Fatalf("read example configuration: %v", err)
	}
	_, expectedHash, err := ParseConfig(raw)
	if err != nil {
		t.Fatalf("parse example configuration: %v", err)
	}
	protectedPath := filepath.Join(t.TempDir(), "example.yaml")
	if err := os.WriteFile(protectedPath, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, hash, err := LoadConfig(protectedPath)
	if err != nil {
		t.Fatalf("load protected example configuration: %v", err)
	}
	if hash != expectedHash {
		t.Fatalf("loaded example hash changed: %s != %s", hash, expectedHash)
	}
	if cfg.SchemaVersion != 1 || cfg.Revision != 1 || !cfg.System.Enabled {
		t.Fatalf("unexpected example configuration: %+v", cfg)
	}
}

func TestOptionalCollectorsPreserveLegacyHashAndRequireExplicitScope(t *testing.T) {
	cfg, hash, err := ParseConfig([]byte(minimalConfig))
	// Frozen from the pre-process/service binary recorded in transport phase.
	const legacyHash = "c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda"
	if err != nil || hash != legacyHash || cfg.Processes != nil || cfg.Services != nil {
		t.Fatalf("legacy managed configuration changed %+v %s %v", cfg, hash, err)
	}
	withScopes := minimalConfig + "processes: {enabled: true, pids: [42]}\nservices: {enabled: true, units: [postgresql.service]}\n"
	cfg, hash, err = ParseConfig([]byte(withScopes))
	if err != nil || hash == legacyHash || cfg.Processes == nil || cfg.Services == nil || cfg.Processes.IncludeCommandLine {
		t.Fatalf("optional collectors/privacy normalization %+v %v", cfg, err)
	}
	raw, err := ManagedYAML(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, roundtrip, err := ParseManagedConfig(raw)
	if err != nil || roundtrip != hash {
		t.Fatal("managed collector roundtrip changed hash")
	}
	for _, section := range []string{
		"processes: null\n", "services: null\n", "processes: {enabled: true}\n", "services: {enabled: true}\n",
		"processes: {enabled: true, pids: ['42']}\n", "processes: {enabled: true, pids: [0]}\n", "processes: {enabled: true, all: yes}\n",
		"processes: {enabled: true, all: true, shell: whoami}\n", "services: {enabled: true, units: ['--all']}\n",
		"services: {enabled: true, units: [sshd.service], systemctl_path: /tmp/evil}\n",
		"services: {enabled: true, units: [sshd.service, sshd.service]}\n", "processes: {enabled: true, uids: [1, 1]}\n",
	} {
		if _, _, err := ParseConfig([]byte(minimalConfig + section)); err == nil {
			t.Fatalf("invalid collector configuration accepted %s", section)
		}
	}
}
