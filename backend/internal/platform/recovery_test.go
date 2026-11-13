package platform

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"noc.local/platform/internal/evidence"
)

func TestRecoveryFenceRejectsRunningAPIAuthAndDomainCommits(t *testing.T) {
	f := newFixture(t)
	f.store.mu.Lock()
	f.store.mem.RecoveryQuarantined = true
	f.store.mu.Unlock()
	ctx := context.Background()
	if !errors.Is(f.store.RecoveryReady(ctx), ErrRecoveryQuarantined) {
		t.Fatal("quarantine lost")
	}
	called := false
	if err := f.store.With(ctx, CoreWorkspace, func(tx *Tx) error { called = true; return nil }); !errors.Is(err, ErrRecoveryQuarantined) || called {
		t.Fatal("domain callback executed during recovery", err)
	}
	for _, path := range []string{"/health/ready", "/api/v1/me", "/api/v1/workspaces/" + CoreWorkspace + "/snapshot", "/api/v1/ingest/" + f.connector + "/heartbeat"} {
		r := f.do(http.MethodGet, path, nil, 0, true)
		if r.Code != 503 || Str(decodeObject(t, r), "code") != "recovery_quarantined" {
			t.Fatal("running API escaped fence", path, r.Code, r.Body.String())
		}
	}
	if r := f.do(http.MethodGet, "/health/live", nil, 0, false); r.Code != 200 {
		t.Fatal("quarantine hid process liveness", r.Code)
	}
	if _, err := f.auth.Principal(ctx, f.cookie.Value); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("restored session escaped fence", err)
	}
	if _, _, err := f.auth.CreateSession(ctx, User{ID: f.user.ID}); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("new session escaped fence", err)
	}
	if err := f.auth.SaveState(ctx, Token(), LoginState{Expires: time.Now().Add(time.Minute)}); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("OIDC state escaped fence", err)
	}
}

func TestRecoveryFenceRejectsWorkerEventCoverageAndPagingMutations(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	if _, err := f.store.Accept(ctx, CoreWorkspace, f.connector, f.event("restore-fault", "firing", 1)); err != nil {
		t.Fatal(err)
	}
	job, err := f.store.Claim(ctx, CoreWorkspace, "restored-worker", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	f.store.mu.Lock()
	f.store.mem.RecoveryQuarantined = true
	before := len(f.store.mem.Audit[CoreWorkspace])
	f.store.mu.Unlock()
	if err := f.store.Process(ctx, job); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("leased job escaped fence", err)
	}
	if _, err := f.store.Claim(ctx, CoreWorkspace, "restored-worker", time.Minute); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("new lease escaped fence", err)
	}
	if _, err := f.store.EvaluateCoverage(ctx, CoreWorkspace, 10); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("coverage escaped fence", err)
	}
	if err := f.store.ReevaluateRouting(ctx, CoreWorkspace); !errors.Is(err, ErrRecoveryQuarantined) {
		t.Fatal("routing escaped fence", err)
	}
	pager := &testPager{}
	if err := f.store.DispatchOne(ctx, CoreWorkspace, "restored-pager", pager); !errors.Is(err, ErrRecoveryQuarantined) || len(pager.sent) > 0 {
		t.Fatal("paging escaped fence", err)
	}
	f.store.mu.Lock()
	defer f.store.mu.Unlock()
	if len(f.store.mem.Audit[CoreWorkspace]) != before {
		t.Fatal("quarantined worker committed")
	}
}

func TestRecoveryRejectsChangedVerifiedPayloadBeforeDatabaseConnection(t *testing.T) {
	v := evidence.Verified{EnvelopeSHA256: "bad", PayloadSHA256: "bad"}
	if _, err := QuarantineRecovery(context.Background(), "unreachable", v, "Recovery test"); err == nil {
		t.Fatal("unverified quarantine allowed")
	}
	if _, err := ReconcileRecoveryAccess(context.Background(), "unreachable", v, "Recovery test"); err == nil {
		t.Fatal("unverified access application allowed")
	}
	if _, err := ReconcileRecoveryEvidence(context.Background(), "unreachable", v, "Recovery test"); err == nil {
		t.Fatal("unverified evidence application allowed")
	}
	if !errors.Is(recoveryError(&pgconn.PgError{Code: "55000"}), ErrRecoveryQuarantined) {
		t.Fatal("durable fence SQL error lost")
	}
	err := &pgconn.PgError{Code: "40001"}
	if recoveryError(err) != err {
		t.Fatal("serialization failure misclassified")
	}
}
