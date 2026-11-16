package recovery

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"

	"noc.local/platform/internal/evidence"
)

const MaxPhysicalEntries = 20000

var physicalMember = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,240}$`)

type PhysicalFileEntry struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`
}

// Paths are rooted at the virtual base-backup/wal-complete archive namespaces.
// Empty directories are part of the census; links and special files are absent.
type PhysicalFileInventory struct {
	SchemaVersion int                 `json:"schema_version"`
	Kind          string              `json:"kind"`
	Entries       []PhysicalFileEntry `json:"entries"`
	DataBytes     int64               `json:"data_bytes"`
}

func physicalMemberPath(name string) bool {
	return physicalMember.MatchString(name) && path.Clean(name) == name && !strings.HasPrefix(name, "/") && name != "." && name != ".." && !strings.HasPrefix(name, "../") && !strings.Contains(name, "/../")
}

func (s PhysicalFileInventory) Validate() error {
	archive := s.Kind == "noc.physical-archive-inventory"
	if s.SchemaVersion != 1 || (!archive && s.Kind != "noc.physical-base-inventory") || len(s.Entries) < 5 || len(s.Entries) > MaxPhysicalEntries || s.DataBytes < 1 || s.DataBytes > MaxArchiveBytes {
		return fmt.Errorf("bounded complete physical file inventory required")
	}
	seen := map[string]string{}
	var total int64
	previous := ""
	for _, e := range s.Entries {
		if !physicalMemberPath(e.Path) || e.Path <= previous || (e.Path != "base-backup" && !strings.HasPrefix(e.Path, "base-backup/") && (!archive || (e.Path != "wal-complete" && !strings.HasPrefix(e.Path, "wal-complete/")))) {
			return fmt.Errorf("physical inventory path/order/scope differs")
		}
		if strings.Contains(e.Path, "/") && seen[path.Dir(e.Path)] != "directory" {
			return fmt.Errorf("complete physical parent directory census required")
		}
		if e.Kind == "directory" {
			if e.Bytes != 0 || e.SHA256 != "" {
				return fmt.Errorf("invalid physical directory entry")
			}
		} else if e.Kind == "file" {
			if e.Bytes < 0 || e.Bytes > MaxArchiveBytes-total || !digest.MatchString(e.SHA256) {
				return fmt.Errorf("invalid bounded physical file entry")
			}
			total += e.Bytes
		} else {
			return fmt.Errorf("physical links/special files are unsupported")
		}
		seen[e.Path] = e.Kind
		previous = e.Path
	}
	if total != s.DataBytes || seen["base-backup"] != "directory" || (archive && seen["wal-complete"] != "directory") {
		return fmt.Errorf("physical inventory total/root differs")
	}
	for _, name := range []string{"PG_VERSION", "backup_label", "backup_manifest", "global/pg_control"} {
		if seen["base-backup/"+name] != "file" {
			return fmt.Errorf("complete PostgreSQL physical base required")
		}
	}
	raw, err := evidence.Canonical(s)
	if err != nil || len(raw) > int(MaxPhysicalInventoryBytes) {
		return fmt.Errorf("physical inventory metadata bound exceeded")
	}
	return nil
}

func physicalDirectory(path string) (*os.File, error) {
	if !physicalPath(path) {
		return nil, fmt.Errorf("canonical private physical directory required")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, fmt.Errorf("physical directory aliases are refused")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("private physical directory unavailable")
	}
	info, err := f.Stat()
	if err == nil {
		err = physicalPrivateInfo(info, true)
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

func physicalHashFile(ctx context.Context, f *os.File, limit int64) (string, int64, error) {
	h := sha256.New()
	buf := make([]byte, 64<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		n, err := f.Read(buf)
		if int64(n) > limit-total {
			return "", 0, fmt.Errorf("physical file byte bound exceeded")
		}
		if n > 0 {
			h.Write(buf[:n])
			total += int64(n)
		}
		if err == io.EOF {
			return hex.EncodeToString(h.Sum(nil)), total, nil
		}
		if err != nil {
			return "", 0, err
		}
	}
}

func physicalTreeInventory(ctx context.Context, directory, prefix string) ([]PhysicalFileEntry, error) {
	if prefix != "base-backup" && prefix != "wal-complete" {
		return nil, fmt.Errorf("physical tree namespace required")
	}
	root, err := physicalDirectory(directory)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries := []PhysicalFileEntry{{Path: prefix, Kind: "directory"}}
	var bytes int64
	var walk func(*os.File, string, int) error
	walk = func(dir *os.File, relative string, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 16 {
			return fmt.Errorf("physical directory depth bound exceeded")
		}
		before, err := dir.Stat()
		if err != nil {
			return err
		}
		var names []string
		for {
			batch, readErr := dir.ReadDir(128)
			for _, e := range batch {
				names = append(names, e.Name())
			}
			if len(names)+len(entries) > MaxPhysicalEntries {
				return fmt.Errorf("physical directory entry bound exceeded")
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				return readErr
			}
		}
		sort.Strings(names)
		for _, name := range names {
			member := relative + "/" + name
			if !physicalMemberPath(member) {
				return fmt.Errorf("unsupported physical member name")
			}
			fd, err := syscall.Openat(int(dir.Fd()), name, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
			if err != nil {
				return fmt.Errorf("physical tree member is unavailable or aliased")
			}
			f := os.NewFile(uintptr(fd), member)
			check := func() error {
				info, err := f.Stat()
				if err != nil {
					return err
				}
				if err = physicalPrivateInfo(info, info.IsDir()); err != nil {
					return err
				}
				if len(entries) >= MaxPhysicalEntries {
					return fmt.Errorf("physical tree entry bound exceeded")
				}
				if info.IsDir() {
					entries = append(entries, PhysicalFileEntry{Path: member, Kind: "directory"})
					return walk(f, member, depth+1)
				}
				st, ok := info.Sys().(*syscall.Stat_t)
				if !ok || st.Nlink != 1 {
					return fmt.Errorf("physical hard-linked files are unsupported")
				}
				if info.Size() < 0 || info.Size() > MaxArchiveBytes-bytes {
					return fmt.Errorf("physical tree byte bound exceeded")
				}
				h, size, err := physicalHashFile(ctx, f, info.Size())
				if err != nil {
					return err
				}
				after, err := f.Stat()
				if err != nil || size != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
					return fmt.Errorf("physical file changed during census")
				}
				bytes += size
				entries = append(entries, PhysicalFileEntry{member, "file", size, h})
				return nil
			}()
			f.Close()
			if check != nil {
				return check
			}
		}
		after, err := dir.Stat()
		if err != nil || !after.ModTime().Equal(before.ModTime()) {
			return fmt.Errorf("physical directory changed during census")
		}
		return nil
	}
	if err = walk(root, prefix, 0); err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return entries, nil
}

func inventoryDataBytes(entries []PhysicalFileEntry) int64 {
	var n int64
	for _, e := range entries {
		n += e.Bytes
	}
	return n
}

func physicalSameInventory(a, b PhysicalFileInventory) bool {
	x, e1 := evidence.Canonical(a)
	y, e2 := evidence.Canonical(b)
	return e1 == nil && e2 == nil && string(x) == string(y)
}

// pg_basebackup's bounded tar stream is extracted only into a newly reserved
// private directory. No header ownership, permissions or executable is applied.
type physicalContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r physicalContextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func extractPhysicalBaseTar(ctx context.Context, in *os.File, destination string) error {
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	reader := tar.NewReader(in)
	seen := map[string]string{}
	var total int64
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		h, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("physical base tar is truncated or invalid")
		}
		name := strings.TrimSuffix(h.Name, "/")
		// PG17 basebackup.c deliberately emits these two directory headers with
		// a leading "./". Admit only those vendor spellings, then enforce the
		// canonical census and duplicate checks. File/other alias paths fail.
		if h.Typeflag == tar.TypeDir && (name == "./pg_wal/archive_status" || name == "./pg_wal/summaries") {
			name = strings.TrimPrefix(name, "./")
		}
		if !physicalMemberPath(name) || len(seen) >= MaxPhysicalEntries || seen[name] != "" || len(h.PAXRecords) > 0 || h.Linkname != "" {
			return fmt.Errorf("physical base tar path/census/link metadata refused")
		}
		if h.Typeflag == tar.TypeDir {
			if h.Size != 0 {
				return fmt.Errorf("physical directory has payload")
			}
			if err = root.MkdirAll(name, 0700); err != nil {
				return err
			}
			seen[name] = "directory"
			continue
		}
		if h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > MaxArchiveBytes-total {
			return fmt.Errorf("physical base special or oversized tar member refused")
		}
		if err = root.MkdirAll(path.Dir(name), 0700); err != nil {
			return err
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return err
		}
		n, copyErr := io.CopyN(f, physicalContextReader{ctx, reader}, h.Size)
		if copyErr == nil {
			copyErr = f.Sync()
		}
		closeErr := f.Close()
		if copyErr != nil || closeErr != nil || n != h.Size {
			return fmt.Errorf("physical base member extraction incomplete")
		}
		total += n
		seen[name] = "file"
	}
	if total < 1 {
		return fmt.Errorf("empty physical base tar refused")
	}
	return syncDirectory(destination)
}
