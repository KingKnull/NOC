package recovery

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

// Called only by the explicit frozen physical/WAL launcher, on its actual
// separate comparison clone. All mutations are owned lab fixtures. The original
// reference remains paused; no operational application or agent is involved.
func qualifyPhysicalQuarantine(t *testing.T, ctx context.Context, conn *pgx.Conn, dsn, directory, label, cli string, publication PhysicalAdmissionInputs, referenceFiles, inspectionFiles PhysicalFiles) []evidence.TopologyConnector {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	check(err)
	defer tx.Rollback(context.Background())
	check(BackupIdentity(ctx, tx))
	cohort, err := Census(ctx, tx)
	check(err)
	payloads := []evidence.Payload{}
	currentTopology := []evidence.TopologyConnector{}
	postBackupRevocations := map[string]int{}
	for _, w := range cohort {
		p := physicalAuthorityPayload(t, publication.Inspection.Payload.Origin.InstallationID, w)
		check(tx.QueryRow(ctx, "SELECT coalesce((SELECT cursor FROM ui_cursors WHERE workspace_id=$1),0)", w.ID).Scan(&p.SourceCursor))
		rows, err := tx.Query(ctx, `SELECT u.id,u.issuer,u.subject,u.active AND m.active,m.role,m.sites FROM users u JOIN memberships m ON m.user_id=u.id WHERE m.workspace_id=$1 ORDER BY u.id`, w.ID)
		check(err)
		for rows.Next() {
			var m evidence.Member
			var issuer, subject string
			check(rows.Scan(&m.UserID, &issuer, &subject, &m.Active, &m.Role, &m.Sites))
			m.IdentityHash = evidence.IdentityHash(issuer, subject)
			p.Members = append(p.Members, m)
			if m.Active && m.Role == "admin" && len(m.Sites) == 0 {
				p.CapturedBy = m.UserID
			}
		}
		check(rows.Err())
		rows.Close()
		rows, err = tx.Query(ctx, "SELECT connector_id,active FROM connector_credentials WHERE workspace_id=$1 ORDER BY connector_id", w.ID)
		check(err)
		for rows.Next() {
			var c evidence.Credential
			check(rows.Scan(&c.ConnectorID, &c.Active))
			p.Credentials = append(p.Credentials, c)
		}
		check(rows.Err())
		rows.Close()
		p.SchemaVersion = 2
		topologyCensus := []evidence.TopologyConnector{}
		rows, err = tx.Query(ctx, `SELECT id,coalesce(data->>'site',''),coalesce(data->>'state',''),
 coalesce((SELECT jsonb_agg(value ORDER BY value->>'id' COLLATE "C") FROM jsonb_array_elements(coalesce(nullif(data->'topology_profiles','null'::jsonb),'[]'::jsonb))),'[]'::jsonb)
 FROM connectors WHERE workspace_id=$1 ORDER BY id`, w.ID)
		check(err)
		for rows.Next() {
			var c evidence.TopologyConnector
			var profiles []byte
			check(rows.Scan(&c.ConnectorID, &c.Site, &c.State, &profiles))
			check(evidence.Strict(profiles, &c.Profiles))
			topologyCensus = append(topologyCensus, c)
		}
		check(rows.Err())
		rows.Close()
		p.TopologyConnectors = &topologyCensus
		if os.Getenv("NOC_TEST_PHYSICAL_RECONCILIATION") == "disposable-lab" {
			// Explicit current-authority fixture: a signed later revocation of
			// the actual retained approved profile. This tests newer checkpoint
			// transformation through physical CLI recovery, not latest-source
			// custody or an independently commissioned live device estate.
			for _, c := range topologyCensus {
				for _, profile := range c.Profiles {
					if evidence.Text(profile, "state") != "approved" || evidence.Number(profile, "version") != 2 {
						continue
					}
					at := time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
					profile["state"], profile["version"] = "revoked", 3
					profile["revoked_by"], profile["revoked_at"] = profile["approved_by"], at
					var history []evidence.Record
					historyRaw, err := json.Marshal(profile["history"])
					check(err)
					check(evidence.Strict(historyRaw, &history))
					history = append(history, evidence.Record{"action": "revoked", "actor_id": profile["approved_by"], "at": at, "reason": "Explicit signed post-backup revocation fixture; no operational release"})
					profile["history"] = history
					postBackupRevocations[w.ID]++
				}
			}
		}
		p.CapturedAt = time.Now().UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
		currentTopology = append(currentTopology, topologyCensus...)
		// This inherited two-workspace SQL fixture contains no retention controls.
		// Refuse fixture drift rather than pretending an empty capture is complete.
		var controls int
		check(tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM retention_policies WHERE workspace_id=$1)+(SELECT count(*) FROM retention_holds WHERE workspace_id=$1)+(SELECT count(*) FROM retention_runs WHERE workspace_id=$1)+(SELECT count(*) FROM retention_entries WHERE workspace_id=$1)+(SELECT count(*) FROM deletion_ledger WHERE workspace_id=$1)`, w.ID).Scan(&controls))
		if controls != 0 {
			t.Fatal("physical admission fixture has uncaptured controls")
		}
		payloads = append(payloads, p)
	}
	check(tx.Commit(ctx))
	inputs, installationRaw, installationPublic, checkpointPublic := signPhysicalCurrentAuthority(t, publication, payloads)
	check(evidence.Write(filepath.Join(directory, "quarantine-"+label+"-installation.json"), installationRaw))
	keys, _ := json.Marshal(map[string]string{"installation_public_key_hex": hex.EncodeToString(installationPublic), "checkpoint_public_key_hex": hex.EncodeToString(checkpointPublic), "qualification": "temporary technical SQL fixture only"})
	check(evidence.Write(filepath.Join(directory, "quarantine-"+label+"-keys.json"), keys))
	for id, v := range inputs.Checkpoints {
		raw, err := v.AuthenticatedCheckpoint()
		check(err)
		check(evidence.Write(filepath.Join(directory, "quarantine-"+label+"-checkpoint-"+id+".json"), raw))
	}
	admit := func(v PhysicalQuarantineInputs) (json.RawMessage, error) {
		return QuarantinePhysicalRecovery(ctx, dsn, v, referenceFiles, inspectionFiles, "Publication-bound isolated SQL lab; no operational release")
	}
	if _, err = admit(inputs); err == nil || !strings.Contains(err.Error(), "promoted physical target") {
		t.Fatal("paused clone admitted", err)
	}
	_, err = conn.Exec(ctx, "SELECT pg_wal_replay_resume()")
	check(err)
	deadline := time.Now().Add(20 * time.Second)
	for {
		var recovering bool
		check(conn.QueryRow(ctx, "SELECT pg_is_in_recovery()").Scan(&recovering))
		if !recovering {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("owned comparison did not promote")
		}
		time.Sleep(50 * time.Millisecond)
	}
	_, err = conn.Exec(ctx, "CHECKPOINT")
	check(err)
	// A real normal writer holds the installation SHARE gate and commits a
	// changed original while admission is confirmed waiting for its UPDATE lock.
	writer, err := pgx.Connect(ctx, dsn)
	check(err)
	defer writer.Close(context.Background())
	writeTx, err := writer.Begin(ctx)
	check(err)
	defer writeTx.Rollback(context.Background())
	_, err = writeTx.Exec(ctx, "SELECT require_normal_installation()")
	check(err)
	var original, id string
	// Every target retains users, while the after-C target intentionally has
	// no incident notes. Change an unspecified original user field so all four
	// targets exercise the same actual committed-content denial.
	check(writeTx.QueryRow(ctx, "SELECT id,name FROM users ORDER BY id LIMIT 1").Scan(&id, &original))
	_, err = writeTx.Exec(ctx, "UPDATE users SET name='Concurrent committed physical admission denial' WHERE id=$1", id)
	check(err)
	done := make(chan error, 1)
	go func() { _, err := admit(inputs); done <- err }()
	deadline = time.Now().Add(10 * time.Second)
	for {
		var waiting bool
		check(conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE wait_event_type='Lock' AND $1::integer=ANY(pg_blocking_pids(pid)) AND query LIKE 'SELECT state,receipt FROM public.installation_recovery%')`, int(writer.PgConn().PID())).Scan(&waiting))
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatal("admission completed before observed gate wait", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("actual admission gate wait not observed")
		}
		time.Sleep(20 * time.Millisecond)
	}
	check(writeTx.Commit(ctx))
	select {
	case err = <-done:
		if err == nil || !strings.Contains(err.Error(), "target content/schema changed") {
			t.Fatal("wait-race committed original hidden from admission", err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var state string
	check(conn.QueryRow(ctx, "SELECT state FROM installation_recovery WHERE singleton").Scan(&state))
	if state != "normal" {
		t.Fatal("refused admission committed quarantine")
	}
	var audits int
	check(conn.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE action IN ('recovery.quarantined','recovery.physical_admitted')").Scan(&audits))
	if audits != 0 {
		t.Fatal("refused admission committed audit")
	}
	_, err = conn.Exec(ctx, "UPDATE users SET name=$2 WHERE id=$1", id, original)
	check(err)
	// Restoring this owned fixture must return the complete signed fingerprint.
	verifyTx, err := conn.Begin(ctx)
	check(err)
	data, err := FingerprintDatabase(ctx, verifyTx)
	check(err)
	check(verifyTx.Commit(ctx))
	if !reflect.DeepEqual(data, publication.Inspection.Payload.Data) {
		t.Fatal("owned original restore drifted")
	}
	var receipt json.RawMessage
	cliChecks := 0
	reconciliationChecks := 0
	if cli == "" {
		receipt, err = admit(inputs)
		check(err)
	} else {
		prefix := filepath.Join(directory, "quarantine-"+label+"-")
		publicFile := func(name string, key ed25519.PublicKey) string {
			der, err := x509.MarshalPKIXPublicKey(key)
			check(err)
			path := prefix + name + "-public.pem"
			check(evidence.Write(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
			return path
		}
		installationKey := publicFile("installation", installationPublic)
		checkpointKey := publicFile("checkpoint", checkpointPublic)
		raw, err := evidence.Read(filepath.Join(directory, "proof-"+label+"-public-key.json"))
		check(err)
		var referenceKey map[string]string
		check(json.Unmarshal(raw, &referenceKey))
		decoded, err := hex.DecodeString(referenceKey["public_key_hex"])
		check(err)
		proofKey := publicFile("reference", ed25519.PublicKey(decoded))
		trust := func(manifest, key, hash string) map[string]string {
			return map[string]string{"manifest": manifest, "public_key": key, "expected_sha256": hash}
		}
		checkpoints := []map[string]string{}
		for _, w := range cohort {
			cp := trust(prefix+"checkpoint-"+w.ID+".json", checkpointKey, inputs.Checkpoints[w.ID].EnvelopeSHA256)
			cp["workspace_id"] = w.ID
			checkpoints = append(checkpoints, cp)
		}
		request := map[string]any{"schema_version": 1, "kind": "noc.physical-quarantine-request", "reason": "Publication-bound isolated SQL lab; no operational release", "installation": trust(prefix+"installation.json", installationKey, inputs.Installation.SHA256), "checkpoints": checkpoints, "publication": map[string]any{"schema_version": 1, "kind": "noc.physical-admission-request", "base": trust(filepath.Join(directory, "physical-base-manifest.json"), filepath.Join(directory, "physical-base-public.pem"), publication.Base.SHA256), "archive": trust(filepath.Join(directory, "physical-archive-manifest.json"), filepath.Join(directory, "physical-archive-public.pem"), publication.Archive.SHA256), "reference": trust(filepath.Join(directory, "proof-"+label+"-reference-manifest.json"), proofKey, publication.Reference.SHA256), "inspection": trust(filepath.Join(directory, "proof-"+label+"-inspection-manifest.json"), proofKey, publication.Inspection.SHA256), "bundle": referenceFiles.Bundle, "inventory": referenceFiles.Inventory, "reference_log": referenceFiles.RecoveryLog, "inspection_log": inspectionFiles.RecoveryLog}}
		raw, err = json.Marshal(request)
		check(err)
		requestPath, connectionPath, outputPath := prefix+"request.json", prefix+"connection", prefix+"cli-receipt.json"
		check(evidence.Write(requestPath, raw))
		check(evidence.Write(connectionPath, []byte(dsn+"\n")))
		runCommand := func(name, operation, request, connection, output string, success bool) {
			command := exec.CommandContext(ctx, cli, operation, "--request", request, "--connection-file", connection, "--output", output)
			command.WaitDelay = 2 * time.Second
			raw, err := command.CombinedOutput()
			check(evidence.Write(prefix+"cli-"+name+".log", raw))
			if (err == nil) != success {
				t.Fatal("actual quarantine CLI outcome differed", name, err)
			}
			cliChecks++
		}
		runCLI := func(name, request, connection, output string, success bool) {
			runCommand(name, "physical-quarantine", request, connection, output, success)
		}
		runCLI("commit", requestPath, connectionPath, outputPath, true)
		receipt, err = evidence.Read(outputPath)
		check(err)
		runCLI("existing-output-denied", requestPath, connectionPath, outputPath, false)
		preserved, err := evidence.Read(outputPath)
		check(err)
		if !reflect.DeepEqual([]byte(receipt), preserved) {
			t.Fatal("CLI overwrote committed receipt")
		}
		retryPath := prefix + "cli-retry-receipt.json"
		runCLI("retry", requestPath, connectionPath, retryPath, true)
		retried, err := evidence.Read(retryPath)
		check(err)
		if !reflect.DeepEqual([]byte(receipt), retried) {
			t.Fatal("CLI retry changed committed receipt")
		}
		request["installation"] = trust(prefix+"installation.json", installationKey, strings.Repeat("f", 64))
		raw, err = json.Marshal(request)
		check(err)
		badRequest, badOutput := prefix+"bad-trust-request.json", prefix+"bad-trust-output.json"
		check(evidence.Write(badRequest, raw))
		runCLI("authority-before-connection-denied", badRequest, prefix+"missing-connection", badOutput, false)
		if _, err = evidence.Read(badOutput); err == nil {
			t.Fatal("failed CLI published receipt")
		}
		if os.Getenv("NOC_TEST_PHYSICAL_RECONCILIATION") == "disposable-lab" {
			if len(cohort) != 2 {
				t.Fatal("complete physical reconciliation fixture requires two domains")
			}
			// A real newer cursor in the second workspace blocks its access
			// transaction after the first workspace has durably reconciled.
			second := cohort[1].ID
			var before *int64
			check(conn.QueryRow(ctx, "SELECT (SELECT cursor FROM ui_cursors WHERE workspace_id=$1)", second).Scan(&before))
			_, err = conn.Exec(ctx, "INSERT INTO ui_cursors(workspace_id,cursor) VALUES($1,$2) ON CONFLICT(workspace_id) DO UPDATE SET cursor=excluded.cursor", second, inputs.Checkpoints[second].Payload.SourceCursor+1)
			check(err)
			partialPath := prefix + "reconciliation-partial.json"
			runCommand("reconciliation-partial-denied", "physical-reconcile", requestPath, connectionPath, partialPath, false)
			var partial struct {
				Completed           bool             `json:"reconciliation_completed"`
				FailedWorkspace     string           `json:"failed_workspace"`
				FailedPhase         string           `json:"failed_phase"`
				FreshReviewRequired bool             `json:"fresh_review_required"`
				ReleaseSupported    bool             `json:"release_supported"`
				Workspaces          []map[string]any `json:"workspaces"`
			}
			raw, err = evidence.Read(partialPath)
			check(err)
			check(json.Unmarshal(raw, &partial))
			if partial.Completed || partial.ReleaseSupported || !partial.FreshReviewRequired || partial.FailedWorkspace != second || partial.FailedPhase != "access" || len(partial.Workspaces) != 1 || partial.Workspaces[0]["access_receipt"] == nil || partial.Workspaces[0]["evidence_receipt"] == nil {
				t.Fatal("failed second workspace misstates committed progress")
			}
			var accessCount, evidenceCount int
			check(conn.QueryRow(ctx, "SELECT (SELECT count(*) FROM recovery_access_receipts),(SELECT count(*) FROM recovery_evidence_receipts)").Scan(&accessCount, &evidenceCount))
			if accessCount != 1 || evidenceCount != 1 {
				t.Fatal("failed workspace committed or earlier phases lost")
			}
			if before == nil {
				_, err = conn.Exec(ctx, "DELETE FROM ui_cursors WHERE workspace_id=$1", second)
			} else {
				_, err = conn.Exec(ctx, "UPDATE ui_cursors SET cursor=$2 WHERE workspace_id=$1", second, *before)
			}
			check(err)
			completePath, retryPath := prefix+"reconciliation-complete.json", prefix+"reconciliation-retry.json"
			runCommand("reconciliation-complete", "physical-reconcile", requestPath, connectionPath, completePath, true)
			runCommand("reconciliation-retry", "physical-reconcile", requestPath, connectionPath, retryPath, true)
			complete, err := evidence.Read(completePath)
			check(err)
			retry, err := evidence.Read(retryPath)
			check(err)
			if !reflect.DeepEqual(complete, retry) {
				t.Fatal("reconciliation retry replaced committed receipts")
			}
			check(json.Unmarshal(complete, &partial))
			if !partial.Completed || partial.ReleaseSupported || !partial.FreshReviewRequired || len(partial.Workspaces) != len(cohort) {
				t.Fatal("complete result misstates its reconciliation/review scope")
			}
			check(conn.QueryRow(ctx, "SELECT (SELECT count(*) FROM recovery_access_receipts),(SELECT count(*) FROM recovery_evidence_receipts)").Scan(&accessCount, &evidenceCount))
			if accessCount != len(cohort) || evidenceCount != len(cohort) {
				t.Fatal("complete retry duplicated/missed workspace receipts")
			}
			var recoveryAudits int
			check(conn.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE action IN ('recovery.access_reconciled','recovery.evidence_reconciled')").Scan(&recoveryAudits))
			if recoveryAudits != 2*len(cohort) {
				t.Fatal("complete retry duplicated/missed recovery audits")
			}
			for _, w := range cohort {
				var imported, entries int
				check(conn.QueryRow(ctx, `SELECT (receipt->>'topology_profiles_imported')::integer,
 (receipt->>'topology_history_entries_imported')::integer FROM recovery_evidence_receipts WHERE workspace_id=$1`, w.ID).Scan(&imported, &entries))
				if imported != postBackupRevocations[w.ID] || entries != postBackupRevocations[w.ID] {
					t.Fatal("physical checkpoint revocation import counts differ from actual original profile baseline")
				}
			}
			reconciliationChecks = 3
			if os.Getenv("NOC_TEST_PHYSICAL_ORIGINAL_REVIEW") == "disposable-lab" {
				u, err := url.Parse(dsn)
				check(err)
				u.Host = publication.Reference.Payload.Endpoint
				referenceConnection := prefix + "reference-connection"
				check(evidence.Write(referenceConnection, []byte(u.String()+"\n")))
				public, private, err := ed25519.GenerateKey(nil)
				check(err)
				der, err := x509.MarshalPKCS8PrivateKey(private)
				check(err)
				privatePath := prefix + "review-private.pem"
				check(evidence.Write(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})))
				publicPath := publicFile("review", public)
				runReview := func(label, operation string, extra []string, success bool) {
					command := exec.CommandContext(ctx, cli, append([]string{operation, "--request", requestPath}, extra...)...)
					command.WaitDelay = 2 * time.Second
					raw, err := command.CombinedOutput()
					check(evidence.Write(prefix+"cli-review-"+label+".log", raw))
					if (err == nil) != success {
						t.Fatal("physical original review CLI outcome differed", label, err, string(raw))
					}
				}
				sourcePath, manifestPath := prefix+"review-source.json", prefix+"review-manifest.json"
				connections := []string{"--connection-file", connectionPath, "--reference-connection-file", referenceConnection}
				runReview("capture", "physical-review", append(connections, "--output", sourcePath), true)
				runReview("seal", "physical-review-seal", []string{"--source", sourcePath, "--key", privatePath, "--output", manifestPath}, true)
				sealed, err := evidence.Read(manifestPath)
				check(err)
				verified, err := VerifyPhysicalReview(sealed, public, evidence.Hash(sealed), inputs, time.Now())
				check(err)
				if verified.Payload.ReleaseSupported || !verified.Payload.OriginalRowsVerified || verified.Payload.OriginalTables != len(data.Tables) {
					t.Fatal("physical original review scope differs")
				}
				origins := []string{"--manifest", manifestPath, "--key", publicPath, "--expected-sha256", evidence.Hash(sealed)}
				checkFreshOutput := func(path string) string {
					raw, err := evidence.Read(path)
					check(err)
					var result struct {
						SchemaVersion         int    `json:"schema_version"`
						Kind                  string `json:"kind"`
						ReviewSHA256          string `json:"review_sha256"`
						RecoveryID            string `json:"recovery_id"`
						InstallationID        string `json:"installation_id"`
						ObservationID         string `json:"observation_id"`
						CheckedAt             string `json:"checked_at"`
						CheckedBy             string `json:"checked_by"`
						TargetSnapshotMatches bool   `json:"target_snapshot_matches"`
						ReleaseSupported      bool   `json:"release_supported"`
					}
					check(evidence.Strict(raw, &result))
					captured, err := time.Parse(time.RFC3339Nano, verified.Payload.CapturedAt)
					check(err)
					checked, err := time.Parse(time.RFC3339Nano, result.CheckedAt)
					check(err)
					if result.SchemaVersion != 1 || result.Kind != "noc.physical-recovery-review-check" || result.ReviewSHA256 != evidence.Hash(sealed) || result.RecoveryID != verified.Payload.RecoveryID || result.InstallationID != inputs.Installation.Payload.InstallationID || !evidence.UUID.MatchString(result.ObservationID) || result.ObservationID == verified.Payload.ID || result.CheckedBy != verified.Payload.CapturedBy || !checked.After(captured) || checked.After(time.Now().Add(5*time.Minute)) || !result.TargetSnapshotMatches || result.ReleaseSupported {
						t.Fatal("fresh physical check output lost actual observation identity/clock or signed origin binding")
					}
					return result.ObservationID
				}
				runReview("offline-verify", "physical-review-verify", append(origins, "--output", prefix+"review-verified.json"), true)
				runReview("fresh-check", "physical-review-check", append(append([]string{}, connections...), append(origins, "--output", prefix+"review-check.json")...), true)
				observation := checkFreshOutput(prefix + "review-check.json")
				_, err = conn.Exec(ctx, "UPDATE users SET name=name||' review-tamper' WHERE id=$1", id)
				check(err)
				denied := prefix + "review-tamper-denied.json"
				runReview("original-tamper-denied", "physical-review-check", append(append([]string{}, connections...), append(origins, "--output", denied)...), false)
				if _, err = os.Stat(denied); !os.IsNotExist(err) {
					t.Fatal("failed original review published success")
				}
				_, err = conn.Exec(ctx, "UPDATE users SET name=$2 WHERE id=$1", id, original)
				check(err)
				runReview("fresh-resume", "physical-review-check", append(append([]string{}, connections...), append(origins, "--output", prefix+"review-resume.json")...), true)
				if checkFreshOutput(prefix+"review-resume.json") == observation {
					t.Fatal("separate fresh check reused historical observation identity")
				}
			}
		}
	}
	var parsed map[string]json.RawMessage
	check(json.Unmarshal(receipt, &parsed))
	var bound PhysicalQuarantineBinding
	check(json.Unmarshal(parsed["physical_admission"], &bound))
	if !bound.Publication.RetainedArtifactBytesVerified || bound.ReleaseSupported || len(bound.Checkpoints) != len(cohort) {
		t.Fatal("incomplete committed physical binding")
	}
	again, err := admit(inputs)
	check(err)
	if !reflect.DeepEqual(receipt, again) {
		t.Fatal("physical quarantine retry changed receipt")
	}
	changed, _, _, _ := signPhysicalCurrentAuthority(t, publication, payloads)
	if _, err = admit(changed); err == nil || !strings.Contains(err.Error(), "already bound") {
		t.Fatal("different signed authority retried", err)
	}
	// Durable receipt drift cannot lend an old quarantine a new origin binding.
	_, err = conn.Exec(ctx, `UPDATE installation_recovery SET receipt=jsonb_set(receipt,'{physical_admission,installation_manifest_sha256}',to_jsonb($1::text)) WHERE singleton`, strings.Repeat("f", 64))
	check(err)
	if _, err = admit(inputs); err == nil || !strings.Contains(err.Error(), "already bound") {
		t.Fatal("modified durable receipt accepted", err)
	}
	_, err = conn.Exec(ctx, "UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", []byte(receipt))
	check(err)
	_, err = conn.Exec(ctx, `UPDATE installation_recovery SET receipt=jsonb_set(receipt,'{workspaces}','0'::jsonb) WHERE singleton`)
	check(err)
	if _, err = admit(inputs); err == nil || !strings.Contains(err.Error(), "receipt/gate/audit linkage") {
		t.Fatal("changed outer quarantine receipt accepted", err)
	}
	_, err = conn.Exec(ctx, "UPDATE installation_recovery SET receipt=$1::jsonb WHERE singleton", []byte(receipt))
	check(err)
	var auditID string
	var auditRaw []byte
	check(conn.QueryRow(ctx, "SELECT id,data FROM audit_records WHERE action='recovery.physical_admitted' ORDER BY id LIMIT 1").Scan(&auditID, &auditRaw))
	_, err = conn.Exec(ctx, "UPDATE audit_records SET data='{}'::jsonb WHERE id=$1", auditID)
	check(err)
	if _, err = admit(inputs); err == nil || !strings.Contains(err.Error(), "receipt/gate/audit linkage") {
		t.Fatal("changed durable audit accepted", err)
	}
	_, err = conn.Exec(ctx, "UPDATE audit_records SET data=$2::jsonb WHERE id=$1", auditID, auditRaw)
	check(err)
	check(conn.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE action='recovery.physical_admitted'").Scan(&audits))
	if audits != len(cohort) {
		t.Fatal("physical admission audit duplicated/missing", audits)
	}
	if _, err = conn.Exec(ctx, "SELECT require_normal_installation()"); err == nil {
		t.Fatal("physical quarantine released operations")
	}
	var sessions, credentials, active int
	check(conn.QueryRow(ctx, `SELECT (SELECT count(*) FROM sessions),(SELECT count(*) FROM connector_credentials WHERE active),(SELECT count(*) FROM workspaces WHERE state='active')`).Scan(&sessions, &credentials, &active))
	if sessions != 0 || credentials != 0 || active != 0 {
		t.Fatal("physical quarantine left authority active")
	}
	check(evidence.Write(filepath.Join(directory, "quarantine-"+label+"-receipt.json"), receipt))
	result, _ := json.Marshal(map[string]any{"schema_version": 1, "kind": "noc.physical-quarantine-lab-result", "label": label, "workspace_count": len(cohort), "complete_original_tables": len(data.Tables), "paused_admission_denied": true, "actual_gate_wait_observed": true, "post_wait_committed_original_denied": true, "denied_gate_and_audit_rollback": true, "exact_original_restored": true, "physical_quarantine_committed": true, "durable_checkpoint_publication_binding": bound, "stable_retry": true, "different_signed_authority_denied": true, "changed_durable_receipt_denied": true, "changed_outer_receipt_denied": true, "changed_audit_denied": true, "per_workspace_audit_count": audits, "normal_operations_denied": true, "sessions_remaining": sessions, "active_credentials_remaining": credentials, "cli_checks": cliChecks, "reconciliation_checks": reconciliationChecks, "release_supported": false})
	check(evidence.Write(filepath.Join(directory, fmt.Sprintf("quarantine-%s-result.json", label)), result))
	return currentTopology
}
