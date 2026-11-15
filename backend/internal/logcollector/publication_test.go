package logcollector

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"noc.local/platform/internal/spoolpublish"
	"noc.local/platform/internal/spoolslot"
)

type publicationFixture struct {
	opts          Options
	prior, next   []byte
	key           []byte
	binding       string
	first, second Event
	old           diskState
}

func logPublicationFixture(t *testing.T, kind string, sentinel bool) publicationFixture {
	t.Helper()
	opts := testOptions(t)
	if sentinel {
		opts.Sentinel = &SentinelProvenance{AgentID: "20000000-0000-4000-8000-000000000002", CertificateSHA256: strings.Repeat("a", 64), ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64)}
	}
	s := testStore(t, opts)
	generation, e := NewID()
	if e != nil {
		t.Fatal(e)
	}
	p := Position{InputID: "controlled-log", Generation: generation, Kind: kind}
	if e = s.Begin(p, false); e != nil {
		t.Fatal(e)
	}
	raw := []byte{0xff, 0, 'a', '\n'}
	if kind == "file" {
		p.Offset = 4
	} else {
		p.Offset = 1
		p.Cursor = "cursor1"
		p.BootID = "boot1"
	}
	first, e := s.Enqueue(context.Background(), raw, p, 0, false, "", "live_recovery")
	if e != nil {
		t.Fatal(e)
	}
	prior := append([]byte(nil), s.checkpointRaw...)
	old := cloneState(s.state)
	start := p.Offset
	if kind == "file" {
		p.Offset += 4
	} else {
		p.Offset++
		p.Cursor = "cursor2"
		p.BootID = "boot2"
	}
	second, e := s.Enqueue(context.Background(), []byte{0xfe, 0, 'b', '\n'}, p, start, false, "", "live_recovery")
	if e != nil {
		t.Fatal(e)
	}
	f := publicationFixture{opts: opts, prior: prior, next: append([]byte(nil), s.checkpointRaw...), key: append([]byte(nil), s.key...), binding: s.checkpointBinding(), first: first, second: second, old: old}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(opts.Directory, "state.json"), prior, 0600); e != nil {
		t.Fatal(e)
	}
	return f
}
func (f publicationFixture) prepare(t *testing.T, raw []byte) string {
	t.Helper()
	dir, e := OpenNoFollow(f.opts.Directory, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer dir.Close()
	c, e := spoolpublish.Prepare(dir, "state.json", f.prior, raw, f.key, f.binding, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	return c.Name()
}
func logPublicationSnapshot(t *testing.T, path string) map[string]string {
	t.Helper()
	entries, e := os.ReadDir(path)
	if e != nil {
		t.Fatal(e)
	}
	result := map[string]string{}
	for _, entry := range entries {
		name := filepath.Join(path, entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			value, e := os.Readlink(name)
			if e != nil {
				t.Fatal(e)
			}
			result[entry.Name()] = "symlink:" + value
			continue
		}
		raw, e := os.ReadFile(name)
		if e != nil {
			t.Fatal(e)
		}
		result[entry.Name()] = Hash(raw)
	}
	return result
}
func assertLogOriginals(t *testing.T, s *Store, f publicationFixture) {
	t.Helper()
	events, e := s.Pending(100)
	if e != nil || len(events) != 2 {
		t.Fatal("pending log originals unavailable", e)
	}
	for i, want := range []Event{f.first, f.second} {
		if !reflect.DeepEqual(events[i], want) {
			t.Fatal("log occurrence/cursor/raw/provenance altered")
		}
		raw, e := base64.StdEncoding.DecodeString(events[i].RawBase64)
		if e != nil || Hash(raw) != want.RawSHA256 {
			t.Fatal("original bytes altered", e)
		}
	}
}
func TestLogCheckpointRecoveryPreservesExactOccurrencesAndDoesNotInferACK(t *testing.T) {
	for _, kind := range []string{"file", "journald"} {
		for _, mode := range []string{"repair", "candidate", "duplicate"} {
			t.Run(kind+"_"+mode, func(t *testing.T) {
				f := logPublicationFixture(t, kind, false)
				if mode != "repair" {
					f.prepare(t, f.next)
				}
				if mode == "duplicate" {
					if e := os.WriteFile(filepath.Join(f.opts.Directory, "state.json"), f.next, 0600); e != nil {
						t.Fatal(e)
					}
				}
				before := logPublicationSnapshot(t, f.opts.Directory)
				s, e := Open(f.opts)
				if e != nil {
					t.Fatal(e)
				}
				assertLogOriginals(t, s, f)
				if !bytes.Equal(s.checkpointRaw, f.next) {
					t.Fatal("checkpoint/cursor advancement differs")
				}
				after := logPublicationSnapshot(t, f.opts.Directory)
				for _, event := range []Event{f.first, f.second} {
					name := event.EventID + ".event"
					if before[name] != after[name] {
						t.Fatal("unacknowledged ciphertext changed")
					}
				}
				if e = s.Close(); e != nil {
					t.Fatal(e)
				}
				s, e = Open(f.opts)
				if e != nil {
					t.Fatal(e)
				}
				defer s.Close()
				assertLogOriginals(t, s, f)
				if e = s.Acknowledge(f.first.EventID); e != nil {
					t.Fatal(e)
				}
				pending, e := s.Pending(10)
				if e != nil || len(pending) != 1 || pending[0].EventID != f.second.EventID {
					t.Fatal("normal confirmed delivery changed wrong original", e)
				}
			})
		}
	}
}
func TestLogCheckpointInvalidInspectionPreservesEveryFile(t *testing.T) {
	for _, kind := range []string{"file", "journald"} {
		for _, scenario := range []string{"namespace", "source", "agent", "history", "rollback", "jump", "cursor", "position_identity", "missing_record", "corrupt_record", "corrupt_accounting", "unknown_field", "malformed", "unknown_file", "unknown_version", "candidate_body", "key_missing", "state_missing", "candidate_hardlink", "key_hardlink", "state_symlink"} {
			t.Run(kind+"_"+scenario, func(t *testing.T) {
				f := logPublicationFixture(t, kind, true)
				var next diskState
				if json.Unmarshal(f.next, &next) != nil {
					t.Fatal("fixture")
				}
				generation := f.first.Generation
				p := next.Positions[generation]
				switch scenario {
				case "namespace":
					next.Namespace = testSource
				case "source":
					next.SourceID = next.Namespace
				case "agent":
					next.SentinelAgentID = testSource
				case "history":
					next.SentinelCertificateSHA256 = strings.Repeat("c", 64)
				case "rollback":
					p.Offset = 0
					p.Cursor = ""
					p.BootID = ""
				case "jump":
					p.Offset += 100
				case "cursor":
					if kind == "journald" {
						p.Cursor = "forged-cursor"
					} else {
						p.AnchorBytes = 1
						p.AnchorSHA256 = strings.Repeat("c", 64)
					}
				case "position_identity":
					p.Device = 123
				}
				next.Positions[generation] = p
				raw, e := json.Marshal(next)
				if e != nil {
					t.Fatal(e)
				}
				if scenario == "unknown_field" {
					raw = append(raw[:len(raw)-1], []byte(",\"foreign\":true}")...)
				}
				if scenario == "malformed" {
					raw = []byte("{truncated")
				}
				name := f.prepare(t, raw)
				path := func(name string) string { return filepath.Join(f.opts.Directory, name) }
				switch scenario {
				case "missing_record":
					e = os.Remove(path(f.second.EventID + ".event"))
				case "corrupt_record":
					e = os.WriteFile(path(f.first.EventID+".event"), []byte("corrupt"), 0600)
				case "corrupt_accounting":
					e = os.WriteFile(path(".collector.lock"), bytes.Repeat([]byte{0x35}, spoolslot.FileBytes), 0600)
				case "unknown_file":
					e = os.WriteFile(path("foreign-state"), []byte("preserve"), 0600)
				case "unknown_version":
					e = os.Rename(path(name), path(strings.Replace(name, ".replace-v1", ".replace-v2", 1)))
				case "candidate_body":
					e = os.WriteFile(path(name), []byte("corrupt candidate"), 0600)
				case "key_missing":
					e = os.Remove(path("buffer.key"))
				case "state_missing":
					e = os.Remove(path("state.json"))
				case "candidate_hardlink":
					e = os.Link(path(name), path("linked-candidate"))
				case "key_hardlink":
					e = os.Link(path("buffer.key"), path("linked-key"))
				case "state_symlink":
					e = os.Rename(path("state.json"), path("outside-state"))
					if e == nil {
						e = os.Symlink(path("outside-state"), path("state.json"))
					}
				}
				if e != nil {
					t.Fatal(e)
				}
				before := logPublicationSnapshot(t, f.opts.Directory)
				s, e := Open(f.opts)
				if s != nil {
					s.Close()
				}
				if !errors.Is(e, ErrIntegrity) {
					t.Fatal("invalid log checkpoint/original admitted", e)
				}
				if !reflect.DeepEqual(before, logPublicationSnapshot(t, f.opts.Directory)) {
					t.Fatal("failed inspection mutated original/state/accounting/key/candidate")
				}
			})
		}
	}
}
func TestLogCheckpointRecoveryApprovedHistoryAndBeginSupersession(t *testing.T) {
	for _, operation := range []string{"history", "begin"} {
		t.Run(operation, func(t *testing.T) {
			f := logPublicationFixture(t, "file", true)
			f.prior = f.next
			var next diskState
			if json.Unmarshal(f.next, &next) != nil {
				t.Fatal("fixture")
			}
			if e := os.WriteFile(filepath.Join(f.opts.Directory, "state.json"), f.prior, 0600); e != nil {
				t.Fatal(e)
			}
			generation := ""
			if operation == "history" {
				next.Format = "noc/log-collector-state/v2"
				next.SentinelCertificateSHA256 = strings.Repeat("c", 64)
				next.CaptureCertificates = []string{strings.Repeat("a", 64), strings.Repeat("c", 64)}
				copy := *f.opts.Sentinel
				copy.CertificateSHA256 = next.SentinelCertificateSHA256
				f.opts.Sentinel = &copy
				f.opts.CaptureCertificates = append([]string(nil), next.CaptureCertificates...)
			} else {
				var e error
				generation, e = NewID()
				if e != nil {
					t.Fatal(e)
				}
				old := next.Positions[f.first.Generation]
				old.Superseded = true
				next.Positions[old.Generation] = old
				next.Positions[generation] = Position{InputID: old.InputID, Generation: generation, Kind: "file", Offset: 16}
				next.Active[old.InputID] = generation
			}
			raw, e := json.Marshal(next)
			if e != nil {
				t.Fatal(e)
			}
			f.prepare(t, raw)
			s, e := Open(f.opts)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			assertLogOriginals(t, s, f)
			if !bytes.Equal(s.checkpointRaw, raw) {
				t.Fatal("metadata recovery changed checkpoint")
			}
			if operation == "begin" {
				p := s.state.Positions[generation]
				if !s.state.Positions[f.first.Generation].Superseded || s.Active(p.InputID) != generation {
					t.Fatal("superseded source resurrected")
				}
				p.Offset = 20
				r, e := s.Enqueue(context.Background(), []byte("new\n"), p, 16, false, "", "live_recovery")
				if e != nil || r.Generation == f.first.Generation || r.EventID == f.first.EventID {
					t.Fatal("new occurrence identity reused", e)
				}
			}
		})
	}
}

func TestLogBeginInvalidCannotOverwriteGenerationOrAdvanceState(t *testing.T) {
	for _, scenario := range []string{"duplicate", "superseded", "kind", "negative", "path", "prefix", "anchor", "cursor"} {
		t.Run(scenario, func(t *testing.T) {
			f := logPublicationFixture(t, "file", false)
			if e := os.WriteFile(filepath.Join(f.opts.Directory, "state.json"), f.next, 0600); e != nil {
				t.Fatal(e)
			}
			s, e := Open(f.opts)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			generation, e := NewID()
			if e != nil {
				t.Fatal(e)
			}
			p := Position{InputID: f.first.InputID, Generation: generation, Kind: "file"}
			switch scenario {
			case "duplicate":
				p.Generation = f.first.Generation
			case "superseded":
				p.Superseded = true
			case "kind":
				p.Kind = "pipe"
			case "negative":
				p.Offset = -1
			case "path":
				p.Path = "../untrusted"
			case "prefix":
				p.PrefixBytes = 1
				p.PrefixSHA256 = "short"
			case "anchor":
				p.AnchorBytes = 1
				p.AnchorSHA256 = strings.Repeat("a", 64)
			case "cursor":
				p.Cursor = "unexpected"
			}
			before := logPublicationSnapshot(t, f.opts.Directory)
			if e = s.Begin(p, true); !errors.Is(e, ErrIntegrity) {
				t.Fatal("invalid Begin admitted", e)
			}
			if !reflect.DeepEqual(before, logPublicationSnapshot(t, f.opts.Directory)) {
				t.Fatal("invalid Begin overwrote source generation/checkpoint")
			}
		})
	}
}
