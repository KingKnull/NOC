package sentinel

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"noc.local/platform/internal/logcollector"
	"noc.local/platform/internal/spoolpublish"
)

func TestBootstrapKernelRecovery(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires bootstrap-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	checkPressureMount(t)
	for _, family := range []string{"metric", "software", "log"} {
		for _, mode := range []string{"bytes", "inodes"} {
			t.Run(family+"_"+mode, func(t *testing.T) {
				caseDir := filepath.Join(pressureRoot, "bootstrap-"+family+"-"+mode)
				if err := os.Mkdir(caseDir, 0700); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.RemoveAll(caseDir) })
				cfg := QueueConfig{Directory: filepath.Join(caseDir, "queue"), MaxBytes: 8 << 20, MaxEvents: 100}
				opts := logcollector.Options{Directory: cfg.Directory, SourceID: testSource, MaxBytes: 8 << 20, MaxEvents: 100}
				if family != "log" {
					stageQueueBootstrap(t, cfg, family, false)
				} else {
					dir, lock, err := lockedDirectory(cfg.Directory, ".collector.lock")
					if err != nil {
						t.Fatal(err)
					}
					state := struct {
						Format    string                           `json:"format"`
						SourceID  string                           `json:"source_id"`
						Namespace string                           `json:"namespace"`
						Positions map[string]logcollector.Position `json:"positions"`
						Active    map[string]string                `json:"active"`
					}{"noc/log-collector-state/v1", testSource, testAgent, map[string]logcollector.Position{}, map[string]string{}}
					raw, _ := json.Marshal(state)
					key := bytes.Repeat([]byte{0x61}, 32)
					calls := 0
					err = spoolpublish.BeginBootstrap(dir, lock, ".collector.lock", "aether/logcollector/bootstrap/v1\x00"+testSource+"\x00", []spoolpublish.BootstrapFile{{Name: "buffer.key", Data: key}, {Name: "state.json", Data: raw}}, func([]spoolpublish.BootstrapFile) ([]byte, error) {
						calls++
						if calls > 1 {
							return nil, ErrQueueIntegrity
						}
						return key, nil
					})
					lock.Close()
					dir.Close()
					if err == nil || calls != 2 {
						t.Fatal("log intent fixture not staged", err)
					}
				}
				before := checkpointSnapshot(t, cfg.Directory)
				filled := fillPressureMount(t, caseDir, mode)
				var err error
				if family == "metric" {
					q, e := OpenOutbox(cfg, testAgent, testFingerprint)
					err = e
					if q != nil {
						q.Close()
						t.Fatal("full-filesystem recovery unexpectedly succeeded")
					}
				} else if family == "software" {
					q, e := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
					err = e
					if q != nil {
						q.Close()
						t.Fatal("full-filesystem recovery unexpectedly succeeded")
					}
				} else {
					s, e := logcollector.Open(opts)
					err = e
					if s != nil {
						s.Close()
						t.Fatal("full-filesystem recovery unexpectedly succeeded")
					}
				}
				if !errors.Is(err, syscall.ENOSPC) {
					t.Fatal("recovery did not report actual kernel ENOSPC", err)
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, cfg.Directory)) {
					t.Fatal("failed recovery changed intent/key/state/lock")
				}
				releasePressure(t, filled)
				if family == "metric" {
					q, e := OpenOutbox(cfg, testAgent, testFingerprint)
					if e != nil {
						t.Fatal(e)
					}
					if q.state.NextSequence != 1 || q.state.ProducerID != recordTestProducer {
						t.Fatal("metric bootstrap changed identity")
					}
					if e = q.Close(); e != nil {
						t.Fatal(e)
					}
				} else if family == "software" {
					q, e := OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
					if e != nil {
						t.Fatal(e)
					}
					if q.state.NextSequence != 1 || q.state.LastReceipt != nil {
						t.Fatal("typed bootstrap advanced state")
					}
					if e = q.Close(); e != nil {
						t.Fatal(e)
					}
				} else {
					s, e := logcollector.Open(opts)
					if e != nil {
						t.Fatal(e)
					}
					if s.Stats().QueuedEvents != 0 {
						t.Fatal("log bootstrap fabricated events")
					}
					if e = s.Close(); e != nil {
						t.Fatal(e)
					}
				}
				t.Logf("actual_kernel_ENOSPC=%s failed_recovery_preserved=true resumed_exact_never_used_identity=true", mode)
			})
		}
	}
}
