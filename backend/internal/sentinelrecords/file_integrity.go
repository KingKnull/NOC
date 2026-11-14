package sentinelrecords

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxFileIntegrityFiles = 256

var fimID = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,63}$`)
var fimMode = regexp.MustCompile(`^[0-7]{4}$`)

// FIMEntry records an explicit file observation. It contains neither file
// contents nor an inferred actor, baseline approval or filesystem action.
type FIMEntry struct {
	ID           string `json:"id"`
	Path         string `json:"path"`
	State        string `json:"state"`
	Reason       string `json:"reason,omitempty"`
	ParentDevice string `json:"parent_device"`
	ParentInode  string `json:"parent_inode"`
	Device       string `json:"device"`
	Inode        string `json:"inode"`
	Size         string `json:"size"`
	UID          string `json:"uid"`
	GID          string `json:"gid"`
	LinkCount    string `json:"link_count"`
	Mode         string `json:"mode"`
	ModifiedAt   string `json:"modified_at"`
	ChangedAt    string `json:"changed_at"`
	SHA256       string `json:"sha256"`
}

type FileIntegritySnapshot struct {
	HashAlgorithm    string     `json:"hash_algorithm"`
	PolicySHA256     string     `json:"policy_sha256"`
	SourceGeneration string     `json:"source_generation"`
	State            string     `json:"state"`
	Reason           string     `json:"reason,omitempty"`
	Files            []FIMEntry `json:"files"`
}

func ValidFileIntegrityID(value string) bool { return fimID.MatchString(value) }

func ValidFileIntegrityPath(path string) bool {
	if len(path) < 2 || len(path) > 1024 || !utf8.ValidString(path) || !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.IndexFunc(path, unicode.IsControl) >= 0 {
		return false
	}
	for _, root := range []string{"/proc", "/sys", "/dev"} {
		if path == root || strings.HasPrefix(path, root+"/") {
			return false
		}
	}
	return true
}

func fimDecimal(value string, positive bool) bool {
	n, err := strconv.ParseUint(value, 10, 64)
	return err == nil && (!positive || n != 0) && strconv.FormatUint(n, 10) == value
}

func fimBoundedDecimal(value string, maximum uint64) bool {
	n, err := strconv.ParseUint(value, 10, 64)
	return err == nil && n <= maximum && strconv.FormatUint(n, 10) == value
}

func fimTimestamp(value string) bool {
	t, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && t.Year() >= 1 && t.Year() <= 9999 && t.UTC().Format(time.RFC3339Nano) == value
}

func ValidateFIMEntry(e FIMEntry) error {
	if !ValidFileIntegrityID(e.ID) || !ValidFileIntegrityPath(e.Path) {
		return ErrInvalid
	}
	if (e.ParentDevice == "") != (e.ParentInode == "") || e.ParentDevice != "" && (!fimDecimal(e.ParentDevice, false) || !fimDecimal(e.ParentInode, true)) {
		return ErrInvalid
	}
	if e.State == "present" {
		if e.Reason != "" || e.ParentDevice == "" || !fimDecimal(e.Device, false) || !fimDecimal(e.Inode, true) || !fimBoundedDecimal(e.Size, 9223372036854775807) || !fimBoundedDecimal(e.UID, 4294967295) || !fimBoundedDecimal(e.GID, 4294967295) || !fimDecimal(e.LinkCount, true) || !fimMode.MatchString(e.Mode) || !fimTimestamp(e.ModifiedAt) || !fimTimestamp(e.ChangedAt) || !IsSHA256(e.SHA256) {
			return ErrInvalid
		}
		return nil
	}
	// Unsupported/unstable observations do not claim stable file metadata.
	// Missing is meaningful only when the parent identity was validated.
	if e.Device != "" || e.Inode != "" || e.Size != "" || e.UID != "" || e.GID != "" || e.LinkCount != "" || e.Mode != "" || e.ModifiedAt != "" || e.ChangedAt != "" || e.SHA256 != "" {
		return ErrInvalid
	}
	if e.State == "missing" {
		if e.Reason != "" || e.ParentDevice == "" {
			return ErrInvalid
		}
		return nil
	}
	if e.State != "unreadable" && e.State != "unstable" && e.State != "unsupported" || !reason.MatchString(e.Reason) {
		return ErrInvalid
	}
	return nil
}

func CloneFileIntegrity(s FileIntegritySnapshot) FileIntegritySnapshot {
	s.Files = append([]FIMEntry{}, s.Files...)
	sort.Slice(s.Files, func(i, j int) bool {
		if s.Files[i].ID != s.Files[j].ID {
			return s.Files[i].ID < s.Files[j].ID
		}
		return s.Files[i].Path < s.Files[j].Path
	})
	return s
}

// FileIntegrityGeneration is a digest of the observed metadata and hashes in
// policy scope, not a monotonic revision or proof of source completeness.
func FileIntegrityGeneration(s FileIntegritySnapshot) string {
	s = CloneFileIntegrity(s)
	raw, _ := json.Marshal(struct {
		HashAlgorithm string     `json:"hash_algorithm"`
		PolicySHA256  string     `json:"policy_sha256"`
		Files         []FIMEntry `json:"files"`
	}{s.HashAlgorithm, s.PolicySHA256, s.Files})
	return Hash(append([]byte("noc/sentinel-file-integrity-observation/v1\n"), raw...))
}

func ValidateFileIntegrity(s FileIntegritySnapshot) error {
	if s.HashAlgorithm != "sha256" || !IsSHA256(s.PolicySHA256) || s.Files == nil || len(s.Files) > MaxFileIntegrityFiles || s.SourceGeneration != "" && !IsSHA256(s.SourceGeneration) {
		return ErrInvalid
	}
	ids, paths := map[string]bool{}, map[string]bool{}
	usable, failed := 0, 0
	for _, e := range s.Files {
		if ValidateFIMEntry(e) != nil || ids[e.ID] || paths[e.Path] {
			return ErrInvalid
		}
		ids[e.ID], paths[e.Path] = true, true
		if e.State == "present" || e.State == "missing" {
			usable++
		} else {
			failed++
		}
	}
	switch s.State {
	case "complete":
		if len(s.Files) == 0 || failed != 0 || s.Reason != "" || !IsSHA256(s.SourceGeneration) || s.SourceGeneration != FileIntegrityGeneration(s) {
			return ErrInvalid
		}
	case "partial":
		if usable == 0 || failed == 0 || !reason.MatchString(s.Reason) {
			return ErrInvalid
		}
	case "unavailable":
		if usable != 0 || !reason.MatchString(s.Reason) {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}
