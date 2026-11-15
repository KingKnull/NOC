package sentinel

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"noc.local/platform/internal/spoolpublish"
)

func TestRenewalPublicationKernelPressure(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires renewal-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	checkPressureMount(t)
	t.Setenv("TMPDIR", pressureRoot)
	for _, operation := range []string{"initial", "issuance", "activation", "identity", "recovery_issuance", "recovery_activation", "recovery_identity"} {
		for _, mode := range []string{"bytes", "inodes"} {
			t.Run(operation+"_"+mode, func(t *testing.T) {
				caseDir := filepath.Join(pressureRoot, "renewal-"+operation+"-"+mode)
				if err := os.Mkdir(caseDir, 0700); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.RemoveAll(caseDir) })
				f, i, p := renewalPublicationFixture(t, false)
				stage := strings.TrimPrefix(operation, "recovery_")
				if stage == "initial" {
					if err := syscall.Unlinkat(int(i.directory.Fd()), "renewal.json"); err != nil {
						t.Fatal(err)
					}
				}
				if stage == "activation" || stage == "identity" {
					if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
						t.Fatal(err)
					}
					p = renewalFixtureReceipt(t, f, i, p)
				}
				if stage == "identity" {
					if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
						t.Fatal(err)
					}
				}
				var bundle identityBundle
				if stage == "identity" {
					_, b, err := p.candidate(f.config, i)
					if err != nil {
						t.Fatal(err)
					}
					bundle = b
				}
				if strings.HasPrefix(operation, "recovery_") {
					raw := []byte(nil)
					target := "renewal.json"
					if stage == "identity" {
						target = "identity.json"
						raw = mustMarshalRenewal(t, bundle)
					} else {
						raw = mustMarshalRenewal(t, p)
					}
					stageRenewalFixture(t, f, i, p, target, raw)
					i.Close()
				}
				before := checkpointSnapshot(t, f.config.IdentityDirectory)
				filled := fillPressureMount(t, caseDir, mode)
				if strings.HasPrefix(operation, "recovery_") {
					current, err := LoadIdentity(f.config)
					if err != nil {
						t.Fatal("complete candidate failed recovery on full tmpfs", err)
					}
					current.Close()
					// A complete candidate requires no new inode or content allocation.
					for name := range before {
						if strings.HasPrefix(name, spoolpublish.Prefix) {
							delete(before, name)
						}
					}
					if stage == "identity" {
						before["identity.json"] = PayloadSHA256(mustMarshalRenewal(t, bundle))
					} else {
						before["renewal.json"] = PayloadSHA256(mustMarshalRenewal(t, p))
					}
					if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
						t.Fatal("completed recovery changed other private files")
					}
				} else {
					var err error
					if stage == "initial" {
						p.Issuance = nil
						err = saveRenewal(i.directory, f.config, i, p, false)
					} else if stage == "identity" {
						err = saveActivatedIdentity(i.directory, f.config, i, p, bundle)
					} else {
						err = saveRenewal(i.directory, f.config, i, p, true)
					}
					if !errors.Is(err, syscall.ENOSPC) {
						t.Fatal("did not expose actual kernel ENOSPC", err)
					}
					if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
						t.Fatal("failed publication left staging or changed credentials")
					}
				}
				releasePressure(t, filled)
				if !strings.HasPrefix(operation, "recovery_") {
					if stage == "initial" {
						if err := saveRenewal(i.directory, f.config, i, p, false); err != nil {
							t.Fatal(err)
						}
					} else if stage == "identity" {
						if err := saveActivatedIdentity(i.directory, f.config, i, p, bundle); err != nil {
							t.Fatal(err)
						}
					} else {
						if err := saveRenewal(i.directory, f.config, i, p, true); err != nil {
							t.Fatal(err)
						}
					}
					i.Close()
				}
				current, err := LoadIdentity(f.config)
				if err != nil {
					t.Fatal(err)
				}
				current.Close()
				stable := checkpointSnapshot(t, f.config.IdentityDirectory)
				current, err = LoadIdentity(f.config)
				if err != nil {
					t.Fatal(err)
				}
				current.Close()
				if !reflect.DeepEqual(stable, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("second restart changed private state")
				}
			})
		}
	}
}
