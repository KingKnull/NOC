package recovery

import (
	"archive/tar"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

func physicalBaseFixture() PhysicalBaseSource {
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	h := strings.Repeat("a", 64)
	entries := []PhysicalFileEntry{{Path: "base-backup", Kind: "directory"}, {"base-backup/PG_VERSION", "file", 3, h}, {"base-backup/backup_label", "file", 10, h}, {"base-backup/backup_manifest", "file", 20, h}, {Path: "base-backup/global", Kind: "directory"}, {"base-backup/global/pg_control", "file", 8192, h}}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return PhysicalBaseSource{SchemaVersion: 1, Kind: "noc.physical-base-source", ID: "40000000-0000-4000-8000-000000000301", Scope: PhysicalBaseScope, Origin: PhysicalOrigin{"/var/tmp/physical-base-fixture-source", "127.0.0.1:35101", "12345678", "40000000-0000-4000-8000-000000000302", "physical_base_fixture"}, DatabaseSchema: dbschema.Current, PostgreSQLVersion: 170011, SourceDirectory: PhysicalDirectory{"/var/tmp/physical-base-fixture-source", 1, 10}, PostmasterPID: 100, PostmasterBootID: "40000000-0000-4000-8000-000000000303", PostmasterStartTicks: 1000, PostmasterStartedAt: at.Add(-time.Minute).Format(time.RFC3339Nano), PostmasterFileStartedAt: at.Add(-time.Minute).Truncate(time.Second).Format(time.RFC3339Nano), StartedAt: at.Format(time.RFC3339Nano), CompletedAt: at.Add(time.Second).Format(time.RFC3339Nano), CapturedBy: "metadata fixture", Reason: "unit fixture; not source capture", WAL: PhysicalWALRange{1, "0/1000000", "0/1000100"}, WALSegmentBytes: 1 << 20, WALObservedBefore: "0/F00000", WALObservedAfter: "0/1000200", ManifestSHA256: h, Inventory: PhysicalFileInventory{1, "noc.physical-base-inventory", entries, inventoryDataBytes(entries)}, BasebackupToolSHA256: h, VerifybackupToolSHA256: h, NormalPrimaryObserved: true, LiveSourceChecked: true, VendorBackupVerified: true}
}

func TestPhysicalBaseSignatureTrustAndLogicalSeparation(t *testing.T) {
	s := physicalBaseFixture()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealPhysicalBase(s, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPhysicalBase(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	if _, err = VerifyBackup(raw, pub, evidence.Hash(raw), time.Now()); err == nil {
		t.Fatal("physical base entered logical domain")
	}
	if _, err = VerifyPhysicalBase(raw, pub, strings.Repeat("f", 64), time.Now()); err == nil {
		t.Fatal("wrong base digest accepted")
	}
	if _, err = SealPhysicalBase(s, key, time.Now().Add(-time.Hour)); err == nil {
		t.Fatal("capture ahead of signer accepted")
	}
	forged := VerifiedPhysicalBase{Payload: s, SHA256: v.SHA256}
	if err = CheckPhysicalBase(context.Background(), "invalid-directory", "invalid-tools", forged); err == nil || strings.Contains(err.Error(), "directory") {
		t.Fatal("unauthenticated wrapper reached file access", err)
	}
	v.Payload.PostmasterStartTicks++
	if _, err = v.Authenticated(); err == nil {
		t.Fatal("changed captured kernel identity accepted")
	}
}

func TestPhysicalBaseSourceBoundsAndCaptureClaims(t *testing.T) {
	for name, mutate := range map[string]func(*PhysicalBaseSource){
		"SQL snapshot claim":       func(s *PhysicalBaseSource) { s.SQLSnapshotClaim = true },
		"release claim":            func(s *PhysicalBaseSource) { s.ReleaseSupported = true },
		"unverified base":          func(s *PhysicalBaseSource) { s.VendorBackupVerified = false },
		"missing kernel ticks":     func(s *PhysicalBaseSource) { s.PostmasterStartTicks = 0 },
		"changed source directory": func(s *PhysicalBaseSource) { s.SourceDirectory.Path = "/var/tmp/other" },
		"unsupported segment size": func(s *PhysicalBaseSource) { s.WALSegmentBytes = 3 << 20 },
		"reversed WAL range":       func(s *PhysicalBaseSource) { s.WAL.StartLSN = s.WAL.EndLSN },
		"lowercase LSN":            func(s *PhysicalBaseSource) { s.WALObservedBefore = "0/f00000" },
		"missing post-capture WAL": func(s *PhysicalBaseSource) { s.WALObservedAfter = "0/F00000" },
		"missing manifest hash":    func(s *PhysicalBaseSource) { s.ManifestSHA256 = strings.Repeat("b", 64) },
		"wrong data total":         func(s *PhysicalBaseSource) { s.Inventory.DataBytes++ },
		"link entry":               func(s *PhysicalBaseSource) { s.Inventory.Entries[1].Kind = "symlink" },
		"traversal":                func(s *PhysicalBaseSource) { s.Inventory.Entries[1].Path = "base-backup/../other" },
		"future capture":           func(s *PhysicalBaseSource) { s.CompletedAt = s.PostmasterFileStartedAt },
	} {
		t.Run(name, func(t *testing.T) {
			s := physicalBaseFixture()
			mutate(&s)
			if err := s.Validate(); err == nil {
				t.Fatal("invalid physical base accepted")
			}
		})
	}
	for _, value := range []string{"000/1", "0/01", "1/100000000", "100000000/0", "-1/0", "0/"} {
		if _, err := physicalLSN(value); err == nil {
			t.Fatal("noncanonical/overflow LSN accepted", value)
		}
	}
}

func TestPhysicalBaseTreeCensusRejectsAliasesAndIncludesEmptyFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "zero")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := physicalTreeInventory(context.Background(), dir, "base-backup")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[1].Kind != "directory" || entries[2].Bytes != 0 || entries[2].SHA256 != evidence.Hash(nil) {
		t.Fatal("empty physical file/directory omitted", entries)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(file, alias); err != nil {
		t.Fatal(err)
	}
	if _, err = physicalTreeInventory(context.Background(), dir, "base-backup"); err == nil {
		t.Fatal("symlink accepted")
	}
	if err = os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err = os.Link(file, alias); err != nil {
		t.Fatal(err)
	}
	if _, err = physicalTreeInventory(context.Background(), dir, "base-backup"); err == nil {
		t.Fatal("hard-linked file accepted")
	}
	if err = os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = physicalTreeInventory(context.Background(), dir, "base-backup"); err == nil {
		t.Fatal("nonprivate file accepted")
	}
}

func TestPhysicalBaseTarExtractionRefusesUnsafeHeadersAndTruncation(t *testing.T) {
	for _, kind := range []string{"traversal", "symlink", "hardlink", "duplicate", "truncated"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "base")
			if err := os.Mkdir(dest, 0700); err != nil {
				t.Fatal(err)
			}
			f, err := os.CreateTemp(dir, "tar")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			w := tar.NewWriter(f)
			h := &tar.Header{Name: "PG_VERSION", Typeflag: tar.TypeReg, Mode: 0600, Size: 3}
			switch kind {
			case "traversal":
				h.Name = "../escaped"
			case "symlink":
				h.Typeflag = tar.TypeSymlink
				h.Linkname = "/tmp/escaped"
				h.Size = 0
			case "hardlink":
				h.Typeflag = tar.TypeLink
				h.Linkname = "PG_VERSION"
				h.Size = 0
			}
			if err = w.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if h.Size > 0 {
				if _, err = w.Write([]byte("17\n")); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "duplicate" {
				if err = w.WriteHeader(h); err != nil {
					t.Fatal(err)
				}
				w.Write([]byte("17\n"))
			}
			if err = w.Close(); err != nil {
				t.Fatal(err)
			}
			if kind == "truncated" {
				if err = f.Truncate(513); err != nil {
					t.Fatal(err)
				}
			}
			if _, err = f.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			if err = extractPhysicalBaseTar(context.Background(), f, dest); err == nil {
				t.Fatal("unsafe/truncated base tar accepted")
			}
			if _, err = os.Stat(filepath.Join(dir, "escaped")); !os.IsNotExist(err) {
				t.Fatal("tar escaped its destination")
			}
		})
	}
}

func TestPhysicalBaseTarVendorDirectoriesAndAliasDuplicates(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		dir := t.TempDir()
		dest := filepath.Join(dir, "base")
		if err := os.Mkdir(dest, 0700); err != nil {
			t.Fatal(err)
		}
		f, err := os.CreateTemp(dir, "tar")
		if err != nil {
			t.Fatal(err)
		}
		w := tar.NewWriter(f)
		for _, name := range []string{"pg_wal/", "./pg_wal/archive_status/", "./pg_wal/summaries/"} {
			if err = w.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeDir, Mode: 0755}); err != nil {
				t.Fatal(err)
			}
		}
		if duplicate {
			if err = w.WriteHeader(&tar.Header{Name: "pg_wal/archive_status/", Typeflag: tar.TypeDir, Mode: 0700}); err != nil {
				t.Fatal(err)
			}
		}
		if err = w.WriteHeader(&tar.Header{Name: "PG_VERSION", Typeflag: tar.TypeReg, Size: 3, Mode: 0644}); err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write([]byte("17\n")); err != nil {
			t.Fatal(err)
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err = f.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		err = extractPhysicalBaseTar(context.Background(), f, dest)
		f.Close()
		if duplicate {
			if err == nil {
				t.Fatal("vendor/canonical alias duplicate accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal("legitimate PG17 WAL directory headers refused", err)
		}
		for _, name := range []string{"pg_wal/archive_status", "pg_wal/summaries"} {
			info, err := os.Stat(filepath.Join(dest, name))
			if err != nil || info.Mode().Perm() != 0700 {
				t.Fatal("vendor directory not privately extracted", err)
			}
		}
	}
}
