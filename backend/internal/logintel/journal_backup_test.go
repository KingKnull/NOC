package logintel

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"
)

func privateBackupDestination(t *testing.T, name string) string {
	t.Helper()
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(parent, name)
}

func TestJournalBackupRestoreIncludesOriginalsAndEvidence(t *testing.T) {
	ctx := context.Background()
	j, opts, scope, ids, metadata := evidenceFixture(t)
	evidenceID := protectedTestID(100)
	bundle, err := j.Preserve(ctx, scope, evidenceID, ids, metadata)
	if err != nil {
		t.Fatal(err)
	}
	backup := privateBackupDestination(t, "backup")
	manifest, err := j.ExportBackup(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.FileCount != "4" || manifest.KeyMaterialIncluded || manifest.ManifestSHA256 == "" {
		t.Fatalf("backup omitted journal/evidence/quota or included keys %+v", manifest)
	}
	verified, err := VerifyJournalBackup(ctx, backup, manifest.ManifestSHA256)
	if err != nil || verified.ContentRoot != manifest.ContentRoot {
		t.Fatal("independent backup verification failed", err)
	}
	restored := privateBackupDestination(t, "restored")
	if err = RestoreJournalBackup(ctx, backup, restored, manifest.ManifestSHA256, 0); err != nil {
		t.Fatal(err)
	}
	opts.Directory = restored
	reopened := protectedTestJournal(t, opts)
	for _, id := range ids {
		got, err := reopened.Get(ctx, scope, id)
		if err != nil || got.RawBase64 == "" {
			t.Fatal("restored source original unavailable", err)
		}
	}
	got, err := reopened.ReadEvidence(ctx, scope, evidenceID)
	if err != nil || !reflect.DeepEqual(got, bundle) {
		t.Fatal("restored evidence bytes/provenance changed", err)
	}
	if err = RestoreJournalBackup(ctx, backup, restored, manifest.ManifestSHA256, 0); err == nil {
		t.Fatal("restore overwrote an existing runtime directory")
	}
	if _, err = j.ExportBackup(ctx, backup); err == nil {
		t.Fatal("backup silently overwrote existing backup")
	}
}

func TestJournalBackupRejectsChangedMissingExtraAndSymlinkFiles(t *testing.T) {
	for _, mutation := range []string{"changed", "missing", "extra", "symlink"} {
		t.Run(mutation, func(t *testing.T) {
			ctx := context.Background()
			j, _, _, _, _ := evidenceFixture(t)
			backup := privateBackupDestination(t, "backup")
			manifest, err := j.ExportBackup(ctx, backup)
			if err != nil {
				t.Fatal(err)
			}
			record := manifest.Files[len(manifest.Files)-1]
			path := filepath.Join(backup, record.Path)
			switch mutation {
			case "changed":
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				raw[len(raw)-1] ^= 1
				if err = os.WriteFile(path, raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "missing":
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "extra":
				if err = os.WriteFile(filepath.Join(backup, "unexpected"), []byte("extra"), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				original, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				outside := filepath.Join(t.TempDir(), "outside")
				if err = os.WriteFile(outside, original, 0600); err != nil {
					t.Fatal(err)
				}
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err = os.Symlink(outside, path); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = VerifyJournalBackup(ctx, backup, manifest.ManifestSHA256); err == nil {
				t.Fatal("invalid backup accepted")
			}
			destination := privateBackupDestination(t, "uncreated")
			if err = RestoreJournalBackup(ctx, backup, destination, manifest.ManifestSHA256, 0); err == nil {
				t.Fatal("invalid backup restored")
			}
			if _, err = os.Lstat(destination); !os.IsNotExist(err) {
				t.Fatal("restore modified destination before validation")
			}
		})
	}
}

func TestJournalBackupRequiresIndependentDigestAndCancellation(t *testing.T) {
	ctx := context.Background()
	j, _, _, _, _ := evidenceFixture(t)
	backup := privateBackupDestination(t, "backup")
	manifest, err := j.ExportBackup(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	for _, digest := range []string{"", evidenceHash([]byte("unrelated manifest"))} {
		if _, err := VerifyJournalBackup(ctx, backup, digest); err == nil {
			t.Fatal("self-trusting manifest accepted without external reference")
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := VerifyJournalBackup(cancelled, backup, manifest.ManifestSHA256); err == nil {
		t.Fatal("backup verifier ignored cancellation")
	}
	if _, err = j.ExportBackup(ctx, filepath.Join(j.opts.Directory, "recursive-backup")); err == nil {
		t.Fatal("recursive backup destination accepted")
	}
}

func BenchmarkJournalPutAtOccupancy(b *testing.B) {
	for _, occupancy := range []int{10, 1000} {
		b.Run(strconv.Itoa(occupancy), func(b *testing.B) {
			directory := b.TempDir()
			if err := os.Chmod(directory, 0700); err != nil {
				b.Fatal(err)
			}
			opts := JournalOptions{Directory: directory, Key: bytes.Repeat([]byte{0x77}, 32), MaxBytes: 1 << 30, MaxEvents: 1000000}
			j, err := NewJournal(opts)
			if err != nil {
				b.Fatal(err)
			}
			ctx := context.Background()
			ws := "10000000-0000-4000-8000-000000000001"
			for i := 0; i < occupancy; i++ {
				event, err := Normalize([]byte("bounded benchmark log"), NormalizeOptions{EventID: protectedTestID(i + 1), WorkspaceID: ws, Site: "site", SourceID: "benchmark", ReceivedAt: timeForBenchmark()})
				if err != nil {
					b.Fatal(err)
				}
				if _, _, err = j.Put(ctx, event); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				event, err := Normalize([]byte("bounded benchmark log"), NormalizeOptions{EventID: protectedTestID(occupancy + i + 1), WorkspaceID: ws, Site: "site", SourceID: "benchmark", ReceivedAt: timeForBenchmark()})
				if err != nil {
					b.Fatal(err)
				}
				if _, _, err = j.Put(ctx, event); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
func timeForBenchmark() time.Time { return time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC) }
