package platform

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func assessmentMemoryTx() *Tx {
	return &Tx{WS: CoreWorkspace, mem: &MemoryState{Rows: map[string]map[string]map[string]Object{
		CoreWorkspace: {"alerts": {}, "assets": {}, "services": {}},
	}}}
}

func TestAssessmentRetainedCompleteOrErrorAndCache(t *testing.T) {
	tx := assessmentMemoryTx()
	for range assessmentTableRows {
		id := ID()
		tx.mem.Rows[tx.WS]["alerts"][id] = Object{"id": id, "summary": "labelled assessment fixture"}
	}
	ctx, cancel := boundedAssessmentContext(context.Background())
	defer cancel()
	rows, err := tx.All(ctx, "alerts")
	if err != nil || len(rows) != assessmentTableRows {
		t.Fatal("exact boundary must remain complete", len(rows), err)
	}
	used := tx.assessment.bytes
	rows, err = tx.All(ctx, "alerts")
	if err != nil || len(rows) != assessmentTableRows || tx.assessment.bytes != used || tx.assessment.rows != assessmentTableRows {
		t.Fatal("repeat read did not reuse complete transaction evidence", err)
	}
	// A separate transaction sees overflow; there is no cross-transaction cache.
	tx.assessment = nil
	id := ID()
	tx.mem.Rows[tx.WS]["alerts"][id] = Object{"id": id}
	rows, err = tx.All(ctx, "alerts")
	if !errors.Is(err, errAssessmentCapacity) || rows != nil {
		t.Fatal("overflow became a successful prefix", len(rows), err)
	}
	// General workers/collections retain their existing independent contract.
	rows, err = tx.All(context.Background(), "alerts")
	if err != nil || len(rows) != assessmentTableRows+1 {
		t.Fatal("interactive limit leaked into unrelated callbacks", len(rows), err)
	}
}

func TestAssessmentRetainedBytesCancellationAndUnknownTable(t *testing.T) {
	ctx, cancel := boundedAssessmentContext(context.Background())
	defer cancel()
	tx := assessmentMemoryTx()
	tx.mem.Rows[tx.WS]["alerts"][ID()] = Object{"padding": strings.Repeat("x", assessmentRowBytes)}
	rows, err := tx.All(ctx, "alerts")
	if rows != nil || !errors.Is(err, errAssessmentCapacity) {
		t.Fatal("oversized row became evidence", err)
	}
	tx = assessmentMemoryTx()
	for _, table := range []string{"alerts", "assets", "services"} {
		for range 40 {
			id := ID()
			tx.mem.Rows[tx.WS][table][id] = Object{"id": id, "padding": strings.Repeat("x", 200<<10)}
		}
		rows, err = tx.All(ctx, table)
		if table != "services" && (err != nil || len(rows) != 40) {
			t.Fatal("valid retained table rejected", table, err)
		}
	}
	if rows != nil || !errors.Is(err, errAssessmentCapacity) {
		t.Fatal("aggregate byte budget reset between tables", err)
	}
	if _, err = tx.All(ctx, "alerts; DROP TABLE assets"); !errors.Is(err, ErrNotFound) {
		t.Fatal("table allowlist lost", err)
	}
	cancel()
	if _, err = tx.All(ctx, "alerts"); !errors.Is(err, context.Canceled) {
		t.Fatal("cached evidence ignored cancellation", err)
	}
	w := httptest.NewRecorder()
	failure(w, errAssessmentCapacity)
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"code":"assessment_capacity"`) || strings.Contains(w.Body.String(), `"items"`) {
		t.Fatal("budget did not return explicit unavailable assessment", w.Code, w.Body.String())
	}
}
