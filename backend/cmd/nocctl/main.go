package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"noc.local/platform/internal/bundle"
	"noc.local/platform/internal/diagnostics"
	"noc.local/platform/internal/evidence"
	"noc.local/platform/internal/platform"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "log-anomaly-validate" {
		if err := logAnomalyValidationCommand(os.Args[2:]); err != nil && err != flag.ErrHelp {
			fail(err.Error())
		}
		return
	}
	// Physical proof commands take explicit protected inputs, independent of
	// operational configuration and deployment-wide secret environment loading.
	if len(os.Args) >= 2 && isPhysicalRecoveryCommand(os.Args[1]) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := physicalRecoveryCommand(ctx, os.Args[1], os.Args[2:]); err != nil {
			fail(err.Error())
		}
		return
	}
	// Pure local planning needs no deployment secrets, network, database or
	// live authorization context.
	if len(os.Args) >= 2 && os.Args[1] == "telemetry-workload" {
		fit, err := telemetryWorkloadCommand(os.Args[2:])
		if err == flag.ErrHelp {
			return
		}
		if err != nil {
			fail(err.Error())
		}
		if !fit {
			os.Exit(2)
		}
		return
	}
	if err := platform.LoadSecretEnv(); err != nil {
		fail(err.Error())
	}
	if len(os.Args) < 2 {
		fmt.Println("nocctl log-anomaly-validate | telemetry-workload | collector-repair-seal | collector-repair-verify | status | doctor | support-export | migrate | workspace-create | workspace-info | workspace-transition | member-enroll | backup | backup-capture | backup-seal | backup-verify | restore-check | physical-base-capture | physical-base-seal | physical-base-verify | physical-archive-publish | physical-archive-seal | physical-archive-verify | physical-archive-extract | physical-reference-capture | physical-reference-seal | physical-reference-verify | physical-target-check | physical-target-seal | physical-target-verify | physical-admission-check | physical-quarantine | physical-reconcile | physical-review | physical-review-seal | physical-review-verify | physical-review-check | restore-check-seal | restore-check-verify | backup-keygen | backup-key-info | backup-protect | backup-storage-seal | backup-storage-verify | backup-decrypt | installation-capture | installation-seal | installation-verify | evidence-seal | evidence-verify | recovery-plan | recovery-quarantine | recovery-access | recovery-evidence | recovery-review | recovery-review-seal | recovery-review-verify | recovery-review-check | preservation-capture | preservation-seal | preservation-verify | preservation-restore-check | preservation-restore-seal | preservation-restore-verify | bundle-keygen | bundle-seal | bundle-verify\nUse a command with -h for options. Secret values can use NOC_*_FILE configuration.")
		return
	}
	timeout := 30 * time.Second
	if os.Args[1] == "backup" || os.Args[1] == "backup-capture" || os.Args[1] == "backup-seal" || os.Args[1] == "backup-verify" || os.Args[1] == "restore-check" || os.Args[1] == "installation-capture" {
		timeout = 30 * time.Minute
	}
	if os.Args[1] == "backup-protect" || os.Args[1] == "backup-storage-seal" || os.Args[1] == "backup-storage-verify" || os.Args[1] == "backup-decrypt" {
		timeout = 30 * time.Minute
	}
	if os.Args[1] == "recovery-review" || os.Args[1] == "recovery-review-check" {
		timeout = 30 * time.Minute
	}
	switch os.Args[1] {
	case "preservation-capture", "preservation-seal", "preservation-verify", "preservation-restore-check", "preservation-restore-seal", "preservation-restore-verify":
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	switch os.Args[1] {
	case "collector-repair-seal", "collector-repair-verify":
		if err := collectorAuthorityCommand(os.Args[1], os.Args[2:]); err != nil {
			fail(err.Error())
		}
	case "preservation-capture", "preservation-seal", "preservation-verify", "preservation-restore-check", "preservation-restore-seal", "preservation-restore-verify":
		if err := preservationCommand(ctx, os.Args[1], os.Args[2:]); err != nil {
			fail(err.Error())
		}
	case "restore-check-seal", "restore-check-verify", "recovery-review", "recovery-review-seal", "recovery-review-verify", "recovery-review-check":
		if err := recoveryReviewCommand(ctx, os.Args[1], os.Args[2:]); err != nil {
			fail(err.Error())
		}
	case "backup-keygen", "backup-key-info", "backup-protect", "backup-storage-seal", "backup-storage-verify", "backup-decrypt":
		if err := storageArtifactCommand(ctx, os.Args[1], os.Args[2:]); err != nil {
			fail(err.Error())
		}
	case "backup-capture", "backup-seal", "backup-verify", "restore-check", "installation-capture", "installation-seal", "installation-verify":
		if err := recoveryArtifactCommand(ctx, os.Args[1], os.Args[2:]); err != nil {
			fail(err.Error())
		}
	case "doctor", "support-export":
		flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
		base := os.Getenv("NOC_API_URL")
		if base == "" {
			base = "https://noc.local"
		}
		o := diagnostics.Options{MetricsToken: os.Getenv("NOC_METRICS_TOKEN")}
		flags.StringVar(&o.APIURL, "api", base, "Local installation HTTPS origin")
		flags.StringVar(&o.CAFile, "ca-file", "", "Trusted internal CA PEM file")
		flags.BoolVar(&o.Development, "development", false, "Permit HTTP probes to loopback only")
		flags.BoolVar(&o.Offline, "offline", false, "Skip component probes and export local CLI metadata")
		output := flags.String("output", "", "New local diagnostic JSON path; required for support-export")
		flags.Parse(os.Args[2:])
		if os.Args[1] == "support-export" && *output == "" {
			fail("--output is required")
		}
		client, err := diagnostics.NewClient(o)
		if err != nil {
			fail(err.Error())
		}
		report, err := diagnostics.Collect(ctx, o, client)
		if err != nil {
			fail(err.Error())
		}
		if *output != "" {
			digest, err := diagnostics.Export(report, *output)
			if err != nil {
				fail(err.Error())
			}
			fmt.Printf("Local diagnostic snapshot written; SHA256 %s\n", digest)
		} else {
			raw, _ := json.MarshalIndent(report, "", "  ")
			fmt.Println(string(raw))
		}
		if os.Args[1] == "doctor" {
			for _, check := range report.Checks {
				if check.Status == "failed" {
					os.Exit(1)
				}
			}
		}
	case "workspace-info":
		flags := flag.NewFlagSet("workspace-info", flag.ExitOnError)
		id := flags.String("workspace", "", "Workspace UUID")
		flags.Parse(os.Args[2:])
		result, err := platform.InspectWorkspace(ctx, adminDSN(), *id)
		if err != nil {
			fail("workspace inspection failed: " + err.Error())
		}
		output, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(output))
	case "workspace-transition":
		flags := flag.NewFlagSet("workspace-transition", flag.ExitOnError)
		id := flags.String("workspace", "", "Workspace UUID")
		state := flags.String("state", "", "active/suspended/archived")
		reason := flags.String("reason", "", "Commissioning or operational reason")
		version := flags.Int64("version", 0, "Current workspace version from workspace-info")
		retention := flags.Int("retention-days", 730, "Approved archival retention floor (1–3650 days); does not perform deletion")
		flags.Parse(os.Args[2:])
		result, err := platform.CommissionWorkspaceTransition(ctx, adminDSN(), *id, *state, *reason, *version, *retention)
		if err != nil {
			fail("workspace transition failed: " + err.Error())
		}
		output, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(output))
	case "workspace-create":
		flags := flag.NewFlagSet("workspace-create", flag.ExitOnError)
		name := flags.String("name", "", "Operational workspace name")
		flags.Parse(os.Args[2:])
		id, err := platform.CreateWorkspace(ctx, adminDSN(), *name)
		if err != nil {
			fail("workspace commissioning failed: " + err.Error())
		}
		fmt.Println(id)
	case "member-enroll":
		flags := flag.NewFlagSet("member-enroll", flag.ExitOnError)
		e := platform.Enrollment{}
		flags.StringVar(&e.Issuer, "issuer", "", "Local HTTPS OIDC issuer")
		flags.StringVar(&e.Subject, "subject", "", "Immutable OIDC subject, verified in local identity provider")
		flags.StringVar(&e.Username, "username", "", "Local username")
		flags.StringVar(&e.Name, "name", "", "Display name")
		flags.StringVar(&e.Workspace, "workspace", "", "Workspace UUID")
		flags.StringVar(&e.Role, "role", "operator", "viewer/operator/engineer/lead/admin/auditor")
		flags.Func("site", "Allowed site; repeat for multiple sites. Omit for whole workspace.", func(site string) error { e.Sites = append(e.Sites, site); return nil })
		flags.Parse(os.Args[2:])
		id, err := platform.EnrollMember(ctx, adminDSN(), e)
		if err != nil {
			fail("membership enrollment failed: " + err.Error())
		}
		fmt.Println(id)
	case "backup":
		flags := flag.NewFlagSet("backup", flag.ExitOnError)
		output := flags.String("output", "", "New path for PostgreSQL custom-format archive")
		flags.Parse(os.Args[2:])
		if *output == "" {
			fail("--output is required")
		}
		if err := backup(ctx, *output); err != nil {
			fail(err.Error())
		}
		fmt.Println("Logical backup written. Verify it by restoring into a separate test database.")
	case "evidence-seal":
		flags := flag.NewFlagSet("evidence-seal", flag.ExitOnError)
		input := flags.String("source", "", "Complete retained checkpoint source JSON")
		keyFile := flags.String("key", "", "Separately held Ed25519 private signing key")
		output := flags.String("output", "", "New private signed checkpoint file")
		flags.Parse(os.Args[2:])
		if *input == "" || *keyFile == "" || *output == "" {
			fail("--source, --key and --output are required")
		}
		raw, err := evidence.Read(*input)
		if err != nil {
			fail(err.Error())
		}
		source, err := evidence.ParseSource(raw)
		if err != nil {
			fail(err.Error())
		}
		key, err := evidence.PrivateKey(*keyFile)
		if err != nil {
			fail(err.Error())
		}
		sealed, err := evidence.Seal(source, key, time.Now())
		if err != nil {
			fail(err.Error())
		}
		if err = evidence.Write(*output, sealed); err != nil {
			fail(err.Error())
		}
		fmt.Printf("Signed retention checkpoint written. Preserve this SHA256 independently: %s\n", evidence.Hash(sealed))
	case "evidence-verify", "recovery-plan", "recovery-quarantine", "recovery-access", "recovery-evidence":
		flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
		checkpoint := flags.String("checkpoint", "", "Signed checkpoint JSON")
		keyFile := flags.String("key", "", "Independently trusted public signing key")
		expected := flags.String("expected-sha256", "", "Latest expected checkpoint digest from independent custody")
		output := flags.String("output", "", "New private recovery plan path; required for recovery-plan")
		reason := flags.String("reason", "", "Required reason for recovery-quarantine/recovery-access/recovery-evidence against an isolated restored target")
		flags.Parse(os.Args[2:])
		if *checkpoint == "" || *keyFile == "" || *expected == "" {
			fail("--checkpoint, --key and --expected-sha256 are required")
		}
		raw, err := evidence.Read(*checkpoint)
		if err != nil {
			fail(err.Error())
		}
		key, err := evidence.PublicKey(*keyFile)
		if err != nil {
			fail(err.Error())
		}
		verified, err := evidence.Verify(raw, key, *expected, time.Now())
		if err != nil {
			fail(err.Error())
		}
		if os.Args[1] == "evidence-verify" {
			fmt.Printf("Verified capture %s for installation %s / workspace %s; %d deletion entries. This does not prove recovery applied them.\n", verified.Payload.CaptureID, verified.Payload.InstallationID, verified.Payload.Workspace.ID, len(verified.Payload.Ledger))
			break
		}
		if os.Args[1] == "recovery-plan" && *output == "" {
			fail("--output is required")
		}
		dsn := os.Getenv("NOC_RECOVERY_URL")
		if dsn == "" {
			fail("NOC_RECOVERY_URL is required for isolated restored-database inspection")
		}
		if os.Args[1] == "recovery-quarantine" || os.Args[1] == "recovery-access" || os.Args[1] == "recovery-evidence" {
			var receipt platform.Object
			if os.Args[1] == "recovery-quarantine" {
				receipt, err = platform.QuarantineRecovery(ctx, dsn, verified, *reason)
			} else if os.Args[1] == "recovery-access" {
				receipt, err = platform.ReconcileRecoveryAccess(ctx, dsn, verified, *reason)
			} else {
				receipt, err = platform.ReconcileRecoveryEvidence(ctx, dsn, verified, *reason)
			}
			if err != nil {
				fail("recovery operation failed: " + err.Error())
			}
			raw, err := json.MarshalIndent(receipt, "", "  ")
			if err != nil {
				fail(err.Error())
			}
			fmt.Println(string(raw))
			break
		}
		target, err := platform.InspectRecoveryTarget(ctx, dsn, verified.Payload)
		if err != nil {
			fail("recovery inspection failed: " + err.Error())
		}
		plan, err := evidence.BuildPlan(verified, target)
		if err != nil {
			fail(err.Error())
		}
		planned, err := json.MarshalIndent(plan, "", "  ")
		if err != nil {
			fail(err.Error())
		}
		if err = evidence.Write(*output, planned); err != nil {
			fail(err.Error())
		}
		fmt.Printf("Read-only recovery plan written: %d actions, %d blockers. No data/access changes were applied.\n", len(plan.Actions), len(plan.Blockers))
		if !plan.Compatible {
			os.Exit(2)
		}
	case "bundle-keygen":
		flags := flag.NewFlagSet("bundle-keygen", flag.ExitOnError)
		private := flags.String("private", "", "New private PEM path (offline signing machine)")
		public := flags.String("public", "", "New trusted public PEM path")
		flags.Parse(os.Args[2:])
		if *private == "" || *public == "" {
			fail("--private and --public are required")
		}
		if err := bundle.Keygen(*private, *public); err != nil {
			fail(err.Error())
		}
		fmt.Println("Ed25519 keys created. Distribute the public key through your trusted installation channel.")
	case "bundle-seal":
		flags := flag.NewFlagSet("bundle-seal", flag.ExitOnError)
		directory := flags.String("directory", "", "Release directory containing images/configuration")
		release := flags.String("release", "", "Release identifier")
		key := flags.String("key", "", "Offline private signing key")
		flags.Parse(os.Args[2:])
		if *directory == "" || *key == "" {
			fail("--directory and --key are required")
		}
		if err := bundle.Seal(*directory, *release, *key); err != nil {
			fail(err.Error())
		}
		fmt.Println("Manifest and Ed25519 signature written.")
	case "bundle-verify":
		flags := flag.NewFlagSet("bundle-verify", flag.ExitOnError)
		directory := flags.String("directory", "", "Release directory")
		key := flags.String("key", "", "Independently trusted public signing key")
		flags.Parse(os.Args[2:])
		if *directory == "" || *key == "" {
			fail("--directory and --key are required")
		}
		manifest, err := bundle.Verify(*directory, *key)
		if err != nil {
			fail(err.Error())
		}
		fmt.Printf("Verified %s: %d files.\n", manifest.Release, len(manifest.Files))
	case "migrate":
		dsn := os.Getenv("NOC_MIGRATION_URL")
		password := os.Getenv("NOC_RUNTIME_PASSWORD")
		if dsn == "" || len(password) < 24 {
			fail("NOC_MIGRATION_URL and a 24+ character NOC_RUNTIME_PASSWORD are required")
		}
		if err := platform.Migrate(ctx, dsn, "noc_runtime", password); err != nil {
			fail("migration failed: " + err.Error())
		}
		fmt.Println("Schema migrations applied; non-owner noc_runtime role configured.")
	case "status":
		base := os.Getenv("NOC_API_URL")
		if base == "" {
			base = "http://127.0.0.1:8728"
		}
		request, _ := http.NewRequestWithContext(ctx, "GET", base+"/health/ready", nil)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			fail("API unavailable")
		}
		defer response.Body.Close()
		var payload any
		if err = json.NewDecoder(response.Body).Decode(&payload); err != nil {
			fail("invalid health response")
		}
		output, _ := json.MarshalIndent(payload, "", "  ")
		fmt.Println(string(output))
		if response.StatusCode != 200 {
			os.Exit(1)
		}
	default:
		fail("unknown command")
	}
}
func adminDSN() string {
	dsn := os.Getenv("NOC_MIGRATION_URL")
	if dsn == "" {
		fail("NOC_MIGRATION_URL is required for local commissioning")
	}
	return dsn
}
func backup(ctx context.Context, output string) error {
	dsn := os.Getenv("NOC_BACKUP_URL")
	if dsn == "" {
		return fmt.Errorf("NOC_BACKUP_URL is required; use a dedicated backup identity")
	}
	if _, err := os.Lstat(output); err == nil {
		return fmt.Errorf("backup destination already exists")
	}
	file, err := os.CreateTemp(filepath.Dir(output), ".noc-backup-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	command := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--no-owner", "--no-privileges")
	command.Env = append(os.Environ(), "PGDATABASE="+dsn)
	command.Stdout = file
	if err = command.Run(); err != nil {
		file.Close()
		return fmt.Errorf("pg_dump failed; check backup connection and local PostgreSQL tools")
	}
	if err = file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err = file.Close(); err != nil {
		return err
	}
	// Hard-link publication never overwrites an existing destination.
	return os.Link(temp, output)
}
func fail(message string) { fmt.Fprintln(os.Stderr, message); os.Exit(1) }
