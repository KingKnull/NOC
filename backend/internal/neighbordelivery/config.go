// Package neighbordelivery preserves exact passive neighbor captures and sends
// them using the existing source-authenticated topology API. Local configuration
// asserts an intended profile; only the server grants current admission.
package neighbordelivery

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/neighborcapture"
	"noc.local/platform/internal/topology"
)

var (
	ErrConfig      = errors.New("neighbor_configuration_invalid")
	ErrIntegrity   = errors.New("neighbor_spool_integrity")
	ErrConcurrent  = errors.New("neighbor_spool_locked")
	ErrCapacity    = errors.New("neighbor_spool_capacity")
	ErrUnconfirmed = errors.New("neighbor_delivery_unconfirmed")
	ErrReceipt     = errors.New("neighbor_receipt_invalid")
)

var uuid = regexp.MustCompile(`^[a-f0-9]{8}(-[a-f0-9]{4}){3}-[a-f0-9]{12}$`)

const MaxWireBytes = 256 << 10
const MaxOriginalBytes = 512 << 10
const MaxRecordBytes = 1 << 20
const MaxReceiptBytes = 4096

type Identity struct {
	WorkspaceID    string                  `json:"workspace_id"`
	ProfileID      string                  `json:"profile_id"`
	ProfileVersion int64                   `json:"profile_version"`
	Profile        topology.Definition     `json:"profile"`
	ProfileHash    string                  `json:"profile_hash"`
	Binding        neighborcapture.Binding `json:"binding"`
	Origin         string                  `json:"origin"`
}

type Destination struct {
	Origin         string `json:"origin"`
	CredentialFile string `json:"credential_file"`
	CAFile         string `json:"ca_file,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

type Config struct {
	SchemaVersion   int                     `json:"schema_version"`
	WorkspaceID     string                  `json:"workspace_id"`
	ProfileID       string                  `json:"profile_id"`
	ProfileVersion  int64                   `json:"profile_version"`
	Profile         topology.Definition     `json:"profile"`
	ProfileHash     string                  `json:"profile_hash"`
	Binding         neighborcapture.Binding `json:"binding"`
	CaptureSeconds  int                     `json:"capture_seconds"`
	MaxFrames       int                     `json:"max_frames"`
	MaxBytes        int                     `json:"max_bytes"`
	MaxFrameBytes   int                     `json:"max_frame_bytes"`
	RunCycles       int                     `json:"run_cycles"`
	DrainLimit      int                     `json:"drain_limit"`
	SpoolDirectory  string                  `json:"spool_directory"`
	SpoolMaxRecords int                     `json:"spool_max_records"`
	SpoolMaxBytes   int64                   `json:"spool_max_bytes"`
	Destination     Destination             `json:"destination"`
}

func validPath(path string) bool {
	return path != "/" && filepath.IsAbs(path) && filepath.Clean(path) == path && len(path) <= 4096 && !strings.ContainsRune(path, 0)
}

func validOrigin(value string) bool {
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && (u.Path == "" || u.Path == "/") && u.RawPath == "" && u.Opaque == "" && len(value) <= 2048
}

func (i Identity) Validate() error {
	if !uuid.MatchString(i.WorkspaceID) || !uuid.MatchString(i.ProfileID) || i.ProfileVersion != 2 || !validOrigin(i.Origin) || i.Profile.Validate() != nil {
		return ErrConfig
	}
	raw, err := json.Marshal(topology.Object(i.Profile))
	if err != nil || evidence.Hash(raw) != i.ProfileHash {
		return ErrConfig
	}
	opts := neighborcapture.Options{Profile: i.Profile, ProfileHash: i.ProfileHash, BatchID: "10000000-0000-4000-8000-000000000001", Binding: i.Binding, Duration: time.Second, MaxFrames: 100, MaxBytes: MaxWireBytes, MaxFrameBytes: 9216}
	if opts.Validate() != nil {
		return ErrConfig
	}
	return nil
}

func (c Config) Identity() Identity {
	return Identity{WorkspaceID: c.WorkspaceID, ProfileID: c.ProfileID, ProfileVersion: c.ProfileVersion, Profile: c.Profile, ProfileHash: c.ProfileHash, Binding: c.Binding, Origin: c.Destination.Origin}
}

func (c Config) CaptureOptions(batchID string) neighborcapture.Options {
	return neighborcapture.Options{Profile: c.Profile, ProfileHash: c.ProfileHash, BatchID: batchID, Binding: c.Binding, Duration: time.Duration(c.CaptureSeconds) * time.Second, MaxFrames: c.MaxFrames, MaxBytes: c.MaxBytes, MaxFrameBytes: c.MaxFrameBytes}
}

func (c Config) SpoolOptions() SpoolOptions {
	return SpoolOptions{Directory: c.SpoolDirectory, Identity: c.Identity(), MaxRecords: c.SpoolMaxRecords, MaxBytes: c.SpoolMaxBytes}
}

func (c Config) Validate() error {
	if c.SchemaVersion != 1 || c.Identity().Validate() != nil || c.CaptureSeconds < 1 || c.CaptureSeconds > 300 || c.RunCycles < 1 || c.RunCycles > 100 || c.DrainLimit < 1 || c.DrainLimit > 100 || c.MaxBytes > 128<<10 || !validPath(c.SpoolDirectory) || c.SpoolMaxRecords < 1 || c.SpoolMaxRecords > 500 || c.SpoolMaxBytes < 1<<20 || c.SpoolMaxBytes > 1<<30 || c.Destination.TimeoutSeconds < 1 || c.Destination.TimeoutSeconds > 60 || !validPath(c.Destination.CredentialFile) || c.Destination.CAFile != "" && !validPath(c.Destination.CAFile) || c.CaptureOptions("10000000-0000-4000-8000-000000000001").Validate() != nil {
		return ErrConfig
	}
	return nil
}

// ReadProtectedFile pins every path component without following symlinks and
// checks actual descriptor ownership/type/links/mode before reading any bytes.
func ReadProtectedFile(path string, limit int) ([]byte, error) {
	if !validPath(path) || limit < 1 || limit > 1<<20 {
		return nil, ErrConfig
	}
	parent, err := logcollector.OpenNoFollow(filepath.Dir(path), syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, ErrConfig
	}
	defer parent.Close()
	info, err := parent.Stat()
	if err != nil || !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return nil, ErrConfig
	}
	fd, err := syscall.Openat(int(parent.Fd()), filepath.Base(path), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, ErrConfig
	}
	f := os.NewFile(uintptr(fd), "protected-neighbor-input")
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0177 != 0 || info.Size() < 1 || info.Size() > int64(limit) {
		return nil, ErrConfig
	}
	meta, ok := info.Sys().(*syscall.Stat_t)
	if !ok || meta.Uid != uint32(os.Geteuid()) || meta.Nlink != 1 {
		return nil, ErrConfig
	}
	raw, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(raw) > limit || len(raw) != int(info.Size()) {
		return nil, ErrConfig
	}
	after, err := f.Stat()
	afterMeta, afterOK := fileMetadata(after)
	if err != nil || !afterOK || afterMeta.Uid != uint32(os.Geteuid()) || afterMeta.Nlink != 1 || !os.SameFile(info, after) || after.Size() != info.Size() || after.ModTime() != info.ModTime() || after.Mode() != info.Mode() {
		return nil, ErrConfig
	}
	return raw, nil
}

func LoadConfig(path string) (Config, error) {
	var c Config
	raw, err := ReadProtectedFile(path, 64<<10)
	if err != nil || !utf8.Valid(raw) || evidence.Strict(raw, &c) != nil || c.Validate() != nil {
		return c, ErrConfig
	}
	return c, nil
}
