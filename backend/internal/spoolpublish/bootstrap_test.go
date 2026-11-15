package spoolpublish

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

func bootstrapFixture(t *testing.T) (*os.File, *os.File, []BootstrapFile, []byte, BootstrapValidator) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "queue")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(path, "instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lock.Close(); dir.Close() })
	files := []BootstrapFile{{"state.json", []byte("fixture initial state")}, {"initialized.json", []byte("fixture marker")}, {"buffer.key", testKey}}
	validate := func(got []BootstrapFile) ([]byte, error) {
		if !reflect.DeepEqual(got, files) {
			return nil, ErrIntegrity
		}
		return testKey, nil
	}
	i := bootstrapIntent{Format: 1, Binding: "fixture", Files: files}
	body, _ := json.Marshal(i)
	i.MAC = bootstrapMAC("pending", body, testKey)
	raw, _ := json.Marshal(i)
	return dir, lock, files, raw, validate
}
func put(t *testing.T, dir *os.File, name string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir.Name(), name), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestBootstrapPartialFilesAndCompleteCleanup(t *testing.T) {
	for subset := 0; subset < 8; subset++ {
		t.Run(string(rune('0'+subset)), func(t *testing.T) {
			dir, lock, files, raw, validate := bootstrapFixture(t)
			put(t, dir, BootstrapIntent, raw)
			for n, file := range files {
				if subset&(1<<n) != 0 {
					put(t, dir, file.Name, file.Data)
				}
			}
			if subset == 7 {
				put(t, dir, BootstrapComplete, sealedIntent(raw, "fixture", testKey))
			}
			before := snapshot(t, dir)
			if ok, err := ResumeBootstrap(dir, lock, "instance.lock", "fixture", validate); !ok || err != nil {
				t.Fatal("resume failed", err)
			}
			if err := VerifyBootstrap(dir, "fixture", testKey); err != nil {
				t.Fatal(err)
			}
			for _, file := range files {
				got, err := read(dir, file.Name, bootstrapLimit)
				if err != nil || !bytes.Equal(got, file.Data) {
					t.Fatal("initial file differs", file.Name, err)
				}
				if prior, existed := before[file.Name]; existed && snapshot(t, dir)[file.Name] != prior {
					t.Fatal("retained file changed")
				}
			}
			after := snapshot(t, dir)
			if _, exists := after[BootstrapIntent]; exists {
				t.Fatal("pending remains")
			}
			if ok, err := ResumeBootstrap(dir, lock, "instance.lock", "fixture", validate); ok || err != nil || !reflect.DeepEqual(after, snapshot(t, dir)) {
				t.Fatal("second restart changed state", err)
			}
		})
	}
}

func TestBootstrapInvalidOrPreviouslyUsedStatePreserved(t *testing.T) {
	for _, scenario := range []string{"foreign", "mac", "duplicate_json", "truncated", "unknown", "record", "changed_file", "lock_used", "lock_replaced", "seal_missing_file", "seal_changed", "symlink", "hardlink", "permissions", "owner_rejects"} {
		t.Run(scenario, func(t *testing.T) {
			dir, lock, files, raw, validate := bootstrapFixture(t)
			put(t, dir, BootstrapIntent, raw)
			binding := "fixture"
			switch scenario {
			case "foreign":
				binding = "other"
			case "mac":
				raw[len(raw)-3] ^= 1
				put(t, dir, BootstrapIntent, raw)
			case "duplicate_json":
				put(t, dir, BootstrapIntent, append([]byte(`{"format":1,`), raw[1:]...))
			case "truncated":
				put(t, dir, BootstrapIntent, raw[:20])
			case "unknown":
				put(t, dir, ".publish-legacy", []byte("unknown"))
			case "record":
				put(t, dir, "00000000000000000001.sample", []byte("retained original"))
			case "changed_file":
				put(t, dir, "state.json", []byte("newer or corrupt"))
			case "lock_used":
				put(t, dir, "instance.lock", []byte("prior accounting"))
			case "lock_replaced":
				if err := os.Rename(filepath.Join(dir.Name(), "instance.lock"), filepath.Join(dir.Name(), "prior-lock")); err != nil {
					t.Fatal(err)
				}
				put(t, dir, "instance.lock", nil)
			case "seal_missing_file":
				put(t, dir, BootstrapComplete, sealedIntent(raw, binding, testKey))
			case "seal_changed":
				put(t, dir, BootstrapComplete, []byte("corrupt seal"))
			case "symlink":
				put(t, dir, "state.json", files[0].Data)
				if err := os.Remove(filepath.Join(dir.Name(), BootstrapIntent)); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("state.json", filepath.Join(dir.Name(), BootstrapIntent)); err != nil {
					t.Fatal(err)
				}
			case "hardlink":
				if err := os.Link(filepath.Join(dir.Name(), BootstrapIntent), filepath.Join(dir.Name(), "linked")); err != nil {
					t.Fatal(err)
				}
			case "permissions":
				if err := os.Chmod(filepath.Join(dir.Name(), BootstrapIntent), 0644); err != nil {
					t.Fatal(err)
				}
			case "owner_rejects":
				validate = func([]BootstrapFile) ([]byte, error) { return nil, ErrIntegrity }
			}
			before := snapshot(t, dir)
			if ok, err := ResumeBootstrap(dir, lock, "instance.lock", binding, validate); ok || !errors.Is(err, ErrIntegrity) {
				t.Fatal("invalid bootstrap admitted", err)
			}
			if !reflect.DeepEqual(before, snapshot(t, dir)) {
				t.Fatal("invalid inspection mutated state")
			}
		})
	}
}

func TestBootstrapBeginSealAndLegacy(t *testing.T) {
	dir, lock, files, _, validate := bootstrapFixture(t)
	if err := BeginBootstrap(dir, lock, "instance.lock", "fixture", files, validate); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBootstrap(dir, "fixture", testKey); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	if err := BeginBootstrap(dir, lock, "instance.lock", "fixture", files, validate); !errors.Is(err, ErrIntegrity) || !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("reinitialized completed directory", err)
	}
	for _, scenario := range []string{"foreign-binding", "foreign-key", "corrupt", "duplicate-json", "legacy"} {
		t.Run(scenario, func(t *testing.T) {
			dir, lock, files, _, validate := bootstrapFixture(t)
			if err := BeginBootstrap(dir, lock, "instance.lock", "fixture", files, validate); err != nil {
				t.Fatal(err)
			}
			binding, key := "fixture", testKey
			switch scenario {
			case "foreign-binding":
				binding = "other"
			case "foreign-key":
				key = bytes.Repeat([]byte{0x43}, 32)
			case "corrupt":
				put(t, dir, BootstrapComplete, []byte("corrupt"))
			case "duplicate-json":
				raw, err := read(dir, BootstrapComplete, bootstrapLimit)
				if err != nil {
					t.Fatal(err)
				}
				put(t, dir, BootstrapComplete, append([]byte(`{"format":1,`), raw[1:]...))
			case "legacy":
				if err := os.Remove(filepath.Join(dir.Name(), BootstrapComplete)); err != nil {
					t.Fatal(err)
				}
			}
			before := snapshot(t, dir)
			err := VerifyBootstrap(dir, binding, key)
			if (err == nil) != (scenario == "legacy") || !reflect.DeepEqual(before, snapshot(t, dir)) {
				t.Fatal("seal/legacy validation incorrect", err)
			}
		})
	}
}
