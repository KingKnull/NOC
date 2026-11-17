package neighbordelivery

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func validConfig(t *testing.T) (Config, string) {
	t.Helper()
	dir := scratch(t)
	i := fixtureIdentity("https://atlas.example")
	c := Config{SchemaVersion: 1, WorkspaceID: i.WorkspaceID, ProfileID: i.ProfileID, ProfileVersion: i.ProfileVersion, Profile: i.Profile, ProfileHash: i.ProfileHash, Binding: i.Binding, CaptureSeconds: 1, MaxFrames: 100, MaxBytes: 64 << 10, MaxFrameBytes: 9216, RunCycles: 1, DrainLimit: 10, SpoolDirectory: filepath.Join(dir, "spool"), SpoolMaxRecords: 20, SpoolMaxBytes: 8 << 20, Destination: Destination{Origin: i.Origin, CredentialFile: filepath.Join(dir, "credential"), TimeoutSeconds: 5}}
	return c, filepath.Join(dir, "config.json")
}

func TestProtectedConfigStrictBoundsAndExactProfileHash(t *testing.T) {
	c, path := validConfig(t)
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	actual, err := LoadConfig(path)
	if err != nil || !same(actual, c) {
		t.Fatal("valid protected configuration rejected", err)
	}
	for _, test := range []struct {
		name   string
		mutate func(*Config)
		raw    []byte
	}{
		{"wrong_profile_hash", func(c *Config) { c.ProfileHash = "bad" }, nil},
		{"unbound_local_chassis", func(c *Config) { c.Binding.LocalChassis.Value = "different" }, nil},
		{"invalid_profile_version", func(c *Config) { c.ProfileVersion = 3 }, nil},
		{"relative_credential", func(c *Config) { c.Destination.CredentialFile = "relative" }, nil},
		{"insecure_transport", func(c *Config) { c.Destination.Origin = "http://127.0.0.1" }, nil},
		{"embedded_credential", func(c *Config) { c.Destination.Origin = "https://secret@atlas.example" }, nil},
		{"capture_overflow", func(c *Config) { c.CaptureSeconds = int(^uint(0) >> 1) }, nil},
		{"unbounded_run", func(c *Config) { c.RunCycles = 101 }, nil},
		{"capture_budget", func(c *Config) { c.MaxBytes = 129 << 10 }, nil},
		{"duplicate_key", nil, append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"schema_version":1}`)...)},
		{"unknown_insecure_field", nil, append(append([]byte(nil), raw[:len(raw)-1]...), []byte(`,"insecure_skip_verify":true}`)...)},
		{"invalid_utf8", nil, bytes.Replace(raw, []byte("Lab"), []byte{'L', 0xff, 'b'}, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			var candidate Config
			_ = json.Unmarshal(raw, &candidate)
			next := test.raw
			if test.mutate != nil {
				test.mutate(&candidate)
				next, _ = json.Marshal(candidate)
			}
			if err := os.WriteFile(path, next, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConfig(path); !errors.Is(err, ErrConfig) {
				t.Fatal("unsafe configuration accepted", err)
			}
		})
	}
}

func TestProtectedConfigSymlinkHardlinkModesAndParentBinding(t *testing.T) {
	c, path := validConfig(t)
	raw, _ := json.Marshal(c)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); !errors.Is(err, ErrConfig) {
		t.Fatal("public configuration accepted", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := path + ".link"
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); !errors.Is(err, ErrConfig) {
		t.Fatal("hardlinked configuration accepted", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(link); !errors.Is(err, ErrConfig) {
		t.Fatal("symlink configuration accepted", err)
	}
	parentLink := filepath.Join(scratch(t), "parent")
	if err := os.Symlink(filepath.Dir(path), parentLink); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(filepath.Join(parentLink, "config.json")); !errors.Is(err, ErrConfig) {
		t.Fatal("symlink ancestor accepted", err)
	}
	if err := os.Chmod(filepath.Dir(path), 0770); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); !errors.Is(err, ErrConfig) {
		t.Fatal("writable foreign parent accepted", err)
	}
}
