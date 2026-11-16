package platform

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestSentinelWorkspaceCursorPostgresErrors(t *testing.T) {
	if os.Getenv("NOC_TEST_SENTINEL_WORKSPACE_ERRORS") != "disposable-lab" {
		t.Skip("explicit isolated PostgreSQL17 workspace-error lab required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	store, _ := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close(context.Background())
	missing := ID()
	called := false
	err = store.With(ctx, missing, func(*Tx) error { called = true; return nil })
	if !errors.Is(err, ErrNotFound) || called {
		t.Fatalf("missing workspace error=%v callback=%v", err, called)
	}
	var cursors int
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM ui_cursors WHERE workspace_id=$1", missing).Scan(&cursors); err != nil || cursors != 0 {
		t.Fatal("missing scope committed cursor", cursors, err)
	}
	if err := store.With(ctx, CoreWorkspace, func(*Tx) error { called = true; return nil }); err != nil || !called {
		t.Fatal("current workspace failed", err)
	}
	if err := owner.QueryRow(ctx, "SELECT count(*) FROM ui_cursors WHERE workspace_id=$1", CoreWorkspace).Scan(&cursors); err != nil || cursors != 1 {
		t.Fatal("current cursor changed", cursors, err)
	}
	// A distinct actual FK violation in the same callback must retain its error.
	asset := NewObject(time.Now(), Object{"name": "labelled missing connector fixture", "connector_id": ID(), "site": "lab"})
	err = store.With(ctx, CoreWorkspace, func(tx *Tx) error { return tx.Put(ctx, "assets", asset, 0) })
	var pg *pgconn.PgError
	if errors.Is(err, ErrNotFound) || !errors.As(err, &pg) || pg.Code != "23503" || pg.TableName != "assets" {
		t.Fatalf("unrelated FK translated or lost: %v", err)
	}
	// A real foreign workspace reaches authorization/RLS rather than an FK.
	foreign := ID()
	if _, err := owner.Exec(ctx, "INSERT INTO workspaces(id,name) VALUES($1,'Labelled foreign workspace')", foreign); err != nil {
		t.Fatal(err)
	}
	marker := NewObject(time.Now(), Object{"name": "foreign workspace fixture", "site": "foreign"})
	if err := store.With(ctx, foreign, func(tx *Tx) error { return tx.Put(ctx, "assets", marker, 0) }); err != nil {
		t.Fatal(err)
	}
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error { _, err := tx.Get(ctx, "assets", Str(marker, "id")); return err }); !errors.Is(err, ErrNotFound) {
		t.Fatal("foreign asset visible", err)
	}
	t.Log("SENTINEL_WORKSPACE_ERROR_EVIDENCE " + string(Marshal(Object{"missing_workspace_not_found": true, "missing_callback_not_run": true, "missing_cursor_absent": true, "current_cursor_preserved": true, "unrelated_asset_fk_propagates": true, "real_foreign_workspace_isolated": true, "runtime_nonowner": true})))
}
