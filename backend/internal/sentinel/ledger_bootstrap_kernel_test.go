package sentinel

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"noc.local/platform/internal/spoolpublish"
)

func TestLedgerBootstrapKernelRecovery(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires ledger-bootstrap-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	checkPressureMount(t)
	for _, family := range []string{"metric", "software", "log"} {
		for _, op := range []string{"start", "repair", "complete"} {
			for _, mode := range []string{"bytes", "inodes"} {
				t.Run(family+"_"+op+"_"+mode, func(t *testing.T) {
					caseDir := filepath.Join(pressureRoot, "ledger-"+family+"-"+op+"-"+mode)
					if err := os.Mkdir(caseDir, 0700); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { os.RemoveAll(caseDir) })
					cfg := QueueConfig{Directory: filepath.Join(caseDir, "queue"), MaxBytes: 8 << 20, MaxEvents: 100}
					files, locked, key, binding, lockName := ledgerBootstrapFixture(t, cfg, family)
					if op == "start" {
						dir, lock, err := lockedDirectory(cfg.Directory, lockName)
						if err != nil {
							t.Fatal(err)
						}
						lock.Close()
						dir.Close()
					} else {
						stageLedgerBootstrap(t, cfg, files, locked, key, binding, lockName)
						for _, file := range files {
							if err := os.WriteFile(filepath.Join(cfg.Directory, file.Name), file.Data, 0600); err != nil {
								t.Fatal(err)
							}
						}
						if err := os.WriteFile(filepath.Join(cfg.Directory, lockName), locked[:16], 0600); err != nil {
							t.Fatal(err)
						}
						if op == "complete" {
							pending, err := os.ReadFile(filepath.Join(cfg.Directory, spoolpublish.BootstrapIntent))
							if err != nil {
								t.Fatal(err)
							}
							dir, lock, err := lockedDirectory(cfg.Directory, lockName)
							if err != nil {
								t.Fatal(err)
							}
							ok, e := spoolpublish.ResumeLockedBootstrap(dir, lock, lockName, binding, nil, func([]spoolpublish.BootstrapFile, []byte) ([]byte, error) { return key, nil })
							lock.Close()
							dir.Close()
							if !ok || e != nil {
								t.Fatal(e)
							}
							// An authentic completed intent duplicate, before any active session.
							if err = os.WriteFile(filepath.Join(cfg.Directory, spoolpublish.BootstrapIntent), pending, 0600); err != nil {
								t.Fatal(err)
							}
						}
					}
					before := checkpointSnapshot(t, cfg.Directory)
					inode, err := os.Stat(filepath.Join(cfg.Directory, lockName))
					if err != nil {
						t.Fatal(err)
					}
					filled := fillPressureMount(t, caseDir, mode)
					if op == "start" {
						dir, lock, e := lockedDirectory(cfg.Directory, lockName)
						if e != nil {
							t.Fatal(e)
						}
						err = spoolpublish.BeginLockedBootstrap(dir, lock, lockName, binding, files, locked, func([]spoolpublish.BootstrapFile, []byte) ([]byte, error) { return key, nil })
						lock.Close()
						dir.Close()
					} else {
						err = openLedgerFixture(t, cfg, family)
					}
					if op == "complete" {
						if err != nil {
							t.Fatal("complete duplicate could not recover on full filesystem", err)
						}
					} else {
						if !errors.Is(err, syscall.ENOSPC) {
							t.Fatal("did not expose actual kernel ENOSPC", err)
						}
						after := checkpointSnapshot(t, cfg.Directory)
						delete(before, lockName)
						delete(after, lockName)
						if !reflect.DeepEqual(before, after) {
							t.Fatal("failed initialization changed state/key/intent or left partial files")
						}
						prior, e := os.ReadFile(filepath.Join(cfg.Directory, lockName))
						if e != nil || len(prior) > len(locked) || !bytes.Equal(prior, locked[:len(prior)]) {
							t.Fatal("failed append corrupted initial prefix", e)
						}
					}
					releasePressure(t, filled)
					if op == "start" {
						stageLedgerBootstrap(t, cfg, files, locked, key, binding, lockName)
					}
					if err = openLedgerFixture(t, cfg, family); err != nil {
						t.Fatal("resumption after released pressure failed", err)
					}
					after, err := os.Stat(filepath.Join(cfg.Directory, lockName))
					if err != nil || !os.SameFile(inode, after) {
						t.Fatal("replaced locked inode", err)
					}
					for _, file := range files {
						raw, e := os.ReadFile(filepath.Join(cfg.Directory, file.Name))
						if e != nil || !bytes.Equal(raw, file.Data) {
							t.Fatal("changed initial state/key/marker", e)
						}
					}
					t.Logf("actual_kernel_ENOSPC=%s operation=%s exact_initial_prefix_retained=true same_locked_inode=true resumed_initial_state=true", mode, op)
				})
			}
		}
	}
}
