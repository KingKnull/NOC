package recovery

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
func qualifyPhysicalQuarantine(t *testing.T, ctx context.Context, conn *pgx.Conn, dsn, directory, label string, publication PhysicalAdmissionInputs, referenceFiles, inspectionFiles PhysicalFiles) {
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
	check(writeTx.QueryRow(ctx, "SELECT id,body FROM incident_updates ORDER BY id LIMIT 1").Scan(&id, &original))
	_, err = writeTx.Exec(ctx, "UPDATE incident_updates SET body='Concurrent committed physical admission denial' WHERE id=$1", id)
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
	_, err = conn.Exec(ctx, "UPDATE incident_updates SET body=$2 WHERE id=$1", id, original)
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
	receipt, err := admit(inputs)
	check(err)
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
	result, _ := json.Marshal(map[string]any{"schema_version": 1, "kind": "noc.physical-quarantine-lab-result", "label": label, "workspace_count": len(cohort), "complete_original_tables": len(data.Tables), "paused_admission_denied": true, "actual_gate_wait_observed": true, "post_wait_committed_original_denied": true, "denied_gate_and_audit_rollback": true, "exact_original_restored": true, "physical_quarantine_committed": true, "durable_checkpoint_publication_binding": bound, "stable_retry": true, "different_signed_authority_denied": true, "changed_durable_receipt_denied": true, "per_workspace_audit_count": audits, "normal_operations_denied": true, "sessions_remaining": sessions, "active_credentials_remaining": credentials, "release_supported": false})
	check(evidence.Write(filepath.Join(directory, fmt.Sprintf("quarantine-%s-result.json", label)), result))
}
