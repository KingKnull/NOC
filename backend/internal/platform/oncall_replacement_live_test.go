package platform

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Uses a disposable database and dedicated non-owner runtime role. Metadata
// domain/HTTP tests do not stand in for this actual pgx/RLS transaction case.
func TestDutyReplacementLivePGXAtomicCutoverRollbackAndWithdrawal(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; actual non-owner calendar pgx cutover remains unqualified")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("dedicated test PostgreSQL URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("test administrator connection failed")
	}
	defer admin.Close(context.Background())
	name, role := "noc_duty_"+Token()[:12], "noc_duty_runtime_"+Token()[:12]
	quotedDB, quotedRole := pgx.Identifier{name}.Sanitize(), pgx.Identifier{role}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quotedDB); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+quotedDB+" WITH (FORCE)"); err != nil {
			t.Error("disposable duty database cleanup failed")
		}
		if _, err := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+quotedRole); err != nil {
			t.Error("disposable runtime role cleanup failed")
		}
	}()
	u.Path = "/" + name
	u.RawPath = ""
	q := u.Query()
	q.Del("dbname")
	q.Del("database")
	q.Del("user")
	q.Del("password")
	u.RawQuery = q.Encode()
	targetDSN := u.String()
	cfg, err := pgx.ParseConfig(targetDSN)
	if err != nil || cfg.Database != name {
		t.Fatal("resolved disposable database differs; no migration attempted")
	}
	password := Token()
	if err = Migrate(ctx, targetDSN, role, password); err != nil {
		t.Fatal(err)
	}
	owner, err := pgx.Connect(ctx, targetDSN)
	if err != nil {
		t.Fatal("disposable duty database connection failed")
	}
	defer owner.Close(context.Background())
	var actual string
	if err = owner.QueryRow(ctx, "SELECT current_database()").Scan(&actual); err != nil || actual != name {
		t.Fatal("resolved disposable database differs; no fixture writes attempted")
	}
	secondary := ID()
	for _, user := range []struct{ id, name, role string }{{BootstrapUser, "Primary", "admin"}, {secondary, "Secondary", "lead"}} {
		if _, err = owner.Exec(ctx, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1::uuid,$1::text,$2,'local',$1::text)", user.id, user.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = owner.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Duty test')", CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$3,'admin'),($2,$3,'lead')", BootstrapUser, secondary, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(role, password)
	runtimeDSN := u.String()
	runtimeCfg, err := pgx.ParseConfig(runtimeDSN)
	if err != nil || runtimeCfg.User != role || runtimeCfg.Database != name {
		t.Fatal("runtime role/database override failed")
	}
	store, err := Open(ctx, Config{DatabaseURL: runtimeDSN})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Pool.Close()
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)
	store.Clock = func() time.Time { return now }
	server := &Server{}
	principal := Principal{ID: BootstrapUser, Name: "Primary"}
	membership := Membership{ID: CoreWorkspace, Role: "admin"}
	var source, target Object
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		source, err = server.createCoordination(ctx, tx, principal, membership, "oncall_schedules", Object{"name": "Current duty", "site": "Tripoli DC", "reason": "Live transaction fixture", "starts_at": Stamp(now.Add(-time.Hour)), "ends_at": Stamp(now.Add(8 * time.Hour)), "primary_id": BootstrapUser, "secondary_id": secondary})
		if err != nil {
			return err
		}
		if err = tx.Put(ctx, "oncall_schedules", source, 0); err != nil {
			return err
		}
		if err = tx.approveCoordination(ctx, "oncall_schedules", source); err != nil {
			return err
		}
		source["state"] = "approved"
		source["routing_binding_version"] = 2
		source["routing_definition_sha256"] = dutyDefinitionHash(source)
		if err = tx.Put(ctx, "oncall_schedules", source, 1); err != nil {
			return err
		}
		route := NewObject(now, Object{"state": "approved", "starts_at": Stamp(now.Add(-time.Hour)), "ends_at": Stamp(now.Add(24 * time.Hour)), "primary_route": "noc.primary", "fallback_route": "noc.fallback", "ack_timeout_seconds": 60})
		return tx.Put(ctx, "notification_routes", route, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	cutover := now.Add(time.Hour)
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		var err error
		target, err = server.createCoordination(ctx, tx, principal, membership, "oncall_schedules", Object{"name": "Incoming duty", "site": "Tripoli DC", "reason": "Atomic replacement", "starts_at": Stamp(cutover), "ends_at": Stamp(now.Add(8 * time.Hour)), "primary_id": secondary, "secondary_id": BootstrapUser, "replaces_id": Str(source, "id"), "replaces_version": fmt.Sprint(Num(source, "version")), "cutover_at": Stamp(cutover)})
		if err != nil {
			return err
		}
		return tx.Put(ctx, "oncall_schedules", target, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	body := replacementApprovalBody(target)
	reviewer := Principal{ID: secondary, Name: "Secondary"}
	reviewMembership := Membership{ID: CoreWorkspace, Role: "lead"}
	forced := errors.New("forced pgx cutover rollback")
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(ctx, "oncall_schedules", Str(target, "id"))
		if err != nil {
			return err
		}
		if err = tx.approveDutyReplacement(ctx, reviewer, reviewMembership, o, body); err != nil {
			return err
		}
		return forced
	})
	if err != forced {
		t.Fatal(err)
	}
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		old, err := tx.Get(ctx, "oncall_schedules", Str(source, "id"))
		if err != nil {
			return err
		}
		candidate, err := tx.Get(ctx, "oncall_schedules", Str(target, "id"))
		if err != nil {
			return err
		}
		if Num(old, "version") != 2 || Str(old, "active_until") != "" || Str(candidate, "state") != "requested" {
			return errors.New("actual pgx rollback leaked source/target changes")
		}
		if err = tx.approveDutyReplacement(ctx, reviewer, reviewMembership, candidate, body); err != nil {
			return err
		}
		candidate["state"] = "approved"
		candidate["routing_binding_version"] = 2
		candidate["routing_definition_sha256"] = dutyDefinitionHash(candidate)
		return tx.Put(ctx, "oncall_schedules", candidate, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	notice := Object{"site": "Tripoli DC", "stage": 0, "attempts": 0, "created_at": Stamp(now)}
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, notice) })
	if err != nil || Str(notice, "schedule_id") != Str(source, "id") {
		t.Fatal("actual pre-cutover selection failed", err)
	}
	notice["attempts"] = 1
	// Withdrawal is committed through the same actual two-row transaction.
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(ctx, "oncall_schedules", Str(target, "id"))
		if err != nil {
			return err
		}
		if err = tx.withdrawDutyReplacement(ctx, reviewer, reviewMembership, o); err != nil {
			return err
		}
		o["state"] = "cancelled"
		return tx.Put(ctx, "oncall_schedules", o, Num(o, "version"))
	})
	if err != nil {
		t.Fatal(err)
	}
	now = cutover
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, notice) })
	if err != nil || Str(notice, "routing_status") != "configured" {
		t.Fatal("actual withdrawal changed original intent", err)
	}
	var second Object
	secondCutover := now.Add(time.Hour)
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		old, err := tx.Get(ctx, "oncall_schedules", Str(source, "id"))
		if err != nil {
			return err
		}
		second, err = server.createCoordination(ctx, tx, principal, membership, "oncall_schedules", Object{"name": "Second incoming duty", "site": "Tripoli DC", "reason": "Actual committed cutover", "starts_at": Stamp(secondCutover), "ends_at": Stamp(time.Date(2026, 11, 2, 17, 0, 0, 0, time.UTC)), "primary_id": secondary, "secondary_id": BootstrapUser, "replaces_id": Str(old, "id"), "replaces_version": fmt.Sprint(Num(old, "version")), "cutover_at": Stamp(secondCutover)})
		if err != nil {
			return err
		}
		if err = tx.Put(ctx, "oncall_schedules", second, 0); err != nil {
			return err
		}
		if err = tx.approveDutyReplacement(ctx, reviewer, reviewMembership, second, replacementApprovalBody(second)); err != nil {
			return err
		}
		second["state"] = "approved"
		second["routing_binding_version"] = 2
		second["routing_definition_sha256"] = dutyDefinitionHash(second)
		return tx.Put(ctx, "oncall_schedules", second, 1)
	})
	if err != nil {
		t.Fatal(err)
	}
	now = secondCutover
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, notice) })
	if err != nil || Str(notice, "routing_status") != "attempted_policy_unavailable" {
		t.Fatal("actual cutover did not hold old attempted intent", err)
	}
	fresh := Object{"site": "Tripoli DC", "stage": 0, "attempts": 0, "created_at": Stamp(now)}
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.configureNotice(ctx, fresh) })
	if err != nil || Str(fresh, "schedule_id") != Str(second, "id") || Str(fresh, "recipient_id") != secondary {
		t.Fatal("actual cutover did not route a new intent to incoming duty", err)
	}
}
