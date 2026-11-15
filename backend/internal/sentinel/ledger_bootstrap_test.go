package sentinel

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/spoolpublish"
	"noc.local/platform/internal/spoolslot"
)

func ledgerBootstrapFixture(t *testing.T, cfg QueueConfig, family string) ([]spoolpublish.BootstrapFile, []byte, []byte, string, string) {
	t.Helper()
	key := bytes.Repeat([]byte{0x61}, 32)
	var files []spoolpublish.BootstrapFile
	var locked []byte
	var binding string
	lockName := "instance.lock"
	if family == "metric" {
		state := queueState{Format: 1, AgentID: testAgent, ProducerID: recordTestProducer, CertificateSHA256: testFingerprint, NextSequence: 1, Key: key}
		raw, _ := json.Marshal(state)
		files = []spoolpublish.BootstrapFile{{Name: "state.json", Data: raw}}
		binding = metricBootstrapBinding(testAgent)
		var err error
		locked, err = initialCapacitySlots(key, testAgent, recordTestProducer, "")
		if err != nil {
			t.Fatal(err)
		}
	} else if family == "software" {
		state := recordQueueState{Format: 1, AgentID: testAgent, ProducerID: recordTestProducer, CertificateSHA256: testFingerprint, CaptureCertificates: []string{testFingerprint}, NextSequence: 1, Key: key}
		raw, _ := json.Marshal(state)
		marker, _ := json.Marshal((&RecordOutbox{state: state}).marker())
		files = []spoolpublish.BootstrapFile{{Name: "state.json", Data: raw}, {Name: "initialized.json", Data: marker}}
		binding = recordBootstrapBinding(testAgent, recordTestProducer)
		var err error
		locked, err = initialCapacitySlots(key, testAgent, recordTestProducer, typedCapacityScope)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		lockName = ".collector.lock"
		binding = "aether/logcollector/bootstrap/v1\x00" + testSource + "\x00"
		state := struct {
			Format    string                           `json:"format"`
			SourceID  string                           `json:"source_id"`
			Namespace string                           `json:"namespace"`
			Positions map[string]logcollector.Position `json:"positions"`
			Active    map[string]string                `json:"active"`
		}{"noc/log-collector-state/v1", testSource, testAgent, map[string]logcollector.Position{}, map[string]string{}}
		raw, _ := json.Marshal(state)
		files = []spoolpublish.BootstrapFile{{Name: "buffer.key", Data: key}, {Name: "state.json", Data: raw}}
		payload, _ := json.Marshal(struct {
			Report logcollector.Accounting `json:"report"`
			Active bool                    `json:"active"`
		}{logcollector.Accounting{Format: 1, Scope: "log_inputs", Since: time.Now().UTC(), AdmissionBlocksLowerBound: "0", AdmissionBytesLowerBound: "0", SourceGapObservationsLowerBound: "0", OversizedObservationsLowerBound: "0", UncleanRestarts: "0"}, false})
		domain := "aether/sentinel/log-accounting/v1\x00" + testSource + "\x00" + testAgent + "\x00"
		a, err := spoolslot.Encode(payload, key, domain, 2)
		if err != nil {
			t.Fatal(err)
		}
		b, err := spoolslot.Encode(payload, key, domain, 1)
		if err != nil {
			t.Fatal(err)
		}
		locked = append(a, b...)
	}
	return files, locked, key, binding, lockName
}
func stageLedgerBootstrap(t *testing.T, cfg QueueConfig, files []spoolpublish.BootstrapFile, locked, key []byte, binding, lockName string) {
	t.Helper()
	dir, lock, err := lockedDirectory(cfg.Directory, lockName)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	defer lock.Close()
	calls := 0
	err = spoolpublish.BeginLockedBootstrap(dir, lock, lockName, binding, files, locked, func([]spoolpublish.BootstrapFile, []byte) ([]byte, error) {
		calls++
		if calls > 1 {
			return nil, ErrQueueIntegrity
		}
		return key, nil
	})
	if err == nil || calls != 2 {
		t.Fatal("fixture staging failed", err)
	}
}
func openLedgerFixture(t *testing.T, cfg QueueConfig, family string) error {
	t.Helper()
	if family == "metric" {
		q, err := OpenOutbox(cfg, testAgent, testFingerprint)
		if err != nil {
			return err
		}
		defer q.Close()
		a := q.Stats().CapacityAccounting
		if q.state.ProducerID != recordTestProducer || q.state.NextSequence != 1 || a.Uncertain || a.UncleanRestarts != "0" || a.RejectedSamplesLowerBound != "0" {
			t.Fatal("never-used ledger changed")
		}
		return q.Close()
	}
	if family == "software" {
		q, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
		if err != nil {
			return err
		}
		defer q.Close()
		a := q.Stats().TypedCapacityAccounting
		if q.state.NextSequence != 1 || a.Uncertain || a.UncleanRestarts != "0" || a.RejectedSoftwareSnapshotsLowerBound != "0" {
			t.Fatal("never-used typed ledger changed")
		}
		return q.Close()
	}
	s, err := logcollector.Open(logcollector.Options{Directory: cfg.Directory, SourceID: testSource, MaxBytes: cfg.MaxBytes, MaxEvents: cfg.MaxEvents})
	if err != nil {
		return err
	}
	defer s.Close()
	a := s.Stats().Accounting
	if a.Uncertain || a.UncleanRestarts != "0" || a.AdmissionBlocksLowerBound != "0" || s.Stats().QueuedEvents != 0 {
		t.Fatal("never-used log ledger changed")
	}
	return s.Close()
}
func TestLedgerBootstrapPartialPrefixOwnerAndSecondRestart(t *testing.T) {
	for _, family := range []string{"metric", "software", "log"} {
		for _, prefix := range []int{0, 1, 16, 2048, 2064, 4096} {
			t.Run(family+strconv.Itoa(prefix), func(t *testing.T) {
				cfg := queueTestConfig(t)
				files, locked, key, binding, lockName := ledgerBootstrapFixture(t, cfg, family)
				stageLedgerBootstrap(t, cfg, files, locked, key, binding, lockName)
				for _, file := range files {
					if err := os.WriteFile(filepath.Join(cfg.Directory, file.Name), file.Data, 0600); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.WriteFile(filepath.Join(cfg.Directory, lockName), locked[:prefix], 0600); err != nil {
					t.Fatal(err)
				}
				inode, err := os.Stat(filepath.Join(cfg.Directory, lockName))
				if err != nil {
					t.Fatal(err)
				}
				if err = openLedgerFixture(t, cfg, family); err != nil {
					t.Fatal("prefix recovery failed", err)
				}
				after, err := os.Stat(filepath.Join(cfg.Directory, lockName))
				if err != nil || !os.SameFile(inode, after) {
					t.Fatal("replaced locked inode", err)
				}
				for _, file := range files {
					raw, err := os.ReadFile(filepath.Join(cfg.Directory, file.Name))
					if err != nil || !bytes.Equal(raw, file.Data) {
						t.Fatal("changed initial owner state/key", err)
					}
				}
				if err = openLedgerFixture(t, cfg, family); err != nil {
					t.Fatal("second restart unstable", err)
				}
			})
		}
	}
}
func TestLedgerBootstrapWrongPrefixAndCompletedDamagePreserved(t *testing.T) {
	for _, family := range []string{"metric", "software", "log"} {
		for _, scenario := range []string{"wrong_prefix", "too_long", "unknown", "completed_zero", "completed_partial", "used_pending"} {
			t.Run(family+"_"+scenario, func(t *testing.T) {
				cfg := queueTestConfig(t)
				files, locked, key, binding, lockName := ledgerBootstrapFixture(t, cfg, family)
				stageLedgerBootstrap(t, cfg, files, locked, key, binding, lockName)
				pending, err := os.ReadFile(filepath.Join(cfg.Directory, spoolpublish.BootstrapIntent))
				if err != nil {
					t.Fatal(err)
				}
				if scenario == "completed_zero" || scenario == "completed_partial" || scenario == "used_pending" {
					if err = openLedgerFixture(t, cfg, family); err != nil {
						t.Fatal(err)
					}
					if scenario == "used_pending" {
						if err = os.WriteFile(filepath.Join(cfg.Directory, spoolpublish.BootstrapIntent), pending, 0600); err != nil {
							t.Fatal(err)
						}
					} else {
						size := int64(0)
						if scenario == "completed_partial" {
							size = 16
						}
						if err = os.Truncate(filepath.Join(cfg.Directory, lockName), size); err != nil {
							t.Fatal(err)
						}
					}
				} else {
					name := lockName
					raw := []byte("previous/altered bytes")
					if scenario == "too_long" {
						raw = append(locked, 1)
					}
					if scenario == "unknown" {
						name = "retained.sample"
					}
					if err = os.WriteFile(filepath.Join(cfg.Directory, name), raw, 0600); err != nil {
						t.Fatal(err)
					}
				}
				before := checkpointSnapshot(t, cfg.Directory)
				err = openLedgerFixture(t, cfg, family)
				if err == nil || !reflect.DeepEqual(before, checkpointSnapshot(t, cfg.Directory)) {
					t.Fatal("damaged/used ledger was rebuilt or inspection changed files", err)
				}
			})
		}
	}
}
func TestLedgerBootstrapAuthenticatedActiveCountsRevisionAndScopeRefused(t *testing.T) {
	for _, family := range []string{"metric", "software"} {
		for _, scenario := range []string{"active", "count", "revision", "scope"} {
			t.Run(family+"_"+scenario, func(t *testing.T) {
				cfg := queueTestConfig(t)
				files, _, key, binding, lockName := ledgerBootstrapFixture(t, cfg, family)
				scope := ""
				if family == "software" {
					scope = typedCapacityScope
				}
				domain, _ := capacityBinding(testAgent, recordTestProducer, scope)
				state := capacityState{Scope: scope, Since: time.Now().UTC()}
				revision := uint64(2)
				switch scenario {
				case "active":
					state.Active = true
				case "count":
					at := time.Now().UTC()
					state.LastRejectionAt = &at
					if scope == "" {
						state.RejectedSamples = 1
						state.RejectedValues = 1
					} else {
						state.RejectedSoftware = 1
					}
				case "revision":
					revision = 4
				case "scope":
					domain = "foreign/scope"
				}
				payload, _ := json.Marshal(state)
				a, err := spoolslot.Encode(payload, key, domain, revision)
				if err != nil {
					t.Fatal(err)
				}
				b, err := spoolslot.Encode(payload, key, domain, revision-1)
				if err != nil {
					t.Fatal(err)
				}
				stageLedgerBootstrap(t, cfg, files, append(a, b...), key, binding, lockName)
				before := checkpointSnapshot(t, cfg.Directory)
				err = openLedgerFixture(t, cfg, family)
				if !errors.Is(err, ErrQueueIntegrity) || !reflect.DeepEqual(before, checkpointSnapshot(t, cfg.Directory)) {
					t.Fatal("invalid authenticated initialization state accepted", err)
				}
			})
		}
	}
}
