package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

func physicalReferenceFixture() PhysicalReferenceSource {
	at := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	h := strings.Repeat("a", 64)
	return PhysicalReferenceSource{PhysicalSnapshot{
		SchemaVersion: 1, Kind: "noc.physical-reference-source", ID: "40000000-0000-4000-8000-000000000101", Scope: PhysicalScope,
		Origin:       PhysicalOrigin{Directory: "/var/tmp/physical-fixture-source", Endpoint: "127.0.0.1:35101", ClusterID: "12345678", InstallationID: "40000000-0000-4000-8000-000000000102", Database: "physical_fixture"},
		Target:       PhysicalTarget{Kind: "time", Value: at.Format(time.RFC3339Nano), Inclusive: true, Timeline: 1},
		BundleSHA256: h, BundleBytes: 64, InventorySHA256: h, InventoryBytes: 64, DatabaseSchema: dbschema.Current, PostgreSQLVersion: 170011, Host: "fixture-host",
		Directory: PhysicalDirectory{Path: "/var/tmp/physical-fixture-reference", Device: 1, Inode: 10}, Endpoint: "127.0.0.1:35102", PostmasterPID: 100, PostmasterStartedAt: at.Add(-time.Minute).Format(time.RFC3339Nano), ReplayLSN: "0/1000000",
		PostmasterFileStartedAt: at.Add(-time.Minute).Truncate(time.Second).Format(time.RFC3339Nano),
		PostmasterBootID:        "40000000-0000-4000-8000-000000000105", PostmasterStartTicks: 12345,
		Log:       PhysicalRecoveryLog{SHA256: h, Bytes: 64, StartupPID: 101, BoundaryKind: "before", BoundaryEvent: "commit", BoundaryTime: at.Add(time.Microsecond).Format(time.RFC3339Nano), TargetPaused: true},
		CheckedAt: at.Add(time.Second).Format(time.RFC3339Nano), CheckedBy: "explicit metadata fixture", SourceEndpointUnavailable: true, DataVerified: true, ArtifactBytesVerified: true,
		Workspaces: []WorkspaceProof{{ID: "40000000-0000-4000-8000-000000000103", Name: "Fixture", State: "active", Version: 1}}, Data: DatabaseProof{SchemaSHA256: h, Tables: []TableProof{{Name: "fixture_table", Rows: 1, SHA256: h}}},
	}}
}
func clonePhysicalFixture(t *testing.T, s PhysicalReferenceSource) PhysicalReferenceSource {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	var out PhysicalReferenceSource
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func signedPhysicalFixture(t *testing.T) (VerifiedPhysicalReference, ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := SealPhysicalReference(physicalReferenceFixture(), key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPhysicalReference(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return v, pub, key
}

func TestPhysicalReferenceSignaturesAndLogicalDomainSeparation(t *testing.T) {
	v, pub, key := signedPhysicalFixture(t)
	if _, err := v.Authenticated(); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyBackup(v.raw, pub, v.SHA256, time.Now()); err == nil {
		t.Fatal("physical reference entered logical backup domain")
	}
	if _, err := VerifyPhysicalReference(v.raw, pub, strings.Repeat("f", 64), time.Now()); err == nil {
		t.Fatal("wrong physical reference digest accepted")
	}
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := VerifyPhysicalReference(v.raw, other, v.SHA256, time.Now()); err == nil {
		t.Fatal("wrong reference signer accepted")
	}
	mutated := v
	mutated.Payload = clonePhysicalFixture(t, v.Payload)
	mutated.Payload.Data.Tables[0].SHA256 = strings.Repeat("f", 64)
	if _, err := mutated.Authenticated(); err == nil {
		t.Fatal("modified authenticated data accepted")
	}
	if _, err := (VerifiedPhysicalReference{Payload: v.Payload, SHA256: v.SHA256}).Authenticated(); err == nil {
		t.Fatal("fabricated reference wrapper accepted")
	}
	if _, err := InspectPhysicalTarget(context.Background(), "invalid connection", VerifiedPhysicalReference{Payload: v.Payload, SHA256: v.SHA256}, PhysicalFiles{}); err == nil || strings.Contains(err.Error(), "connection") {
		t.Fatal("reference trust was not checked before routing")
	}
	if _, err := SealPhysicalReference(v.Payload, key, time.Now().Add(-time.Hour)); err == nil {
		t.Fatal("capture ahead of signer accepted")
	}
	if _, err := VerifyPhysicalReference(v.raw, pub, v.SHA256, time.Now().Add(-time.Hour)); err == nil {
		t.Fatal("future signing clock accepted")
	}
	precise := clonePhysicalFixture(t, v.Payload)
	precise.PostmasterStartTicks = ^uint64(0)
	raw, err := SealPhysicalReference(precise, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verified, err := VerifyPhysicalReference(raw, pub, evidence.Hash(raw), time.Now())
	if err != nil || verified.Payload.PostmasterStartTicks != precise.PostmasterStartTicks {
		t.Fatalf("signed kernel ticks lost integer precision: %v", err)
	}
}

func TestPhysicalReferenceBoundsAndBoundarySemantics(t *testing.T) {
	base := physicalReferenceFixture()
	// PostgreSQL creates the PID file before PgStartTime, with substantial
	// initialization between them. These timestamps are not process identities.
	slow := clonePhysicalFixture(t, base)
	at, _ := time.Parse(time.RFC3339Nano, slow.PostmasterStartedAt)
	slow.PostmasterFileStartedAt = at.Add(-30 * time.Second).Truncate(time.Second).Format(time.RFC3339Nano)
	if err := slow.Validate(); err != nil {
		t.Fatalf("valid slow startup refused: %v", err)
	}
	for name, mutate := range map[string]func(*PhysicalReferenceSource){
		"same source directory": func(s *PhysicalReferenceSource) { s.Directory.Path = s.Origin.Directory },
		"same source endpoint":  func(s *PhysicalReferenceSource) { s.Endpoint = s.Origin.Endpoint },
		"host routing":          func(s *PhysicalReferenceSource) { s.Endpoint = "example.net:5432" },
		"noncanonical port":     func(s *PhysicalReferenceSource) { s.Endpoint = "127.0.0.1:035102" },
		"relative directory":    func(s *PhysicalReferenceSource) { s.Directory.Path = "relative" },
		"directory traversal":   func(s *PhysicalReferenceSource) { s.Directory.Path = "/var/tmp/ref/../other" },
		"zero inode":            func(s *PhysicalReferenceSource) { s.Directory.Inode = 0 },
		"missing boot identity": func(s *PhysicalReferenceSource) { s.PostmasterBootID = "" },
		"missing process ticks": func(s *PhysicalReferenceSource) { s.PostmasterStartTicks = 0 },
		"PID-file clock after capture": func(s *PhysicalReferenceSource) {
			s.PostmasterFileStartedAt = time.Now().UTC().Add(time.Hour).Truncate(time.Second).Format(time.RFC3339Nano)
		},
		"missing timeline":              func(s *PhysicalReferenceSource) { s.Target.Timeline = 0 },
		"nanosecond target":             func(s *PhysicalReferenceSource) { s.Target.Value = "2026-11-16T00:00:00.000000001Z" },
		"noncanonical UTC":              func(s *PhysicalReferenceSource) { s.Target.Value = "2026-11-16T00:00:00+00:00" },
		"unsupported target":            func(s *PhysicalReferenceSource) { s.Target.Kind = "xid" },
		"promoted":                      func(s *PhysicalReferenceSource) { s.Log.TargetPaused = false },
		"inclusive before exact commit": func(s *PhysicalReferenceSource) { s.Log.BoundaryTime = s.Target.Value },
		"wrong after commit":            func(s *PhysicalReferenceSource) { s.Log.BoundaryKind = "after" },
		"log budget":                    func(s *PhysicalReferenceSource) { s.Log.Bytes = MaxPhysicalLogBytes + 1 },
		"inventory budget":              func(s *PhysicalReferenceSource) { s.InventoryBytes = MaxPhysicalInventoryBytes + 1 },
		"unverified bytes":              func(s *PhysicalReferenceSource) { s.ArtifactBytesVerified = false },
		"reachable source":              func(s *PhysicalReferenceSource) { s.SourceEndpointUnavailable = false },
		"release":                       func(s *PhysicalReferenceSource) { s.ReleaseSupported = true },
		"wrong schema":                  func(s *PhysicalReferenceSource) { s.DatabaseSchema-- },
		"duplicate table":               func(s *PhysicalReferenceSource) { s.Data.Tables = append(s.Data.Tables, s.Data.Tables[0]) },
		"duplicate workspace":           func(s *PhysicalReferenceSource) { s.Workspaces = append(s.Workspaces, s.Workspaces[0]) },
	} {
		t.Run(name, func(t *testing.T) {
			s := clonePhysicalFixture(t, base)
			mutate(&s)
			if err := s.Validate(); err == nil {
				t.Fatal("invalid physical reference accepted")
			}
		})
	}
	exclusive := clonePhysicalFixture(t, base)
	exclusive.Target.Inclusive = false
	exclusive.Log.BoundaryTime = exclusive.Target.Value
	if err := exclusive.Validate(); err != nil {
		t.Fatal(err)
	}
	after := clonePhysicalFixture(t, base)
	after.Log.BoundaryKind = "after"
	after.Log.BoundaryTime = after.Target.Value
	if err := after.Validate(); err != nil {
		t.Fatal(err)
	}
	named := clonePhysicalFixture(t, base)
	named.Target.Kind = "name"
	named.Target.Value = "after_b"
	named.Log.BoundaryKind = "name"
	named.Log.BoundaryEvent = "restore_point"
	named.Log.BoundaryTime = ""
	if err := named.Validate(); err != nil {
		t.Fatal(err)
	}
	named.Target.Inclusive = false
	if err := named.Validate(); err == nil {
		t.Fatal("ignored named inclusivity accepted")
	}
}

func TestPhysicalKernelStatParsing(t *testing.T) {
	stat := func(comm, ticks string) []byte {
		// Suffix starts at field3; the start time is field22 (suffix index19).
		return []byte("123 (" + comm + ") S " + strings.Repeat("0 ", 18) + ticks + " 0\n")
	}
	for _, comm := range []string{"postgres", "postgres (startup)", "name ) with ( spaces)"} {
		t.Run(comm, func(t *testing.T) {
			value, err := physicalProcessStart(stat(comm, "18446744073709551615"), 123)
			if err != nil || value != ^uint64(0) {
				t.Fatalf("stat process-name parsing or exact uint64 failed: %d %v", value, err)
			}
		})
	}
	for name, raw := range map[string][]byte{
		"wrong PID":          []byte(strings.Replace(string(stat("postgres", "10")), "123", "124", 1)),
		"truncated":          []byte("123 (postgres) S 0"),
		"no comm":            []byte("123 postgres S " + strings.Repeat("0 ", 18) + "10"),
		"zero ticks":         stat("postgres", "0"),
		"negative ticks":     stat("postgres", "-1"),
		"overflow ticks":     stat("postgres", "18446744073709551616"),
		"noncanonical ticks": stat("postgres", "010"),
		"zombie":             []byte(strings.Replace(string(stat("postgres", "10")), ") S ", ") Z ", 1)),
		"oversized":          []byte(strings.Repeat("x", 16385)),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := physicalProcessStart(raw, 123); err == nil {
				t.Fatal("invalid kernel process identity accepted")
			}
		})
	}
}

func TestPhysicalKernelIdentityRejectsChangedOrExitedProcess(t *testing.T) {
	child := exec.Command("/bin/sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { child.Process.Kill(); child.Wait() })
	boot, ticks, err := physicalKernelIdentity(child.Process.Pid)
	if err != nil || ticks == 0 || !evidence.UUID.MatchString(boot) {
		t.Fatalf("actual kernel identity unavailable: %v", err)
	}
	for _, field := range []string{"boot", "ticks"} {
		t.Run(field, func(t *testing.T) {
			b := physicalHostBinding{postmaster: child.Process.Pid, bootID: boot, startTicks: ticks}
			if field == "boot" {
				b.bootID = "40000000-0000-4000-8000-000000000105"
			} else {
				b.startTicks++
			}
			if err := b.recheck(); err == nil || !strings.Contains(err.Error(), "kernel process identity changed") {
				t.Fatalf("changed %s accepted: %v", field, err)
			}
		})
	}
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	child.Wait()
	b := physicalHostBinding{postmaster: child.Process.Pid, bootID: boot, startTicks: ticks}
	if err := b.recheck(); err == nil || !strings.Contains(err.Error(), "kernel process identity changed") {
		t.Fatalf("exited process accepted: %v", err)
	}
	if _, _, err := physicalKernelIdentity(-1); err == nil {
		t.Fatal("negative kernel PID accepted")
	}
}

func physicalInspectionFixture(ref VerifiedPhysicalReference) PhysicalInspectionSource {
	s := ref.Payload.PhysicalSnapshot
	s.Kind = "noc.physical-inspection-source"
	s.ID = "40000000-0000-4000-8000-000000000104"
	s.Directory = PhysicalDirectory{Path: "/var/tmp/physical-fixture-inspection", Device: 1, Inode: 11}
	s.Endpoint = "127.0.0.1:35103"
	s.PostmasterPID = 102
	s.PostmasterStartTicks++
	return PhysicalInspectionSource{s, ref.Payload.ID, ref.SHA256}
}
func TestPhysicalInspectionSignedReferenceBinding(t *testing.T) {
	r, pub, key := signedPhysicalFixture(t)
	s := physicalInspectionFixture(r)
	raw, err := SealPhysicalInspection(s, r, key, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v, err := VerifyPhysicalInspection(raw, pub, evidence.Hash(raw), r, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = v.Authenticated(r); err != nil {
		t.Fatal(err)
	}
	v.Payload.ReferenceSHA256 = strings.Repeat("f", 64)
	if _, err = v.Authenticated(r); err == nil {
		t.Fatal("modified inspection reference accepted")
	}
	if _, err := (VerifiedPhysicalInspection{Payload: s, SHA256: evidence.Hash(raw)}).Authenticated(r); err == nil {
		t.Fatal("fabricated physical inspection accepted")
	}
	for name, mutate := range map[string]func(*PhysicalInspectionSource){
		"same reference directory": func(s *PhysicalInspectionSource) { s.Directory.Path = r.Payload.Directory.Path },
		"same reference inode":     func(s *PhysicalInspectionSource) { s.Directory.Inode = r.Payload.Directory.Inode },
		"same reference endpoint":  func(s *PhysicalInspectionSource) { s.Endpoint = r.Payload.Endpoint },
		"same reference process": func(s *PhysicalInspectionSource) {
			s.PostmasterPID = r.Payload.PostmasterPID
			s.PostmasterStartTicks = r.Payload.PostmasterStartTicks
		},
		"source identity":      func(s *PhysicalInspectionSource) { s.Origin.ClusterID = "999" },
		"target specification": func(s *PhysicalInspectionSource) { s.Target.Timeline++ },
		"replay position":      func(s *PhysicalInspectionSource) { s.ReplayLSN = "0/2000000" },
		"boundary event":       func(s *PhysicalInspectionSource) { s.Log.BoundaryEvent = "abort" },
		"artifact provenance":  func(s *PhysicalInspectionSource) { s.BundleSHA256 = strings.Repeat("b", 64) },
		"target fingerprint": func(s *PhysicalInspectionSource) {
			s.Data.Tables = append([]TableProof(nil), s.Data.Tables...)
			s.Data.Tables[0].Rows++
		},
		"workspace census": func(s *PhysicalInspectionSource) {
			s.Workspaces = append([]WorkspaceProof(nil), s.Workspaces...)
			s.Workspaces[0].Version++
		},
		"other host": func(s *PhysicalInspectionSource) { s.Host = "other-host" },
	} {
		t.Run(name, func(t *testing.T) {
			s := physicalInspectionFixture(r)
			mutate(&s)
			if err := s.Matches(r); err == nil {
				t.Fatal("physical inspection binding mismatch accepted")
			}
		})
	}
}

func TestPhysicalEvidenceFilesRejectUnsafeInputsAndDigestMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact")
	data := []byte("private physical fixture bytes")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalFileHash(context.Background(), path, evidence.Hash(data), 100); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalFileHash(context.Background(), path, strings.Repeat("0", 64), 100); err == nil {
		t.Fatal("wrong bytes accepted")
	}
	if _, err := physicalFileHash(context.Background(), path, evidence.Hash(data), 2); err == nil {
		t.Fatal("oversized bytes accepted")
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalFileHash(context.Background(), link, evidence.Hash(data), 100); err == nil {
		t.Fatal("symlink accepted")
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0600); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if _, err := physicalFileHash(context.Background(), fifo, evidence.Hash(data), 100); err == nil {
		t.Fatal("FIFO accepted")
	}
	if time.Since(started) > time.Second {
		t.Fatal("FIFO without writer blocked")
	}
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	if _, err := physicalFileHash(context.Background(), path, evidence.Hash(data), 100); err == nil {
		t.Fatal("shared evidence accepted")
	}
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := physicalFileHash(ctx, path, evidence.Hash(data), 100); err == nil {
		t.Fatal("cancelled inspection succeeded")
	}
}

func TestPhysicalRetainedArtifactsRequireExactBytesAndCapturedLogPrefix(t *testing.T) {
	dir := t.TempDir()
	files := PhysicalFiles{filepath.Join(dir, "bundle"), filepath.Join(dir, "inventory"), filepath.Join(dir, "log")}
	bundle, inventory, log := []byte("encrypted fixture bundle"), []byte("{\"fixture\":true}"), []byte("captured fixture log\n")
	for path, raw := range map[string][]byte{files.Bundle: bundle, files.Inventory: inventory, files.RecoveryLog: log} {
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := physicalReferenceFixture().PhysicalSnapshot
	s.BundleSHA256, s.BundleBytes = evidence.Hash(bundle), int64(len(bundle))
	s.InventorySHA256, s.InventoryBytes = evidence.Hash(inventory), int64(len(inventory))
	s.Log.SHA256, s.Log.Bytes = evidence.Hash(log), int64(len(log))
	if err := CheckPhysicalArtifacts(context.Background(), s, files); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files.RecoveryLog, append(append([]byte{}, log...), []byte("later log event\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckPhysicalArtifacts(context.Background(), s, files); err != nil {
		t.Fatalf("valid appended log refused: %v", err)
	}
	if err := os.WriteFile(files.RecoveryLog, []byte("altered captured prefix\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckPhysicalArtifacts(context.Background(), s, files); err == nil {
		t.Fatal("altered retained log prefix accepted")
	}
	if err := os.WriteFile(files.RecoveryLog, log[:len(log)-1], 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckPhysicalArtifacts(context.Background(), s, files); err == nil {
		t.Fatal("truncated retained log prefix accepted")
	}
	if err := os.WriteFile(files.RecoveryLog, log, 0600); err != nil {
		t.Fatal(err)
	}
	s.BundleBytes++
	if err := CheckPhysicalArtifacts(context.Background(), s, files); err == nil {
		t.Fatal("wrong declared bundle size accepted")
	}
	s.BundleBytes--
	if err := os.WriteFile(files.Bundle, []byte("altered fixture bundle"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckPhysicalArtifacts(context.Background(), s, files); err == nil {
		t.Fatal("changed bundle bytes accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := CheckPhysicalArtifacts(ctx, s, files); err == nil {
		t.Fatal("cancelled retained-byte verification accepted")
	}
}

func TestPhysicalConnectionRejectsExternalRoutingAndAmbientOverrides(t *testing.T) {
	for _, name := range []string{"PGSERVICE", "PGSERVICEFILE", "PGHOSTADDR", "PGOPTIONS", "PGAPPNAME"} {
		t.Setenv(name, "")
	}
	valid := "postgres://fixture:fixture@127.0.0.1:35432/fixture?sslmode=disable&connect_timeout=5"
	if _, err := physicalConnection(valid); err != nil {
		t.Fatal(err)
	}
	for name, dsn := range map[string]string{
		"remote host":         "postgres://fixture@192.0.2.1:35432/fixture?sslmode=disable",
		"DNS name":            "postgres://fixture@localhost:35432/fixture?sslmode=disable",
		"missing port":        "postgres://fixture@127.0.0.1/fixture?sslmode=disable",
		"service routing":     valid + "&service=other",
		"host override":       valid + "&host=192.0.2.1",
		"SQL options":         valid + "&options=-csearch_path=public",
		"duplicate parameter": valid + "&sslmode=disable",
		"TLS fallback":        "postgres://fixture@127.0.0.1:35432/fixture?sslmode=prefer",
		"unbounded connect":   "postgres://fixture@127.0.0.1:35432/fixture?sslmode=disable&connect_timeout=1000",
		"fragment":            valid + "#other",
		"keyword routing":     "host=127.0.0.1 port=35432 user=fixture dbname=fixture sslmode=disable",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := physicalConnection(dsn); err == nil {
				t.Fatal("unsupported physical routing accepted")
			}
		})
	}
	for _, name := range []string{"PGSERVICE", "PGSERVICEFILE", "PGHOSTADDR", "PGOPTIONS"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "unexpected")
			if _, err := physicalConnection(valid); err == nil {
				t.Fatal("ambient routing accepted")
			}
		})
	}
}
