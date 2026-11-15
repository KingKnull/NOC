package spoolpublish

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"noc.local/platform/internal/spoolslot"
)

func stageLockedFixture(t *testing.T) (*os.File, *os.File, []BootstrapFile, []byte, LockedBootstrapValidator) {
	t.Helper()
	dir, lock, files, _, validate := bootstrapFixture(t)
	locked := bytes.Repeat([]byte{0x61}, spoolslot.FileBytes)
	v := func(got []BootstrapFile, raw []byte) ([]byte, error) {
		if !bytes.Equal(raw, locked) {
			return nil, ErrIntegrity
		}
		return validate(got)
	}
	calls := 0
	err := BeginLockedBootstrap(dir, lock, "instance.lock", "fixture", files, locked, func(got []BootstrapFile, raw []byte) ([]byte, error) {
		calls++
		if calls > 1 {
			return nil, ErrIntegrity
		}
		return v(got, raw)
	})
	if !errors.Is(err, ErrIntegrity) || calls != 2 {
		t.Fatal("staging fixture failed", err)
	}
	return dir, lock, files, locked, v
}
func TestLockedBootstrapExactPrefixAndSameInode(t *testing.T) {
	for _, prefix := range []int{0, 1, 16, 2048, 2064, 4095, 4096} {
		t.Run(strconv.Itoa(prefix), func(t *testing.T) {
			dir, lock, files, locked, v := stageLockedFixture(t)
			for _, file := range files {
				put(t, dir, file.Name, file.Data)
			}
			if _, err := lock.WriteAt(locked[:prefix], 0); err != nil {
				t.Fatal(err)
			}
			inode, err := lock.Stat()
			if err != nil {
				t.Fatal(err)
			}
			if ok, err := ResumeLockedBootstrap(dir, lock, "instance.lock", "fixture", nil, v); !ok || err != nil {
				t.Fatal("prefix recovery failed", err)
			}
			after, err := lock.Stat()
			if err != nil || !os.SameFile(inode, after) || after.Size() != int64(len(locked)) {
				t.Fatal("replaced/truncated inode", err)
			}
			got, err := read(dir, "instance.lock", spoolslot.FileBytes)
			if err != nil || !bytes.Equal(got, locked) {
				t.Fatal("recovery changed initial bytes", err)
			}
			if err = VerifyBootstrap(dir, "fixture", testKey, "instance.lock"); err != nil {
				t.Fatal(err)
			}
			if err = VerifyBootstrap(dir, "fixture", testKey, "other.lock"); !errors.Is(err, ErrIntegrity) {
				t.Fatal("seal accepted foreign lock")
			}
			before := snapshot(t, dir)
			if ok, err := ResumeLockedBootstrap(dir, lock, "instance.lock", "fixture", nil, v); ok || err != nil || !reflect.DeepEqual(before, snapshot(t, dir)) {
				t.Fatal("second restart unstable", err)
			}
		})
	}
}
func TestLockedBootstrapBadPrefixOwnerOrCompletedLedgerPreserved(t *testing.T) {
	for _, scenario := range []string{"prefix", "too_long", "unknown", "owner", "legacy_reader", "lock_name", "completed_zero", "completed_partial", "completed_corrupt_seal"} {
		t.Run(scenario, func(t *testing.T) {
			dir, lock, files, locked, v := stageLockedFixture(t)
			for _, file := range files {
				put(t, dir, file.Name, file.Data)
			}
			name := "instance.lock"
			switch scenario {
			case "prefix":
				put(t, dir, name, []byte("foreign/used prefix"))
			case "too_long":
				put(t, dir, name, append(locked, 1))
			case "unknown":
				put(t, dir, "old.sample", []byte("retained original"))
			case "owner":
				v = func([]BootstrapFile, []byte) ([]byte, error) { return nil, ErrIntegrity }
			case "legacy_reader":
				v = nil
			case "lock_name":
				name = "other.lock"
			default:
				if ok, err := ResumeLockedBootstrap(dir, lock, name, "fixture", nil, v); !ok || err != nil {
					t.Fatal(err)
				}
				if scenario == "completed_corrupt_seal" {
					put(t, dir, BootstrapComplete, []byte("corrupt"))
				} else {
					size := int64(0)
					if scenario == "completed_partial" {
						size = 16
					}
					if err := lock.Truncate(size); err != nil {
						t.Fatal(err)
					}
				}
			}
			before := snapshot(t, dir)
			var err error
			if scenario[:min(len(scenario), 9)] == "completed" {
				err = VerifyBootstrap(dir, "fixture", testKey, "instance.lock")
			} else {
				_, err = ResumeLockedBootstrap(dir, lock, name, "fixture", nil, v)
			}
			if !errors.Is(err, ErrIntegrity) || !reflect.DeepEqual(before, snapshot(t, dir)) {
				t.Fatal("invalid recovery changed state", err)
			}
		})
	}
}
func TestLockedBootstrapSealPendingCannotRepairMissingCompletedLedger(t *testing.T) {
	dir, lock, files, locked, v := stageLockedFixture(t)
	pending, err := os.ReadFile(filepath.Join(dir.Name(), BootstrapIntent))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := ResumeLockedBootstrap(dir, lock, "instance.lock", "fixture", nil, v); !ok || err != nil {
		t.Fatal(err)
	}
	put(t, dir, BootstrapIntent, pending)
	if err = lock.Truncate(16); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	if ok, err := ResumeLockedBootstrap(dir, lock, "instance.lock", "fixture", nil, v); ok || !errors.Is(err, ErrIntegrity) || !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("completion seal allowed prefix rebuild", err)
	}
	_ = files
	_ = locked
}
