package platform

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func (s *Store) withPostgres(ctx context.Context, ws string, fn func(*Tx) error) (err error) {
	started, completed, outcome := time.Now(), false, dbWithAcquireFailed
	s.database.withStart()
	defer func() {
		if !completed {
			outcome = dbWithPanic
		}
		s.database.withEnd(outcome, time.Since(started), err)
	}()
	err = s.runPostgres(ctx, ws, fn, &outcome)
	completed = true
	return err
}

func (s *Store) runPostgres(ctx context.Context, ws string, fn func(*Tx) error, outcome *int) error {
	limits := s.limits.normalized()
	acquireCtx, cancelAcquire := context.WithTimeout(ctx, limits.acquire)
	at := time.Now()
	conn, err := s.Pool.Acquire(acquireCtx)
	s.database.phase(dbPhaseAcquire, time.Since(at))
	err = databaseAdmissionError(ctx, acquireCtx, err)
	cancelAcquire()
	if err != nil {
		return err
	}
	defer conn.Release()

	admissionCtx, cancelAdmission := context.WithTimeout(ctx, limits.admission)
	defer cancelAdmission()
	*outcome = dbWithBeginFailed
	at = time.Now()
	tx, err := conn.Begin(admissionCtx)
	s.database.phase(dbPhaseBegin, time.Since(at))
	if err != nil {
		return databaseAdmissionError(ctx, admissionCtx, err)
	}
	finished := false
	var heldAt time.Time
	defer func() {
		if !finished {
			// Cancellation does not auto-rollback pgx transactions. Give only
			// cleanup a small independent budget, then let Release discard a
			// broken/non-idle connection. Never turn failed cleanup into success.
			cleanupCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			at := time.Now()
			rollbackErr := tx.Rollback(cleanupCtx)
			cancel()
			s.database.phase(dbPhaseRollback, time.Since(at))
			s.database.cleanupResult(rollbackErr)
		}
		if !heldAt.IsZero() {
			s.database.phase(dbPhaseHold, time.Since(heldAt))
		}
	}()
	step := func(phase int, call func() error) error {
		at := time.Now()
		defer func() { s.database.phase(phase, time.Since(at)) }()
		return call()
	}
	*outcome = dbWithAdmissionFailed
	err = step(dbPhaseSetup, func() error {
		if _, err := tx.Exec(admissionCtx, "SELECT require_normal_installation()"); err != nil {
			return recoveryError(err)
		}
		_, err := tx.Exec(admissionCtx, "SELECT set_config('app.workspace_id',$1,true)", ws)
		return err
	})
	if err != nil {
		return databaseAdmissionError(ctx, admissionCtx, err)
	}
	err = step(dbPhaseWorkspace, func() error {
		if _, err := tx.Exec(admissionCtx, "INSERT INTO ui_cursors(workspace_id) VALUES($1) ON CONFLICT DO NOTHING", ws); err != nil {
			var pg *pgconn.PgError
			if errors.As(err, &pg) && pg.Code == "23503" && pg.SchemaName == "public" && pg.TableName == "ui_cursors" && pg.ConstraintName == "ui_cursors_workspace_id_fkey" {
				return ErrNotFound
			}
			return err
		}
		// Preserve the original workspace serialization/commit-watermark fence.
		var cursor int64
		if err := tx.QueryRow(admissionCtx, "SELECT cursor FROM ui_cursors WHERE workspace_id=$1 FOR UPDATE", ws).Scan(&cursor); err != nil {
			return err
		}
		heldAt = time.Now()
		return nil
	})
	if err != nil {
		return databaseAdmissionError(ctx, admissionCtx, err)
	}
	workspaceTx := &Tx{sql: tx, WS: ws, identity: s.Identity}
	if err = step(dbPhaseAuthorization, func() error { return workspaceTx.CheckWorkspaceAccess(admissionCtx) }); err != nil {
		return databaseAdmissionError(ctx, admissionCtx, err)
	}
	// Admission checks do not use the domain operation clock. Sample it only
	// now, so pool/lock waits cannot spend a new lease before its callback runs.
	workspaceTx.now = time.Now()
	if s.Clock != nil {
		workspaceTx.now = s.Clock()
	}
	if err = admissionCtx.Err(); err != nil {
		return databaseAdmissionError(ctx, admissionCtx, err)
	}
	cancelAdmission()
	*outcome = dbWithCallbackFailed
	if err = step(dbPhaseCallback, func() error { return fn(workspaceTx) }); err != nil {
		return err
	}
	*outcome = dbWithCommitFailed
	err = step(dbPhaseCommit, func() error { return tx.Commit(ctx) })
	finished = true // pgx closes the Tx after any Commit attempt.
	if errors.Is(err, pgx.ErrTxCommitRollback) {
		*outcome = dbWithCommitRolledBack
	} else if err == nil {
		*outcome = dbWithCommitted
	}
	return err
}
