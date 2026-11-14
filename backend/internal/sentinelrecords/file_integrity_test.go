package sentinelrecords

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func fimPresentFixture(id, path string) FIMEntry {
	return FIMEntry{ID: id, Path: path, State: "present", ParentDevice: "0", ParentInode: "9007199254740993", Device: "18446744073709551615", Inode: "18446744073709551615", Size: "0", UID: "0", GID: "4294967295", LinkCount: "1", Mode: "0600", ModifiedAt: "2026-11-15T01:02:03.123456789Z", ChangedAt: "2026-11-15T01:02:04Z", SHA256: Hash(nil)}
}

func fimCompleteFixture(files ...FIMEntry) FileIntegritySnapshot {
	s := FileIntegritySnapshot{HashAlgorithm: "sha256", PolicySHA256: Hash([]byte("approved policy")), State: "complete", Files: files}
	s.SourceGeneration = FileIntegrityGeneration(s)
	return s
}

func TestFileIntegrityPayloadExactStringsAndSortedIndependentCopy(t *testing.T) {
	s := fimCompleteFixture(fimPresentFixture("z", "/etc/z"), FIMEntry{ID: "a", Path: "/etc/a", State: "missing", ParentDevice: "0", ParentInode: "9007199254740993"})
	if err := ValidateFileIntegrity(s); err != nil {
		t.Fatal(err)
	}
	clone := CloneFileIntegrity(s)
	if clone.Files[0].ID != "a" || s.Files[0].ID != "z" || FileIntegrityGeneration(clone) != s.SourceGeneration {
		t.Fatal("canonical copy changed source/digest")
	}
	clone.Files[0].Path = "/etc/changed"
	if s.Files[1].Path != "/etc/a" {
		t.Fatal("copy mutated retained input")
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var reopened FileIntegritySnapshot
	if err := json.Unmarshal(raw, &reopened); err != nil || !reflect.DeepEqual(s, reopened) {
		t.Fatal("exact metadata failed reopen", err)
	}
	if !strings.Contains(string(raw), `"inode":"18446744073709551615"`) || strings.Contains(string(raw), `"reason"`) {
		t.Fatal("metadata precision/optional reason changed")
	}
}

func TestFileIntegrityEntryRejectsUntrustedMetadata(t *testing.T) {
	for name, mutate := range map[string]func(*FIMEntry){
		"id":                       func(e *FIMEntry) { e.ID = "../file" },
		"path":                     func(e *FIMEntry) { e.Path = "/etc/../secret" },
		"proc":                     func(e *FIMEntry) { e.Path = "/proc/self/mem" },
		"mode":                     func(e *FIMEntry) { e.Mode = "600" },
		"invalid octal":            func(e *FIMEntry) { e.Mode = "0888" },
		"negative size":            func(e *FIMEntry) { e.Size = "-1" },
		"int64 size overflow":      func(e *FIMEntry) { e.Size = "9223372036854775808" },
		"uid overflow":             func(e *FIMEntry) { e.UID = "4294967296" },
		"gid overflow":             func(e *FIMEntry) { e.GID = "4294967296" },
		"integer precision syntax": func(e *FIMEntry) { e.Inode = "9.007199254740993e15" },
		"leading zero":             func(e *FIMEntry) { e.Inode = "01" },
		"missing parent":           func(e *FIMEntry) { e.ParentInode = "" },
		"zero inode":               func(e *FIMEntry) { e.Inode = "0" },
		"zero links":               func(e *FIMEntry) { e.LinkCount = "0" },
		"timezone":                 func(e *FIMEntry) { e.ModifiedAt = "2026-11-15T01:02:03+00:00" },
		"noncanonical timestamp":   func(e *FIMEntry) { e.ChangedAt = "2026-11-15T01:02:04.000Z" },
		"hash":                     func(e *FIMEntry) { e.SHA256 = "fake" },
		"success reason":           func(e *FIMEntry) { e.Reason = "read_failed" },
		"missing with hash":        func(e *FIMEntry) { e.State = "missing" },
	} {
		t.Run(name, func(t *testing.T) {
			e := fimPresentFixture("file", "/etc/file")
			mutate(&e)
			if ValidateFIMEntry(e) == nil {
				t.Fatal("invalid file metadata accepted")
			}
		})
	}
	for _, state := range []string{"unreadable", "unstable", "unsupported"} {
		e := FIMEntry{ID: "file", Path: "/etc/file", State: state, Reason: "source_unreadable"}
		if ValidateFIMEntry(e) != nil {
			t.Fatal("truthful failed observation rejected", state)
		}
		e.Size = "0"
		if ValidateFIMEntry(e) == nil {
			t.Fatal("failed observation claimed stable metadata", state)
		}
	}
	if ValidateFIMEntry(FIMEntry{ID: "file", Path: "/etc/file", State: "missing"}) == nil {
		t.Fatal("ancestor absence treated as validated missing file")
	}
}

func TestFileIntegritySnapshotCoverageAndDigestGuards(t *testing.T) {
	for name, mutate := range map[string]func(*FileIntegritySnapshot){
		"nil":                     func(s *FileIntegritySnapshot) { s.Files = nil },
		"empty complete":          func(s *FileIntegritySnapshot) { s.Files = []FIMEntry{} },
		"duplicate id":            func(s *FileIntegritySnapshot) { s.Files = append(s.Files, fimPresentFixture("file", "/etc/other")) },
		"duplicate path":          func(s *FileIntegritySnapshot) { s.Files = append(s.Files, fimPresentFixture("other", "/etc/file")) },
		"fake digest":             func(s *FileIntegritySnapshot) { s.SourceGeneration = Hash([]byte("unrelated")) },
		"wrong algorithm":         func(s *FileIntegritySnapshot) { s.HashAlgorithm = "md5" },
		"missing policy":          func(s *FileIntegritySnapshot) { s.PolicySHA256 = "" },
		"partial all usable":      func(s *FileIntegritySnapshot) { s.State, s.Reason = "partial", "source_partial" },
		"unavailable claims data": func(s *FileIntegritySnapshot) { s.State, s.Reason = "unavailable", "source_unavailable" },
	} {
		t.Run(name, func(t *testing.T) {
			s := fimCompleteFixture(fimPresentFixture("file", "/etc/file"))
			mutate(&s)
			if ValidateFileIntegrity(s) == nil {
				t.Fatal("invalid snapshot accepted")
			}
		})
	}
	failed := FIMEntry{ID: "failed", Path: "/etc/failed", State: "unreadable", Reason: "source_unreadable"}
	s := FileIntegritySnapshot{HashAlgorithm: "sha256", PolicySHA256: Hash([]byte("policy")), State: "partial", Reason: "source_partial", Files: []FIMEntry{fimPresentFixture("file", "/etc/file"), failed}}
	if err := ValidateFileIntegrity(s); err != nil {
		t.Fatal("partial mixed coverage rejected", err)
	}
	s.State, s.Reason, s.Files = "unavailable", "source_unavailable", []FIMEntry{failed}
	if err := ValidateFileIntegrity(s); err != nil {
		t.Fatal("failed-only unavailable coverage rejected", err)
	}
	s.State, s.Reason, s.Files = "unavailable", "disabled", []FIMEntry{}
	if err := ValidateFileIntegrity(s); err != nil || CloneFileIntegrity(s).Files == nil {
		t.Fatal("explicit disabled/non-nil coverage failed", err)
	}
}
