package sentinel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"syscall"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

const fimOPath = 0x200000 // Linux O_PATH: pin metadata without opening devices.

type FileIntegrityFile struct {
	ID   string `yaml:"id" json:"id"`
	Path string `yaml:"path" json:"path"`
}

type FileIntegrityConfig struct {
	Enabled       bool                `yaml:"enabled" json:"enabled"`
	HashAlgorithm string              `yaml:"hash_algorithm" json:"hash_algorithm"`
	Interval      Duration            `yaml:"interval" json:"interval"`
	Timeout       Duration            `yaml:"timeout" json:"timeout"`
	MaxFileBytes  int64               `yaml:"max_file_bytes" json:"max_file_bytes"`
	MaxTotalBytes int64               `yaml:"max_total_bytes" json:"max_total_bytes"`
	Files         []FileIntegrityFile `yaml:"files" json:"files"`
}

func DefaultFileIntegrityConfig() FileIntegrityConfig {
	return FileIntegrityConfig{HashAlgorithm: "sha256", Interval: Duration(time.Hour), Timeout: Duration(10 * time.Second), MaxFileBytes: 16 << 20, MaxTotalBytes: 64 << 20, Files: []FileIntegrityFile{}}
}

func (c FileIntegrityConfig) Validate() error {
	if c.HashAlgorithm != "sha256" || !validSchedule(c.Interval, c.Timeout) || c.MaxFileBytes < 1 || c.MaxFileBytes > 64<<20 || c.MaxTotalBytes < 1 || c.MaxTotalBytes > 256<<20 || len(c.Files) > sentinelrecords.MaxFileIntegrityFiles || c.Enabled && len(c.Files) == 0 {
		return errors.New("sentinel_file_integrity_configuration_invalid")
	}
	ids, paths := map[string]bool{}, map[string]bool{}
	for _, file := range c.Files {
		if !sentinelrecords.ValidFileIntegrityID(file.ID) || !sentinelrecords.ValidFileIntegrityPath(file.Path) || ids[file.ID] || paths[file.Path] {
			return errors.New("sentinel_file_integrity_scope_invalid")
		}
		ids[file.ID], paths[file.Path] = true, true
	}
	return nil
}

func (c FileIntegrityConfig) ScopeSHA256() string {
	files := append([]FileIntegrityFile{}, c.Files...)
	sort.Slice(files, func(i, j int) bool {
		if files[i].ID != files[j].ID {
			return files[i].ID < files[j].ID
		}
		return files[i].Path < files[j].Path
	})
	raw, _ := json.Marshal(struct {
		HashAlgorithm string              `json:"hash_algorithm"`
		MaxFileBytes  int64               `json:"max_file_bytes"`
		MaxTotalBytes int64               `json:"max_total_bytes"`
		Files         []FileIntegrityFile `json:"files"`
	}{c.HashAlgorithm, c.MaxFileBytes, c.MaxTotalBytes, files})
	return sentinelrecords.Hash(append([]byte("noc/sentinel-file-integrity-policy/v1\n"), raw...))
}

// ValidateFileIntegrityScope combines managed intent with endpoint-owned exact
// file authority. Capture cannot include private identity or any queue storage.
func ValidateFileIntegrityScope(managed, local Config) error {
	if managed.FileIntegrity == nil || !managed.FileIntegrity.Enabled {
		return nil
	}
	if err := managed.FileIntegrity.Validate(); err != nil {
		return err
	}
	if err := local.Validate(); err != nil {
		return err
	}
	if local.ControlPlane == nil || local.Queue == nil || local.RecordsQueue == nil {
		return errors.New("sentinel_file_integrity_local_records_required")
	}
	allowed := map[string]bool{}
	for _, path := range local.FileIntegrityPaths {
		allowed[path] = true
	}
	storage := []string{local.ControlPlane.IdentityDirectory, local.Queue.Directory, local.RecordsQueue.Directory}
	if local.LogQueue != nil {
		storage = append(storage, local.LogQueue.Directory)
	}
	for _, file := range managed.FileIntegrity.Files {
		if !allowed[file.Path] {
			return errors.New("sentinel_file_integrity_local_path_forbidden")
		}
		for _, directory := range storage {
			if pathsOverlap(file.Path, directory) {
				return errors.New("sentinel_file_integrity_private_storage_forbidden")
			}
		}
	}
	return nil
}

type fimHooks struct {
	afterPin           func(FileIntegrityFile)
	afterRead          func(FileIntegrityFile)
	beforeMissingCheck func(FileIntegrityFile)
}

func CollectFileIntegrity(ctx context.Context, cfg FileIntegrityConfig) (sentinelrecords.FileIntegritySnapshot, error) {
	return collectFileIntegrity(ctx, cfg, fimHooks{})
}

func collectFileIntegrity(ctx context.Context, cfg FileIntegrityConfig, hooks fimHooks) (sentinelrecords.FileIntegritySnapshot, error) {
	out := sentinelrecords.FileIntegritySnapshot{HashAlgorithm: cfg.HashAlgorithm, PolicySHA256: cfg.ScopeSHA256(), State: "unavailable", Files: []sentinelrecords.FIMEntry{}}
	if err := cfg.Validate(); err != nil {
		out.Reason = "invalid_configuration"
		return out, err
	}
	if !cfg.Enabled {
		out.Reason = "disabled"
		return out, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(cfg.Timeout))
	defer cancel()
	files := append([]FileIntegrityFile{}, cfg.Files...)
	sort.Slice(files, func(i, j int) bool { return files[i].ID < files[j].ID })
	remaining, usable := cfg.MaxTotalBytes, 0
	var failures []error
	for _, file := range files {
		entry, err := collectFIMFile(ctx, file, cfg.MaxFileBytes, &remaining, hooks)
		out.Files = append(out.Files, entry)
		if entry.State == "present" || entry.State == "missing" {
			usable++
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	if usable == len(files) {
		out.State = "complete"
		out.SourceGeneration = sentinelrecords.FileIntegrityGeneration(out)
	} else if usable > 0 {
		out.State, out.Reason = "partial", "sources_partial"
	} else {
		out.State, out.Reason = "unavailable", "sources_unavailable"
	}
	if err := sentinelrecords.ValidateFileIntegrity(out); err != nil {
		return out, errors.Join(err, errors.Join(failures...))
	}
	return out, errors.Join(failures...)
}

func fimFailure(file FileIntegrityFile, state, reason string) sentinelrecords.FIMEntry {
	return sentinelrecords.FIMEntry{ID: file.ID, Path: file.Path, State: state, Reason: reason}
}

func fimOpenParent(path string) (*os.File, error) {
	if path != "/" {
		return openPath(path, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	}
	fd, err := syscall.Open("/", syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "/"), nil
}

func fimPin(parent *os.File, name string) (*os.File, error) {
	fd, err := syscall.Openat(int(parent.Fd()), name, fimOPath|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func fimStatSame(a, b os.FileInfo) bool {
	x, xok := a.Sys().(*syscall.Stat_t)
	y, yok := b.Sys().(*syscall.Stat_t)
	return xok && yok && x.Dev == y.Dev && x.Ino == y.Ino && x.Mode == y.Mode && x.Uid == y.Uid && x.Gid == y.Gid && x.Nlink == y.Nlink && x.Size == y.Size && x.Mtim == y.Mtim && x.Ctim == y.Ctim
}

func fimParentStable(path string, parent *os.File, before os.FileInfo) error {
	after, err := parent.Stat()
	if err != nil || !fimStatSame(before, after) {
		return errors.New("sentinel_file_integrity_parent_changed")
	}
	fresh, err := fimOpenParent(path)
	if err != nil {
		return errors.New("sentinel_file_integrity_parent_changed")
	}
	defer fresh.Close()
	current, err := fresh.Stat()
	if err != nil || !fimStatSame(before, current) {
		return errors.New("sentinel_file_integrity_parent_changed")
	}
	return nil
}

func fimSetParent(entry *sentinelrecords.FIMEntry, info os.FileInfo) {
	stat := info.Sys().(*syscall.Stat_t)
	entry.ParentDevice = strconv.FormatUint(uint64(stat.Dev), 10)
	entry.ParentInode = strconv.FormatUint(stat.Ino, 10)
}

// Reopen an already pinned regular inode through this process's verified
// procfs fd directory. The only followed magic link is our live descriptor;
// a source-path replacement cannot cause a device or FIFO to be opened.
func fimReadDescriptor(pinned *os.File) (*os.File, error) {
	proc, err := openPath("/proc/"+strconv.Itoa(os.Getpid())+"/fd", syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	defer proc.Close()
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(int(proc.Fd()), &fs); err != nil || uint64(fs.Type) != 0x9fa0 {
		return nil, errors.New("sentinel_file_integrity_procfs_unavailable")
	}
	fd, err := syscall.Openat(int(proc.Fd()), strconv.FormatUint(uint64(pinned.Fd()), 10), syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "pinned-file"), nil
}

func fimReadHash(ctx context.Context, f *os.File, size int64, remaining *int64) (string, error) {
	return fimReadHashFrom(ctx, f, size, remaining)
}

// fimReadHashFrom is the one hashing loop behind both the collection read and
// the verification re-read. remaining may be nil for a verification pass that
// must not consume the caller's byte budget a second time.
func fimReadHashFrom(ctx context.Context, r io.Reader, size int64, remaining *int64) (string, error) {
	h := sha256.New()
	chunk := make([]byte, 32<<10)
	left := size
	for left > 0 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := r.Read(chunk[:min(int64(len(chunk)), left)])
		if n > 0 {
			if remaining != nil {
				*remaining -= int64(n)
			}
			left -= int64(n)
			h.Write(chunk[:n])
		}
		if err != nil {
			if err == io.EOF && left == 0 {
				break
			}
			return "", err
		}
		if n == 0 {
			return "", io.ErrNoProgress
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func collectFIMFile(ctx context.Context, file FileIntegrityFile, maxBytes int64, remaining *int64, hooks fimHooks) (sentinelrecords.FIMEntry, error) {
	entry := fimFailure(file, "unreadable", "source_unreadable")
	if err := ctx.Err(); err != nil {
		entry.Reason = "collection_canceled"
		return entry, err
	}
	parentPath := filepath.Dir(file.Path)
	parent, err := fimOpenParent(parentPath)
	if err != nil {
		entry.Reason = "ancestor_unreadable"
		if errors.Is(err, os.ErrNotExist) {
			entry.Reason = "ancestor_missing"
		}
		return entry, err
	}
	defer parent.Close()
	beforeParent, err := parent.Stat()
	if err != nil || !beforeParent.IsDir() {
		return entry, errors.New("sentinel_file_integrity_parent_unreadable")
	}
	if _, ok := beforeParent.Sys().(*syscall.Stat_t); !ok {
		return entry, errors.New("sentinel_file_integrity_parent_identity_unavailable")
	}
	var fs syscall.Statfs_t
	if err := syscall.Fstatfs(int(parent.Fd()), &fs); err != nil {
		return entry, err
	}
	knownFS := false
	for _, kind := range filesystemTypes {
		knownFS = knownFS || uint64(fs.Type) == kind
	}
	if !knownFS {
		entry.Reason = "ancestor_filesystem_unsupported"
		return entry, errors.New("sentinel_file_integrity_filesystem_unsupported")
	}
	finishFailure := func(state, reason string, err error) (sentinelrecords.FIMEntry, error) {
		e := fimFailure(file, state, reason)
		if changed := fimParentStable(parentPath, parent, beforeParent); changed != nil {
			return fimFailure(file, "unstable", "parent_changed"), errors.Join(err, changed)
		}
		fimSetParent(&e, beforeParent)
		return e, err
	}
	name := filepath.Base(file.Path)
	pinned, err := fimPin(parent, name)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return finishFailure("unreadable", "file_unreadable", err)
		}
		if hooks.beforeMissingCheck != nil {
			hooks.beforeMissingCheck(file)
		}
		if err := ctx.Err(); err != nil {
			return finishFailure("unreadable", "collection_canceled", err)
		}
		if err := fimParentStable(parentPath, parent, beforeParent); err != nil {
			return fimFailure(file, "unstable", "parent_changed"), err
		}
		fresh, again := fimPin(parent, name)
		if again == nil {
			fresh.Close()
			return finishFailure("unstable", "file_reappeared", errors.New("sentinel_file_integrity_file_reappeared"))
		}
		if !errors.Is(again, os.ErrNotExist) {
			return finishFailure("unreadable", "file_unreadable", again)
		}
		if err := fimParentStable(parentPath, parent, beforeParent); err != nil {
			return fimFailure(file, "unstable", "parent_changed"), err
		}
		if err := ctx.Err(); err != nil {
			return finishFailure("unreadable", "collection_canceled", err)
		}
		entry.State, entry.Reason = "missing", ""
		fimSetParent(&entry, beforeParent)
		return entry, nil
	}
	defer pinned.Close()
	before, err := pinned.Stat()
	if err != nil {
		return finishFailure("unreadable", "file_unreadable", err)
	}
	if !before.Mode().IsRegular() {
		return finishFailure("unsupported", "file_type_unsupported", errors.New("sentinel_file_integrity_file_type_unsupported"))
	}
	if before.Size() < 0 || before.Size() > maxBytes {
		return finishFailure("unreadable", "file_byte_limit", errors.New("sentinel_file_integrity_file_byte_limit"))
	}
	if before.Size() > *remaining {
		return finishFailure("unreadable", "total_byte_limit", errors.New("sentinel_file_integrity_total_byte_limit"))
	}
	if hooks.afterPin != nil {
		hooks.afterPin(file)
	}
	reader, err := fimReadDescriptor(pinned)
	if err != nil {
		reason := "file_unreadable"
		if errors.Is(err, os.ErrPermission) {
			reason = "permission_denied"
		}
		return finishFailure("unreadable", reason, err)
	}
	defer reader.Close()
	opened, err := reader.Stat()
	if err != nil || !opened.Mode().IsRegular() || !fimStatSame(before, opened) {
		return finishFailure("unstable", "file_changed", errors.New("sentinel_file_integrity_file_changed"))
	}
	digest, err := fimReadHash(ctx, reader, before.Size(), remaining)
	if err != nil {
		state, reason := "unreadable", "file_unreadable"
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			reason = "collection_canceled"
		} else if errors.Is(err, io.EOF) || errors.Is(err, io.ErrNoProgress) {
			state, reason = "unstable", "file_changed"
		}
		return finishFailure(state, reason, err)
	}
	if hooks.afterRead != nil {
		hooks.afterRead(file)
	}
	if err := ctx.Err(); err != nil {
		return finishFailure("unreadable", "collection_canceled", err)
	}
	after, err := reader.Stat()
	if err != nil || !fimStatSame(before, after) {
		return finishFailure("unstable", "file_changed", errors.New("sentinel_file_integrity_file_changed"))
	}
	if err := fimParentStable(parentPath, parent, beforeParent); err != nil {
		return fimFailure(file, "unstable", "parent_changed"), err
	}
	fresh, err := fimPin(parent, name)
	if err != nil {
		return finishFailure("unstable", "file_changed", err)
	}
	defer fresh.Close()
	current, err := fresh.Stat()
	if err != nil || !fimStatSame(before, current) {
		return finishFailure("unstable", "file_changed", errors.New("sentinel_file_integrity_file_changed"))
	}
	if err := fimParentStable(parentPath, parent, beforeParent); err != nil {
		return fimFailure(file, "unstable", "parent_changed"), err
	}
	// Attribute equality cannot prove the bytes are unchanged: an in-place
	// rewrite that keeps the size and restores mtime leaves every identity field
	// byte-identical wherever st_ctime granularity is coarser than the interval
	// between the write and the mutation (measured at 4ms on one filesystem, 40
	// of 40 such pairs in the same tick). Re-hash the pinned descriptor and
	// require it to equal the digest that will be published, so an observable
	// mutation can never be reported as a stable present file.
	// `fresh` is pinned with O_PATH, which carries metadata but cannot be read,
	// so a second readable descriptor is taken from it the same way the
	// collection read does.
	recheck, recheckErr := fimReadDescriptor(fresh)
	if recheckErr != nil {
		return finishFailure("unstable", "file_changed", errors.New("sentinel_file_integrity_file_changed"))
	}
	verify, verifyErr := fimReadHashFrom(ctx, recheck, before.Size(), nil)
	recheck.Close()
	if verifyErr != nil || verify != digest {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return finishFailure("unreadable", "collection_canceled", ctxErr)
		}
		return finishFailure("unstable", "file_changed", errors.New("sentinel_file_integrity_file_changed"))
	}
	stat := before.Sys().(*syscall.Stat_t)
	modified := time.Unix(stat.Mtim.Sec, stat.Mtim.Nsec).UTC()
	changed := time.Unix(stat.Ctim.Sec, stat.Ctim.Nsec).UTC()
	if modified.Year() < 1 || modified.Year() > 9999 || changed.Year() < 1 || changed.Year() > 9999 {
		return finishFailure("unsupported", "timestamp_unsupported", errors.New("sentinel_file_integrity_timestamp_unsupported"))
	}
	entry.State, entry.Reason = "present", ""
	fimSetParent(&entry, beforeParent)
	entry.Device, entry.Inode = strconv.FormatUint(uint64(stat.Dev), 10), strconv.FormatUint(stat.Ino, 10)
	entry.Size = strconv.FormatInt(stat.Size, 10)
	entry.UID, entry.GID = strconv.FormatUint(uint64(stat.Uid), 10), strconv.FormatUint(uint64(stat.Gid), 10)
	entry.LinkCount, entry.Mode = strconv.FormatUint(uint64(stat.Nlink), 10), fmt.Sprintf("%04o", stat.Mode&07777)
	entry.ModifiedAt, entry.ChangedAt = modified.Format(time.RFC3339Nano), changed.Format(time.RFC3339Nano)
	entry.SHA256 = digest
	if err := ctx.Err(); err != nil {
		return finishFailure("unreadable", "collection_canceled", err)
	}
	return entry, nil
}
