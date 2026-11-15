package recovery

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
// actual physical recovery; it does not invoke the application/Sentinel or
// substitute fixture signatures for production backup/recovery authorization.
func TestPhysicalWALLiveEncryptedBaseTimeNameTargetsCorruptionAndQuarantine(t *testing.T) {
	if os.Getenv("NOC_TEST_PITR") != "disposable-lab" {
		t.Skip("explicit private physical-WAL launcher absent")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Minute)
	defer cancel()
	activeTest := t
	check := func(err error) {
		activeTest.Helper()
		if err != nil {
			activeTest.Fatal(err)
		}
	}
	var settings struct {
		Root     string         `json:"root"`
		Evidence string         `json:"evidence"`
		Helper   string         `json:"helper"`
		PGBin    string         `json:"pg_bin"`
		Ports    map[string]int `json:"ports"`
		Custody  string         `json:"custody_directory"`
	}
	raw, err := os.ReadFile(os.Getenv("NOC_PITR_SETTINGS"))
	check(err)
	check(json.Unmarshal(raw, &settings))
	if filepath.Dir(settings.Root) != "/var/tmp" || !strings.HasPrefix(filepath.Base(settings.Root), "noc-pitr-") || settings.PGBin != "/usr/lib/postgresql/17/bin" || settings.Helper != filepath.Join(settings.Root, "source/scripts/pitr-lab-files.py") {
		activeTest.Fatal("owned literal private launcher settings required")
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
	if serverVersion != 170011 || checksum != "on" || timeline != 1 {
		activeTest.Fatal("checksummed reviewed PostgreSQL17.11 original timeline required")
	}
	owner, err := artifactID()
	check(err)
	execSQL(source, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1,'pitr-fixture-person','PITR fixture person','local','pitr-fixture-person')", owner)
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
		execSQL(source, "INSERT INTO incidents(workspace_id,id,data,version) VALUES($1,$2,$3,1)", ws, incident, []byte(`{"summary":"Disposable point-in-time fixture","site":"East"}`))
		execSQL(source, "INSERT INTO incident_updates(workspace_id,id,incident_id,author,audience,body) VALUES($1,$2,$3,'PITR fixture','restricted','Committed A original')", ws, note, incident)
		execSQL(source, "INSERT INTO connectors(workspace_id,id,data,version) VALUES($1,$2,'{\"name\":\"PITR SQL fixture connector\",\"site\":\"East\"}',1)", ws, connector)
		execSQL(source, "INSERT INTO connector_credentials(connector_id,workspace_id,token_hash) VALUES($1,$2,$3)", connector, ws, evidence.Hash([]byte("disposable fixture credential "+ws)))
	}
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
	run("basebackup", []string{filepath.Join(settings.PGBin, "pg_basebackup"), "--pgdata=" + base, "--wal-method=stream", "--checkpoint=fast", "--manifest-checksums=SHA256", "--no-password", "--verbose"}, toolEnv, true)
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
	packed := helper("pack", "", "")
	inventoryDigest := packed["inventory_sha256"].(string)
	bundleDigest := packed["bundle_sha256"].(string)
	inventoryBytes, err := os.ReadFile(filepath.Join(settings.Root, "bundle-inventory.json"))
	check(err)
	check(evidence.Write(filepath.Join(settings.Evidence, "bundle-inventory.json"), inventoryBytes))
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
	plainPath := filepath.Join(settings.Root, "bundle.tar.gz")
	plain, err := os.Open(plainPath)
	check(err)
	cipherPath := filepath.Join(settings.Evidence, "physical-base-and-wal.tar.gz.gpg")
	cipher, err := os.OpenFile(cipherPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	check(err)
	check(runGPG(ctx, "", false, plain, cipher, key))
	check(cipher.Sync())
	check(cipher.Close())
	check(plain.Close())
	check(os.Remove(keyPath))
	check(os.Remove(plainPath))
	check(os.RemoveAll(base))
	check(os.RemoveAll(filepath.Join(settings.Root, "wal-complete")))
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
	unpacked := helper("unpack", inventoryDigest, bundleDigest)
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
	stage("02-encrypted-recovered-physical-bundle", map[string]any{"packed": packed, "unpacked": unpacked, "wrong_key_rejected": true, "wrong_digests_rejected": true, "altered_base_rejected": true, "original_key_and_plain_bundle_removed": true, "original_base_and_wal_removed": true, "recovered_key_id": recoveredKey.ID(), "private_key_custody": settings.Custody, "production_storage_format": false})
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
