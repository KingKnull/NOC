package sentinel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"noc.local/platform/internal/spoolpublish"
)

// Stage a complete intent with the real writer. The deliberate second owner
// validation refusal is a fixture boundary, not a production recovery switch.
func stageQueueBootstrap(t *testing.T, cfg QueueConfig, family string, advanced bool) []spoolpublish.BootstrapFile {
	t.Helper()
	key := bytes.Repeat([]byte{0x61}, 32)
	var files []spoolpublish.BootstrapFile
	var binding string
	var validate spoolpublish.BootstrapValidator
	next := uint64(1)
	if advanced {
		next = 2
	}
	if family == "metric" {
		state := queueState{Format: 1, AgentID: testAgent, ProducerID: recordTestProducer, CertificateSHA256: testFingerprint, NextSequence: next, Key: key}
		raw, _ := json.Marshal(state)
		files = []spoolpublish.BootstrapFile{{Name: "state.json", Data: raw}}
		binding = metricBootstrapBinding(testAgent)
		validate = metricBootstrapValidator(testAgent, []string{testFingerprint})
	} else {
		state := recordQueueState{Format: 1, AgentID: testAgent, ProducerID: recordTestProducer, CertificateSHA256: testFingerprint, CaptureCertificates: []string{testFingerprint}, NextSequence: next, Key: key}
		raw, _ := json.Marshal(state)
		marker, _ := json.Marshal((&RecordOutbox{state: state}).marker())
		files = []spoolpublish.BootstrapFile{{Name: "state.json", Data: raw}, {Name: "initialized.json", Data: marker}}
		binding = recordBootstrapBinding(testAgent, recordTestProducer)
		validate = recordBootstrapValidator(testAgent, recordTestProducer, []string{testFingerprint})
	}
	dir, lock, err := lockedDirectory(cfg.Directory, "instance.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	defer lock.Close()
	calls := 0
	err = spoolpublish.BeginBootstrap(dir, lock, "instance.lock", binding, files, func(got []spoolpublish.BootstrapFile) ([]byte, error) {
		calls++
		if calls > 1 {
			return nil, ErrQueueIntegrity
		}
		if advanced {
			return key, nil
		}
		return validate(got)
	})
	if !errors.Is(err, ErrQueueIntegrity) || calls != 2 {
		t.Fatal("intent staging fixture failed", err)
	}
	return files
}

func TestQueueBootstrapPartialFilesRealAdmissionAndRestart(t *testing.T) {
	for _, family := range []string{"metric", "software"} {
		for subset := 0; subset < map[string]int{"metric": 2, "software": 4}[family]; subset++ {
			t.Run(family+string(rune('0'+subset)), func(t *testing.T) {
				cfg := queueTestConfig(t)
				files := stageQueueBootstrap(t, cfg, family, false)
				for n, file := range files {
					if subset&(1<<n) != 0 {
						if err := os.WriteFile(filepath.Join(cfg.Directory, file.Name), file.Data, 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				if family == "metric" {
					q, err := OpenOutbox(cfg, testAgent, testFingerprint)
					if err != nil {
						t.Fatal(err)
					}
					if q.ProducerID() != recordTestProducer || q.state.NextSequence != 1 || !bytes.Equal(q.checkpointRaw, files[0].Data) {
						t.Fatal("recreated metric identity/state differs")
					}
					r, err := q.Enqueue(context.Background(), validLocalSample())
					if err != nil || r.Sample.Sequence != "1" {
						t.Fatal("first admission failed", err)
					}
					head, err := q.Next()
					if err != nil {
						t.Fatal(err)
					}
					if err = q.Close(); err != nil {
						t.Fatal(err)
					}
					q, err = OpenOutbox(cfg, testAgent, testFingerprint)
					if err != nil {
						t.Fatal(err)
					}
					defer q.Close()
					again, err := q.Next()
					if err != nil || again.SHA256 != head.SHA256 || q.state.NextSequence != 2 {
						t.Fatal("restart changed metric original", err)
					}
					if err = q.Acknowledge(again, acceptedReceipt(again)); err != nil {
						t.Fatal(err)
					}
				} else {
					q, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
					if err != nil {
						t.Fatal(err)
					}
					if q.state.NextSequence != 1 || !bytes.Equal(q.checkpointRaw, files[0].Data) {
						t.Fatal("recreated typed state differs")
					}
					r, err := q.Enqueue(context.Background(), recordLocalObservation())
					if err != nil || r.Sequence != "1" {
						t.Fatal("first typed admission failed", err)
					}
					head, err := q.Peek()
					if err != nil {
						t.Fatal(err)
					}
					if err = q.Close(); err != nil {
						t.Fatal(err)
					}
					q, err = OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
					if err != nil {
						t.Fatal(err)
					}
					defer q.Close()
					again, err := q.Peek()
					if err != nil || again.SHA256 != head.SHA256 || q.state.NextSequence != 2 {
						t.Fatal("restart changed typed original", err)
					}
					if err = q.Ack(recordAccepted(again)); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestQueueBootstrapInvalidNeverUsedAuthorityPreserved(t *testing.T) {
	for _, family := range []string{"metric", "software"} {
		for _, scenario := range []string{"advanced", "used_lock", "changed_state", "unknown", "foreign_agent", "missing_completed_state", "missing_legacy_state", "corrupt_seal"} {
			t.Run(family+"_"+scenario, func(t *testing.T) {
				cfg := queueTestConfig(t)
				if scenario == "missing_completed_state" || scenario == "missing_legacy_state" || scenario == "corrupt_seal" {
					if family == "metric" {
						q := openTestOutbox(t, cfg)
						if err := q.Close(); err != nil {
							t.Fatal(err)
						}
					} else {
						q, err := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
						if err != nil {
							t.Fatal(err)
						}
						if err = q.Close(); err != nil {
							t.Fatal(err)
						}
					}
					if scenario == "corrupt_seal" {
						if err := os.WriteFile(filepath.Join(cfg.Directory, spoolpublish.BootstrapComplete), []byte("corrupt"), 0600); err != nil {
							t.Fatal(err)
						}
					} else {
						if err := os.Remove(filepath.Join(cfg.Directory, "state.json")); err != nil {
							t.Fatal(err)
						}
						if scenario == "missing_legacy_state" {
							if err := os.Remove(filepath.Join(cfg.Directory, spoolpublish.BootstrapComplete)); err != nil {
								t.Fatal(err)
							}
						}
					}
				} else {
					stageQueueBootstrap(t, cfg, family, scenario == "advanced")
					switch scenario {
					case "used_lock":
						if err := os.WriteFile(filepath.Join(cfg.Directory, "instance.lock"), []byte("previous accounting"), 0600); err != nil {
							t.Fatal(err)
						}
					case "changed_state":
						if err := os.WriteFile(filepath.Join(cfg.Directory, "state.json"), []byte("newer/corrupt"), 0600); err != nil {
							t.Fatal(err)
						}
					case "unknown":
						if err := os.WriteFile(filepath.Join(cfg.Directory, ".state-legacy.tmp"), []byte("retained"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				agent := testAgent
				if scenario == "foreign_agent" {
					agent = testSource
				}
				before := checkpointSnapshot(t, cfg.Directory)
				if family == "metric" {
					q, err := OpenOutbox(cfg, agent, testFingerprint)
					if q != nil || !errors.Is(err, ErrQueueIntegrity) {
						t.Fatal("invalid bootstrap accepted", err)
					}
				} else {
					q, err := OpenRecordOutbox(cfg, agent, recordTestProducer, testFingerprint, []string{testFingerprint})
					if q != nil || !errors.Is(err, ErrQueueIntegrity) {
						t.Fatal("invalid bootstrap accepted", err)
					}
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, cfg.Directory)) {
					t.Fatal("invalid initialization inspection changed retained files")
				}
			})
		}
	}
}
