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

func TestApprovedConfigurationKernelPressure(t *testing.T) {
	if os.Getenv("ATLAS_NATIVE_PRESSURE") != "isolated-tmpfs-v1" {
		t.Skip("requires configuration-kernel mode of scripts/run-sentinel-storage-pressure.py")
	}
	checkPressureMount(t)
	t.Setenv("TMPDIR", pressureRoot)
	for _, op := range []string{"initial", "replace", "legacy", "recovery_replace", "recovery_legacy", "duplicate_replace", "duplicate_legacy"} {
		for _, mode := range []string{"bytes", "inodes"} {
			t.Run(op+"_"+mode, func(t *testing.T) {
				caseDir := filepath.Join(pressureRoot, "configuration-"+op+"-"+mode)
				if err := os.Mkdir(caseDir, 0700); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.RemoveAll(caseDir) })
				f := newTLSFixture(t)
				c, i := f.enrolledClient(t)
				defer c.Close()
				defer i.Close()
				domain := strings.TrimPrefix(strings.TrimPrefix(op, "recovery_"), "duplicate_")
				revision := "2"
				if domain != "replace" {
					revision = "1"
				}
				response := fixtureApproval(t, f, i, revision)
				if domain == "replace" {
					if err := saveApprovedConfiguration(f.config, i, fixtureApproval(t, f, i, "1"), nil); err != nil {
						t.Fatal(err)
					}
				}
				if domain == "legacy" {
					if err := anonymousPrivateWrite(i.directory, "applied.yaml", []byte(minimalConfig)); err != nil {
						t.Fatal(err)
					}
				}
				state, err := inspectConfigurationCache(f.config, i)
				if err != nil {
					t.Fatal(err)
				}
				raw, err := approvedConfigurationBytes(response)
				if err != nil {
					t.Fatal(err)
				}
				recovering := strings.HasPrefix(op, "recovery_") || strings.HasPrefix(op, "duplicate_")
				if recovering {
					key, binding, e := configurationPublicationAuthority(f.config, i)
					if e != nil {
						t.Fatal(e)
					}
					if _, e = spoolpublish.Prepare(i.directory, "applied.yaml", state.raw, raw, key, binding, MaxApprovedConfigurationBytes); e != nil {
						t.Fatal(e)
					}
					if strings.HasPrefix(op, "duplicate_") {
						if e = atomicPrivateWrite(i.directory, "applied.yaml", raw, true); e != nil {
							t.Fatal(e)
						}
					}
				}
				before := checkpointSnapshot(t, f.config.IdentityDirectory)
				filled := fillPressureMount(t, caseDir, mode)
				if recovering {
					state, err = inspectConfigurationCache(f.config, i)
					if err != nil {
						t.Fatal(err)
					}
					if err = saveApprovedConfiguration(f.config, i, state.response, state.raw); err != nil {
						t.Fatal("complete candidate failed on full tmpfs", err)
					}
					for name := range before {
						if strings.HasPrefix(name, spoolpublish.Prefix) {
							delete(before, name)
						}
					}
					before["applied.yaml"] = PayloadSHA256(raw)
					if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
						t.Fatal("recovery changed unrelated files")
					}
				} else {
					err = saveApprovedConfiguration(f.config, i, response, state.raw)
					if !errors.Is(err, syscall.ENOSPC) {
						t.Fatal("actual kernel ENOSPC missing", err)
					}
					if !reflect.DeepEqual(before, checkpointSnapshot(t, f.config.IdentityDirectory)) {
						t.Fatal("failed publication mutated prior state")
					}
				}
				releasePressure(t, filled)
				state, err = inspectConfigurationCache(f.config, i)
				if err != nil {
					t.Fatal(err)
				}
				if err = saveApprovedConfiguration(f.config, i, response, state.raw); err != nil {
					t.Fatal("post-pressure retry failed", err)
				}
				state, err = inspectConfigurationCache(f.config, i)
				if err != nil || state.legacy || state.candidate != nil || state.response.Revision != revision {
					t.Fatal("post-pressure cache invalid", err)
				}
				stable := checkpointSnapshot(t, f.config.IdentityDirectory)
				i.Close()
				reopened, err := LoadIdentity(f.config)
				if err != nil {
					t.Fatal(err)
				}
				reopened.Close()
				if !reflect.DeepEqual(stable, checkpointSnapshot(t, f.config.IdentityDirectory)) {
					t.Fatal("reopen changed settled state")
				}
			})
		}
	}
}
