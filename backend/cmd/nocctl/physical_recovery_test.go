package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/recovery"
)

func TestPhysicalCLIPrivateInputsAndExclusiveOutput(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "input")
	if err := os.WriteFile(path, []byte("private fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalPrivateRead(path, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalPrivateRead(path, 2); err == nil {
		t.Fatal("unbounded input accepted")
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalPrivateRead(path, 100); err == nil {
		t.Fatal("public input accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalPrivateRead(alias, 100); err == nil {
		t.Fatal("aliased input accepted")
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalPrivateRead(fifo, 100); err == nil {
		t.Fatal("FIFO input accepted")
	}
	if err := physicalOutput(path); err == nil {
		t.Fatal("existing output accepted")
	}
	if err := physicalOutput(filepath.Join(dir, "new")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := physicalOutput(filepath.Join(dir, "new")); err == nil {
		t.Fatal("public output directory accepted")
	}
}

func TestPhysicalCLISignVerifyAndByteDenials(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name string, raw []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	jsonFile := func(name string, v any) string {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return write(name, raw)
	}
	keyPair := func(label string) (string, string) {
		t.Helper()
		pub, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		private, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		public, err := x509.MarshalPKIXPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		return write(label+"-private.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})), write(label+"-public.pem", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}))
	}
	bundle, inventory, log := []byte("encrypted physical CLI fixture"), []byte("{\"fixture\":true}"), []byte("retained CLI fixture log\n")
	bundlePath, inventoryPath, logPath := write("bundle", bundle), write("inventory", inventory), write("log", log)
	files := []string{"--bundle", bundlePath, "--inventory", inventoryPath, "--recovery-log", logPath}
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	h := strings.Repeat("a", 64)
	s := recovery.PhysicalReferenceSource{PhysicalSnapshot: recovery.PhysicalSnapshot{
		SchemaVersion: 1, Kind: "noc.physical-reference-source", ID: "40000000-0000-4000-8000-000000000201", Scope: recovery.PhysicalScope,
		Origin:       recovery.PhysicalOrigin{Directory: "/var/tmp/physical-cli-fixture-original", Endpoint: "127.0.0.1:35101", ClusterID: "12345678", InstallationID: "40000000-0000-4000-8000-000000000202", Database: "physical_cli_fixture"},
		Target:       recovery.PhysicalTarget{Kind: "time", Value: at.Format(time.RFC3339Nano), Inclusive: true, Timeline: 1},
		BundleSHA256: evidence.Hash(bundle), BundleBytes: int64(len(bundle)), InventorySHA256: evidence.Hash(inventory), InventoryBytes: int64(len(inventory)),
		DatabaseSchema: dbschema.Current, PostgreSQLVersion: 170011, Host: "CLI fixture", Directory: recovery.PhysicalDirectory{Path: "/var/tmp/physical-cli-fixture-reference", Device: 1, Inode: 10}, Endpoint: "127.0.0.1:35102",
		PostmasterPID: 100, PostmasterBootID: "40000000-0000-4000-8000-000000000203", PostmasterStartTicks: 1000, PostmasterStartedAt: at.Add(-time.Minute).Format(time.RFC3339Nano), PostmasterFileStartedAt: at.Add(-time.Minute).Truncate(time.Second).Format(time.RFC3339Nano), ReplayLSN: "0/1000000",
		Log:       recovery.PhysicalRecoveryLog{SHA256: evidence.Hash(log), Bytes: int64(len(log)), StartupPID: 101, BoundaryKind: "before", BoundaryEvent: "commit", BoundaryTime: at.Add(time.Microsecond).Format(time.RFC3339Nano), TargetPaused: true},
		CheckedAt: at.Add(time.Second).Format(time.RFC3339Nano), CheckedBy: "metadata fixture", SourceEndpointUnavailable: true, DataVerified: true, ArtifactBytesVerified: true,
		Workspaces: []recovery.WorkspaceProof{{ID: "40000000-0000-4000-8000-000000000204", Name: "Fixture", State: "active", Version: 1}}, Data: recovery.DatabaseProof{SchemaSHA256: h, Tables: []recovery.TableProof{{Name: "fixture_table", Rows: 1, SHA256: h}}},
	}}
	private, public := keyPair("reference")
	refSource := jsonFile("reference-source.json", s)
	refManifest := filepath.Join(dir, "reference-manifest.json")
	sealArgs := append(append([]string{}, files...), "--source", refSource, "--key", private, "--output", refManifest)
	if err := physicalRecoveryCommand(context.Background(), "physical-reference-seal", sealArgs); err != nil {
		t.Fatal(err)
	}
	refRaw, err := os.ReadFile(refManifest)
	if err != nil {
		t.Fatal(err)
	}
	verifyArgs := append(append([]string{}, files...), "--manifest", refManifest, "--key", public, "--expected-sha256", evidence.Hash(refRaw))
	if err := physicalRecoveryCommand(context.Background(), "physical-reference-verify", verifyArgs); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), "physical-reference-seal", sealArgs); err == nil {
		t.Fatal("CLI overwrote signed reference")
	}
	inspected := recovery.PhysicalInspectionSource{PhysicalSnapshot: s.PhysicalSnapshot, ReferenceID: s.ID, ReferenceSHA256: evidence.Hash(refRaw)}
	inspected.Kind = "noc.physical-inspection-source"
	inspected.ID = "40000000-0000-4000-8000-000000000205"
	inspected.Directory = recovery.PhysicalDirectory{Path: "/var/tmp/physical-cli-fixture-target", Device: 1, Inode: 11}
	inspected.Endpoint = "127.0.0.1:35103"
	inspected.PostmasterPID = 200
	inspected.PostmasterStartTicks = 1001
	trust := []string{"--reference-manifest", refManifest, "--reference-key", public, "--expected-reference-sha256", evidence.Hash(refRaw)}
	targetPrivate, targetPublic := keyPair("inspection")
	targetManifest := filepath.Join(dir, "target-manifest.json")
	targetArgs := append(append(append([]string{}, files...), trust...), "--source", jsonFile("target-source.json", inspected), "--key", targetPrivate, "--output", targetManifest)
	if err := physicalRecoveryCommand(context.Background(), "physical-target-seal", targetArgs); err != nil {
		t.Fatal(err)
	}
	targetRaw, err := os.ReadFile(targetManifest)
	if err != nil {
		t.Fatal(err)
	}
	targetVerify := append(append(append([]string{}, files...), trust...), "--manifest", targetManifest, "--key", targetPublic, "--expected-sha256", evidence.Hash(targetRaw))
	if err := physicalRecoveryCommand(context.Background(), "physical-target-verify", targetVerify); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, append(append([]byte{}, log...), []byte("appended event\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), "physical-target-verify", targetVerify); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inventoryPath, []byte("{\"changed\":true}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), "physical-target-verify", targetVerify); err == nil {
		t.Fatal("signed proof accepted altered inventory")
	}
	if err := os.WriteFile(inventoryPath, inventory, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("truncated"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := physicalRecoveryCommand(context.Background(), "physical-target-verify", targetVerify); err == nil {
		t.Fatal("signed proof accepted truncated log")
	}
	for _, path := range []string{refManifest, targetManifest} {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("signed output is not private", err)
		}
	}
}

func TestPhysicalCLIAuthenticatesReferenceBeforeCredentialRead(t *testing.T) {
	for _, name := range []string{"physical-reference-capture", "physical-reference-seal", "physical-reference-verify", "physical-target-check", "physical-target-seal", "physical-target-verify"} {
		if !isPhysicalRecoveryCommand(name) {
			t.Fatal("physical command missing from main dispatcher", name)
		}
		if err := physicalRecoveryCommand(context.Background(), name, []string{"-h"}); err != nil {
			t.Fatal(err)
		}
		if err := physicalRecoveryCommand(context.Background(), name, nil); err == nil {
			t.Fatal("missing inputs accepted", name)
		}
	}
	if isPhysicalRecoveryCommand("physical-target-promote") {
		t.Fatal("unsupported physical release dispatched")
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "bad-reference")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--bundle", path, "--inventory", path, "--recovery-log", path, "--reference-manifest", path, "--reference-key", path, "--expected-reference-sha256", strings.Repeat("a", 64), "--connection-file", filepath.Join(dir, "missing-credentials"), "--output", filepath.Join(dir, "result")}
	if err := physicalRecoveryCommand(context.Background(), "physical-target-check", args); err == nil || strings.Contains(err.Error(), "unavailable") {
		t.Fatal("credential read preceded invalid reference trust", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "result")); !os.IsNotExist(err) {
		t.Fatal("denied inspection published output")
	}
}
