package spoolpublish

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var testKey = bytes.Repeat([]byte{0x42}, 32)

func setup(t *testing.T) (*os.File, []byte, []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	dir, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dir.Close() })
	prior, next := []byte("previous checkpoint"), []byte("next checkpoint")
	if err = os.WriteFile(filepath.Join(path, "state.json"), prior, 0600); err != nil {
		t.Fatal(err)
	}
	return dir, prior, next
}
func snapshot(t *testing.T, dir *os.File) map[string]string {
	t.Helper()
	result := map[string]string{}
	entries, err := os.ReadDir(dir.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		path := filepath.Join(dir.Name(), entry.Name())
		if entry.Type()&os.ModeSymlink != 0 {
			link, e := os.Readlink(path)
			if e != nil {
				t.Fatal(e)
			}
			result[entry.Name()] = "symlink:" + link
			continue
		}
		raw, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		result[entry.Name()] = hash(raw)
	}
	return result
}

func TestCandidateReadOnlyInspectionAndExactCommit(t *testing.T) {
	dir, prior, next := setup(t)
	c, err := Prepare(dir, "state.json", prior, next, testKey, "fixture", 1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Name()) > 255 {
		t.Fatal("candidate name exceeds filesystem bounds")
	}
	before := snapshot(t, dir)
	got, err := Inspect(dir, "state.json", prior, testKey, "fixture", 1024)
	if err != nil || got == nil || got.Duplicate() || !bytes.Equal(got.Bytes(), next) || !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("inspection mutated or misclassified candidate", err)
	}
	if err = got.Commit(); err != nil {
		t.Fatal(err)
	}
	if raw, e := read(dir, "state.json", 1024); e != nil || !bytes.Equal(raw, next) {
		t.Fatal("committed checkpoint differs", e)
	}
	if c, err = Inspect(dir, "state.json", next, testKey, "fixture", 1024); err != nil || c != nil {
		t.Fatal("finished candidate remains", err)
	}
}

func TestCandidateAuthenticatedDuplicateOnlyRemovesCandidate(t *testing.T) {
	dir, prior, next := setup(t)
	c, err := Prepare(dir, "state.json", prior, next, testKey, "fixture", 1024)
	if err != nil {
		t.Fatal(err)
	}
	// Explicit fixture for a durable destination plus a matching candidate.
	if err = os.WriteFile(filepath.Join(dir.Name(), "state.json"), next, 0600); err != nil {
		t.Fatal(err)
	}
	verified, err := Inspect(dir, "state.json", next, testKey, "fixture", 1024)
	if err != nil || !verified.Duplicate() {
		t.Fatal("matching duplicate not recognized", err)
	}
	if err = verified.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir.Name(), c.Name())); !os.IsNotExist(err) {
		t.Fatal("verified duplicate not removed")
	}
	if raw, e := read(dir, "state.json", 1024); e != nil || !bytes.Equal(raw, next) {
		t.Fatal("duplicate removed checkpoint", e)
	}
}

func TestCandidateMalformedForeignAndChangedStatePreserved(t *testing.T) {
	for _, scenario := range []string{"key", "binding", "target", "base", "body", "truncated", "symlink", "hardlink", "permissions", "multiple", "version", "mac", "current_symlink", "current_hardlink", "limit"} {
		t.Run(scenario, func(t *testing.T) {
			dir, prior, next := setup(t)
			c, err := Prepare(dir, "state.json", prior, next, testKey, "fixture", 1024)
			if err != nil {
				t.Fatal(err)
			}
			current, key, binding, target, limit := prior, testKey, "fixture", "state.json", 1024
			path := filepath.Join(dir.Name(), c.Name())
			switch scenario {
			case "key":
				key = bytes.Repeat([]byte{0x43}, 32)
			case "binding":
				binding = "foreign"
			case "target":
				target = "other.json"
			case "base":
				current = []byte("different current checkpoint")
				err = os.WriteFile(filepath.Join(dir.Name(), target), current, 0600)
			case "body":
				err = os.WriteFile(path, []byte("corrupt candidate"), 0600)
			case "truncated":
				err = os.Truncate(path, 0)
			case "symlink":
				err = os.Remove(path)
				if err == nil {
					err = os.Symlink(filepath.Join(dir.Name(), target), path)
				}
			case "hardlink":
				err = os.Link(path, filepath.Join(dir.Name(), "extra-link"))
			case "permissions":
				err = os.Chmod(path, 0644)
			case "multiple":
				var n string
				n, err = stagingName(target, prior, []byte("other candidate"), key, binding)
				if err == nil {
					err = os.WriteFile(filepath.Join(dir.Name(), n), []byte("other candidate"), 0600)
				}
			case "version":
				err = os.Rename(path, strings.Replace(path, ".replace-v1~", ".replace-v2~", 1))
			case "mac":
				err = os.Rename(path, path[:len(path)-1]+map[bool]string{true: "b", false: "a"}[path[len(path)-1] == 'a'])
			case "current_symlink":
				err = os.Rename(filepath.Join(dir.Name(), target), filepath.Join(dir.Name(), "outside"))
				if err == nil {
					err = os.Symlink(filepath.Join(dir.Name(), "outside"), filepath.Join(dir.Name(), target))
				}
			case "current_hardlink":
				err = os.Link(filepath.Join(dir.Name(), target), filepath.Join(dir.Name(), "linked-state"))
			case "limit":
				limit = 1
			}
			if err != nil {
				t.Fatal(err)
			}
			before := snapshot(t, dir)
			if c, e := Inspect(dir, target, current, key, binding, limit); c != nil || !errors.Is(e, ErrIntegrity) {
				t.Fatal("invalid candidate admitted", e)
			}
			if !reflect.DeepEqual(before, snapshot(t, dir)) {
				t.Fatal("failed inspection changed retained files")
			}
		})
	}
}

func TestCandidateCommitRechecksFenceAndPrepareRefusesCompetingWriter(t *testing.T) {
	dir, prior, next := setup(t)
	c, err := Prepare(dir, "state.json", prior, next, testKey, "fixture", 1024)
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	if _, err = Prepare(dir, "state.json", prior, []byte("another"), testKey, "fixture", 1024); !errors.Is(err, ErrIntegrity) {
		t.Fatal("competing candidate created", err)
	}
	if !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("competing write mutated state")
	}
	if err = os.WriteFile(filepath.Join(dir.Name(), "state.json"), []byte("concurrently changed"), 0600); err != nil {
		t.Fatal(err)
	}
	before = snapshot(t, dir)
	if !errors.Is(c.Commit(), ErrIntegrity) || !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("commit bypassed current-state fence")
	}
}

func TestCandidateInvalidInputCannotCreateStaging(t *testing.T) {
	dir, prior, next := setup(t)
	before := snapshot(t, dir)
	for _, target := range []string{"", ".", "..", "../state", "a/b", "state~json", strings.Repeat("a", 33)} {
		if _, err := Prepare(dir, target, prior, next, testKey, "fixture", 1024); !errors.Is(err, ErrIntegrity) {
			t.Fatalf("unsafe target admitted %q", target)
		}
	}
	for _, value := range []struct {
		prior, next, key []byte
		binding          string
		limit            int
	}{{nil, next, testKey, "fixture", 1024}, {prior, nil, testKey, "fixture", 1024}, {prior, next, nil, "fixture", 1024}, {prior, next, testKey, "", 1024}, {prior, next, testKey, "fixture", 0}, {prior, next, testKey, "fixture", 1<<20 + 1}} {
		if _, err := Prepare(dir, "state.json", value.prior, value.next, value.key, value.binding, value.limit); !errors.Is(err, ErrIntegrity) {
			t.Fatal("invalid metadata admitted", err)
		}
	}
	if !reflect.DeepEqual(before, snapshot(t, dir)) {
		t.Fatal("invalid prepare created staging")
	}
}
