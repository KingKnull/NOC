package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

func softwareStatus(name, arch, version, status string) string {
	return "Package: " + name + "\nStatus: " + status + "\nArchitecture: " + arch + "\nVersion: " + version + "\n\n"
}

func enabledSoftwareConfig() SoftwareInventoryConfig {
	c := DefaultSoftwareInventoryConfig()
	c.Enabled = true
	return c
}

func softwareFixture(t *testing.T, raw string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "status")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSoftwareInventoryStrictManagedConfigAndLegacyHash(t *testing.T) {
	c, h, err := ParseConfig([]byte(minimalConfig))
	if err != nil || c.SoftwareInventory != nil || h != "c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda" {
		t.Fatalf("legacy hash/presence changed: %s %v", h, err)
	}
	with := minimalConfig + "software_inventory: {enabled: true}\n"
	c, h2, err := ParseManagedConfig([]byte(with))
	if err != nil || h == h2 || c.SoftwareInventory == nil || !c.SoftwareInventory.Enabled || c.SoftwareInventory.Manager != "dpkg" || c.SoftwareInventory.MaxPackages != 8192 || c.SoftwareInventory.MaxSourceBytes != 64<<20 || time.Duration(c.SoftwareInventory.Interval) != time.Hour || time.Duration(c.SoftwareInventory.Timeout) != 10*time.Second {
		t.Fatalf("managed/default inventory config: %+v %v", c.SoftwareInventory, err)
	}
	managed, err := ManagedYAML(c)
	if err != nil {
		t.Fatal(err)
	}
	_, roundtrip, err := ParseManagedConfig(managed)
	if err != nil || roundtrip != h2 {
		t.Fatalf("managed inventory lost in export: %s %s %v", h2, roundtrip, err)
	}
	_, reordered, err := ParseConfig([]byte("revision: 1\nsoftware_inventory: {manager: dpkg, enabled: true}\nschema_version: 1\nsystem: {enabled: true}\n"))
	if err != nil || reordered != h2 {
		t.Fatal("defaulted/reordered inventory changed canonical hash", err)
	}
	for _, section := range []string{
		"null", "[]", "{enabled: yes}", "{enabled: 'true'}", "{manager: 7}", "{manager: rpm}", "{timeout: 10}", "{interval: 1h, timeout: 2h}", "{interval: 0s}", "{max_packages: '8'}", "{max_packages: 0}", "{max_packages: 16385}", "{max_packages: 0x10}", "{max_source_bytes: 67108865}", "{max_source_bytes: 0}", "{path: /etc/shadow}", "{enabled: true, enabled: false}",
	} {
		t.Run(section, func(t *testing.T) {
			if _, _, err := ParseConfig([]byte(minimalConfig + "software_inventory: " + section + "\n")); err == nil {
				t.Fatal("unsafe inventory configuration accepted")
			}
		})
	}
}

func TestSoftwareInventoryRecordsQueueLocalOnlyAndBounds(t *testing.T) {
	base := minimalConfig + `software_inventory: {enabled: true}
control_plane:
  origin: https://atlas.example
  allowed_hosts: [atlas.example]
  workspace_id: 11111111-1111-4111-8111-111111111111
  server_ca_file: /var/lib/aether/ca.pem
  identity_directory: /var/lib/aether/identity
  request_timeout: 5s
  max_bytes_per_second: 1048576
queue: {directory: /var/lib/aether/samples, max_bytes: 8388608, max_events: 20, reserve_bytes: 1048576}
log_queue: {directory: /var/lib/aether/logs, max_bytes: 8388608, max_events: 20, reserve_bytes: 1048576}
`
	queue := "records_queue: {directory: /var/lib/aether/records, max_bytes: 8388608, max_events: 20, reserve_bytes: 1048576}\n"
	_, beforeHash, err := ParseConfig([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	c, afterHash, err := ParseConfig([]byte(base + queue))
	if err != nil || c.RecordsQueue == nil || beforeHash != afterHash {
		t.Fatal("local records storage changed managed hash or was rejected", err)
	}
	managed, err := ManagedYAML(c)
	if err != nil || strings.Contains(string(managed), "records_queue") || strings.Contains(string(managed), "control_plane") || strings.Contains(string(managed), "log_queue") {
		t.Fatal("local records storage leaked into managed export", err)
	}
	parsed, managedHash, err := ParseManagedConfig(managed)
	if err != nil || managedHash != beforeHash || parsed.RecordsQueue != nil || parsed.SoftwareInventory == nil || !parsed.SoftwareInventory.Enabled {
		t.Fatal("managed export/hash did not preserve collector-only scope", err)
	}
	if _, _, err := ParseManagedConfig([]byte(base + queue)); err == nil {
		t.Fatal("managed endpoint settings accepted")
	}
	if _, _, err := ParseConfig([]byte(minimalConfig + queue)); err == nil {
		t.Fatal("records storage without control plane accepted")
	}
	for name, raw := range map[string]string{
		"identity overlap":     strings.Replace(queue, "/var/lib/aether/records", "/var/lib/aether/identity/records", 1),
		"sample overlap":       strings.Replace(queue, "/var/lib/aether/records", "/var/lib/aether/samples/records", 1),
		"log overlap":          strings.Replace(queue, "/var/lib/aether/records", "/var/lib/aether/logs", 1),
		"parent overlap":       strings.Replace(queue, "/var/lib/aether/records", "/var/lib/aether", 1),
		"relative directory":   strings.Replace(queue, "/var/lib/aether/records", "records", 1),
		"quoted budget":        strings.Replace(queue, "max_events: 20", "max_events: '20'", 1),
		"non-string directory": strings.Replace(queue, "/var/lib/aether/records", "7", 1),
		"zero events":          strings.Replace(queue, "max_events: 20", "max_events: 0", 1),
		"small bytes":          strings.Replace(queue, "max_bytes: 8388608", "max_bytes: 1024", 1),
		"small reserve":        strings.Replace(queue, "reserve_bytes: 1048576", "reserve_bytes: 0", 1),
		"unknown option":       strings.Replace(queue, "max_events: 20", "max_events: 20, reset: true", 1),
		"null section":         "records_queue: null\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := ParseConfig([]byte(base + raw)); err == nil {
				t.Fatal("unsafe local records queue accepted")
			}
		})
	}
}

func TestSoftwareInventoryExactInstalledMultiarchAndIgnoredContinuations(t *testing.T) {
	raw := softwareStatus("z-package", "amd64", "2:9007199254740993.1+dfsg-2~deb13u1", "install ok installed") +
		"Package: a-package\nStatus: install ok installed\nArchitecture: all\nVersion: 0:1.0-01\nDescription: summary\n continuation: includes a colon\n .\n another line\n\n" +
		softwareStatus("z-package", "arm64", "2:9007199254740993.1+dfsg-2~deb13u1", "install ok installed") +
		softwareStatus("removed-package", "amd64", "1.1", "deinstall ok config-files") +
		softwareStatus("held-package", "amd64", "1.1", "hold ok installed") +
		softwareStatus("broken-package", "amd64", "1.1", "install reinstreq half-installed")
	path := softwareFixture(t, raw)
	snapshot, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, nil)
	if err != nil || snapshot.State != "complete" || snapshot.Reason != "" || len(snapshot.Packages) != 3 || len(snapshot.SourceGeneration) != 64 {
		t.Fatalf("complete inventory: %+v %v", snapshot, err)
	}
	if snapshot.Packages[0].Name != "a-package" || snapshot.Packages[0].Version != "0:1.0-01" || snapshot.Packages[1].Architecture != "amd64" || snapshot.Packages[2].Architecture != "arm64" || snapshot.Packages[1].Version != "2:9007199254740993.1+dfsg-2~deb13u1" {
		t.Fatalf("identity/version changed: %+v", snapshot.Packages)
	}
	if err := sentinelrecords.ValidateSoftware(snapshot); err != nil {
		t.Fatal("collector violated typed contract", err)
	}
	again, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, nil)
	if err != nil || !reflect.DeepEqual(snapshot, again) {
		t.Fatal("stable source changed snapshot", err)
	}
}

func TestSoftwareInventoryMalformedAndTruncatedSourcesNeverComplete(t *testing.T) {
	good := softwareStatus("good-package", "amd64", "1.2", "install ok installed")
	for name, suffix := range map[string]string{
		"duplicate package field":      "Package: bad-package\nPackage: another-package\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1\n\n",
		"case duplicate version":       "Package: bad-package\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1\nVERSION: 2\n\n",
		"missing architecture":         "Package: bad-package\nStatus: install ok installed\nVersion: 1\n\n",
		"critical continuation":        "Package: bad-package\n continued\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1\n\n",
		"orphan continuation":          " continuation\n\n",
		"invalid field":                "bad field: value\n\n",
		"unknown fields only":          "Description: no identity\n\n",
		"malformed status":             softwareStatus("bad-package", "amd64", "1", "success"),
		"duplicate installed identity": good,
		"version whitespace":           softwareStatus("bad-package", "amd64", "1.0 secret", "install ok installed"),
		"version over contract":        softwareStatus("bad-package", "amd64", strings.Repeat("1", 257), "install ok installed"),
		"invalid epoch":                softwareStatus("bad-package", "amd64", "epoch:1", "install ok installed"),
		"nul source":                   "Package: bad\x00package\n\n",
		"line byte bound":              "Description: " + strings.Repeat("x", maxSoftwareSourceLine) + "\n\n",
		"truncated paragraph":          "Package: bad-package\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1\n",
		"truncated line":               "Package: bad-package\nStatus: install ok installed\nArchitecture: amd64\nVersion: 1",
	} {
		t.Run(name, func(t *testing.T) {
			path := softwareFixture(t, good+suffix)
			s, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, nil)
			if err == nil || s.State != "partial" || s.Reason == "" || len(s.Packages) != 1 || s.Packages[0].Name != "good-package" {
				t.Fatalf("bad source produced complete/invalid coverage: %+v %v", s, err)
			}
			if err := sentinelrecords.ValidateSoftware(s); err != nil {
				t.Fatal("partial snapshot violated typed contract", err)
			}
		})
	}
}

func TestSoftwareInventoryBoundsAndUnavailableStates(t *testing.T) {
	good := softwareStatus("good-package", "amd64", "1", "install ok installed")
	path := softwareFixture(t, good+softwareStatus("second-package", "amd64", "2", "install ok installed"))
	c := enabledSoftwareConfig()
	c.MaxPackages = 1
	s, err := collectSoftwareInventoryPath(context.Background(), c, path, nil)
	if !errors.Is(err, errSoftwarePackageLimit) || s.State != "partial" || s.Reason != "package_limit" || len(s.Packages) != 1 {
		t.Fatalf("package limit: %+v %v", s, err)
	}
	c = enabledSoftwareConfig()
	c.MaxSourceBytes = 4096
	large := softwareFixture(t, good+"Description: "+strings.Repeat("x", 4096)+"\n\n")
	s, err = collectSoftwareInventoryPath(context.Background(), c, large, nil)
	if err == nil || s.State != "unavailable" || s.Reason != "source_byte_limit" || len(s.Packages) != 0 {
		t.Fatalf("byte limit: %+v %v", s, err)
	}
	for name, file := range map[string]string{"missing": filepath.Join(t.TempDir(), "missing"), "empty": softwareFixture(t, "")} {
		t.Run(name, func(t *testing.T) {
			s, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), file, nil)
			if err == nil || s.State != "unavailable" || s.Packages == nil || len(s.Packages) != 0 {
				t.Fatalf("unavailable source claims empty complete inventory: %+v %v", s, err)
			}
		})
	}
	c = DefaultSoftwareInventoryConfig()
	s, err = collectSoftwareInventoryPath(context.Background(), c, path, nil)
	if err != nil || s.State != "unavailable" || s.Reason != "disabled" || len(s.Packages) != 0 {
		t.Fatal("disabled collector read source", s, err)
	}
	c.Manager = "rpm"
	s, err = collectSoftwareInventoryPath(context.Background(), c, path, nil)
	if err == nil || s.State == "complete" {
		t.Fatal("unsupported manager accepted", s)
	}
}

func TestSoftwareInventoryEncodedSnapshotBudgetIsPartial(t *testing.T) {
	var raw strings.Builder
	for i := 0; i < sentinelrecords.MaxPackages; i++ {
		name := fmt.Sprintf("package-%05d-%s", i, strings.Repeat("x", 100))
		raw.WriteString(softwareStatus(name, "amd64", strings.Repeat("1", 256), "install ok installed"))
	}
	path := softwareFixture(t, raw.String())
	c := enabledSoftwareConfig()
	c.MaxPackages = sentinelrecords.MaxPackages
	s, err := collectSoftwareInventoryPath(context.Background(), c, path, nil)
	if !errors.Is(err, errSoftwareSnapshotLimit) || s.State != "partial" || s.Reason != "snapshot_byte_limit" || len(s.Packages) == 0 || len(s.Packages) >= sentinelrecords.MaxPackages {
		t.Fatalf("oversized snapshot was not partial: state=%s reason=%s packages=%d %v", s.State, s.Reason, len(s.Packages), err)
	}
	encoded, err := json.Marshal(s)
	if err != nil || len(encoded) > sentinelrecords.MaxBytes-2048 {
		t.Fatalf("partial payload left no envelope room: bytes=%d %v", len(encoded), err)
	}
	if err := sentinelrecords.ValidateSoftware(s); err != nil {
		t.Fatal("partial budget snapshot violated typed contract", err)
	}
}

func TestSoftwareInventoryRejectsUnsafeFilesWithoutBlocking(t *testing.T) {
	good := softwareFixture(t, softwareStatus("good-package", "amd64", "1", "install ok installed"))
	dir := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	parentLink := filepath.Join(dir, "parent")
	if err := os.Symlink(filepath.Dir(good), parentLink); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	writable := softwareFixture(t, softwareStatus("good-package", "amd64", "1", "install ok installed"))
	if err := os.Chmod(writable, 0666); err != nil {
		t.Fatal(err)
	}
	for name, path := range map[string]string{"symlink": link, "parent symlink": filepath.Join(parentLink, "status"), "fifo": fifo, "directory": dir, "writable": writable} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			s, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, nil)
			if err == nil || s.State != "unavailable" || len(s.Packages) != 0 || time.Since(start) > time.Second {
				t.Fatalf("unsafe/blocked source: %+v %v", s, err)
			}
		})
	}
}

func TestSoftwareInventoryDeniedSourceIsUnavailable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root bypasses ordinary source mode permissions")
	}
	path := softwareFixture(t, softwareStatus("good-package", "amd64", "1", "install ok installed"))
	if err := os.Chmod(path, 0000); err != nil {
		t.Fatal(err)
	}
	s, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, nil)
	if !errors.Is(err, os.ErrPermission) || s.State != "unavailable" || s.Reason != "permission_denied" || s.Packages == nil || len(s.Packages) != 0 {
		t.Fatalf("denied source misreported: %+v %v", s, err)
	}
}

func TestSoftwareInventoryDetectsSourceMutationAndPathReplacement(t *testing.T) {
	for _, change := range []string{"in-place same-size", "path replaced", "path removed", "mode changed", "parent replaced"} {
		t.Run(change, func(t *testing.T) {
			raw := softwareStatus("good-package", "amd64", "1", "install ok installed")
			path := softwareFixture(t, raw)
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			hook := func() {
				switch change {
				case "in-place same-size":
					err = os.WriteFile(path, []byte(strings.Replace(raw, "Version: 1", "Version: 2", 1)), 0600)
					if err == nil {
						err = os.Chtimes(path, before.ModTime(), before.ModTime())
					}
				case "path replaced":
					replacement := path + ".new"
					err = os.WriteFile(replacement, []byte(raw), 0600)
					if err == nil {
						err = os.Rename(replacement, path)
					}
				case "path removed":
					err = os.Remove(path)
				case "mode changed":
					err = os.Chmod(path, 0644)
				case "parent replaced":
					dir := filepath.Dir(path)
					err = os.Rename(dir, dir+".old")
					if err == nil {
						err = os.Mkdir(dir, 0700)
					}
					if err == nil {
						err = os.WriteFile(path, []byte(raw), 0600)
					}
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			s, err := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, hook)
			if err == nil || s.State != "partial" || s.Reason != "source_changed" || len(s.Packages) != 0 {
				t.Fatalf("mutated source published snapshot: %+v %v", s, err)
			}
		})
	}
}

func TestSoftwareInventoryCancellationAndDeadline(t *testing.T) {
	path := softwareFixture(t, softwareStatus("good-package", "amd64", "1", "install ok installed"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s, err := collectSoftwareInventoryPath(ctx, enabledSoftwareConfig(), path, nil)
	if !errors.Is(err, context.Canceled) || s.State != "unavailable" || s.Reason != "collection_canceled" {
		t.Fatalf("initial cancellation: %+v %v", s, err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	s, err = collectSoftwareInventoryPath(ctx, enabledSoftwareConfig(), path, cancel)
	if !errors.Is(err, context.Canceled) || s.State != "partial" || s.Reason != "collection_canceled" || len(s.Packages) != 0 {
		t.Fatalf("read/parse cancellation: %+v %v", s, err)
	}
	c := enabledSoftwareConfig()
	c.Timeout = Duration(100 * time.Millisecond)
	s, err = collectSoftwareInventoryPath(context.Background(), c, path, func() { time.Sleep(150 * time.Millisecond) })
	if !errors.Is(err, context.DeadlineExceeded) || s.State != "partial" || s.Reason != "collection_canceled" {
		t.Fatalf("deadline: %+v %v", s, err)
	}
}

func TestSoftwareInventoryConcurrentIndependentCollections(t *testing.T) {
	path := softwareFixture(t, softwareStatus("good-package", "amd64", "1:2.3-4", "install ok installed"))
	type result struct {
		s sentinelrecords.SoftwareSnapshot
		e error
	}
	results := make(chan result, 8)
	for i := 0; i < cap(results); i++ {
		go func() {
			s, e := collectSoftwareInventoryPath(context.Background(), enabledSoftwareConfig(), path, nil)
			results <- result{s, e}
		}()
	}
	var first sentinelrecords.SoftwareSnapshot
	for i := 0; i < cap(results); i++ {
		r := <-results
		if r.e != nil || r.s.State != "complete" {
			t.Fatal(r.e, r.s)
		}
		if i == 0 {
			first = r.s
		} else if !reflect.DeepEqual(first, r.s) {
			t.Fatal("concurrent collections changed identity")
		}
	}
}

func TestSoftwareInventoryActualHostComparison(t *testing.T) {
	if os.Getenv("ATLAS_SOFTWARE_HOST_COMPARE") != "1" {
		t.Skip("set ATLAS_SOFTWARE_HOST_COMPARE=1 for actual read-only dpkg-query comparison")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg := enabledSoftwareConfig()
	first, err := CollectSoftwareInventory(ctx, cfg)
	if err != nil || first.State != "complete" {
		t.Fatalf("actual status collection failed: state=%s reason=%s %v", first.State, first.Reason, err)
	}
	cmd := exec.CommandContext(ctx, "/usr/bin/dpkg-query", "-W", "-f=${Package}\t${Architecture}\t${Version}\t${Status}\n")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal("actual dpkg-query failed", err)
	}
	second, err := CollectSoftwareInventory(ctx, cfg)
	if err != nil || first.SourceGeneration != second.SourceGeneration {
		t.Fatal("host source changed during independent comparison", err)
	}
	want := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			t.Fatal("invalid dpkg-query comparison row")
		}
		if fields[3] == "install ok installed" {
			want[fields[0]+"\x00"+fields[1]] = fields[2]
		}
	}
	if len(first.Packages) != len(want) {
		t.Fatalf("actual installed package count differs: collected=%d query=%d", len(first.Packages), len(want))
	}
	for _, p := range first.Packages {
		if want[p.Name+"\x00"+p.Architecture] != p.Version {
			t.Fatal("actual package identity/version differs for", p.Name, p.Architecture)
		}
	}
	if err := sentinelrecords.ValidateSoftware(first); err != nil {
		t.Fatal("actual snapshot violated typed contract", err)
	}
	t.Log("actual installed packages=" + strconv.Itoa(len(first.Packages)) + " source_generation=" + first.SourceGeneration)
}
