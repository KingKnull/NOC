package sentinel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

func TestInitialEnrollmentKernelPressure(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires enrollment-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	checkPressureMount(t)
	t.Setenv("TMPDIR", pressureRoot)
	for _, operation := range []string{"pending", "identity", "cleanup"} {
		for _, mode := range []string{"bytes", "inodes"} {
			t.Run(operation+"_"+mode, func(t *testing.T) {
				caseDir := filepath.Join(pressureRoot, "enrollment-"+operation+"-"+mode)
				if err := os.Mkdir(caseDir, 0700); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.RemoveAll(caseDir) })
				f := newTLSFixture(t)
				f.config.IdentityDirectory = filepath.Join(caseDir, "identity")
				dir, lock, err := lockedDirectory(f.config.IdentityDirectory, "instance.lock")
				if err != nil {
					t.Fatal(err)
				}
				lock.Close()
				dir.Close()
				var pending []byte
				if operation != "pending" {
					f.setMode("enrollment-ambiguous")
					if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err == nil {
						t.Fatal("ambiguous reply reported success")
					}
					pending, err = os.ReadFile(filepath.Join(f.config.IdentityDirectory, "pending.json"))
					if err != nil {
						t.Fatal(err)
					}
					f.setMode("")
					if operation == "cleanup" {
						if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
							t.Fatal(err)
						}
						if err = os.WriteFile(filepath.Join(f.config.IdentityDirectory, "pending.json"), pending, 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				before := checkpointSnapshot(t, f.config.IdentityDirectory)
				filled := fillPressureMount(t, caseDir, mode)
				if operation == "cleanup" {
					i, e := LoadIdentity(f.config)
					if e != nil {
						t.Fatal("complete intent cleanup failed on full filesystem", e)
					}
					if err = i.Close(); err != nil {
						t.Fatal(err)
					}
					delete(before, "pending.json")
				} else {
					_, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host")
					if !errors.Is(err, syscall.ENOSPC) {
						t.Fatal("missing actual kernel ENOSPC", err)
					}
				}
				if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("failed publication altered files or left partial staging")
				}
				releasePressure(t, filled)
				if operation != "cleanup" {
					if _, err = Enroll(context.Background(), f.config, f.tokenFile, "fixture-host"); err != nil {
						t.Fatal("retry failed after pressure release", err)
					}
				}
				i, err := LoadIdentity(f.config)
				if err != nil {
					t.Fatal(err)
				}
				i.Close()
				stable := checkpointSnapshot(t, f.config.IdentityDirectory)
				i, err = LoadIdentity(f.config)
				if err != nil {
					t.Fatal(err)
				}
				i.Close()
				if !reflect.DeepEqual(stable, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("second restart unstable")
				}
			})
		}
	}
}
