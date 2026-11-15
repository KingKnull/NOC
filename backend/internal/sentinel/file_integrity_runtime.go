package sentinel

import (
	"context"
	"errors"
	"strconv"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

type FIMHealth struct {
	ObservedAt      time.Time  `json:"observed_at"`
	State           string     `json:"state"`
	CollectionState string     `json:"collection_state"`
	Reason          string     `json:"reason,omitempty"`
	FileCount       int        `json:"file_count"`
	PolicySHA256    string     `json:"policy_sha256"`
	Queue           QueueStats `json:"queue"`
}

func (h FIMHealth) Validate() error {
	if h.ObservedAt.IsZero() || !sentinelrecords.IsSHA256(h.PolicySHA256) || h.FileCount < 0 || h.FileCount > sentinelrecords.MaxFileIntegrityFiles || h.Queue.Events < 0 || h.Queue.Bytes < 0 || h.Queue.MaxEvents < 1 || h.Queue.MaxEvents > 100000 || h.Queue.Events > h.Queue.MaxEvents || h.Queue.MaxBytes < 8<<20 || h.Queue.MaxBytes > 16<<30 || h.Queue.Bytes > h.Queue.MaxBytes {
		return errors.New("sentinel_file_integrity_health_invalid")
	}
	switch h.Queue.State {
	case "ready", "capacity", "integrity_failure", "closed":
	default:
		return errors.New("sentinel_file_integrity_health_invalid")
	}
	if h.State == "starting" {
		if h.CollectionState != "" || h.FileCount != 0 || h.Reason != "" {
			return errors.New("sentinel_file_integrity_health_invalid")
		}
		return nil
	}
	if h.CollectionState != "complete" && h.CollectionState != "partial" && h.CollectionState != "unavailable" || h.FileCount < 1 || len(h.Reason) > 128 {
		return errors.New("sentinel_file_integrity_health_invalid")
	}
	if h.State != "captured" && h.State != "partial" && h.State != "unavailable" && h.State != "queue_blocked" || h.State == "captured" && h.CollectionState != "complete" || h.State == "partial" && h.CollectionState != "partial" || h.State == "unavailable" && h.CollectionState != "unavailable" {
		return errors.New("sentinel_file_integrity_health_invalid")
	}
	if h.CollectionState == "complete" && h.State != "queue_blocked" && h.Reason != "" || h.State != "captured" && h.Reason == "" {
		return errors.New("sentinel_file_integrity_health_invalid")
	}
	return nil
}

// Failed source reads retain explicit coverage states; normal captures never
// approve a baseline or claim intermediate changes or an attributed actor.
func runFileIntegrity(ctx context.Context, cfg FileIntegrityConfig, revision uint64, hash string, queue *RecordOutbox, report func(FIMHealth)) error {
	if queue == nil || !cfg.Enabled || cfg.Validate() != nil {
		return errors.New("sentinel_file_integrity_runtime_scope_invalid")
	}
	if !scheduledWait(ctx, initialJitter(time.Second)) {
		return nil
	}
	for ctx.Err() == nil {
		capture, stop := context.WithTimeout(ctx, time.Duration(cfg.Timeout))
		snapshot, _ := CollectFileIntegrity(capture, cfg)
		stop()
		if ctx.Err() != nil {
			return nil
		}
		if sentinelrecords.ValidateFileIntegrity(snapshot) != nil || len(snapshot.Files) != len(cfg.Files) {
			return errors.New("sentinel_file_integrity_capture_invalid")
		}
		at := time.Now().UTC()
		_, queueErr := queue.Enqueue(ctx, sentinelrecords.Request{ConfigRevision: strconv.FormatUint(revision, 10), ConfigSHA256: hash, ObservedAt: at, FileIntegrity: &snapshot})
		health := FIMHealth{ObservedAt: at, State: "captured", CollectionState: snapshot.State, Reason: snapshot.Reason, FileCount: len(snapshot.Files), PolicySHA256: snapshot.PolicySHA256, Queue: queue.collectorStats()}
		if snapshot.State != "complete" {
			health.State = snapshot.State
		}
		if queueErr != nil {
			health.State, health.Reason = "queue_blocked", "local_queue_unconfirmed"
		}
		if report != nil {
			report(health)
		}
		if errors.Is(queueErr, ErrQueueIntegrity) {
			return queueErr
		}
		if !scheduledWait(ctx, time.Duration(cfg.Interval)+initialJitter(time.Duration(cfg.Interval)/10)) {
			return nil
		}
	}
	return nil
}
