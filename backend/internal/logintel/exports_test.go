package logintel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedExportSurvivesRestartAndRetainsScopedBytes(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	scope := Scope{WorkspaceID: "10000000-0000-4000-8000-000000000001", Sites: []string{"site-one", "site-two"}}
	id := protectedTestID(100)
	data := []byte("timestamp,message\r\n2026-11-14T12:00:00Z,normalized export\r\n")
	if err := j.SaveExport(ctx, scope, id, data); err != nil {
		t.Fatal(err)
	}
	if err := j.SaveExport(ctx, scope, id, data); err != nil {
		t.Fatal("identical export retry failed", err)
	}
	path, _ := j.exportPath(scope.WorkspaceID, id)
	ciphertext, err := os.ReadFile(path)
	if err != nil || bytes.Contains(ciphertext, data) {
		t.Fatal("export was stored in plaintext")
	}
	reopened := protectedTestJournal(t, opts)
	got, err := reopened.ReadExport(ctx, scope, id)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("restart changed scoped export", err)
	}
	for _, denied := range []Scope{{WorkspaceID: scope.WorkspaceID, Sites: []string{"site-one"}}, {WorkspaceID: "10000000-0000-4000-8000-000000000002"}} {
		if _, err := j.ReadExport(ctx, denied, id); !errors.Is(err, ErrEventNotFound) {
			t.Fatal("export broadened current authorization", err)
		}
	}
	if err := j.SaveExport(ctx, scope, id, []byte("changed")); !errors.Is(err, ErrIdentityConflict) {
		t.Fatal("export identity reused for changed bytes", err)
	}
	usage, err := reopened.Usage(ctx)
	if err != nil || usage.ExportEvents != 1 || usage.Events != 0 || usage.EvidenceEvents != 0 || usage.Bytes != usage.ExportBytes {
		t.Fatalf("export quota mixed event/evidence counts %+v %v", usage, err)
	}
}

func TestProtectedExportQuotaOversizeAndDeletion(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	opts.MaxExportEvents = 1
	j := protectedTestJournal(t, opts)
	scope := Scope{WorkspaceID: "10000000-0000-4000-8000-000000000001", Sites: []string{"site-one"}}
	id := protectedTestID(100)
	if err := j.SaveExport(ctx, scope, id, []byte("bounded export")); err != nil {
		t.Fatal(err)
	}
	if err := j.SaveExport(ctx, scope, protectedTestID(101), []byte("another")); !errors.Is(err, ErrCapacity) {
		t.Fatal("export count quota bypassed", err)
	}
	if err := j.SaveExport(ctx, scope, protectedTestID(101), bytes.Repeat([]byte{'x'}, MaxSavedExportBytes+1)); !errors.Is(err, ErrSearchBudget) {
		t.Fatal("unbounded export payload accepted", err)
	}
	if err := j.DeleteExport(ctx, Scope{WorkspaceID: scope.WorkspaceID, Sites: []string{"site-two"}}, id); !errors.Is(err, ErrEventNotFound) {
		t.Fatal("foreign site deleted export", err)
	}
	if err := j.DeleteExport(ctx, scope, id); err != nil {
		t.Fatal(err)
	}
	usage, err := j.Usage(ctx)
	if err != nil || usage.ExportEvents != 0 || usage.ExportBytes != 0 || usage.Bytes != 0 {
		t.Fatal("export cleanup left inconsistent quota", err)
	}
}

func TestProtectedExportPendingRetryAndBackupRestore(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	scope := Scope{WorkspaceID: "10000000-0000-4000-8000-000000000001", Sites: []string{"site-one"}}
	id := protectedTestID(100)
	data := []byte(`[{"message":"bounded JSON export"}]`)
	if err := j.SaveExport(ctx, scope, id, data); err != nil {
		t.Fatal(err)
	}
	path, _ := j.exportPath(scope.WorkspaceID, id)
	if err := os.Rename(path, filepath.Join(filepath.Dir(path), ".publish-"+id)); err != nil {
		t.Fatal(err)
	}
	if err := j.SaveExport(ctx, scope, id, data); err != nil {
		t.Fatal("pending export retry failed", err)
	}
	usage, err := j.Usage(ctx)
	if err != nil || usage.ExportEvents != 1 {
		t.Fatal("pending retry duplicated artifact reservation", err)
	}
	backup := privateBackupDestination(t, "backup")
	manifest, err := j.ExportBackup(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	destination := privateBackupDestination(t, "restored")
	if err := RestoreJournalBackup(ctx, backup, destination, manifest.ManifestSHA256, 0); err != nil {
		t.Fatal(err)
	}
	opts.Directory = destination
	restored := protectedTestJournal(t, opts)
	got, err := restored.ReadExport(ctx, scope, id)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatal("backup/restore omitted export artifact", err)
	}
}

func TestProtectedExportIntegrityAndStrictEnvelope(t *testing.T) {
	ctx := context.Background()
	opts := protectedTestOptions(t)
	j := protectedTestJournal(t, opts)
	scope := Scope{WorkspaceID: "10000000-0000-4000-8000-000000000001"}
	id := protectedTestID(100)
	data := []byte("approved bytes")
	if err := j.SaveExport(ctx, scope, id, data); err != nil {
		t.Fatal(err)
	}
	path, _ := j.exportPath(scope.WorkspaceID, id)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 1
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := j.ReadExport(ctx, scope, id); err == nil {
		t.Fatal("modified encrypted artifact accepted")
	}
	artifact := protectedExport{Format: exportFormat, WorkspaceID: scope.WorkspaceID, ID: id, Sites: []string{}, SHA256: evidenceHash(data), DataBase64: "YXBwcm92ZWQgYnl0ZXM="}
	plain, _ := json.Marshal(artifact)
	duplicate := append(append([]byte{}, plain[:len(plain)-1]...), []byte(`,"id":"duplicate"}`)...)
	if _, err := decodeProtectedExport(duplicate, scope.WorkspaceID, id); err == nil {
		t.Fatal("ambiguous export envelope accepted")
	}
}
