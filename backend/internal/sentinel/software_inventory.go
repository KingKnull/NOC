package sentinel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

const (
	dpkgStatusPath          = "/var/lib/dpkg/status"
	dpkgInventorySourceID   = "dpkg-status"
	maxSoftwareSourceBytes  = 64 << 20
	maxSoftwareSourceLine   = 1 << 20
	maxSoftwarePackageCount = sentinelrecords.MaxPackages
	softwareEnvelopeReserve = 4 << 10
)

// SoftwareInventoryConfig authorizes installed-package metadata only. Paths,
// commands, credentials and package operations are not remotely configurable.
type SoftwareInventoryConfig struct {
	Enabled        bool     `yaml:"enabled" json:"enabled"`
	Manager        string   `yaml:"manager" json:"manager"`
	Interval       Duration `yaml:"interval" json:"interval"`
	Timeout        Duration `yaml:"timeout" json:"timeout"`
	MaxSourceBytes int      `yaml:"max_source_bytes" json:"max_source_bytes"`
	MaxPackages    int      `yaml:"max_packages" json:"max_packages"`
}

func DefaultSoftwareInventoryConfig() SoftwareInventoryConfig {
	return SoftwareInventoryConfig{Manager: "dpkg", Interval: Duration(time.Hour), Timeout: Duration(10 * time.Second), MaxSourceBytes: maxSoftwareSourceBytes, MaxPackages: 8192}
}

func (c SoftwareInventoryConfig) Validate() error {
	if c.Manager != "dpkg" || !validSchedule(c.Interval, c.Timeout) || c.MaxSourceBytes < 4096 || c.MaxSourceBytes > maxSoftwareSourceBytes || c.MaxPackages < 1 || c.MaxPackages > maxSoftwarePackageCount {
		return errors.New("sentinel_software_inventory_configuration_invalid")
	}
	return nil
}

// CollectSoftwareInventory returns source metadata, not an asset import, a
// package operation or a central receipt. Only complete snapshots can support
// absence comparison. Every error returns an explicitly incomplete state.
func CollectSoftwareInventory(ctx context.Context, cfg SoftwareInventoryConfig) (sentinelrecords.SoftwareSnapshot, error) {
	return collectSoftwareInventoryPath(ctx, cfg, dpkgStatusPath, nil)
}

// afterRead is an instance-local test seam for filesystem races. Production
// callers cannot change the fixed source or mutate shared collection hooks.
func collectSoftwareInventoryPath(ctx context.Context, cfg SoftwareInventoryConfig, path string, afterRead func()) (sentinelrecords.SoftwareSnapshot, error) {
	out := sentinelrecords.SoftwareSnapshot{Manager: cfg.Manager, SourceID: dpkgInventorySourceID, State: "unavailable", Packages: []sentinelrecords.Package{}}
	fail := func(state, reason string, err error) (sentinelrecords.SoftwareSnapshot, error) {
		out.State, out.Reason = state, reason
		return out, err
	}
	if err := cfg.Validate(); err != nil {
		return fail("unavailable", "invalid_configuration", err)
	}
	if !cfg.Enabled {
		return fail("unavailable", "disabled", nil)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.Timeout))
	defer cancel()
	if err := ctx.Err(); err != nil {
		return fail("unavailable", "collection_canceled", err)
	}
	f, err := openPath(path, syscall.O_RDONLY, 0)
	if err != nil {
		return fail("unavailable", softwareReadReason(err), err)
	}
	defer f.Close()
	before, err := f.Stat()
	if err != nil {
		return fail("unavailable", "source_unreadable", err)
	}
	if !before.Mode().IsRegular() || before.Mode().Perm()&0022 != 0 {
		return fail("unavailable", "source_unsafe", errors.New("sentinel_software_source_unsafe"))
	}
	if before.Size() < 1 {
		return fail("unavailable", "source_empty", errors.New("sentinel_software_source_empty"))
	}
	if before.Size() > int64(cfg.MaxSourceBytes) {
		return fail("unavailable", "source_byte_limit", errors.New("sentinel_software_source_byte_limit"))
	}
	if _, ok := before.Sys().(*syscall.Stat_t); !ok {
		return fail("unavailable", "source_identity_unavailable", errors.New("sentinel_software_source_identity_unavailable"))
	}
	raw, err := readSoftwareSource(ctx, f, cfg.MaxSourceBytes)
	if err != nil {
		return fail("partial", softwareReadReason(err), err)
	}
	if afterRead != nil {
		afterRead()
	}
	// Compare the open descriptor and a fresh no-follow resolution of the path.
	// Stat on the original descriptor alone misses dpkg's atomic replacement.
	if err = softwareSourceUnchanged(path, f, before, len(raw)); err != nil {
		return fail("partial", "source_changed", err)
	}
	// Attributes alone are not sufficient. An in-place rewrite that keeps the
	// size and restores mtime is invisible wherever st_ctime granularity is
	// coarser than the interval between the write and the mutation -- measured
	// at 4ms on one filesystem, where 40 of 40 such pairs landed in the same
	// ctime tick and every identity field stayed byte-identical. Re-read the
	// source on a fresh descriptor and compare it to what was actually parsed,
	// so a torn or silently rewritten file can never be published as complete.
	if err = softwareSourceContentUnchanged(ctx, path, before, raw); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return fail("partial", "collection_canceled", err)
		}
		return fail("partial", "source_changed", err)
	}
	out.SourceGeneration, err = softwareSourceGeneration(ctx, before, raw)
	if err != nil {
		return fail("partial", "collection_canceled", err)
	}
	out.Packages, err = parseDPKGStatus(ctx, raw, cfg.MaxPackages)
	// Recheck after parsing as well. Do not publish a complete snapshot while
	// the path/database has changed during the bounded collection interval.
	if changed := softwareSourceUnchanged(path, f, before, len(raw)); changed != nil {
		out.Packages = []sentinelrecords.Package{}
		return fail("partial", "source_changed", changed)
	}
	if err != nil {
		reason := "malformed_source"
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			reason = "collection_canceled"
		case errors.Is(err, errSoftwarePackageLimit):
			reason = "package_limit"
		case errors.Is(err, errSoftwareSnapshotLimit):
			reason = "snapshot_byte_limit"
		case errors.Is(err, errSoftwareTruncated):
			reason = "source_truncated"
		}
		return fail("partial", reason, err)
	}
	if err = ctx.Err(); err != nil {
		return fail("partial", "collection_canceled", err)
	}
	out.State, out.Reason = "complete", ""
	return out, nil
}

func softwareReadReason(err error) string {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "collection_canceled"
	case errors.Is(err, errSoftwareByteLimit):
		return "source_byte_limit"
	case errors.Is(err, os.ErrPermission):
		return "permission_denied"
	case errors.Is(err, os.ErrNotExist):
		return "source_missing"
	case errors.Is(err, syscall.ELOOP), errors.Is(err, syscall.ENOTDIR), errors.Is(err, ErrQueueIntegrity):
		return "source_unsafe"
	default:
		return "source_unreadable"
	}
}

var (
	errSoftwareByteLimit     = errors.New("sentinel_software_source_byte_limit")
	errSoftwarePackageLimit  = errors.New("sentinel_software_package_limit")
	errSoftwareSnapshotLimit = errors.New("sentinel_software_snapshot_byte_limit")
	errSoftwareTruncated     = errors.New("sentinel_software_source_truncated")
	errSoftwareMalformed     = errors.New("sentinel_software_source_malformed")
	softwarePackageName      = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]{1,127}$`)
	softwareArchitecture     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

func readSoftwareSource(ctx context.Context, f *os.File, limit int) ([]byte, error) {
	return readSoftwareSourceFrom(ctx, f, limit)
}

// readSoftwareSourceFrom is the single bounded reader shared by the collection
// pass and the verification re-read, so both enforce the same limit and
// cancellation contract.
func readSoftwareSourceFrom(ctx context.Context, r io.Reader, limit int) ([]byte, error) {
	var out bytes.Buffer
	chunk := make([]byte, 32<<10)
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, err := r.Read(chunk)
		if n > 0 {
			if out.Len()+n > limit {
				return nil, errSoftwareByteLimit
			}
			out.Write(chunk[:n])
		}
		if err == io.EOF {
			return out.Bytes(), ctx.Err()
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrNoProgress
		}
	}
}

func softwareSameIdentity(a, b os.FileInfo) bool {
	x, xok := a.Sys().(*syscall.Stat_t)
	y, yok := b.Sys().(*syscall.Stat_t)
	return xok && yok && a.Mode().IsRegular() && b.Mode().IsRegular() && x.Dev == y.Dev && x.Ino == y.Ino && x.Size == y.Size && x.Mode == y.Mode && x.Uid == y.Uid && x.Gid == y.Gid && x.Mtim == y.Mtim && x.Ctim == y.Ctim
}

func softwareSourceUnchanged(path string, f *os.File, before os.FileInfo, bytesRead int) error {
	after, err := f.Stat()
	if err != nil || int64(bytesRead) != before.Size() || !softwareSameIdentity(before, after) {
		return errors.New("sentinel_software_source_changed")
	}
	current, err := openPath(path, syscall.O_RDONLY, 0)
	if err != nil {
		return errors.New("sentinel_software_source_changed")
	}
	defer current.Close()
	info, err := current.Stat()
	if err != nil || !softwareSameIdentity(before, info) {
		return errors.New("sentinel_software_source_changed")
	}
	return nil
}

// softwareSourceContentUnchanged re-reads the source on a fresh no-follow
// descriptor and requires the bytes to match exactly what was parsed. Identity
// attributes cannot prove this: ctime resolution is coarser than a
// write-then-restore-mtime pair on common filesystems, and the size is
// unchanged by construction in the case that matters.
func softwareSourceContentUnchanged(ctx context.Context, path string, before os.FileInfo, raw []byte) error {
	changed := errors.New("sentinel_software_source_changed")
	current, err := openPath(path, syscall.O_RDONLY, 0)
	if err != nil {
		return changed
	}
	defer current.Close()
	info, err := current.Stat()
	if err != nil || !softwareSameIdentity(before, info) {
		return changed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	again, err := readSoftwareSourceFrom(ctx, current, len(raw)+1)
	if err != nil {
		// A canceled or expired collection is reported as such by the caller.
		// Anything else -- including the source growing past the length that was
		// parsed -- means the bytes we hold no longer describe the file.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return changed
	}
	if !bytes.Equal(again, raw) {
		return changed
	}
	return nil
}

func softwareSourceGeneration(ctx context.Context, info os.FileInfo, raw []byte) (string, error) {
	stat := info.Sys().(*syscall.Stat_t)
	h := sha256.New()
	fmt.Fprintf(h, "aether/sentinel-software/dpkg/v1\n%d\n%d\n%d\n%d:%d\n%d:%d\n", stat.Dev, stat.Ino, stat.Size, stat.Mtim.Sec, stat.Mtim.Nsec, stat.Ctim.Sec, stat.Ctim.Nsec)
	for len(raw) > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n := min(len(raw), 32<<10)
		h.Write(raw[:n])
		raw = raw[n:]
	}
	return hex.EncodeToString(h.Sum(nil)), ctx.Err()
}

func validSoftwareVersion(v string) bool {
	if len(v) < 1 || len(v) > 256 {
		return false
	}
	for _, c := range v {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".+:~-", c)) {
			return false
		}
	}
	upstream := v
	if epoch, rest, ok := strings.Cut(v, ":"); ok {
		if !allDigits(epoch) || rest == "" {
			return false
		}
		upstream = rest
	}
	return upstream[0] >= '0' && upstream[0] <= '9'
}

// dpkg writes blank-line-terminated status paragraphs. Require that terminator
// before claiming complete coverage; an interrupted final paragraph is partial.
// Ignored fields may fold, but identity/status/version fields cannot fold or
// repeat (including case variants). Their exact values are never float parsed.
func parseDPKGStatus(ctx context.Context, raw []byte, limit int) ([]sentinelrecords.Package, error) {
	packages := []sentinelrecords.Package{}
	seen := map[string]bool{}
	fields := map[string]string{}
	last := ""
	records, encodedBytes := 0, 2
	finish := func() error {
		if len(fields) == 0 && last == "" {
			return nil
		}
		name, status := fields["package"], fields["status"]
		if !softwarePackageName.MatchString(name) || !validDPKGStatus(status) {
			return errSoftwareMalformed
		}
		records++
		if status == "install ok installed" {
			arch, version := fields["architecture"], fields["version"]
			if !softwareArchitecture.MatchString(arch) || !validSoftwareVersion(version) {
				return errSoftwareMalformed
			}
			key := name + "\x00" + arch
			if seen[key] {
				return errSoftwareMalformed
			}
			if len(packages) >= limit {
				return errSoftwarePackageLimit
			}
			p := sentinelrecords.Package{Manager: "dpkg", Name: name, Architecture: arch, Version: version, Status: "installed"}
			encoded, err := json.Marshal(p)
			if err != nil || encodedBytes+len(encoded)+1 > sentinelrecords.MaxBytes-softwareEnvelopeReserve {
				return errSoftwareSnapshotLimit
			}
			encodedBytes += len(encoded) + 1
			seen[key] = true
			packages = append(packages, p)
		}
		fields = map[string]string{}
		last = ""
		return nil
	}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), maxSoftwareSourceLine)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return packages, err
		}
		line := scanner.Text()
		if strings.IndexFunc(line, func(r rune) bool { return r == 0 || r == '\r' || r < 32 && r != '\t' }) >= 0 {
			return packages, errSoftwareMalformed
		}
		if line == "" {
			if err := finish(); err != nil {
				return packages, err
			}
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if last == "" || softwareCriticalField(last) {
				return packages, errSoftwareMalformed
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || !validDPKGFieldName(key) {
			return packages, errSoftwareMalformed
		}
		key, value = strings.ToLower(key), strings.TrimSpace(value)
		if softwareCriticalField(key) {
			if _, duplicate := fields[key]; duplicate || value == "" {
				return packages, errSoftwareMalformed
			}
			fields[key] = value
		}
		last = key
	}
	if err := scanner.Err(); err != nil {
		return packages, errSoftwareMalformed
	}
	if len(fields) != 0 || last != "" || len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return packages, errSoftwareTruncated
	}
	if records == 0 {
		return packages, errSoftwareMalformed
	}
	sort.Slice(packages, func(i, j int) bool {
		if packages[i].Name != packages[j].Name {
			return packages[i].Name < packages[j].Name
		}
		return packages[i].Architecture < packages[j].Architecture
	})
	return packages, ctx.Err()
}

func softwareCriticalField(key string) bool {
	return key == "package" || key == "status" || key == "architecture" || key == "version"
}

func validDPKGFieldName(key string) bool {
	if len(key) < 1 || len(key) > 128 {
		return false
	}
	for _, c := range key {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func validDPKGStatus(status string) bool {
	parts := strings.Split(status, " ")
	if len(parts) != 3 {
		return false
	}
	return containsExact([]string{"unknown", "install", "hold", "deinstall", "purge"}, parts[0]) && containsExact([]string{"ok", "reinstreq"}, parts[1]) && containsExact([]string{"not-installed", "config-files", "half-installed", "unpacked", "half-configured", "triggers-awaited", "triggers-pending", "installed"}, parts[2])
}
