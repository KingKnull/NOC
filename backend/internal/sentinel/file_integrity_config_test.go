package sentinel

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const fimManagedSection = "file_integrity: {enabled: true, files: [{id: config, path: /etc/example.conf}]}\n"

func TestFileIntegrityConfigScopeHashAndCompatibility(t *testing.T) {
	c, legacy, err := ParseManagedConfig([]byte(minimalConfig))
	if err != nil || legacy != "c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda" || c.FileIntegrity != nil || c.FileIntegrityPaths != nil {
		t.Fatal("absent FIM changed existing hash", err)
	}
	c, h, err := ParseManagedConfig([]byte(minimalConfig + fimManagedSection))
	if err != nil || c.FileIntegrity == nil || c.FileIntegrity.HashAlgorithm != "sha256" || c.FileIntegrity.MaxFileBytes != 16<<20 || c.FileIntegrity.MaxTotalBytes != 64<<20 || time.Duration(c.FileIntegrity.Interval) != time.Hour || time.Duration(c.FileIntegrity.Timeout) != 10*time.Second || h == legacy {
		t.Fatal("explicit managed FIM/defaults rejected", err)
	}
	policy := c.FileIntegrity.ScopeSHA256()
	copy := *c.FileIntegrity
	copy.Interval, copy.Timeout, copy.Enabled = Duration(time.Minute), Duration(time.Second), false
	if policy != copy.ScopeSHA256() {
		t.Fatal("policy scope included scheduling/enable state")
	}
	copy.MaxFileBytes++
	if policy == copy.ScopeSHA256() {
		t.Fatal("per-file budget omitted from policy")
	}
	copy = *c.FileIntegrity
	copy.MaxTotalBytes++
	if policy == copy.ScopeSHA256() {
		t.Fatal("total budget omitted from policy")
	}
	copy.Files = []FileIntegrityFile{{ID: "b", Path: "/etc/b"}, {ID: "a", Path: "/etc/a"}}
	ordered := copy.ScopeSHA256()
	copy.Files[0], copy.Files[1] = copy.Files[1], copy.Files[0]
	if ordered != copy.ScopeSHA256() || copy.Files[0].ID != "a" {
		t.Fatal("scope order/source mutation changed digest")
	}
	copy.Files[0].Path = "/etc/changed"
	if ordered == copy.ScopeSHA256() {
		t.Fatal("file path omitted from policy")
	}
	copy.Files[0].Path, copy.Files[0].ID = "/etc/a", "changed"
	if ordered == copy.ScopeSHA256() {
		t.Fatal("file ID omitted from policy")
	}
	withPaths := minimalConfig + "file_integrity_paths: [/etc/example.conf]\n"
	local, localHash, err := ParseConfig([]byte(withPaths))
	if err != nil || localHash != legacy || len(local.FileIntegrityPaths) != 1 {
		t.Fatal("local path authority affected managed hash", err)
	}
	for _, raw := range []string{withPaths, minimalConfig + "file_integrity_paths: []\n"} {
		if _, _, err := ParseManagedConfig([]byte(raw)); err == nil {
			t.Fatal("managed local paths accepted, including explicit empty list")
		}
	}
	managed, err := ManagedYAML(local)
	if err != nil || strings.Contains(string(managed), "file_integrity_paths") {
		t.Fatal("local paths leaked in operator export", err)
	}
}

func TestFileIntegrityConfigRejectsUnboundedOrAmbiguousScopes(t *testing.T) {
	for name, section := range map[string]string{
		"null": "null", "unknown": "{enabled: true, watch: true}", "missing scope": "{enabled: true}", "boolean coercion": "{enabled: yes}", "wrong hash": "{hash_algorithm: md5}", "duration type": "{timeout: 10}", "schedule": "{interval: 1s, timeout: 2s}", "file budget": "{max_file_bytes: 67108865}", "total budget": "{max_total_bytes: 268435457}", "zero budget": "{max_total_bytes: 0}", "quoted budget": "{max_file_bytes: '10'}", "duplicate scope": "{files: [{id: one, path: /etc/a}, {id: two, path: /etc/a}]}", "duplicate id": "{files: [{id: one, path: /etc/a}, {id: one, path: /etc/b}]}", "id type": "{files: [{id: 7, path: /etc/a}]}", "path type": "{files: [{id: one, path: 7}]}", "invalid id": "{files: [{id: '../file', path: /etc/a}]}", "relative path": "{files: [{id: one, path: etc/a}]}", "root": "{files: [{id: one, path: /}]}", "proc": "{files: [{id: one, path: /proc/self/mem}]}", "sys": "{files: [{id: one, path: /sys/x}]}", "dev": "{files: [{id: one, path: /dev/null}]}", "traversal": "{files: [{id: one, path: /etc/../a}]}", "unknown file field": "{files: [{id: one, path: /etc/a, contents: true}]}", "file mapping": "{files: {id: one, path: /etc/a}}", "scalar entry": "{files: [/etc/a]}",
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := ParseConfig([]byte(minimalConfig + "file_integrity: " + section + "\n")); err == nil {
				t.Fatal("unsafe FIM config accepted")
			}
		})
	}
	for _, raw := range []string{"null", "7", "[7]", "[/proc/a]", "[/etc/a, /etc/a]", "[etc/a]"} {
		if _, _, err := ParseConfig([]byte(minimalConfig + "file_integrity_paths: " + raw + "\n")); err == nil {
			t.Fatal("unsafe local allowed list accepted", raw)
		}
	}
	c := DefaultFileIntegrityConfig()
	c.Files = []FileIntegrityFile{{ID: "one", Path: "/" + strings.Repeat("a", 1024)}}
	if c.Validate() == nil {
		t.Fatal("overlong path accepted")
	}
	c = DefaultFileIntegrityConfig()
	c.Enabled = true
	for i := 0; i < 256; i++ {
		c.Files = append(c.Files, FileIntegrityFile{ID: fmt.Sprintf("file-%03d", i), Path: fmt.Sprintf("/etc/file-%03d", i)})
	}
	if err := c.Validate(); err != nil {
		t.Fatal("maximum bounded file scope rejected", err)
	}
	c.Files = append(c.Files, FileIntegrityFile{ID: "overflow", Path: "/etc/overflow"})
	if c.Validate() == nil {
		t.Fatal("oversized explicit scope accepted")
	}
	local := fimLocalAuthority(t)
	local.FileIntegrityPaths = []string{}
	for i := 0; i < 257; i++ {
		local.FileIntegrityPaths = append(local.FileIntegrityPaths, fmt.Sprintf("/etc/file-%03d", i))
	}
	if local.Validate() == nil {
		t.Fatal("oversized local allowlist accepted")
	}
}

func fimLocalAuthority(t *testing.T) Config {
	t.Helper()
	raw := minimalConfig + `control_plane: {origin: https://atlas.example, allowed_hosts: [atlas.example], workspace_id: 11111111-1111-4111-8111-111111111111, server_ca_file: /var/lib/aether/ca.pem, identity_directory: /var/lib/aether/identity, request_timeout: 5s, max_bytes_per_second: 1048576}
queue: {directory: /var/lib/aether/samples, max_bytes: 8388608, max_events: 20, reserve_bytes: 1048576}
log_queue: {directory: /var/lib/aether/logs, max_bytes: 8388608, max_events: 20, reserve_bytes: 1048576}
records_queue: {directory: /var/lib/aether/records, max_bytes: 8388608, max_events: 20, reserve_bytes: 1048576}
file_integrity_paths: [/etc/example.conf]
`
	c, _, err := ParseConfig([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestFileIntegrityExactLocalAuthorityAndPrivateStorageExclusion(t *testing.T) {
	managed, _, err := ParseManagedConfig([]byte(minimalConfig + fimManagedSection))
	if err != nil {
		t.Fatal(err)
	}
	local := fimLocalAuthority(t)
	if err := ValidateFileIntegrityScope(managed, local); err != nil {
		t.Fatal("exact approved local file rejected", err)
	}
	for name, mutate := range map[string]func(*Config){
		"no records queue":                    func(c *Config) { c.RecordsQueue = nil },
		"no exact file":                       func(c *Config) { c.FileIntegrityPaths = []string{"/etc/example.conf.other"} },
		"directory permission not exact file": func(c *Config) { c.FileIntegrityPaths = []string{"/etc"} },
	} {
		t.Run(name, func(t *testing.T) {
			copy := local
			mutate(&copy)
			if ValidateFileIntegrityScope(managed, copy) == nil {
				t.Fatal("missing local authority accepted")
			}
		})
	}
	for _, path := range []string{"/var/lib/aether/identity/key", "/var/lib/aether/samples/state", "/var/lib/aether/logs/source", "/var/lib/aether/records/event", "/var/lib/aether"} {
		copy, localCopy := managed, local
		fim := *managed.FileIntegrity
		fim.Files = []FileIntegrityFile{{ID: "private", Path: path}}
		copy.FileIntegrity = &fim
		localCopy.FileIntegrityPaths = []string{path}
		if ValidateFileIntegrityScope(copy, localCopy) == nil {
			t.Fatal("private store included in capture", path)
		}
	}
}
