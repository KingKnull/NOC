package platform

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Uses a disposable database and dedicated non-owner runtime role. Metadata
// domain/HTTP tests do not stand in for this actual pgx/RLS transaction case.
func TestPagingReconciliationLivePGXRollbackRetiredCallbacksAndIdentity(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL not configured; actual non-owner paging reconciliation pgx remains unqualified")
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
	name, role := "noc_resend_"+Token()[:12], "noc_resend_runtime_"+Token()[:12]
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
	now := time.Now().UTC()
	store.Clock = func() time.Time { return now }
	auth := NewAuth(store)
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "http://noc.test"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{s: server, store: store, auth: auth}
	signIn := func(id, name string) {
		t.Helper()
		token, session, err := auth.CreateSession(ctx, User{ID: id, Name: name, Active: true})
		if err != nil {
			t.Fatal(err)
		}
		f.cookie = &http.Cookie{Name: "noc_session", Value: token}
		f.user = Principal{ID: id, Name: name, CSRF: session.CSRF}
	}
	signIn(BootstrapUser, "Primary")
	var final Object
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		asset := NewObject(now, Object{"name": "Actual pgx fixture device", "site": "Tripoli DC", "state": "unknown"})
		if err := tx.Put(ctx, "assets", asset, 0); err != nil {
			return err
		}
		alert := NewObject(now.Add(-20*time.Minute), Object{"asset_id": Str(asset, "id"), "site": "Tripoli DC", "state": "firing", "routing": "active", "summary": "Live SQL transport fixture", "severity": "critical", "acknowledged": false})
		if err := tx.Put(ctx, "alerts", alert, 0); err != nil {
			return err
		}
		duty := NewObject(now, Object{"name": "Actual runtime duty", "site": "Tripoli DC", "state": "approved", "starts_at": Stamp(now.Add(-time.Hour)), "ends_at": Stamp(now.Add(time.Hour)), "primary_id": BootstrapUser, "secondary_id": secondary})
		if err := tx.Put(ctx, "oncall_schedules", duty, 0); err != nil {
			return err
		}
		route := NewObject(now, Object{"name": "Actual runtime route", "site": "Tripoli DC", "state": "approved", "starts_at": Stamp(now.Add(-time.Hour)), "ends_at": Stamp(now.Add(time.Hour)), "primary_route": "noc.primary", "fallback_route": "noc.fallback", "ack_timeout_seconds": 60})
		if err := tx.Put(ctx, "notification_routes", route, 0); err != nil {
			return err
		}
		root := notificationIntent(now.Add(-20*time.Minute), alert)
		if err := tx.configureNotice(ctx, root); err != nil {
			return err
		}
		root["state"] = "cancelled"
		if err := tx.Put(ctx, "notifications", root, 0); err != nil {
			return err
		}
		final = notificationIntent(now.Add(-10*time.Minute), alert)
		final["root_id"], final["stage"], final["channel"] = Str(root, "id"), 2, "fallback"
		final["ack_deadline_at"], final["fallback_due_at"] = Str(root, "ack_deadline_at"), Str(root, "fallback_due_at")
		if err := tx.configureNotice(ctx, final); err != nil {
			return err
		}
		final["attempts"], final["state"], final["delivery_state"] = 5, "dead_letter", "ambiguous"
		return tx.Put(ctx, "notifications", final, 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	draft := proposeResend(t, f, final, "actual-pgx-draft")
	forced := errors.New("force actual pgx delivery rollback")
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		o, err := tx.Get(ctx, "notifications", Str(draft, "id"))
		if err != nil {
			return err
		}
		if err = tx.applyPagingReconciliation(ctx, o, Principal{ID: secondary, Name: "Secondary"}, Membership{ID: CoreWorkspace, Role: "lead"}, "reconcile-approve", resendApproval(draft)); err != nil {
			return err
		}
		if err = tx.Put(ctx, "notifications", o, Num(o, "version")); err != nil {
			return err
		}
		if err = tx.Change(ctx, "notifications", Str(o, "id"), Str(o, "site")); err != nil {
			return err
		}
		return forced
	})
	if err != forced {
		t.Fatal(err)
	}
	current := readPage(t, f, Str(final, "id"))
	if Str(current, "delivery_id") != "" || Num(current, "version") != Num(draft, "version") || len(deliveryPart(current, "reconciliation_candidate")) == 0 {
		t.Fatal("real pgx rollback retained new delivery", current)
	}
	signIn(secondary, "Secondary")
	response := f.keyed(pageReconciliationPath(draft, "reconcile-approve"), resendApproval(draft), Num(draft, "version"), "actual-pgx-approve")
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	approved := decodeObject(t, response)
	if !reviewedDeliveryValid(approved) || deliveryIdentity(approved) == Str(final, "id") {
		t.Fatal("actual pgx approval lacked immutable delivery identity", approved)
	}
	token := strings.Repeat("l", 32)
	t.Setenv("NOC_FALLBACK_PAGING_CALLBACK_TOKEN", token)
	t.Setenv("NOC_PAGING_CALLBACK_WORKSPACES", CoreWorkspace)
	callback := pagingCallback{CallbackID: "actual-pgx-late-original", Workspace: CoreWorkspace, Notification: Str(final, "id"), State: "delivered", StateVersion: 9, OccurredAt: now}
	pager := pageFunc(func(_ context.Context, notice Object) error {
		if deliveryIdentity(notice) != deliveryIdentity(approved) {
			t.Fatal("actual pgx dispatch reused old delivery identity")
		}
		response := f.callback(callback, token, "fallback")
		if response.Code != 200 {
			t.Fatal(response.Body.String())
		}
		return errors.New("intentional transport ambiguity; gateway remains a fixture")
	})
	if err := store.DispatchOne(ctx, CoreWorkspace, "actual-pgx-sender", pager); err != nil {
		t.Fatal(err)
	}
	current = readPage(t, f, Str(final, "id"))
	if Str(current, "state") != "retry" || Num(current, "delivery_callback_version") != 0 {
		t.Fatal("historical callback falsely proved current pgx acceptance", current)
	}
	history, err := deliveryHistory(current)
	if err != nil || len(history) != 1 || Str(history[0], "delivery_state") != "delivered" || Str(deliveryPart(history[0], "snapshot"), "delivery_state") != "ambiguous" {
		t.Fatal("real pgx history projection rewrote retired snapshot", err)
	}
	callback.CallbackID, callback.Delivery, callback.StateVersion = "actual-pgx-current", deliveryIdentity(approved), 1
	if response := f.callback(callback, token, "fallback"); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	callback.CallbackID, callback.State, callback.Recipient = "actual-pgx-old-ack", "acknowledged", secondary
	callback.Delivery = ""
	if response := f.callback(callback, token, "fallback"); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	current = readPage(t, f, Str(final, "id"))
	if Str(current, "ack_state") != "acknowledged" || Str(current, "ack_deadline_at") != Str(final, "ack_deadline_at") || Str(current, "gateway_ack_delivery_id") != Str(final, "id") {
		t.Fatal("actual pgx acknowledgement lost original delivery/deadline", current)
	}
}
