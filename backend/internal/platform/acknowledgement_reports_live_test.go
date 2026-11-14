package platform

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestAcknowledgementReportLivePGXScopedProjectionAndBudget(t *testing.T) {
	dsn := os.Getenv("NOC_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("disposable PostgreSQL administrator absent; installed report projection unqualified")
	}
	origin, err := monitoringLoopAdmin(dsn)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	store, _ := disposableMonitoringDatabase(t, ctx, dsn, origin, false)
	now := time.Now().UTC()
	store.Clock = func() time.Time { return now }
	alert := NewObject(now, Object{"site": "Tripoli", "state": "recovered", "detected_at": Stamp(now.Add(-time.Hour)), "detection_clock": "source_event", "evidence": "private-report-body", "timeline": []any{Object{"body": "private-report-body"}}})
	root := notificationIntent(now, alert)
	notice := NewObject(now, Object{"site": "Tripoli", "alert_id": Str(alert, "id"), "ack_state": "acknowledged", "acknowledged_at": Stamp(now), "acknowledged_by_id": BootstrapUser, "ack_source": "gateway.primary", "stage": 1, "history": []any{Object{"body": "private-report-body"}}, "last_error": "private-report-body"})
	notice["root_id"] = Str(root, "id")
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		if err := tx.Put(ctx, "alerts", alert, 0); err != nil {
			return err
		}
		if err := tx.Put(ctx, "notifications", root, 0); err != nil {
			return err
		}
		if err := tx.Put(ctx, "notifications", notice, 0); err != nil {
			return err
		}
		m := Membership{ID: CoreWorkspace, Role: "auditor", Sites: []string{"Tripoli"}}
		alerts, err := tx.reportRows(ctx, "alerts", m, "")
		if err != nil {
			return err
		}
		notices, err := tx.reportRows(ctx, "notifications", m, "")
		if err != nil {
			return err
		}
		if len(alerts) != 1 || len(notices) != 2 || strings.Contains(string(Marshal(alerts)), "private-report-body") || strings.Contains(string(Marshal(notices)), "private-report-body") {
			t.Fatal("SQL metadata projection leaked or failed", alerts, notices)
		}
		stats, items := acknowledgementReport(alerts, notices, now.Add(-2*time.Hour), now, now)
		if Num(stats, "acknowledgement_samples") != 1 || Str(items[0], "recorded_acknowledgement_seconds") != "3600" || Num(items[0], "first_human_ack_escalation_stage") != 1 {
			t.Fatal("SQL and memory measurements diverged", stats, items)
		}
		m.Sites = []string{"Benghazi"}
		for _, table := range []string{"alerts", "notifications"} {
			rows, err := tx.reportRows(ctx, table, m, "")
			if err != nil {
				return err
			}
			if len(rows) != 0 {
				t.Fatal("SQL site scope broadened", table, rows)
			}
		}
		// An explicit site filter intersects rather than replaces caller scope.
		rows, err := tx.reportRows(ctx, "alerts", m, "Tripoli")
		if err == nil && len(rows) != 0 {
			t.Fatal("SQL exact site overrode authority")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Store.With serializes against a workspace cursor, so an RLS negative needs
	// a real foreign workspace rather than failing its cursor foreign key first.
	foreign := ID()
	ownerURL := *origin
	ownerURL.Path = "/" + store.Pool.Config().ConnConfig.Database
	owner, err := pgx.Connect(ctx, ownerURL.String())
	if err != nil {
		t.Fatal("disposable report fixture owner unavailable")
	}
	defer owner.Close(context.Background())
	if _, err := owner.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'Foreign report fixture')`, foreign); err != nil {
		t.Fatal(err)
	}
	if err := store.With(ctx, foreign, func(tx *Tx) error {
		rows, err := tx.reportRows(ctx, "alerts", Membership{}, "")
		if err == nil && len(rows) != 0 {
			t.Fatal("foreign workspace report leaked")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		for i := 0; i < reportRowLimit-1; i++ {
			row := notificationIntent(now, alert)
			if err := tx.Put(ctx, "notifications", row, 0); err != nil {
				return err
			}
		}
		rows, err := tx.reportRows(ctx, "notifications", Membership{}, "Tripoli")
		if !errors.Is(err, errReportLimit) || rows != nil {
			t.Fatal("oversized SQL report returned partial evidence", err, len(rows))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
