package platform

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Actual non-owner pgx + HTTP + savepoints. This test needs a dedicated local
// administrator URI and creates/drops its own database and runtime role.
func TestAlertBatchLivePGXSavepointsRetryAndAuthority(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("NOC_TEST_ADMIN_URL absent; actual pgx bulk triage/rollback/authority remains unqualified")
	}
	uri, err := url.Parse(dsn)
	if err != nil || (uri.Scheme != "postgres" && uri.Scheme != "postgresql") {
		t.Fatal("dedicated test PostgreSQL URI required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal("dedicated test administrator unavailable")
	}
	defer admin.Close(context.Background())
	name, role := "noc_triage_"+Token()[:12], "noc_triage_runtime_"+Token()[:12]
	quotedDB, quotedRole := pgx.Identifier{name}.Sanitize(), pgx.Identifier{role}.Sanitize()
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+quotedDB); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, e := admin.Exec(cleanup, "DROP DATABASE "+quotedDB+" WITH (FORCE)"); e != nil {
			t.Error("disposable triage database cleanup failed")
		}
		if _, e := admin.Exec(cleanup, "DROP ROLE IF EXISTS "+quotedRole); e != nil {
			t.Error("disposable triage runtime cleanup failed")
		}
	}()
	uri.Path = "/" + name
	uri.RawPath = ""
	q := uri.Query()
	for _, key := range []string{"dbname", "database", "user", "password"} {
		q.Del(key)
	}
	uri.RawQuery = q.Encode()
	target := uri.String()
	cfg, err := pgx.ParseConfig(target)
	if err != nil || cfg.Database != name {
		t.Fatal("disposable database target does not match; no migrations attempted")
	}
	password := Token()
	if err = Migrate(ctx, target, role, password); err != nil {
		t.Fatal(err)
	}
	owner, err := pgx.Connect(ctx, target)
	if err != nil {
		t.Fatal("disposable database owner unavailable")
	}
	defer owner.Close(context.Background())
	if _, err = owner.Exec(ctx, "INSERT INTO users(id,username,name,issuer,subject) VALUES($1::uuid,$1::text,'Triage operator','local',$1::text);", BootstrapUser); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Disposable triage');", CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "INSERT INTO memberships(user_id,workspace_id,role) VALUES($1,$2,'admin')", BootstrapUser, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	uri.User = url.UserPassword(role, password)
	runtime := uri.String()
	runtimeCfg, err := pgx.ParseConfig(runtime)
	if err != nil || runtimeCfg.User != role || runtimeCfg.Database != name {
		t.Fatal("non-owner runtime binding does not match")
	}
	store, err := Open(ctx, Config{DatabaseURL: runtime})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Pool.Close()
	auth := NewAuth(store)
	server, err := NewServer(ctx, Config{Dev: true, AuthMode: "local", PublicURL: "http://noc.test"}, store, auth)
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := auth.CreateSession(ctx, User{ID: BootstrapUser})
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Principal(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{s: server, store: store, auth: auth, user: principal, cookie: &http.Cookie{Name: "noc_session", Value: token}}
	first, stale := responseAlert(t, f), responseAlert(t, f)
	var page Object
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		page = notificationIntent(tx.now, first)
		return tx.Put(ctx, "notifications", page, 0)
	}); err != nil {
		t.Fatal(err)
	}
	items := triageItems(first, stale)
	items[1].Version++
	body := triageBody("acknowledge", items, "")
	// Failure at the final durable response write must undo earlier successful
	// alert/page/audit/cursor changes, including released nested savepoints.
	if _, err = owner.Exec(ctx, `CREATE FUNCTION triage_test_fail() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'injected test mutation-store outage';END$$;CREATE TRIGGER triage_test_failure BEFORE INSERT ON mutations FOR EACH ROW EXECUTE FUNCTION triage_test_fail();`); err != nil {
		t.Fatal(err)
	}
	failed := f.keyed(triagePath, body, 0, "live-rollback")
	if failed.Code != 500 {
		t.Fatal("injected durable response failure did not abort batch", failed.Code)
	}
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.Get(ctx, "alerts", Str(first, "id"))
		if e != nil {
			return e
		}
		if row["acknowledged"] == true || Num(row, "version") != 1 {
			t.Fatal("failed outer transaction retained alert write", row)
		}
		notice, e := tx.Get(ctx, "notifications", Str(page, "id"))
		if e != nil {
			return e
		}
		if Str(notice, "ack_state") == "acknowledged" {
			t.Fatal("failed outer transaction retained page write", notice)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "DROP TRIGGER triage_test_failure ON mutations;DROP FUNCTION triage_test_fail()"); err != nil {
		t.Fatal(err)
	}
	original := f.keyed(triagePath, body, 0, "live-rollback")
	if original.Code != 200 {
		t.Fatal(original.Code, original.Body.String())
	}
	result := decodeObject(t, original)
	if Num(result, "applied") != 1 || Num(result, "conflicts") != 1 {
		t.Fatal(result)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := f.keyed(triagePath, body, 0, "live-rollback")
			if r.Code != 200 {
				t.Error(r.Code)
				return
			}
			replay := decodeObject(t, r)
			if Str(replay, "batch_id") != Str(result, "batch_id") || Num(replay, "applied") != 1 {
				t.Error("concurrent retry produced another result")
			}
		}()
	}
	wg.Wait()
	if err = store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		row, e := tx.Get(ctx, "alerts", Str(first, "id"))
		if e != nil {
			return e
		}
		if Num(row, "version") != 2 {
			t.Fatal("retries repeated acknowledgement", row)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, "UPDATE memberships SET sites='[\"Benghazi\"]' WHERE user_id=$1 AND workspace_id=$2", BootstrapUser, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	redacted := f.keyed(triagePath, body, 0, "live-rollback")
	if redacted.Code != 200 || Num(decodeObject(t, redacted), "applied") != 0 {
		t.Fatal("cached result escaped current live site authorization", redacted.Code)
	}
	if _, err = owner.Exec(ctx, "UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2", BootstrapUser, CoreWorkspace); err != nil {
		t.Fatal(err)
	}
	if denied := f.keyed(triagePath, body, 0, "live-rollback"); denied.Code != 403 {
		t.Fatal("revoked live role replayed batch", denied.Code)
	}
}
