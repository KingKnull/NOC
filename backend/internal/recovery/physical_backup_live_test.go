package recovery

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/db"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/evidence"
)

// All mutations are SQL lab fixtures in newly owned clusters. This exercises
// actual physical recovery; it does not invoke the API/Sentinel or
// substitute fixture signatures for production backup/recovery authorization.
func TestPhysicalWALLiveEncryptedBaseTimeNameTargetsCorruptionAndQuarantine(t *testing.T) {
	if os.Getenv("NOC_TEST_PITR") != "disposable-lab" {
		t.Skip("explicit private physical-WAL launcher absent")
	}
	// Four separately restored targets now each repeat authenticated quarantine,
	// real gate-wait, CLI retry and receipt/audit tamper checks. This is the total
	// disposable fixture budget; individual admission/lock budgets stay bounded.
	budget := 12 * time.Minute
	// Complete review adds four full-artifact hash/signature/capture/check
	// cycles per physical target. This is an explicit total lab budget only;
	// application, lock, connection and individual commissioning limits stay.
	if os.Getenv("NOC_TEST_PHYSICAL_ORIGINAL_REVIEW") == "disposable-lab" {
		budget = 20 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	activeTest := t
	check := func(err error) {
		activeTest.Helper()
		if err != nil {
			activeTest.Fatal(err)
		}
	}
	var settings struct {
		Root                      string         `json:"root"`
		Evidence                  string         `json:"evidence"`
		Helper                    string         `json:"helper"`
		PGBin                     string         `json:"pg_bin"`
		Ports                     map[string]int `json:"ports"`
		Custody                   string         `json:"custody_directory"`
		CLI                       string         `json:"cli"`
		BaseCapture               bool           `json:"base_capture"`
		ArchivePublication        bool           `json:"archive_publication"`
		ExpectedPostgreSQLVersion int            `json:"expected_postgresql_version"`
	}
	raw, err := os.ReadFile(os.Getenv("NOC_PITR_SETTINGS"))
	check(err)
	check(json.Unmarshal(raw, &settings))
	if settings.ExpectedPostgreSQLVersion == 0 {
		settings.ExpectedPostgreSQLVersion = 170011
	}
	if settings.ExpectedPostgreSQLVersion != 170011 && settings.ExpectedPostgreSQLVersion != 170012 {
		activeTest.Fatal("explicit reviewed PostgreSQL patch profile required")
	}
	if filepath.Dir(settings.Root) != "/var/tmp" || !strings.HasPrefix(filepath.Base(settings.Root), "noc-pitr-") || settings.PGBin != "/usr/lib/postgresql/17/bin" || settings.Helper != filepath.Join(settings.Root, "source/scripts/pitr-lab-files.py") {
		activeTest.Fatal("owned literal private launcher settings required")
	}
	if settings.CLI != "" && settings.CLI != filepath.Join(settings.Root, "nocctl") {
		activeTest.Fatal("owned frozen nocctl executable required")
	}
	if settings.ArchivePublication && !settings.BaseCapture {
		activeTest.Fatal("product archive requires product base capture")
	}
	origin, err := url.Parse(os.Getenv("NOC_TEST_ADMIN_URL"))
	check(err)
	if origin.Scheme != "postgres" || origin.Hostname() != "127.0.0.1" || origin.Port() != strconv.Itoa(settings.Ports["source"]) || origin.Path != "/noc_acceptance_lab" || origin.Fragment != "" {
		activeTest.Fatal("dedicated source binding required")
	}
	for key := range origin.Query() {
		if key != "sslmode" && key != "connect_timeout" {
			activeTest.Fatal("unsupported source routing override")
		}
	}
	sequence := 0
	run := func(label string, argv []string, env []string, success bool) []byte {
		activeTest.Helper()
		sequence++
		command := exec.CommandContext(ctx, argv[0], argv[1:]...)
		command.Env = env
		command.WaitDelay = 2 * time.Second
		out, err := command.CombinedOutput()
		name := fmt.Sprintf("command-%02d-%s", sequence, label)
		check(os.WriteFile(filepath.Join(settings.Evidence, name+".log"), out, 0600))
		record, _ := json.Marshal(map[string]any{"argv": argv, "success_expected": success, "succeeded": err == nil})
		check(evidence.Write(filepath.Join(settings.Evidence, name+".json"), record))
		if success && err != nil {
			activeTest.Fatalf("owned %s failed: %s", label, out)
		}
		if !success && err == nil {
			activeTest.Fatal("negative operation unexpectedly succeeded: " + label)
		}
		return out
	}
	stage := func(name string, value any) {
		activeTest.Helper()
		raw, err := json.MarshalIndent(value, "", "  ")
		check(err)
		check(evidence.Write(filepath.Join(settings.Evidence, name+".json"), raw))
		activeTest.Log("PITR_STAGE " + name)
	}
	cliRun := func(label, command string, args []string, success bool) []byte {
		activeTest.Helper()
		var env []string
		for _, value := range os.Environ() {
			key, _, _ := strings.Cut(value, "=")
			if !strings.HasPrefix(key, "NOC_") && !strings.HasPrefix(key, "PG") && key != "GORACE" {
				env = append(env, value)
			}
		}
		// Prove physical commands bypass unrelated deployment secret loading.
		env = append(env, "NOC_DATABASE_URL_FILE="+filepath.Join(settings.Root, "absent-operational-config"), "GORACE=atexit_sleep_ms=0")
		return run("cli-"+label, append([]string{settings.CLI, command}, args...), env, success)
	}
	cliFileArgs := func(files PhysicalFiles) []string {
		return []string{"--bundle", files.Bundle, "--inventory", files.Inventory, "--recovery-log", files.RecoveryLog}
	}
	helper := func(action, expected, bundle string) map[string]any {
		argv := []string{"/usr/bin/python3", settings.Helper, "--root", settings.Root, "--action", action}
		if expected != "" {
			argv = append(argv, "--expected-inventory", expected)
		}
		if bundle != "" {
			argv = append(argv, "--expected-bundle", bundle)
		}
		var result map[string]any
		check(json.Unmarshal(run("files-"+action, argv, os.Environ(), true), &result))
		return result
	}
	admin, err := pgx.Connect(ctx, origin.String())
	check(err)
	defer admin.Close(context.Background())
	var suffix [8]byte
	_, err = rand.Read(suffix[:])
	check(err)
	name := "noc_pitr_" + hex.EncodeToString(suffix[:])
	_, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()+" TEMPLATE template0")
	check(err)
	sourceURL := *origin
	sourceURL.Path = "/" + name
	sourceDSN := sourceURL.String()
	source, err := pgx.Connect(ctx, sourceDSN)
	check(err)
	defer source.Close(context.Background())
	execSQL := func(conn *pgx.Conn, sql string, args ...any) {
		activeTest.Helper()
		_, err := conn.Exec(ctx, sql, args...)
		check(err)
	}
	entries, err := db.Migrations.ReadDir("migrations")
	check(err)
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			raw, err := db.Migrations.ReadFile("migrations/" + entry.Name())
			check(err)
			execSQL(source, string(raw))
		}
	}
	var versions []int
	check(source.QueryRow(ctx, dbschema.CurrentVersionsSQL).Scan(&versions))
	check(dbschema.ValidateCurrentVersions(versions))
	var serverVersion int
	var cluster string
	var timeline int
	var checksum string
	check(source.QueryRow(ctx, "SELECT current_setting('server_version_num')::integer,system_identifier::text FROM pg_control_system()").Scan(&serverVersion, &cluster))
	check(source.QueryRow(ctx, "SELECT timeline_id FROM pg_control_checkpoint()").Scan(&timeline))
	check(source.QueryRow(ctx, "SHOW data_checksums").Scan(&checksum))
	if serverVersion != settings.ExpectedPostgreSQLVersion || checksum != "on" || timeline != 1 {
		activeTest.Fatal("checksummed explicit reviewed PostgreSQL patch/original timeline required")
	}
	owner, err := artifactID()
	check(err)
	execSQL(source, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,'pitr-fixture-person','PITR fixture person','local','pitr-fixture-person')", owner)
	var checkpointOwner string
	if os.Getenv("NOC_TEST_PHYSICAL_QUARANTINE") == "disposable-lab" {
		checkpointOwner, err = artifactID()
		check(err)
		execSQL(source, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,'physical-fixture-admin','Physical fixture administrator','local','physical-fixture-admin')", checkpointOwner)
	}
	workspaces := []string{}
	notes := []string{}
	for i := 0; i < 2; i++ {
		ws, err := artifactID()
		check(err)
		workspaces = append(workspaces, ws)
		incident, err := artifactID()
		check(err)
		note, err := artifactID()
		check(err)
		notes = append(notes, note)
		connector, err := artifactID()
		check(err)
		execSQL(source, "INSERT INTO workspaces(id,name) VALUES($1,$2)", ws, "PITR SQL fixture workspace "+strconv.Itoa(i))
		execSQL(source, `INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,'operator','["East"]')`, owner, ws)
		if checkpointOwner != "" {
			execSQL(source, `INSERT INTO memberships(user_id,workspace_id,role,sites) VALUES($1,$2,'admin','[]')`, checkpointOwner, ws)
		}
		execSQL(source, "INSERT INTO incidents(workspace_id,id,data,version) VALUES($1,$2,$3,1)", ws, incident, []byte(`{"summary":"Disposable point-in-time fixture","site":"East"}`))
		execSQL(source, "INSERT INTO incident_updates(workspace_id,id,incident_id,author,audience,body) VALUES($1,$2,$3,'PITR fixture','restricted','Committed A original')", ws, note, incident)
		execSQL(source, "INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,'{\"name\":\"PITR SQL fixture connector\",\"site\":\"East\"}',1)", ws, connector)
		execSQL(source, "INSERT INTO connector_credentials(connector_id,workspace_id,token_hash) VALUES($1,$2,$3)", connector, ws, evidence.Hash([]byte("disposable fixture credential "+ws)))
	}
	topologyOriginals := seedTopologyBackupHistory(t, ctx, source, workspaces[0])
	execSQL(source, "INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES($1,$2,'PITR fixture CSRF',clock_timestamp()+interval '1 hour')", evidence.Hash([]byte("disposable session fixture")), owner)
	runtimeName := "noc_pitr_runtime_" + hex.EncodeToString(suffix[:])
	runtimeRole := pgx.Identifier{runtimeName}.Sanitize()
	var runtimeSecret [32]byte
	_, err = rand.Read(runtimeSecret[:])
	check(err)
	runtimePassword := hex.EncodeToString(runtimeSecret[:])
	execSQL(source, "CREATE ROLE "+runtimeRole+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE PASSWORD '"+runtimePassword+"'")
	grants, err := db.Migrations.ReadFile("runtime_grants.sql")
	check(err)
	execSQL(source, strings.ReplaceAll(string(grants), "NOC_RUNTIME_ROLE", runtimeRole))
	runtimeSourceURL := sourceURL
	runtimeSourceURL.User = url.UserPassword(runtimeName, runtimePassword)
	runtimeSource, err := pgx.Connect(ctx, runtimeSourceURL.String())
	check(err)
	var sourceSuper, sourceBypass, sourceOwns bool
	check(runtimeSource.QueryRow(ctx, "SELECT r.rolsuper,r.rolbypassrls,d.datdba=r.oid FROM pg_roles r JOIN pg_database d ON d.datname=current_database() WHERE r.rolname=current_user").Scan(&sourceSuper, &sourceBypass, &sourceOwns))
	if sourceSuper || sourceBypass || sourceOwns {
		activeTest.Fatal("source runtime elevated")
	}
	_, err = runtimeSource.Exec(ctx, "SELECT set_config('app.workspace_id',$1,false)", workspaces[0])
	check(err)
	var sourceVisible, sourceHidden int
	check(runtimeSource.QueryRow(ctx, "SELECT count(*) FROM incident_updates WHERE workspace_id=$1", workspaces[0]).Scan(&sourceVisible))
	check(runtimeSource.QueryRow(ctx, "SELECT count(*) FROM incident_updates WHERE workspace_id=$1", workspaces[1]).Scan(&sourceHidden))
	if sourceVisible != 1 || sourceHidden != 0 {
		activeTest.Fatal("source runtime RLS boundary absent")
	}
	check(runtimeSource.Close(ctx))
	fingerprint := func(conn *pgx.Conn) DatabaseProof {
		activeTest.Helper()
		tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
		check(err)
		defer tx.Rollback(context.Background())
		proof, err := FingerprintDatabase(ctx, tx)
		check(err)
		check(tx.Commit(ctx))
		return proof
	}
	stateA := fingerprint(source)
	toolEnv, err := PostgresToolEnv(sourceDSN)
	check(err)
	base := filepath.Join(settings.Root, "base-backup")
	var productBase VerifiedPhysicalBase
	var selectedWALDirectory, selectedWALEnd string
	if settings.BaseCapture {
		// A committed migration must be visible after the capture has actually
		// waited for its schema interlock. This is a disposable ledger fixture,
		// not an applied product migration. Restore it before the real backup.
		migrator, err := pgx.Connect(ctx, sourceDSN)
		check(err)
		migration, err := migrator.Begin(ctx)
		check(err)
		_, err = migration.Exec(ctx, "UPDATE schema_migrations SET version=$1 WHERE version=$2", dbschema.Current+1, dbschema.Current)
		check(err)
		admissionCtx, admissionCancel := context.WithTimeout(ctx, 10*time.Second)
		admissionDone := make(chan error, 1)
		deniedBase := filepath.Join(settings.Root, "concurrent-migration-base-denied")
		go func() {
			_, e := CapturePhysicalBase(admissionCtx, sourceDSN, PhysicalBaseOptions{Directory: deniedBase, PGBin: settings.PGBin, Reason: "Disposable concurrent migration admission fixture"})
			admissionDone <- e
		}()
		blocked := false
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			check(source.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_locks WHERE database=(SELECT oid FROM pg_database WHERE datname=current_database()) AND relation='public.schema_migrations'::regclass AND mode='ShareLock' AND NOT granted)`).Scan(&blocked))
			if blocked {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !blocked {
			admissionCancel()
			migration.Rollback(ctx)
			migrator.Close(ctx)
			<-admissionDone
			t.Fatal("capture did not wait for actual migration interlock")
		}
		check(migration.Commit(ctx))
		check(migrator.Close(ctx))
		admissionErr := <-admissionDone
		admissionCancel()
		_, err = source.Exec(ctx, "UPDATE schema_migrations SET version=$1 WHERE version=$2", dbschema.Current, dbschema.Current+1)
		check(err)
		if admissionErr == nil || !strings.Contains(admissionErr.Error(), fmt.Sprintf("schema %03d", dbschema.Current)) {
			t.Fatal("migration committed during lock wait was not denied by fresh admission", admissionErr)
		}
		for _, p := range []string{deniedBase, deniedBase + ".tar.partial", deniedBase + ".source.json"} {
			if _, err := os.Lstat(p); !os.IsNotExist(err) {
				t.Fatal("unsupported concurrent migration created capture bytes")
			}
		}
		stage("product-base-concurrent-migration-denied", map[string]any{"actual_share_lock_wait": blocked, "committed_unsupported_version_observed": true, "capture_denied_before_files": true, "fixture_schema_restored": true, "production_migration": false})
		var captured PhysicalBaseSource
		if settings.CLI != "" {
			connection := filepath.Join(settings.Root, "cli-base-capture-connection")
			check(os.WriteFile(connection, []byte(sourceURL.String()+"\n"), 0600))
			args := []string{"--directory", base, "--pg-bin", settings.PGBin, "--connection-file", connection, "--reason", "Owned SQL-fixture base capture; not production acceptance"}
			cliRun("base-capture", "physical-base-capture", args, true)
			cliRun("base-repeat-destination-denied", "physical-base-capture", args, false)
		} else {
			captured, err = CapturePhysicalBase(ctx, sourceURL.String(), PhysicalBaseOptions{Directory: base, PGBin: settings.PGBin, Reason: "Owned SQL-fixture base capture; not production acceptance"})
			check(err)
		}
		capturedRaw, err := os.ReadFile(base + ".source.json")
		check(err)
		check(evidence.Strict(capturedRaw, &captured))
		check(evidence.Write(filepath.Join(settings.Evidence, "physical-base-source.json"), capturedRaw))
		public, private, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		manifestPath := filepath.Join(settings.Evidence, "physical-base-manifest.json")
		var manifest []byte
		if settings.CLI != "" {
			privateBytes, err := x509.MarshalPKCS8PrivateKey(private)
			check(err)
			publicBytes, err := x509.MarshalPKIXPublicKey(public)
			check(err)
			privatePath := filepath.Join(settings.Custody, "physical-base-signing-private.pem")
			publicPath := filepath.Join(settings.Evidence, "physical-base-public.pem")
			check(evidence.Write(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateBytes})))
			check(evidence.Write(publicPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicBytes})))
			args := []string{"--directory", base, "--pg-bin", settings.PGBin, "--key", privatePath, "--output", manifestPath}
			cliRun("base-seal", "physical-base-seal", args, true)
			manifest, err = evidence.Read(manifestPath)
			check(err)
			cliRun("base-exclusive-manifest-denied", "physical-base-seal", args, false)
			cliRun("base-verify", "physical-base-verify", []string{"--directory", base, "--pg-bin", settings.PGBin, "--key", publicPath, "--manifest", manifestPath, "--expected-sha256", evidence.Hash(manifest)}, true)
		} else {
			manifest, err = SealPhysicalBase(captured, private, time.Now())
			check(err)
			check(evidence.Write(manifestPath, manifest))
		}
		verified, err := VerifyPhysicalBase(manifest, public, evidence.Hash(manifest), time.Now())
		check(err)
		productBase = verified
		publicJSON, _ := json.Marshal(map[string]string{"public_key_hex": hex.EncodeToString(public), "scope": "temporary lab signer"})
		check(evidence.Write(filepath.Join(settings.Evidence, "physical-base-public-key.json"), publicJSON))
		check(CheckPhysicalBase(ctx, base, settings.PGBin, verified))
		if _, err := CapturePhysicalBase(ctx, sourceURL.String(), PhysicalBaseOptions{Directory: base, PGBin: settings.PGBin, Reason: "Repeat destination refusal fixture"}); err == nil {
			t.Fatal("physical base capture overwrote existing destination")
		}
		unchanged, err := os.ReadFile(base + ".source.json")
		check(err)
		if !bytes.Equal(unchanged, capturedRaw) {
			t.Fatal("repeat capture changed completion source")
		}
		if _, err := os.Lstat(base + ".tar.partial"); !os.IsNotExist(err) {
			t.Fatal("completed capture retained intermediate tar")
		}
		forged := VerifiedPhysicalBase{Payload: captured, SHA256: verified.SHA256}
		if err := CheckPhysicalBase(ctx, "invalid-directory", settings.PGBin, forged); err == nil || strings.Contains(err.Error(), "directory") {
			t.Fatal("physical base trust was not checked before files", err)
		}
		badBase := filepath.Join(settings.Root, "tampered-product-base")
		run("copy-product-base-negative", []string{"/usr/bin/cp", "-a", base, badBase}, os.Environ(), true)
		check(os.WriteFile(filepath.Join(badBase, "PG_VERSION"), []byte("18\n"), 0600))
		if err := CheckPhysicalBase(ctx, badBase, settings.PGBin, verified); err == nil {
			t.Fatal("signed physical base accepted changed actual bytes")
		}
		if settings.CLI != "" {
			cliRun("base-changed-files-denied", "physical-base-verify", []string{"--directory", badBase, "--pg-bin", settings.PGBin, "--key", filepath.Join(settings.Evidence, "physical-base-public.pem"), "--manifest", manifestPath, "--expected-sha256", evidence.Hash(manifest)}, false)
		}
		stage("product-base-capture-and-admission", map[string]any{"source": captured, "manifest_sha256": verified.SHA256, "actual_vendor_verification": true, "changed_base_denied": true, "existing_destination_preserved": true, "authentication_before_files": true, "sql_snapshot_claim": false, "cli_base_commands": settings.CLI != "", "production_release": false})
	} else {
		run("basebackup", []string{filepath.Join(settings.PGBin, "pg_basebackup"), "--pgdata=" + base, "--wal-method=stream", "--checkpoint=fast", "--manifest-checksums=SHA256", "--no-password", "--verbose"}, toolEnv, true)
	}
	run("verify-base", []string{filepath.Join(settings.PGBin, "pg_verifybackup"), "--exit-on-error", base}, os.Environ(), true)
	var baseBoundary string
	check(source.QueryRow(ctx, "SELECT pg_walfile_name(pg_switch_wal())").Scan(&baseBoundary))
	// Get the exact commit clock from PostgreSQL's commit-timestamp store. Wall
	// clocks sampled by the caller cannot define exact inclusivity at a commit.
	commit := func(which string) time.Time {
		activeTest.Helper()
		tx, err := source.Begin(ctx)
		check(err)
		defer tx.Rollback(context.Background())
		var xid string
		check(tx.QueryRow(ctx, "SELECT pg_current_xact_id()::text").Scan(&xid))
		for i, ws := range workspaces {
			if which == "B" {
				_, err = tx.Exec(ctx, "UPDATE incident_updates SET body='Committed B retained original' WHERE workspace_id=$1 AND id=$2", ws, notes[i])
			} else {
				_, err = tx.Exec(ctx, "DELETE FROM incident_updates WHERE workspace_id=$1 AND id=$2", ws, notes[i])
			}
			check(err)
			audit, err := artifactID()
			check(err)
			_, err = tx.Exec(ctx, "INSERT INTO audit_records(workspace_id,id,actor,action,resource_id,data) VALUES($1,$2,'SQL fixture',$3,$4,'{\"fixture\":true}')", ws, audit, "pitr.fixture.commit."+which, notes[i])
			check(err)
			if which == "C" {
				_, err = tx.Exec(ctx, "UPDATE memberships SET active=false WHERE workspace_id=$1 AND user_id=$2", ws, owner)
				check(err)
			}
		}
		check(tx.Commit(ctx))
		var at time.Time
		check(source.QueryRow(ctx, "SELECT pg_xact_commit_timestamp($1::xid)", xid).Scan(&at))
		return at.UTC()
	}
	commitB := commit("B")
	stateB := fingerprint(source)
	restorePoint := "noc_pitr_after_b_" + hex.EncodeToString(suffix[:])
	var pointLSN, requiredSegment string
	check(source.QueryRow(ctx, "SELECT pg_create_restore_point($1)::text", restorePoint).Scan(&pointLSN))
	check(source.QueryRow(ctx, "SELECT pg_walfile_name(pg_switch_wal())").Scan(&requiredSegment))
	pending, err := pgx.Connect(ctx, sourceDSN)
	check(err)
	defer pending.Close(context.Background())
	pendingTx, err := pending.Begin(ctx)
	check(err)
	defer pendingTx.Rollback(context.Background())
	pendingID, err := artifactID()
	check(err)
	_, err = pendingTx.Exec(ctx, "INSERT INTO audit_records(workspace_id,id,actor,action,resource_id) VALUES($1,$2,'SQL fixture','pitr.fixture.uncommitted','never committed')", workspaces[0], pendingID)
	check(err)
	commitC := commit("C")
	stateC := fingerprint(source)
	check(pendingTx.Rollback(ctx))
	var finalSegment string
	check(source.QueryRow(ctx, "SELECT pg_walfile_name(pg_switch_wal())").Scan(&finalSegment))
	deadline := time.Now().Add(25 * time.Second)
	for {
		var failures int
		var last string
		check(source.QueryRow(ctx, "SELECT failed_count,coalesce(last_archived_wal,'') FROM pg_stat_archiver").Scan(&failures, &last))
		if failures != 0 {
			activeTest.Fatal("owned WAL archiver reported failure")
		}
		if _, err := os.Stat(filepath.Join(settings.Root, "wal-complete", finalSegment)); err == nil {
			break
		}
		if time.Now().After(deadline) {
			activeTest.Fatal("final committed WAL did not archive")
		}
		time.Sleep(100 * time.Millisecond)
	}
	var installation string
	check(source.QueryRow(ctx, "SELECT id FROM installation_identity WHERE singleton").Scan(&installation))
	stage("01-committed-source-and-base", map[string]any{"schema_versions": versions, "server_version": serverVersion, "data_checksums": checksum, "cluster_id": cluster, "timeline": timeline, "database": name, "installation_id": installation, "state_a": stateA, "state_b": stateB, "state_c": stateC, "commit_b": commitB, "commit_c": commitC, "restore_point": restorePoint, "restore_point_lsn": pointLSN, "base_boundary_segment": baseBoundary, "required_b_segment": requiredSegment, "final_c_segment": finalSegment, "rolled_back_id": pendingID, "source_runtime_non_owner": true, "source_visible_note_rows": sourceVisible, "source_cross_workspace_note_rows": sourceHidden, "fixture_scope": "SQL records only; no product or native ingestion"})
	// Stop the owned primary. Every subsequent successful target depends on
	// copied base/WAL files; no source streaming connection or live DB fallback.
	run("stop-primary", []string{filepath.Join(settings.PGBin, "pg_ctl"), "-D", filepath.Join(settings.Root, "pg-source"), "-m", "fast", "-t", "15", "stop"}, os.Environ(), true)
	if settings.BaseCapture {
		// Select only the declared complete segment interval into a new private
		// directory. The operational archive and unrelated histories are untouched.
		logID, e := strconv.ParseUint(finalSegment[8:16], 16, 32)
		check(e)
		segmentID, e := strconv.ParseUint(finalSegment[16:24], 16, 32)
		check(e)
		end := (logID << 32) + (segmentID+1)*uint64(productBase.Payload.WALSegmentBytes)
		endLSN := fmt.Sprintf("%X/%X", end>>32, uint32(end))
		selection := filepath.Join(settings.Root, "selected-product-wal")
		selectedWALDirectory, selectedWALEnd = selection, endLSN
		check(os.Mkdir(selection, 0700))
		selectedRange := PhysicalWALRange{productBase.Payload.WAL.Timeline, productBase.Payload.WAL.StartLSN, endLSN}
		names, e := physicalWALSegments(selectedRange, productBase.Payload.WALSegmentBytes)
		check(e)
		for _, name := range names {
			raw, e := os.ReadFile(filepath.Join(settings.Root, "wal-complete", name))
			check(e)
			check(evidence.Write(filepath.Join(selection, name), raw))
		}
		wal, e := CapturePhysicalWAL(ctx, selection, settings.PGBin, productBase, endLSN)
		check(e)
		check(CheckPhysicalWALSource(ctx, selection, settings.PGBin, productBase, wal))
		firstFile := filepath.Join(selection, names[0])
		original, e := os.ReadFile(firstFile)
		check(e)
		changed := append([]byte{}, original...)
		changed[24] ^= 1 // valid layout with a foreign system identifier
		check(os.WriteFile(firstFile, changed, 0600))
		if _, e = CapturePhysicalWAL(ctx, selection, settings.PGBin, productBase, endLSN); e == nil || !strings.Contains(e.Error(), "header/system/timeline/position") {
			t.Fatal("foreign WAL system identifier was accepted", e)
		}
		changed = append([]byte{}, original...)
		startLSN, e := physicalLSN(selectedRange.StartLSN)
		check(e)
		changed[startLSN%uint64(wal.SegmentBytes)+32] ^= 1 // first checkpoint record body, preserving header
		check(os.WriteFile(firstFile, changed, 0600))
		if _, e = CapturePhysicalWAL(ctx, selection, settings.PGBin, productBase, endLSN); e == nil || !strings.Contains(e.Error(), "record integrity") {
			t.Fatal("WAL record corruption was accepted", e)
		}
		check(os.WriteFile(firstFile, original, 0600))
		check(os.Remove(firstFile))
		if _, e = CapturePhysicalWAL(ctx, selection, settings.PGBin, productBase, endLSN); e == nil {
			t.Fatal("missing required WAL segment was accepted")
		}
		check(evidence.Write(firstFile, original))
		check(evidence.Write(filepath.Join(selection, "unexpected.partial"), []byte("lab unknown member")))
		if _, e = CapturePhysicalWAL(ctx, selection, settings.PGBin, productBase, endLSN); e == nil {
			t.Fatal("unknown retained WAL member was accepted")
		}
		check(os.Remove(filepath.Join(selection, "unexpected.partial")))
		check(CheckPhysicalWALSource(ctx, selection, settings.PGBin, productBase, wal))
		stage("product-wal-selection-and-integrity", map[string]any{"source": wal, "actual_record_integrity": true, "foreign_system_denied": true, "corrupt_record_denied": true, "missing_segment_denied": true, "unknown_member_denied": true, "source_stopped": true, "target_proven": false, "production_release": false})
	}

	keyPath := filepath.Join(settings.Root, "physical-storage-key")
	_, err = GenerateStorageKey(keyPath)
	check(err)
	key, err := ReadStorageKey(keyPath)
	check(err)
	if !filepath.IsAbs(settings.Custody) {
		activeTest.Fatal("separate private persistent test-key custody required")
	}
	keyBytes, err := os.ReadFile(keyPath)
	check(err)
	recoveredKeyPath := filepath.Join(settings.Custody, "physical-storage-key")
	check(evidence.Write(recoveredKeyPath, keyBytes))
	var packed, unpacked map[string]any
	var inventoryDigest, bundleDigest string
	cipherPath := filepath.Join(settings.Evidence, "physical-base-and-wal.tar.gz.gpg")
	plainPath := filepath.Join(settings.Root, "bundle.tar.gz")
	var archive VerifiedPhysicalArchive
	archiveDirectory := filepath.Join(settings.Evidence, "product-archive")
	archiveManifestPath := filepath.Join(settings.Evidence, "physical-archive-manifest.json")
	archivePublicPath := filepath.Join(settings.Evidence, "physical-archive-public.pem")
	var archiveArgs []string
	if settings.ArchivePublication {
		options := PhysicalArchiveOptions{Directory: archiveDirectory, PGBin: settings.PGBin, EndLSN: selectedWALEnd, Reason: "Disposable physical product archive; no commissioning or release"}
		baseManifest := filepath.Join(settings.Evidence, "physical-base-manifest.json")
		basePublic := filepath.Join(settings.Evidence, "physical-base-public.pem")
		archiveArgs = []string{"--directory", archiveDirectory, "--base-manifest", baseManifest, "--base-key", basePublic, "--expected-base-sha256", productBase.SHA256, "--storage-key", keyPath, "--pg-bin", settings.PGBin}
		var archiveSource PhysicalArchiveSource
		if settings.CLI != "" {
			args := append(append([]string{}, archiveArgs...), "--base-directory", base, "--wal-directory", selectedWALDirectory, "--end-lsn", selectedWALEnd, "--reason", options.Reason)
			cliRun("archive-publish", "physical-archive-publish", args, true)
			raw, err := evidence.Read(filepath.Join(archiveDirectory, "archive-source.json"))
			check(err)
			check(evidence.Strict(raw, &archiveSource))
			cliRun("archive-repeat-publication-denied", "physical-archive-publish", args, false)
		} else {
			archiveSource, err = ProtectPhysicalArchive(ctx, base, selectedWALDirectory, productBase, key, options)
			check(err)
		}
		public, private, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		privateDER, err := x509.MarshalPKCS8PrivateKey(private)
		check(err)
		publicDER, err := x509.MarshalPKIXPublicKey(public)
		check(err)
		privatePath := filepath.Join(settings.Root, "physical-archive-private.pem")
		check(evidence.Write(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})))
		check(evidence.Write(archivePublicPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})))
		var raw []byte
		if settings.CLI != "" {
			args := append(append([]string{}, archiveArgs...), "--key", privatePath, "--output", archiveManifestPath, "--staging-directory", filepath.Join(settings.Root, "archive-seal-stage"))
			cliRun("archive-seal", "physical-archive-seal", args, true)
			raw, err = evidence.Read(archiveManifestPath)
			check(err)
		} else {
			options.Directory = filepath.Join(settings.Root, "archive-seal-stage")
			check(CheckPhysicalArchiveSource(ctx, archiveDirectory, archiveSource, productBase, key, options))
			raw, err = SealPhysicalArchive(archiveSource, private, time.Now())
			check(err)
			check(evidence.Write(archiveManifestPath, raw))
		}
		archive, err = VerifyPhysicalArchive(raw, public, evidence.Hash(raw), time.Now())
		check(err)
		if settings.CLI != "" {
			args := append(append([]string{}, archiveArgs...), "--key", archivePublicPath, "--manifest", archiveManifestPath, "--expected-sha256", archive.SHA256, "--staging-directory", filepath.Join(settings.Root, "archive-verify-stage"))
			cliRun("archive-verify", "physical-archive-verify", args, true)
			// Invalid independent archive authority must fail before an absent key.
			bad := append([]string{}, args...)
			for i := range bad {
				if i > 0 && bad[i-1] == "--expected-sha256" {
					bad[i] = strings.Repeat("0", 64)
				}
				if i > 0 && bad[i-1] == "--storage-key" {
					bad[i] = filepath.Join(settings.Root, "absent-storage-secret")
				}
				if i > 0 && bad[i-1] == "--staging-directory" {
					bad[i] = filepath.Join(settings.Root, "archive-bad-trust-stage")
				}
			}
			cliRun("archive-authentication-before-secret-denied", "physical-archive-verify", bad, false)
			if _, err := os.Stat(filepath.Join(settings.Root, "archive-bad-trust-stage")); !os.IsNotExist(err) {
				t.Fatal("bad authority created plaintext staging")
			}
		} else {
			options.Directory = filepath.Join(settings.Root, "archive-verify-stage")
			check(CheckPhysicalArchive(ctx, archiveDirectory, archive, productBase, key, options))
		}
		inventoryDigest, bundleDigest = archiveSource.InventorySHA256, archiveSource.ArchiveSHA256
		inventoryBytes, err := os.ReadFile(filepath.Join(archiveDirectory, "archive-inventory.json"))
		check(err)
		check(evidence.Write(filepath.Join(settings.Root, "bundle-inventory.json"), inventoryBytes))
		check(evidence.Write(filepath.Join(settings.Evidence, "bundle-inventory.json"), inventoryBytes))
		packed = map[string]any{"inventory_sha256": inventoryDigest, "bundle_sha256": bundleDigest, "product_publication": true, "base_entries": len(archiveSource.Base.Inventory.Entries), "wal_entries": len(archiveSource.WAL.Entries)}
		input, err := os.Open(filepath.Join(archiveDirectory, "physical.tar.gz.gpg"))
		check(err)
		output, err := os.OpenFile(cipherPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(err)
		_, err = io.Copy(output, input)
		check(err)
		check(output.Sync())
		check(output.Close())
		check(input.Close())
		stage("product-encrypted-archive-publication", map[string]any{"source": archiveSource, "manifest_sha256": archive.SHA256, "base_manifest_sha256": productBase.SHA256, "actual_encryption_and_roundtrip": true, "actual_verified_seal_and_verify_staging": true, "independent_archive_signer": true, "publication_reuse_denied": true, "production_release": false})
	} else {
		packed = helper("pack", "", "")
		inventoryDigest = packed["inventory_sha256"].(string)
		bundleDigest = packed["bundle_sha256"].(string)
		inventoryBytes, err := os.ReadFile(filepath.Join(settings.Root, "bundle-inventory.json"))
		check(err)
		check(evidence.Write(filepath.Join(settings.Evidence, "bundle-inventory.json"), inventoryBytes))
		plain, err := os.Open(plainPath)
		check(err)
		cipher, err := os.OpenFile(cipherPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(err)
		check(runGPG(ctx, "", false, plain, cipher, key))
		check(cipher.Sync())
		check(cipher.Close())
		check(plain.Close())
	}
	check(os.Remove(keyPath))
	if !settings.ArchivePublication {
		check(os.Remove(plainPath))
	}
	check(os.RemoveAll(base))
	check(os.RemoveAll(filepath.Join(settings.Root, "wal-complete")))
	if selectedWALDirectory != "" {
		check(os.RemoveAll(selectedWALDirectory))
	}
	if _, err = ReadStorageKey(keyPath); err == nil {
		activeTest.Fatal("removed physical storage key loaded")
	}
	key = StorageKey{}
	recoveredKey, err := ReadStorageKey(recoveredKeyPath)
	check(err)
	wrongPath := filepath.Join(settings.Root, "wrong-storage-key")
	_, err = GenerateStorageKey(wrongPath)
	check(err)
	wrongKey, err := ReadStorageKey(wrongPath)
	check(err)
	wrongInput, err := os.Open(cipherPath)
	check(err)
	var wrongOutput bytes.Buffer
	if err = runGPG(ctx, "", true, wrongInput, &wrongOutput, wrongKey); err == nil {
		activeTest.Fatal("wrong physical archive key accepted")
	}
	check(wrongInput.Close())
	if settings.ArchivePublication {
		wrongStage := filepath.Join(settings.Root, "archive-wrong-key-stage")
		if err := ExtractPhysicalArchive(ctx, archiveDirectory, archive, productBase, wrongKey, PhysicalArchiveOptions{Directory: wrongStage, PGBin: settings.PGBin}); err == nil {
			t.Fatal("wrong product archive key admitted")
		}
		if _, err := os.Stat(wrongStage); !os.IsNotExist(err) {
			t.Fatal("wrong key created plaintext staging")
		}
		badBundle := filepath.Join(settings.Root, "archive-corrupt-bundle")
		run("copy-product-archive-negative", []string{"/usr/bin/cp", "-a", archiveDirectory, badBundle}, os.Environ(), true)
		path := filepath.Join(badBundle, "physical.tar.gz.gpg")
		raw, err := os.ReadFile(path)
		check(err)
		raw[len(raw)/2] ^= 1
		check(os.WriteFile(path, raw, 0600))
		badStage := filepath.Join(settings.Root, "archive-corrupt-stage")
		if err := ExtractPhysicalArchive(ctx, badBundle, archive, productBase, recoveredKey, PhysicalArchiveOptions{Directory: badStage, PGBin: settings.PGBin}); err == nil {
			t.Fatal("changed product ciphertext admitted")
		}
		if _, err := os.Stat(badStage); !os.IsNotExist(err) {
			t.Fatal("bad ciphertext created staging")
		}
		recoveredDirectory := filepath.Join(settings.Root, "recovered")
		if settings.CLI != "" {
			args := append([]string{}, archiveArgs...)
			for i := range args {
				if i > 0 && args[i-1] == "--storage-key" {
					args[i] = recoveredKeyPath
				}
			}
			args = append(args, "--key", archivePublicPath, "--manifest", archiveManifestPath, "--expected-sha256", archive.SHA256, "--staging-directory", recoveredDirectory)
			cliRun("archive-extract", "physical-archive-extract", args, true)
			before, err := os.ReadFile(filepath.Join(recoveredDirectory, "extraction-source.json"))
			check(err)
			cliRun("archive-existing-extraction-denied", "physical-archive-extract", args, false)
			after, err := os.ReadFile(filepath.Join(recoveredDirectory, "extraction-source.json"))
			check(err)
			if !bytes.Equal(before, after) {
				t.Fatal("existing extraction receipt overwritten")
			}
		} else {
			check(ExtractPhysicalArchive(ctx, archiveDirectory, archive, productBase, recoveredKey, PhysicalArchiveOptions{Directory: recoveredDirectory, PGBin: settings.PGBin}))
		}
		receipt, err := evidence.Read(filepath.Join(recoveredDirectory, "extraction-source.json"))
		check(err)
		check(evidence.Write(filepath.Join(settings.Evidence, "physical-extraction-source.json"), receipt))
		var receiptValue map[string]any
		check(evidence.Strict(receipt, &receiptValue))
		if receiptValue["archive_manifest_sha256"] != archive.SHA256 || receiptValue["release_supported"] != false {
			t.Fatal("extraction receipt lacks authenticated archive/no-release binding")
		}
		unpacked = map[string]any{"exact_inventory_verified": true, "product_extraction": true, "wrong_key_and_ciphertext_denied_before_staging": true, "existing_destination_preserved": true, "independent_archive_manifest_sha256": archive.SHA256}
		stage("product-physical-archive-extraction", map[string]any{"wrong_key_denied": true, "changed_ciphertext_denied": true, "new_private_destination": true, "base_wal_originals_removed_before_extraction": true, "receipt": receiptValue, "production_release": false})
	} else {
		in, err := os.Open(cipherPath)
		check(err)
		recovered, err := os.OpenFile(filepath.Join(settings.Root, "recovered.tar.gz"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		check(err)
		check(runGPG(ctx, "", true, in, recovered, recoveredKey))
		check(recovered.Sync())
		check(recovered.Close())
		check(in.Close())
		run("wrong-inventory", []string{"/usr/bin/python3", settings.Helper, "--root", settings.Root, "--action", "unpack", "--expected-inventory", strings.Repeat("0", 64), "--expected-bundle", bundleDigest}, os.Environ(), false)
		run("wrong-bundle", []string{"/usr/bin/python3", settings.Helper, "--root", settings.Root, "--action", "unpack", "--expected-inventory", inventoryDigest, "--expected-bundle", strings.Repeat("0", 64)}, os.Environ(), false)
		unpacked = helper("unpack", inventoryDigest, bundleDigest)
	}
	recoveredBase := filepath.Join(settings.Root, "recovered/base-backup")
	run("verify-recovered-base", []string{filepath.Join(settings.PGBin, "pg_verifybackup"), "--exit-on-error", recoveredBase}, os.Environ(), true)
	// Actual changed base bytes must be rejected by PostgreSQL's verifier.
	controlPath := filepath.Join(recoveredBase, "global/pg_control")
	controlBytes, err := os.ReadFile(controlPath)
	check(err)
	changed := append([]byte(nil), controlBytes...)
	changed[200] ^= 1
	check(os.WriteFile(controlPath, changed, 0600))
	run("altered-base", []string{filepath.Join(settings.PGBin, "pg_verifybackup"), "--exit-on-error", recoveredBase}, os.Environ(), false)
	check(os.WriteFile(controlPath, controlBytes, 0600))
	run("recheck-recovered-base", []string{filepath.Join(settings.PGBin, "pg_verifybackup"), "--exit-on-error", recoveredBase}, os.Environ(), true)
	for _, profile := range []string{"complete", "missing", "corrupt"} {
		run("copy-wal-"+profile, []string{"/usr/bin/cp", "-a", filepath.Join(settings.Root, "recovered/wal-complete"), filepath.Join(settings.Root, "wal-"+profile)}, os.Environ(), true)
	}
	check(os.Remove(filepath.Join(settings.Root, "wal-missing", requiredSegment)))
	corruptPath := filepath.Join(settings.Root, "wal-corrupt", requiredSegment)
	walBytes, err := os.ReadFile(corruptPath)
	check(err)
	walBytes[len(walBytes)/2] ^= 1
	check(os.WriteFile(corruptPath, walBytes, 0600))
	stage("02-encrypted-recovered-physical-bundle", map[string]any{"packed": packed, "unpacked": unpacked, "wrong_key_rejected": true, "wrong_digests_rejected": true, "altered_base_rejected": true, "original_key_and_plain_bundle_removed": true, "original_base_and_wal_removed": true, "recovered_key_id": recoveredKey.ID(), "private_key_custody": settings.Custody, "production_storage_format": settings.ArchivePublication})
	type targetCase struct {
		name, kind, value, archive string
		inclusive                  bool
		want                       DatabaseProof
		fails                      bool
	}
	cases := []targetCase{
		{"exclusive", "time", commitB.Format("2006-01-02 15:04:05.000000-07:00"), "complete", false, stateA, false},
		{"inclusive", "time", commitB.Format("2006-01-02 15:04:05.000000-07:00"), "complete", true, stateB, false},
		{"named", "name", restorePoint, "complete", true, stateB, false},
		{"after_c", "time", commitC.Format("2006-01-02 15:04:05.000000-07:00"), "complete", true, stateC, false},
		{"missing", "time", commitB.Format("2006-01-02 15:04:05.000000-07:00"), "missing", true, DatabaseProof{}, true},
		{"corrupt", "time", commitB.Format("2006-01-02 15:04:05.000000-07:00"), "corrupt", true, DatabaseProof{}, true},
		{"unreachable", "time", commitC.Add(24 * time.Hour).Format("2006-01-02 15:04:05.000000-07:00"), "complete", true, DatabaseProof{}, true},
	}
	for _, tc := range cases {
		ok := t.Run(tc.name, func(t *testing.T) {
			previousTest := activeTest
			activeTest = t
			defer func() { activeTest = previousTest }()
			data := filepath.Join(settings.Root, "targets", tc.name)
			run("clone-"+tc.name, []string{"/usr/bin/cp", "-a", recoveredBase, data}, os.Environ(), true)
			config, err := os.OpenFile(filepath.Join(data, "postgresql.conf"), os.O_APPEND|os.O_WRONLY, 0600)
			check(err)
			restoreCommand := fmt.Sprintf("/usr/bin/python3 %s --root %s --action restore --source %s --name '%%f' --destination '%%p' --expected-inventory %s", settings.Helper, settings.Root, filepath.Join(settings.Root, "wal-"+tc.archive), inventoryDigest)
			_, err = fmt.Fprintf(config, "\narchive_mode=off\narchive_command=''\nprimary_conninfo=''\nrestore_command='%s'\nrecovery_target_timeline='1'\nrecovery_target_%s='%s'\nrecovery_target_inclusive=%t\nrecovery_target_action='pause'\n", strings.ReplaceAll(restoreCommand, "'", "''"), tc.kind, tc.value, tc.inclusive)
			check(err)
			check(config.Close())
			check(os.WriteFile(filepath.Join(data, "recovery.signal"), nil, 0600))
			logPath := filepath.Join(settings.Evidence, "target-"+tc.name+"-runtime.log")
			start := time.Now()
			startArgs := []string{filepath.Join(settings.PGBin, "pg_ctl"), "-D", data, "-l", logPath, "-t", "25", "-o", fmt.Sprintf("-h 127.0.0.1 -p %d -k ''", settings.Ports[tc.name]), "start"}
			// pg_ctl readiness is not proof that the requested target was reached.
			// Poll recovery pause after start; negative cases must actually exit.
			command := exec.CommandContext(ctx, startArgs[0], startArgs[1:]...)
			command.WaitDelay = 2 * time.Second
			startOut, startErr := command.CombinedOutput()
			check(os.WriteFile(filepath.Join(settings.Evidence, "target-"+tc.name+"-start.log"), startOut, 0600))
			defer func() {
				status := exec.Command(filepath.Join(settings.PGBin, "pg_ctl"), "-D", data, "status").Run()
				if status == nil {
					out, err := exec.Command(filepath.Join(settings.PGBin, "pg_ctl"), "-D", data, "-m", "fast", "-t", "15", "stop").CombinedOutput()
					if err != nil {
						t.Errorf("owned target stop failed: %s", out)
					}
				}
			}()
			if tc.fails {
				deadline := time.Now().Add(30 * time.Second)
				for exec.Command(filepath.Join(settings.PGBin, "pg_ctl"), "-D", data, "status").Run() == nil {
					if time.Now().After(deadline) {
						t.Fatal("incomplete recovery did not exit without promotion")
					}
					time.Sleep(100 * time.Millisecond)
				}
				logs, err := os.ReadFile(logPath)
				check(err)
				if !bytes.Contains(logs, []byte("recovery ended before configured recovery target was reached")) || bytes.Contains(logs, []byte("archive recovery complete")) {
					t.Fatalf("negative target did not establish unreached-target refusal: %s", logs)
				}
				stage("target-"+tc.name+"-result", map[string]any{"target": tc.value, "kind": tc.kind, "archive": tc.archive, "startup_failed": startErr != nil, "configured_target_unreached": true, "promoted": false, "elapsed_seconds": time.Since(start).Seconds()})
				return
			}
			if startErr != nil {
				t.Fatalf("owned target startup failed: %s", startOut)
			}
			targetURL := sourceURL
			targetURL.Host = "127.0.0.1:" + strconv.Itoa(settings.Ports[tc.name])
			target, err := pgx.Connect(ctx, targetURL.String())
			check(err)
			defer target.Close(context.Background())
			deadline := time.Now().Add(30 * time.Second)
			for {
				var recovering, paused bool
				check(target.QueryRow(ctx, "SELECT pg_is_in_recovery(),pg_is_wal_replay_paused()").Scan(&recovering, &paused))
				if !recovering {
					t.Fatal("target silently promoted before verification")
				}
				if paused {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("requested target did not pause")
				}
				time.Sleep(100 * time.Millisecond)
			}
			actual := fingerprint(target)
			if !reflect.DeepEqual(actual, tc.want) {
				t.Fatal("actual recovered full schema/rows differ from declared committed target")
			}
			topologyOriginals.checkRestored(t, ctx, target)
			var recoveredCluster string
			check(target.QueryRow(ctx, "SELECT system_identifier::text FROM pg_control_system()").Scan(&recoveredCluster))
			if recoveredCluster != cluster {
				t.Fatal("physical cluster identity unexpectedly changed")
			}
			var uncommitted int
			check(target.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE id=$1", pendingID).Scan(&uncommitted))
			if uncommitted != 0 {
				t.Fatal("rolled-back transaction became visible")
			}
			if _, err = target.Exec(ctx, "UPDATE users SET name='Forbidden while paused' WHERE id=$1", owner); err == nil {
				t.Fatal("paused physical recovery accepted a write")
			}
			stage("target-"+tc.name+"-result", map[string]any{"kind": tc.kind, "target": tc.value, "inclusive": tc.inclusive, "cluster_id": recoveredCluster, "original_timeline": timeline, "paused_in_recovery": true, "read_only_write_denied": true, "full_fingerprint": actual, "elapsed_seconds": time.Since(start).Seconds(), "uncommitted_rows": uncommitted})
			if os.Getenv("NOC_TEST_PHYSICAL_PROOFS") == "disposable-lab" {
				proofTarget := PhysicalTarget{Kind: tc.kind, Value: tc.value, Inclusive: tc.inclusive, Timeline: 1}
				if tc.kind == "time" {
					proofTarget.Value = commitB.Format(time.RFC3339Nano)
					if tc.name == "after_c" {
						proofTarget.Value = commitC.Format(time.RFC3339Nano)
					}
				}
				proofOrigin := PhysicalOrigin{Directory: filepath.Join(settings.Root, "pg-source"), Endpoint: "127.0.0.1:" + strconv.Itoa(settings.Ports["source"]), ClusterID: cluster, InstallationID: installation, Database: name}
				cipherBytes, err := os.ReadFile(cipherPath)
				check(err)
				cipherHash := evidence.Hash(cipherBytes)
				proofFiles := PhysicalFiles{Bundle: cipherPath, Inventory: filepath.Join(settings.Evidence, "bundle-inventory.json"), RecoveryLog: logPath}
				pidFileBytes, err := os.ReadFile(filepath.Join(data, "postmaster.pid"))
				check(err)
				check(evidence.Write(filepath.Join(settings.Evidence, "proof-"+tc.name+"-postmaster-pid.txt"), pidFileBytes))
				referenceSource, err := CapturePhysicalReference(ctx, targetURL.String(), proofOrigin, proofTarget, cipherHash, inventoryDigest, proofFiles)
				check(err)
				publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
				check(err)
				referenceRaw, err := SealPhysicalReference(referenceSource, privateKey, time.Now())
				check(err)
				reference, err := VerifyPhysicalReference(referenceRaw, publicKey, evidence.Hash(referenceRaw), time.Now())
				check(err)
				check(evidence.Write(filepath.Join(settings.Evidence, "proof-"+tc.name+"-reference-manifest.json"), referenceRaw))
				publicRaw, _ := json.Marshal(map[string]string{"algorithm": "Ed25519", "public_key_hex": hex.EncodeToString(publicKey), "scope": "temporary disposable lab signer; not independent human acceptance"})
				check(evidence.Write(filepath.Join(settings.Evidence, "proof-"+tc.name+"-public-key.json"), publicRaw))
				if _, err = InspectPhysicalTarget(ctx, targetURL.String(), reference, proofFiles); err == nil {
					t.Fatal("physical reference was accepted as its own independent target")
				}
				badFiles := proofFiles
				logBytes, err := os.ReadFile(logPath)
				check(err)
				badFiles.RecoveryLog = filepath.Join(settings.Evidence, "proof-"+tc.name+"-copied-log")
				check(evidence.Write(badFiles.RecoveryLog, logBytes))
				if _, err = CapturePhysicalReference(ctx, targetURL.String(), proofOrigin, proofTarget, cipherHash, inventoryDigest, badFiles); err == nil {
					t.Fatal("copied log accepted instead of current postmaster descriptor")
				}
				wrongTarget := proofTarget
				wrongTarget.Timeline++
				if _, err = CapturePhysicalReference(ctx, targetURL.String(), proofOrigin, wrongTarget, cipherHash, inventoryDigest, proofFiles); err == nil {
					t.Fatal("wrong actual physical target settings accepted")
				}
				reachable, err := net.Listen("tcp4", proofOrigin.Endpoint)
				check(err)
				_, probeErr := CapturePhysicalReference(ctx, targetURL.String(), proofOrigin, proofTarget, cipherHash, inventoryDigest, proofFiles)
				check(reachable.Close())
				if probeErr == nil {
					t.Fatal("reachable source endpoint accepted")
				}
				startComparison := func(label string, manual bool) (*pgx.Conn, string, PhysicalFiles, func()) {
					activeTest.Helper()
					comparison := filepath.Join(settings.Root, "targets", label)
					run("proof-clone-"+label, []string{"/usr/bin/cp", "-a", recoveredBase, comparison}, os.Environ(), true)
					configuration, err := os.ReadFile(filepath.Join(data, "postgresql.conf"))
					check(err)
					if manual {
						gate := filepath.Join(settings.Root, "manual-replay-gate")
						check(os.WriteFile(gate, []byte("1"), 0600))
						gatedCommand := restoreCommand + " --wait-name " + finalSegment
						configuration = append(configuration, []byte("\nrecovery_prefetch=off\nrecovery_target_time='"+commitC.Format("2006-01-02 15:04:05.000000-07:00")+"'\nrestore_command='"+strings.ReplaceAll(gatedCommand, "'", "''")+"'\n")...)
					}
					check(os.WriteFile(filepath.Join(comparison, "postgresql.conf"), configuration, 0600))
					check(os.WriteFile(filepath.Join(comparison, "recovery.signal"), nil, 0600))
					comparisonLog := filepath.Join(settings.Evidence, "proof-"+label+"-runtime.log")
					run("proof-start-"+label, []string{filepath.Join(settings.PGBin, "pg_ctl"), "-D", comparison, "-l", comparisonLog, "-t", "25", "-o", fmt.Sprintf("-h 127.0.0.1 -p %d -k ''", settings.Ports[label]), "start"}, os.Environ(), true)
					stop := func() {
						run("proof-stop-"+label, []string{filepath.Join(settings.PGBin, "pg_ctl"), "-D", comparison, "-m", "fast", "-t", "15", "stop"}, os.Environ(), true)
					}
					comparisonURL := targetURL
					comparisonURL.Host = "127.0.0.1:" + strconv.Itoa(settings.Ports[label])
					comparisonConn, err := pgx.Connect(ctx, comparisonURL.String())
					check(err)
					return comparisonConn, comparisonURL.String(), PhysicalFiles{Bundle: proofFiles.Bundle, Inventory: proofFiles.Inventory, RecoveryLog: comparisonLog}, stop
				}
				comparisonConn, comparisonDSN, comparisonFiles, stopComparison := startComparison(tc.name+"_comparison", false)
				defer comparisonConn.Close(context.Background())
				defer stopComparison()
				waitPaused := func(conn *pgx.Conn) {
					activeTest.Helper()
					deadline := time.Now().Add(25 * time.Second)
					for {
						var recovering, paused bool
						check(conn.QueryRow(ctx, "SELECT pg_is_in_recovery(),pg_is_wal_replay_paused()").Scan(&recovering, &paused))
						if !recovering {
							t.Fatal("comparison clone promoted")
						}
						if paused {
							return
						}
						if time.Now().After(deadline) {
							t.Fatal("comparison clone failed pause")
						}
						time.Sleep(50 * time.Millisecond)
					}
				}
				waitPaused(comparisonConn)
				inspection, err := InspectPhysicalTarget(ctx, comparisonDSN, reference, comparisonFiles)
				check(err)
				inspectionRaw, err := SealPhysicalInspection(inspection, reference, privateKey, time.Now())
				check(err)
				verifiedInspection, err := VerifyPhysicalInspection(inspectionRaw, publicKey, evidence.Hash(inspectionRaw), reference, time.Now())
				check(err)
				_, err = verifiedInspection.Authenticated(reference)
				check(err)
				check(evidence.Write(filepath.Join(settings.Evidence, "proof-"+tc.name+"-inspection-manifest.json"), inspectionRaw))
				if settings.ArchivePublication {
					inputs := PhysicalAdmissionInputs{Base: productBase, Archive: archive, Reference: reference, Inspection: verifiedInspection}
					bound, err := CheckPhysicalPublication(ctx, inputs, proofFiles, comparisonFiles)
					check(err)
					stage("proof-"+tc.name+"-publication-bound", bound)
					// Both signatures remain valid and match each other, but a
					// replay end beyond the authenticated archive must be refused.
					outside := referenceSource
					end, err := physicalLSN(archive.Payload.WAL.Range.EndLSN)
					check(err)
					outside.ReplayLSN = fmt.Sprintf("%X/%X", (end+1)>>32, (end+1)&0xffffffff)
					raw, err := SealPhysicalReference(outside, privateKey, time.Now())
					check(err)
					outsideRef, err := VerifyPhysicalReference(raw, publicKey, evidence.Hash(raw), time.Now())
					check(err)
					outsideInspection := inspection
					outsideInspection.ReplayLSN, outsideInspection.ReferenceSHA256 = outside.ReplayLSN, outsideRef.SHA256
					raw, err = SealPhysicalInspection(outsideInspection, outsideRef, privateKey, time.Now())
					check(err)
					outsideTarget, err := VerifyPhysicalInspection(raw, publicKey, evidence.Hash(raw), outsideRef, time.Now())
					check(err)
					inputs.Reference, inputs.Inspection = outsideRef, outsideTarget
					_, err = CheckPhysicalPublication(ctx, inputs, proofFiles, comparisonFiles)
					if err == nil || !strings.Contains(err.Error(), "outside backup consistency/retained WAL bounds") {
						t.Fatal("signed target beyond retained WAL was not specifically refused", err)
					}
					stage("proof-"+tc.name+"-publication-replay-denied", map[string]any{"signed_pair_matches": true, "replay_lsn": outside.ReplayLSN, "wal_end": archive.Payload.WAL.Range.EndLSN, "denied_before_retained_byte_check": true, "release_supported": false})
				}
				changedReference := referenceSource
				changedReference.Data.Tables = append([]TableProof(nil), referenceSource.Data.Tables...)
				changedReference.Data.Tables[0].SHA256 = strings.Repeat("f", 64)
				changedRaw, err := SealPhysicalReference(changedReference, privateKey, time.Now())
				check(err)
				changed, err := VerifyPhysicalReference(changedRaw, publicKey, evidence.Hash(changedRaw), time.Now())
				check(err)
				if _, err = InspectPhysicalTarget(ctx, comparisonDSN, changed, comparisonFiles); err == nil {
					t.Fatal("physical target accepted altered signed reference fingerprint")
				}
				if settings.CLI != "" {
					prefix := filepath.Join(settings.Evidence, "cli-"+tc.name+"-")
					connection := filepath.Join(settings.Root, "cli-"+tc.name+"-connection")
					check(os.WriteFile(connection, []byte(targetURL.String()+"\n"), 0600))
					request := prefix + "request.json"
					requestBytes, err := json.Marshal(map[string]any{"schema_version": 1, "kind": "noc.physical-reference-request", "origin": proofOrigin, "target": proofTarget, "bundle_sha256": cipherHash, "inventory_sha256": inventoryDigest})
					check(err)
					check(evidence.Write(request, requestBytes))
					refSourcePath, refManifestPath := prefix+"reference-source.json", prefix+"reference-manifest.json"
					captureArgs := append(cliFileArgs(proofFiles), "--connection-file", connection, "--request", request, "--output", refSourcePath)
					cliRun(tc.name+"-capture", "physical-reference-capture", captureArgs, true)
					keyFiles := func(label string, pub ed25519.PublicKey, key ed25519.PrivateKey) (string, string) {
						private, err := x509.MarshalPKCS8PrivateKey(key)
						check(err)
						public, err := x509.MarshalPKIXPublicKey(pub)
						check(err)
						privatePath := filepath.Join(settings.Custody, "cli-"+tc.name+"-"+label+"-private.pem")
						publicPath := prefix + label + "-public.pem"
						check(evidence.Write(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})))
						check(evidence.Write(publicPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})))
						return privatePath, publicPath
					}
					privatePath, publicPath := keyFiles("reference", publicKey, privateKey)
					sealArgs := append(cliFileArgs(proofFiles), "--source", refSourcePath, "--key", privatePath, "--output", refManifestPath)
					cliRun(tc.name+"-reference-seal", "physical-reference-seal", sealArgs, true)
					refRaw, err := evidence.Read(refManifestPath)
					check(err)
					cliReference, err := VerifyPhysicalReference(refRaw, publicKey, evidence.Hash(refRaw), time.Now())
					check(err)
					if !reflect.DeepEqual(cliReference.Payload.Data, referenceSource.Data) {
						t.Fatal("CLI captured different reference state")
					}
					verifyArgs := append(cliFileArgs(proofFiles), "--manifest", refManifestPath, "--key", publicPath, "--expected-sha256", evidence.Hash(refRaw))
					cliRun(tc.name+"-reference-verify", "physical-reference-verify", verifyArgs, true)
					cliRun(tc.name+"-exclusive-reference-output", "physical-reference-seal", sealArgs, false)
					trust := []string{"--reference-manifest", refManifestPath, "--reference-key", publicPath, "--expected-reference-sha256", evidence.Hash(refRaw)}
					ownArgs := append(append(cliFileArgs(proofFiles), trust...), "--connection-file", connection, "--output", prefix+"own-reference-denied.json")
					cliRun(tc.name+"-own-reference-denied", "physical-target-check", ownArgs, false)
					comparisonConnection := filepath.Join(settings.Root, "cli-"+tc.name+"-comparison-connection")
					check(os.WriteFile(comparisonConnection, []byte(comparisonDSN+"\n"), 0600))
					targetSourcePath, targetManifestPath := prefix+"target-source.json", prefix+"inspection-manifest.json"
					targetArgs := append(append(cliFileArgs(comparisonFiles), trust...), "--connection-file", comparisonConnection, "--output", targetSourcePath)
					cliRun(tc.name+"-target-check", "physical-target-check", targetArgs, true)
					inspectionPublic, inspectionPrivate, err := ed25519.GenerateKey(rand.Reader)
					check(err)
					inspectionPrivatePath, inspectionPublicPath := keyFiles("inspection", inspectionPublic, inspectionPrivate)
					targetSealArgs := append(append(cliFileArgs(comparisonFiles), trust...), "--source", targetSourcePath, "--key", inspectionPrivatePath, "--output", targetManifestPath)
					cliRun(tc.name+"-target-seal", "physical-target-seal", targetSealArgs, true)
					targetRaw, err := evidence.Read(targetManifestPath)
					check(err)
					cliInspection, err := VerifyPhysicalInspection(targetRaw, inspectionPublic, evidence.Hash(targetRaw), cliReference, time.Now())
					check(err)
					_, err = cliInspection.Authenticated(cliReference)
					check(err)
					targetVerifyArgs := append(append(cliFileArgs(comparisonFiles), trust...), "--manifest", targetManifestPath, "--key", inspectionPublicPath, "--expected-sha256", evidence.Hash(targetRaw))
					cliRun(tc.name+"-target-verify", "physical-target-verify", targetVerifyArgs, true)
					if settings.ArchivePublication {
						trustInput := func(manifest, key, hash string) map[string]string {
							return map[string]string{"manifest": manifest, "public_key": key, "expected_sha256": hash}
						}
						request := map[string]any{
							"schema_version": 1, "kind": "noc.physical-admission-request",
							"base":       trustInput(filepath.Join(settings.Evidence, "physical-base-manifest.json"), filepath.Join(settings.Evidence, "physical-base-public.pem"), productBase.SHA256),
							"archive":    trustInput(archiveManifestPath, archivePublicPath, archive.SHA256),
							"reference":  trustInput(refManifestPath, publicPath, cliReference.SHA256),
							"inspection": trustInput(targetManifestPath, inspectionPublicPath, cliInspection.SHA256),
							"bundle":     proofFiles.Bundle, "inventory": proofFiles.Inventory, "reference_log": proofFiles.RecoveryLog, "inspection_log": comparisonFiles.RecoveryLog,
						}
						requestPath, outputPath := prefix+"admission-request.json", prefix+"publication-check.json"
						raw, err := evidence.Canonical(request)
						check(err)
						check(evidence.Write(requestPath, raw))
						args := []string{"--request", requestPath, "--output", outputPath}
						cliRun(tc.name+"-admission-check", "physical-admission-check", args, true)
						original, err := evidence.Read(outputPath)
						check(err)
						var receipt PhysicalPublicationCheck
						check(evidence.Strict(original, &receipt))
						if !receipt.PublicationBound || !receipt.RetainedArtifactBytesVerified || !receipt.FreshReviewRequired || receipt.ReleaseSupported || receipt.ArchiveManifestSHA256 != archive.SHA256 || receipt.ReferenceManifestSHA256 != cliReference.SHA256 || receipt.InspectionManifestSHA256 != cliInspection.SHA256 {
							t.Fatal("CLI publication admission misstated its exact scope", receipt)
						}
						cliRun(tc.name+"-admission-repeat-output-denied", "physical-admission-check", args, false)
						after, err := evidence.Read(outputPath)
						check(err)
						if !bytes.Equal(original, after) {
							t.Fatal("admission retry changed existing completion")
						}
						request["archive"] = trustInput(archiveManifestPath, archivePublicPath, strings.Repeat("f", 64))
						request["bundle"] = filepath.Join(settings.Root, "absent-admission-bundle")
						raw, err = evidence.Canonical(request)
						check(err)
						badRequest, badOutput := prefix+"admission-bad-trust-request.json", prefix+"admission-bad-trust-denied.json"
						check(evidence.Write(badRequest, raw))
						out := cliRun(tc.name+"-admission-trust-before-bytes-denied", "physical-admission-check", []string{"--request", badRequest, "--output", badOutput}, false)
						if bytes.Contains(out, []byte("unavailable")) {
							t.Fatal("admission read retained bundle before checking publication authority")
						}
						if _, err := os.Lstat(badOutput); !os.IsNotExist(err) {
							t.Fatal("denied admission published a completion")
						}
					}
					wrongInventory := prefix + "altered-inventory.json"
					check(evidence.Write(wrongInventory, []byte("{\"altered\":true}")))
					alteredArgs := append([]string{}, targetVerifyArgs...)
					for i := range alteredArgs {
						if alteredArgs[i] == comparisonFiles.Inventory {
							alteredArgs[i] = wrongInventory
						}
					}
					cliRun(tc.name+"-altered-inventory-denied", "physical-target-verify", alteredArgs, false)
					wrongTrustArgs := append([]string{}, targetArgs...)
					for i := range wrongTrustArgs {
						if wrongTrustArgs[i] == evidence.Hash(refRaw) {
							wrongTrustArgs[i] = strings.Repeat("f", 64)
						}
						if wrongTrustArgs[i] == targetSourcePath {
							wrongTrustArgs[i] = prefix + "bad-trust-denied.json"
						}
						if wrongTrustArgs[i] == comparisonConnection {
							wrongTrustArgs[i] = filepath.Join(settings.Root, "absent-target-credentials")
						}
					}
					out := cliRun(tc.name+"-trust-before-credential-denied", "physical-target-check", wrongTrustArgs, false)
					if bytes.Contains(out, []byte("unavailable")) {
						t.Fatal("CLI credential read preceded invalid reference authentication")
					}
					for _, path := range []string{prefix + "own-reference-denied.json", prefix + "bad-trust-denied.json"} {
						if _, err := os.Lstat(path); !os.IsNotExist(err) {
							t.Fatal("denied CLI inspection produced an artifact")
						}
					}
					stage("cli-"+tc.name+"-result", map[string]any{"reference_manifest_sha256": cliReference.SHA256, "inspection_manifest_sha256": cliInspection.SHA256, "reference": cliReference.Payload, "inspection": cliInspection.Payload, "all_six_commands_passed": true, "distinct_inspection_signer": true, "own_reference_denied": true, "existing_output_preserved": true, "altered_inventory_denied": true, "authentication_before_credential": true, "deployment_secret_loading_bypassed": true, "production_release": false})
				}
				if tc.name == "inclusive" {
					manualConn, manualDSN, manualFiles, stopManual := startComparison("manual", true)
					defer manualConn.Close(context.Background())
					defer stopManual()
					manualDeadline := time.Now().Add(20 * time.Second)
					for {
						var appliedB int
						check(manualConn.QueryRow(ctx, "SELECT count(*) FROM incident_updates WHERE body='Committed B retained original'").Scan(&appliedB))
						if appliedB == 2 {
							break
						}
						if time.Now().After(manualDeadline) {
							t.Fatal("manual clone did not apply B before its gated C WAL")
						}
						time.Sleep(25 * time.Millisecond)
					}
					execSQL(manualConn, "SELECT pg_wal_replay_pause()")
					check(os.Remove(filepath.Join(settings.Root, "manual-replay-gate")))
					waitPaused(manualConn)
					if !reflect.DeepEqual(fingerprint(manualConn), stateB) {
						t.Fatal("manual early pause failed to preserve pre-C state B")
					}
					manualTarget := proofTarget
					manualTarget.Value = commitC.Format(time.RFC3339Nano)
					if _, err = CapturePhysicalReference(ctx, manualDSN, proofOrigin, manualTarget, cipherHash, inventoryDigest, manualFiles); err == nil || !strings.Contains(err.Error(), "target-stop/pause log evidence required") {
						t.Fatal("manual early pause accepted as reached configured target")
					}
					if settings.CLI != "" {
						manualConnection := filepath.Join(settings.Root, "cli-manual-connection")
						check(os.WriteFile(manualConnection, []byte(manualDSN+"\n"), 0600))
						request := filepath.Join(settings.Evidence, "cli-manual-request.json")
						raw, err := json.Marshal(map[string]any{"schema_version": 1, "kind": "noc.physical-reference-request", "origin": proofOrigin, "target": manualTarget, "bundle_sha256": cipherHash, "inventory_sha256": inventoryDigest})
						check(err)
						check(evidence.Write(request, raw))
						denied := filepath.Join(settings.Evidence, "cli-manual-denied.json")
						args := append(cliFileArgs(manualFiles), "--request", request, "--connection-file", manualConnection, "--output", denied)
						out := cliRun("manual-early-pause-denied", "physical-reference-capture", args, false)
						if !bytes.Contains(out, []byte("target-stop/pause log evidence required")) {
							t.Fatal("manual CLI denial was not actual log-boundary admission")
						}
						if _, err := os.Lstat(denied); !os.IsNotExist(err) {
							t.Fatal("manual CLI denial published an artifact")
						}
					}
					stage("proof-manual-early-pause-denied", map[string]any{"actually_paused_before_c": true, "full_state_b": true, "configured_target_c_not_reached": true, "capture_denied": true})
				}
				stage("proof-"+tc.name+"-separate-signed-target", map[string]any{"reference_manifest_sha256": reference.SHA256, "inspection_manifest_sha256": verifiedInspection.SHA256, "reference": referenceSource, "inspection": inspection, "same_physical_cluster_and_database": true, "separate_directories_and_endpoints": true, "copied_log_denied": true, "wrong_target_settings_denied": true, "reachable_source_denied": true, "changed_signed_fingerprint_denied": true, "own_reference_inspection_denied": true, "production_release": false})
				if os.Getenv("NOC_TEST_PHYSICAL_QUARANTINE") == "disposable-lab" {
					if !settings.ArchivePublication {
						t.Fatal("physical quarantine lab requires authenticated archive publication")
					}
					currentGovernance := qualifyPhysicalQuarantine(activeTest, ctx, comparisonConn, comparisonDSN, settings.Evidence, tc.name, settings.CLI,
						PhysicalAdmissionInputs{Base: productBase, Archive: archive, Reference: reference, Inspection: verifiedInspection}, proofFiles, comparisonFiles)
					topologyOriginals.checkRestored(t, ctx, comparisonConn, currentGovernance)
					stage("topology-"+tc.name+"-nonempty-originals-preserved", map[string]any{"schema": dbschema.Current, "nonempty_tables": []string{"topology_neighbor_batches", "topology_neighbor_links", "topology_graph_generations"}, "profile_definition_and_history_preserved": true, "after_physical_restore_quarantine_access_evidence": true, "signed_current_topology_governance_vector": true, "post_backup_governance_change": os.Getenv("NOC_TEST_PHYSICAL_RECONCILIATION") == "disposable-lab", "current_authority_is_explicit_fixture": true, "production_release": false})
				}
			}
			if tc.name != "named" {
				return
			}
			// Explicit lab-only promotion of a verified stopped target. Source is
			// already stopped and no application has connected to this clone.
			execSQL(target, "SELECT pg_wal_replay_resume()")
			deadline = time.Now().Add(20 * time.Second)
			for {
				var recovering bool
				check(target.QueryRow(ctx, "SELECT pg_is_in_recovery()").Scan(&recovering))
				if !recovering {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("verified named target did not finish recovery")
				}
				time.Sleep(100 * time.Millisecond)
			}
			execSQL(target, "CHECKPOINT")
			var branch int
			check(target.QueryRow(ctx, "SELECT timeline_id FROM pg_control_checkpoint()").Scan(&branch))
			if branch != 2 {
				t.Fatal("verified target did not branch original timeline")
			}
			if !reflect.DeepEqual(fingerprint(target), stateB) {
				t.Fatal("promotion replayed later committed deletion")
			}
			check(target.Close(ctx))
			run("named-restart", []string{filepath.Join(settings.PGBin, "pg_ctl"), "-D", data, "-l", logPath, "-m", "fast", "-t", "15", "-o", fmt.Sprintf("-h 127.0.0.1 -p %d -k ''", settings.Ports[tc.name]), "restart"}, os.Environ(), true)
			target, err = pgx.Connect(ctx, targetURL.String())
			check(err)
			defer target.Close(context.Background())
			if !reflect.DeepEqual(fingerprint(target), stateB) {
				t.Fatal("promoted target changed after restart")
			}
			runtimeURL := targetURL
			runtimeURL.User = url.UserPassword(runtimeName, runtimePassword)
			runtime, err := pgx.Connect(ctx, runtimeURL.String())
			check(err)
			defer runtime.Close(context.Background())
			var super, bypass, owns bool
			check(runtime.QueryRow(ctx, "SELECT r.rolsuper,r.rolbypassrls,d.datdba=r.oid FROM pg_roles r JOIN pg_database d ON d.datname=current_database() WHERE r.rolname=current_user").Scan(&super, &bypass, &owns))
			if super || bypass || owns {
				t.Fatal("restored runtime elevated")
			}
			_, err = runtime.Exec(ctx, "SELECT set_config('app.workspace_id',$1,false)", workspaces[0])
			check(err)
			var visible, hidden int
			check(runtime.QueryRow(ctx, "SELECT count(*) FROM incident_updates WHERE workspace_id=$1", workspaces[0]).Scan(&visible))
			check(runtime.QueryRow(ctx, "SELECT count(*) FROM incident_updates WHERE workspace_id=$1", workspaces[1]).Scan(&hidden))
			if visible != 1 || hidden != 0 {
				t.Fatal("physical restore lost runtime RLS boundary")
			}
			// A direct SQL fixture hash exercises the existing database fence.
			// It is not a signed checkpoint/current-reconciliation/release proof.
			var quarantine []byte
			check(target.QueryRow(ctx, "SELECT quarantine_installation($1,$2,$3,'Physical SQL fixture quarantine only')", installation, workspaces[0], evidence.Hash([]byte("explicit unsigned physical lab checkpoint fixture"))).Scan(&quarantine))
			var sessions, credentials int
			check(target.QueryRow(ctx, "SELECT count(*) FROM sessions").Scan(&sessions))
			check(target.QueryRow(ctx, "SELECT count(*) FROM connector_credentials WHERE active").Scan(&credentials))
			if sessions != 0 || credentials != 0 {
				t.Fatal("physical restore quarantine retained credentials/sessions")
			}
			topologyOriginals.checkRestored(t, ctx, target)
			if _, err = runtime.Exec(ctx, "SELECT require_normal_installation()"); err == nil {
				t.Fatal("quarantined physical runtime admitted")
			}
			if _, err = target.Exec(ctx, "UPDATE workspaces SET state='active' WHERE id=$1", workspaces[0]); err == nil {
				t.Fatal("physical fixture quarantine released operations")
			}
			stage("03-named-promotion-restart-rls-and-quarantine", map[string]any{"timeline": branch, "restart_preserves_state_b": true, "runtime_non_owner": true, "visible_note_rows": visible, "cross_workspace_note_rows": hidden, "sessions_remaining": sessions, "active_credentials_remaining": credentials, "quarantine_receipt": json.RawMessage(quarantine), "unsigned_fixture_quarantine": true, "production_release": false})
		})
		if !ok {
			t.FailNow()
		}
	}
	stage("04-complete-target-matrix", map[string]any{"positive_targets": 4, "negative_targets": 3, "exact_commit_inclusivity": true, "named_restore_point": true, "rolled_back_transaction_excluded": true, "source_stopped_before_restores": true, "retained_b_despite_later_deletion": true, "physical_cluster_identity_preserved": true, "logical_distinct_target_admission_not_invoked": true, "production_release": false})
}
