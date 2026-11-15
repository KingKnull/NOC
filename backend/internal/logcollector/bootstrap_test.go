package logcollector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"noc.local/platform/internal/spoolpublish"
)

func stageLogBootstrap(t *testing.T, opts Options, advanced bool) []spoolpublish.BootstrapFile {
	t.Helper()
	if err := privateDir(opts.Directory); err != nil {
		t.Fatal(err)
	}
	dir, err := OpenNoFollow(opts.Directory, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	lock, err := OpenNoFollow(filepath.Join(opts.Directory, ".collector.lock"), syscall.O_CREAT|syscall.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	s := &Store{opts: opts, state: diskState{Format: "noc/log-collector-state/v1", SourceID: opts.SourceID, Namespace: testSource, Positions: map[string]Position{}, Active: map[string]string{}}}
	if opts.Sentinel != nil {
		s.state.SentinelAgentID = opts.Sentinel.AgentID
		s.state.SentinelCertificateSHA256 = opts.Sentinel.CertificateSHA256
	}
	if advanced {
		s.state.Positions[testSource] = Position{InputID: "auth-file", Generation: testSource, Kind: "file", Offset: 4}
		s.state.Active["auth-file"] = testSource
	}
	raw, _ := json.Marshal(s.state)
	key := bytes.Repeat([]byte{0x61}, 32)
	files := []spoolpublish.BootstrapFile{{Name: "buffer.key", Data: key}, {Name: "state.json", Data: raw}}
	calls := 0
	err = spoolpublish.BeginBootstrap(dir, lock, ".collector.lock", s.bootstrapBinding(), files, func(got []spoolpublish.BootstrapFile) ([]byte, error) {
		calls++
		if calls > 1 {
			return nil, ErrIntegrity
		}
		if advanced {
			return key, nil
		}
		return s.bootstrapValidator(got)
	})
	if !errors.Is(err, ErrIntegrity) || calls != 2 {
		t.Fatal("intent staging fixture failed", err)
	}
	return files
}
func TestLogBootstrapPartialFilesExactIdentityOriginalAndRestart(t *testing.T) {
	for _, owner := range []string{"standalone", "sentinel"} {
		for subset := 0; subset < 4; subset++ {
			t.Run(owner+string(rune('0'+subset)), func(t *testing.T) {
				opts := testOptions(t)
				if owner == "sentinel" {
					opts.Sentinel = &SentinelProvenance{AgentID: testSource, CertificateSHA256: strings.Repeat("a", 64), ConfigRevision: "1", ConfigSHA256: strings.Repeat("b", 64)}
				}
				files := stageLogBootstrap(t, opts, false)
				for n, file := range files {
					if subset&(1<<n) != 0 {
						if err := os.WriteFile(filepath.Join(opts.Directory, file.Name), file.Data, 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				s, err := Open(opts)
				if err != nil {
					t.Fatal(err)
				}
				if s.state.Namespace != testSource || !bytes.Equal(s.key, files[0].Data) || !bytes.Equal(s.checkpointRaw, files[1].Data) {
					t.Fatal("bootstrap replaced key/namespace/state")
				}
				p := Position{InputID: "auth-file", Generation: testSource, Kind: "file"}
				if err = s.Begin(p, false); err != nil {
					t.Fatal(err)
				}
				p.Offset = 4
				event, err := s.Enqueue(context.Background(), []byte{0xff, 'a', 'b', '\n'}, p, 0, false, "", "live_recovery")
				if err != nil {
					t.Fatal(err)
				}
				if err = s.Close(); err != nil {
					t.Fatal(err)
				}
				s, err = Open(opts)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				events, err := s.Pending(10)
				if err != nil || len(events) != 1 || events[0].EventID != event.EventID || events[0].RawSHA256 != event.RawSHA256 || s.state.Positions[testSource].Offset != 4 {
					t.Fatal("log restart changed original/cursor", err)
				}
				if err = s.Acknowledge(event.EventID); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
func TestLogBootstrapInvalidAuthorityInspectionPreserved(t *testing.T) {
	for _, scenario := range []string{"advanced", "used_lock", "changed_key", "changed_state", "unknown", "foreign_source", "missing_completed_key", "missing_completed_state", "missing_legacy_state", "corrupt_seal"} {
		t.Run(scenario, func(t *testing.T) {
			opts := testOptions(t)
			if strings.HasPrefix(scenario, "missing_") || scenario == "corrupt_seal" {
				s := testStore(t, opts)
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				if scenario == "corrupt_seal" {
					if err := os.WriteFile(filepath.Join(opts.Directory, spoolpublish.BootstrapComplete), []byte("corrupt"), 0600); err != nil {
						t.Fatal(err)
					}
				} else {
					name := "state.json"
					if scenario == "missing_completed_key" {
						name = "buffer.key"
					}
					if err := os.Remove(filepath.Join(opts.Directory, name)); err != nil {
						t.Fatal(err)
					}
					if scenario == "missing_legacy_state" {
						if err := os.Remove(filepath.Join(opts.Directory, spoolpublish.BootstrapComplete)); err != nil {
							t.Fatal(err)
						}
					}
				}
			} else {
				stageLogBootstrap(t, opts, scenario == "advanced")
				name := ""
				switch scenario {
				case "used_lock":
					name = ".collector.lock"
				case "changed_key":
					name = "buffer.key"
				case "changed_state":
					name = "state.json"
				case "unknown":
					name = ".publish-legacy"
				case "foreign_source":
					opts.SourceID = "20000000-0000-4000-8000-000000000002"
				}
				if name != "" {
					if err := os.WriteFile(filepath.Join(opts.Directory, name), []byte("retained changed bytes"), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			before := logPublicationSnapshot(t, opts.Directory)
			if s, err := Open(opts); s != nil || !errors.Is(err, ErrIntegrity) {
				t.Fatal("invalid initialization admitted", err)
			}
			if !reflect.DeepEqual(before, logPublicationSnapshot(t, opts.Directory)) {
				t.Fatal("failed initialization inspection mutated retained files")
			}
		})
	}
}
