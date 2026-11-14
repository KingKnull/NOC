package platform

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/dbschema"
	"noc.local/platform/internal/sentinel"
)

func TestSentinelExpiryPostgresApprovedLostIssuanceRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	x := sentinelExpiryFixture(t, ctx, true)
	command, done, logPath := x.start(t, ctx)
	sentinelExpiryWait(t, ctx, 5*time.Second, "lost issuance not reached", func() bool {
		log, _ := os.ReadFile(logPath)
		return x.issueDrops.Load() == 1 && bytes.Contains(log, []byte(`"state":"renewal_pending"`))
	})
	sentinelExpiryWait(t, ctx, 20*time.Second, "prior leaf did not genuinely expire", func() bool { return !x.old.Current() })
	sentinelExpiryStop(t, command, done)
	pendingPath := filepath.Join(x.cfg.ControlPlane.IdentityDirectory, "renewal.json")
	pendingBefore, err := os.ReadFile(pendingPath)
	if err != nil {
		t.Fatal(err)
	}
	inspect := exec.CommandContext(ctx, x.binary, "recovery-request", "--config", x.configPath)
	inspect.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
	raw, err := inspect.Output()
	var intent sentinel.RenewalRecoveryRequest
	if err != nil || sentinel.DecodeStrictJSON(raw, &intent, 8<<10) != nil || intent.AgentID != x.old.Enrollment.AgentID || intent.PreviousSHA256 != x.old.CertificateSHA256 || !sentinel.IsSHA256(intent.CSRSHA256) || bytes.Contains(raw, []byte("PRIVATE KEY")) {
		t.Fatal("native public recovery request failed", err)
	}
	exportPath := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + intent.AgentID + "/certificates/" + intent.RequestID + "/recover-issuance"
	body := Object{"previous_sha256": intent.PreviousSHA256, "csr_sha256": intent.CSRSHA256, "reason": "Explicit disposable lost-issuance recovery approval"}
	wrong := Clone(body)
	wrong["csr_sha256"] = strings.Repeat("f", 64)
	monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", exportPath, wrong, 0, "", 412)
	adminURL, err := monitoringLoopAdmin(os.Getenv("NOC_TEST_ADMIN_URL"))
	if err != nil {
		t.Fatal(err)
	}
	ownerURL := *adminURL
	ownerURL.Path = "/" + x.store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	// The actual deferred trigger fires at COMMIT after approval/audit code
	// completed. It belongs only to this disposable test database.
	_, err = owner.Exec(ctx, `CREATE FUNCTION public.noc_recovery_commit_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'disposable recovery export commit fault'; END $$;
CREATE CONSTRAINT TRIGGER noc_recovery_commit_fault AFTER INSERT ON public.audit_records DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (NEW.action='sentinel.certificate.recovery_approved_export') EXECUTE FUNCTION public.noc_recovery_commit_fault();`)
	if err != nil {
		t.Fatal(err)
	}
	monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", exportPath, body, 0, "", 500)
	var rejectedAudits int
	if err = owner.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE resource_id=$1 AND action='sentinel.certificate.recovery_approved_export'", intent.RequestID).Scan(&rejectedAudits); err != nil || rejectedAudits != 0 {
		t.Fatal("failed export commit retained approval audit", err)
	}
	if _, err = owner.Exec(ctx, "DROP TRIGGER noc_recovery_commit_fault ON public.audit_records; DROP FUNCTION public.noc_recovery_commit_fault()"); err != nil {
		t.Fatal(err)
	}
	issuance := monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", exportPath, body, 0, "", 200)
	if err = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		agent, err := tx.sentinelGet(ctx, "sentinel_agents", intent.AgentID)
		if err != nil || Str(agent, "certificate_generation") != "1" {
			return errors.New("export changed current generation")
		}
		var n int
		if err = tx.sql.QueryRow(ctx, "SELECT count(*) FROM audit_records WHERE workspace_id=$1 AND resource_id=$2 AND action='sentinel.certificate.recovery_approved_export'", tx.WS, intent.RequestID).Scan(&n); err != nil || n != 1 {
			return errors.New("recovery approval audit missing")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "approved-issuance.json")
	bad := Clone(issuance)
	bad["request_id"] = x.request.EventID
	if err = os.WriteFile(file, Marshal(bad), 0600); err != nil {
		t.Fatal(err)
	}
	before := x.handlerCalls.Load()
	if _, err = sentinel.RecoverRenewal(ctx, *x.cfg.ControlPlane, file); err == nil || x.handlerCalls.Load() != before {
		t.Fatal("mismatched import reached activation")
	}
	after, _ := os.ReadFile(pendingPath)
	if !bytes.Equal(after, pendingBefore) {
		t.Fatal("rejected import altered pending state")
	}
	if err = os.WriteFile(file, Marshal(issuance), 0600); err != nil {
		t.Fatal(err)
	}
	recoverCommand := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, x.binary, "recover-renewal", "--config", x.configPath, "--issuance-file", file)
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TZ=UTC"}
		return cmd
	}
	raw, err = recoverCommand().CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Fatal("blocked activation reported recovery", err)
	}
	i, err := sentinel.LoadIdentity(*x.cfg.ControlPlane)
	if err != nil {
		t.Fatal("valid imported pending state missing", err)
	}
	if i.Current() {
		t.Fatal("import granted expired transport authority")
	}
	i.Close()
	x.blockActivate.Store(false)
	raw, err = recoverCommand().Output()
	var ack sentinel.RenewalActivationResponse
	if err != nil || sentinel.DecodeStrictJSON(raw, &ack, 16<<10) != nil || ack.State != "active" || ack.Generation != "2" || ack.AgentID != intent.AgentID {
		t.Fatal("actual native approved recovery failed", err)
	}
	for path, hash := range x.ciphertexts {
		if fileSHA256ForSentinel(t, path) != hash {
			t.Fatal("approved recovery rewrote original ciphertext")
		}
	}
	i, err = sentinel.LoadIdentity(*x.cfg.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	if !i.Current() || i.Generation() != "2" {
		t.Fatal("new current identity not committed")
	}
	i.Close()
	x.sampleAllowed.Store(true)
	command, done, _ = x.start(t, ctx)
	sentinelExpiryWait(t, ctx, 8*time.Second, "recovered daemon did not replay historical original", func() bool {
		ok := false
		_ = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
			row, err := tx.sentinelGet(ctx, "sentinel_samples", x.request.EventID)
			ok = err == nil && Str(row, "state") == "accepted"
			return nil
		})
		return ok
	})
	sentinelExpiryStop(t, command, done)
	evidence := Object{"approved_lost_issuance_recovered": true, "actual_native_recovery_command": true, "wrong_import_no_network_or_mutation": true, "failed_activation_retained_import": true, "safe_approval_audit_committed": true, "failed_sql_commit_no_export_or_audit": true, "export_did_not_advance_generation": true, "real_prior_expiry": x.old.Certificate.Leaf.NotAfter.UTC(), "production_ready": false, "schema_version": dbschema.Current}
	finishSentinelRenewalLive(t, ctx, x.server, x.store, x.cfg, x.request, x.canonical, ack.CertificateSHA256, evidence)
	monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", exportPath, body, 0, "", 412)
	sentinelRecoveryRevocationAfterExport(t, ctx)
	evidence["revocation_after_export_denied_activation"] = true
	t.Log("SENTINEL_EXPIRY_EVIDENCE " + string(Marshal(evidence)))
}

func sentinelRecoveryRevocationAfterExport(t *testing.T, ctx context.Context) {
	t.Helper()
	x := sentinelExpiryFixture(t, ctx, true)
	command, done, logPath := x.start(t, ctx)
	sentinelExpiryWait(t, ctx, 5*time.Second, "revocation fixture lost issuance not reached", func() bool {
		log, _ := os.ReadFile(logPath)
		return x.issueDrops.Load() == 1 && bytes.Contains(log, []byte(`"state":"renewal_pending"`))
	})
	sentinelExpiryWait(t, ctx, 20*time.Second, "revocation fixture prior leaf not expired", func() bool { return !x.old.Current() })
	sentinelExpiryStop(t, command, done)
	intent, err := sentinel.InspectRenewalRecovery(*x.cfg.ControlPlane)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + CoreWorkspace + "/sentinel/agents/" + intent.AgentID
	body := Object{"previous_sha256": intent.PreviousSHA256, "csr_sha256": intent.CSRSHA256, "reason": "Disposable revocation-after-export negative"}
	issuance := monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", base+"/certificates/"+intent.RequestID+"/recover-issuance", body, 0, "", 200)
	monitoringLoopCall(t, ctx, x.operator, x.origin, x.requester, "POST", base+"/revoke", Object{"reason": "Disposable revocation after approved export"}, 0, "", 200)
	file := filepath.Join(t.TempDir(), "issued-before-revoke.json")
	if err = os.WriteFile(file, Marshal(issuance), 0600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(x.cfg.ControlPlane.IdentityDirectory, "identity.json")
	before, _ := os.ReadFile(manifest)
	x.blockActivate.Store(false)
	if _, err = sentinel.RecoverRenewal(ctx, *x.cfg.ControlPlane, file); err == nil {
		t.Fatal("revoked authority recovered using prior export")
	}
	after, _ := os.ReadFile(manifest)
	if !bytes.Equal(before, after) {
		t.Fatal("denied recovery changed manifest")
	}
	for path, hash := range x.ciphertexts {
		if fileSHA256ForSentinel(t, path) != hash {
			t.Fatal("denied recovery changed backlog")
		}
	}
	if err = x.store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		agent, err := tx.sentinelGet(ctx, "sentinel_agents", intent.AgentID)
		if err == nil && (Str(agent, "state") != "revoked" || Str(agent, "certificate_generation") != "1") {
			return errors.New("denied activation changed revoked generation")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}
