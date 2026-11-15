package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

// This test cannot write to a host filesystem: the existing mount guard requires
// the runner-owned, unprivileged, bounded tmpfs with no network or capabilities.
func TestCheckpointKernelRecovery(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires checkpoint-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	checkPressureMount(t)
	for _, family := range []string{"metric", "software"} {
		operations := []string{"repair", "candidate"}
		if family == "software" {
			operations = append(operations, "ack")
		}
		for _, operation := range operations {
			for _, mode := range []string{"bytes", "inodes"} {
				t.Run(family+"_"+operation+"_"+mode, func(t *testing.T) {
					caseDir := filepath.Join(pressureRoot, family+"-"+operation+"-"+mode)
					if err := os.Mkdir(caseDir, 0700); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { os.RemoveAll(caseDir) })
					cfg := QueueConfig{Directory: filepath.Join(caseDir, "queue"), MaxBytes: 8 << 20, MaxEvents: 100}
					var metric *Outbox
					var typed *RecordOutbox
					var err error
					open := func() {
						if family == "metric" {
							metric, err = OpenOutbox(cfg, testAgent, testFingerprint)
						} else {
							typed, err = OpenRecordOutbox(cfg, testAgent, recordTestProducer, testFingerprint, []string{testFingerprint})
						}
					}
					closeQueue := func() {
						if metric != nil {
							err = metric.Close()
						} else if typed != nil {
							err = typed.Close()
						}
						if err != nil {
							t.Fatal(err)
						}
					}
					enqueue := func() {
						if metric != nil {
							_, err = metric.Enqueue(context.Background(), validLocalSample())
						} else {
							_, err = typed.Enqueue(context.Background(), recordLocalObservation())
						}
						if err != nil {
							t.Fatal(err)
						}
					}
					state := func() []byte {
						if metric != nil {
							return append([]byte(nil), metric.checkpointRaw...)
						}
						return append([]byte(nil), typed.checkpointRaw...)
					}
					open()
					if err != nil {
						t.Fatal(err)
					}
					enqueue()
					prior := state()
					enqueue()
					next := state()
					key := []byte(nil)
					binding := ""
					suffix := ".sample"
					if metric != nil {
						key = append(key, metric.state.Key...)
						binding = metric.checkpointBinding()
					} else {
						key = append(key, typed.state.Key...)
						binding = typed.checkpointBinding()
						suffix = ".record"
					}
					if operation == "ack" {
						prior = next
						head, e := typed.Peek()
						if e != nil {
							t.Fatal(e)
						}
						receipt := recordAccepted(head)
						s := typed.state
						s.LastAcknowledged = 1
						s.LastReceipt = &receipt
						next, err = json.Marshal(s)
						if err != nil {
							t.Fatal(err)
						}
					}
					closeQueue()
					if err = os.WriteFile(filepath.Join(cfg.Directory, "state.json"), prior, 0600); err != nil {
						t.Fatal(err)
					}
					if operation != "repair" {
						prepareCheckpoint(t, cfg.Directory, prior, next, key, binding)
					}
					before := checkpointSnapshot(t, cfg.Directory)
					filled := fillPressureMount(t, caseDir, mode)
					open()
					if operation == "repair" {
						if metric != nil || typed != nil || !errors.Is(err, syscall.ENOSPC) {
							t.Fatal("recovery requiring a new inode did not report actual kernel ENOSPC", err)
						}
						after := checkpointSnapshot(t, cfg.Directory)
						delete(before, "instance.lock")
						delete(after, "instance.lock")
						if !reflect.DeepEqual(before, after) {
							t.Fatal("failed recovery changed original/state or left truncated candidate")
						}
					} else {
						if err != nil {
							t.Fatal("complete candidate could not reconcile on full tmpfs", err)
						}
						closeQueue()
					}
					releasePressure(t, filled)
					open()
					if err != nil {
						t.Fatal("restart after released pressure failed", err)
					}
					defer closeQueue()
					after := checkpointSnapshot(t, cfg.Directory)
					count := 2
					if operation == "ack" {
						count = 1
					}
					for name, hash := range before {
						if filepath.Ext(name) != suffix {
							continue
						}
						if operation == "ack" && name == "00000000000000000001.record" {
							if _, exists := after[name]; exists {
								t.Fatal("confirmed acknowledged head not removed")
							}
							continue
						}
						if after[name] != hash {
							t.Fatal("kernel recovery changed unacknowledged ciphertext")
						}
					}
					if metric != nil {
						if metric.state.NextSequence != 3 || metric.Stats().Events != count {
							t.Fatal("metric recovery sequence/count wrong")
						}
						r, e := metric.Enqueue(context.Background(), validLocalSample())
						if e != nil || r.Sample.Sequence != "3" {
							t.Fatal("metric next sequence reused", e)
						}
					} else {
						if typed.state.NextSequence != 3 || typed.Stats().Events != count || (operation == "ack") != (typed.state.LastAcknowledged == 1) {
							t.Fatal("typed recovery sequence/count/receipt wrong")
						}
						r, e := typed.Enqueue(context.Background(), recordLocalObservation())
						if e != nil || r.Sequence != "3" {
							t.Fatal("typed next sequence reused", e)
						}
					}
					t.Logf("actual_kernel_ENOSPC=%s operation=%s failed_repair_preserves_state=%t complete_candidate_recovery=%t exact_unacknowledged_ciphertext=true next_sequence=3", mode, operation, operation == "repair", operation != "repair")
				})
			}
		}
	}
}
