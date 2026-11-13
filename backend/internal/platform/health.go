package platform

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

const healthChallengeHeader = "X-NOC-Health-Challenge"

// This challenge binds readiness to a fresh request over authenticated TLS.
// It is not a signature or evidence of device/service recovery.
func readinessChallenge(r *http.Request) (string, error) {
	values := r.Header.Values(healthChallengeHeader)
	if len(values) == 0 {
		return "", nil
	}
	if len(values) != 1 || len(values[0]) != 64 {
		return "", fmt.Errorf("invalid health challenge")
	}
	for _, char := range values[0] {
		if !(char >= '0' && char <= '9') && !(char >= 'a' && char <= 'f') {
			return "", fmt.Errorf("invalid health challenge")
		}
	}
	return values[0], nil
}

func (s *Store) Heartbeat(ctx context.Context, owner, kind string) error {
	if s.Pool == nil {
		return nil
	}
	_, err := s.Pool.Exec(ctx, "INSERT INTO worker_heartbeats(worker_id,kind,last_success_at) VALUES($1,$2,now()) ON CONFLICT(worker_id) DO UPDATE SET last_success_at=EXCLUDED.last_success_at", owner, kind)
	return err
}
func (s *Store) WorkerHealth(ctx context.Context) (Object, error) {
	out := Object{"event_workers": 0, "paging_workers": 0, "coverage_workers": 0, "coverage_due_assets": 0, "coverage_paused_assets": 0, "oldest_coverage_due_age_seconds": float64(0), "pending_event_jobs": 0, "oldest_job_age_seconds": 0, "oldest_due_age_seconds": float64(0), "oldest_accepted_job_age_seconds": float64(0), "overdue_publication_jobs": 0, "paused_event_jobs": 0}
	if s.Pool == nil {
		now := time.Now()
		if s.Clock != nil {
			now = s.Clock()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, job := range s.mem.Jobs {
			if job.State == "done" {
				continue
			}
			out["pending_event_jobs"] = Num(out, "pending_event_jobs") + 1
			accepted := job.AcceptedAt
			if accepted.IsZero() {
				accepted = s.mem.Receipts[job.ReceiptID].Created
			}
			age := now.Sub(accepted).Seconds()
			dueAge := now.Sub(job.Due).Seconds()
			if job.State == "leased" {
				dueAge = now.Sub(job.LeaseUntil).Seconds()
			}
			if age > out["oldest_accepted_job_age_seconds"].(float64) {
				out["oldest_accepted_job_age_seconds"] = age
			}
			if dueAge > out["oldest_due_age_seconds"].(float64) {
				out["oldest_due_age_seconds"] = dueAge
			}
			if age > 5 {
				out["overdue_publication_jobs"] = Num(out, "overdue_publication_jobs") + 1
			}
			if Str(s.mem.Workspaces[job.Workspace], "state") != "active" {
				out["paused_event_jobs"] = Num(out, "paused_event_jobs") + 1
			}
		}
		out["oldest_job_age_seconds"] = out["oldest_due_age_seconds"]
		for ws, rows := range s.mem.CoverageDue {
			for _, text := range rows {
				at, err := time.Parse(time.RFC3339Nano, text)
				if err != nil {
					continue
				}
				if Str(s.mem.Workspaces[ws], "state") != "active" {
					out["coverage_paused_assets"] = Num(out, "coverage_paused_assets") + 1
					continue
				}
				if !at.After(now) {
					out["coverage_due_assets"] = Num(out, "coverage_due_assets") + 1
					age := now.Sub(at).Seconds()
					if age > out["oldest_coverage_due_age_seconds"].(float64) {
						out["oldest_coverage_due_age_seconds"] = age
					}
				}
			}
		}
		return out, nil
	}
	var event, paging, pending, overdue, paused int
	var oldest, acceptedAge float64
	err := s.Pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM worker_heartbeats WHERE kind='event' AND last_success_at>now()-interval '30 seconds'),
 (SELECT count(*) FROM worker_heartbeats WHERE kind='paging' AND last_success_at>now()-interval '30 seconds'),
 (SELECT count(*) FROM job_ready_metadata),
 (SELECT coalesce(greatest(extract(epoch FROM now()-min(due_at)),0),0)::double precision FROM job_ready_metadata),
 (SELECT coalesce(greatest(extract(epoch FROM now()-min(accepted_at)),0),0)::double precision FROM job_ready_metadata),
 (SELECT count(*) FROM job_ready_metadata WHERE accepted_at<now()-interval '5 seconds'),
 (SELECT count(*) FROM job_ready_metadata j JOIN workspaces w ON w.id=j.workspace_id WHERE w.state<>'active')`).Scan(&event, &paging, &pending, &oldest, &acceptedAge, &overdue, &paused)
	if err != nil {
		return nil, err
	}
	out["event_workers"] = event
	out["paging_workers"] = paging
	out["pending_event_jobs"] = pending
	out["oldest_job_age_seconds"] = oldest
	out["oldest_due_age_seconds"], out["oldest_accepted_job_age_seconds"], out["overdue_publication_jobs"], out["paused_event_jobs"] = oldest, acceptedAge, overdue, paused
	var coverage, due, coveragePaused int
	var coverageAge float64
	err = s.Pool.QueryRow(ctx, `SELECT
 (SELECT count(*) FROM worker_heartbeats WHERE kind='coverage' AND last_success_at>now()-interval '30 seconds'),
 (SELECT count(*) FROM coverage_due_metadata d JOIN workspaces w ON w.id=d.workspace_id WHERE w.state='active' AND d.due_at<=now()),
 (SELECT coalesce(greatest(extract(epoch FROM now()-min(d.due_at)),0),0)::double precision FROM coverage_due_metadata d JOIN workspaces w ON w.id=d.workspace_id WHERE w.state='active'),
 (SELECT count(*) FROM coverage_due_metadata d JOIN workspaces w ON w.id=d.workspace_id WHERE w.state<>'active')`).Scan(&coverage, &due, &coverageAge, &coveragePaused)
	if err != nil {
		return nil, err
	}
	out["coverage_workers"], out["coverage_due_assets"], out["oldest_coverage_due_age_seconds"], out["coverage_paused_assets"] = coverage, due, coverageAge, coveragePaused
	return out, nil
}
func boundedHealthContext(parent context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(parent, 3*time.Second)
}
