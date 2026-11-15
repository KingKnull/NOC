package sentinel

import (
	"context"
	"errors"
	"strconv"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

type SoftwareHealth struct {
	ObservedAt      time.Time  `json:"observed_at"`
	State           string     `json:"state"`
	CollectionState string     `json:"collection_state"`
	Reason          string     `json:"reason,omitempty"`
	PackageCount    int        `json:"package_count"`
	Queue           QueueStats `json:"queue"`
}

func (h SoftwareHealth) Validate() error {
	if h.ObservedAt.IsZero() || h.PackageCount < 0 || h.PackageCount > sentinelrecords.MaxPackages || h.Queue.Events < 0 || h.Queue.Bytes < 0 || h.Queue.MaxEvents < 1 || h.Queue.MaxEvents > 100000 || h.Queue.Events > h.Queue.MaxEvents || h.Queue.MaxBytes < 8<<20 || h.Queue.MaxBytes > 16<<30 || h.Queue.Bytes > h.Queue.MaxBytes {
		return errors.New("sentinel_software_health_invalid")
	}
	if h.State != "starting" && h.State != "captured" && h.State != "partial" && h.State != "unavailable" && h.State != "queue_blocked" {
		return errors.New("sentinel_software_health_invalid")
	}
	if h.CollectionState != "" && h.CollectionState != "complete" && h.CollectionState != "partial" && h.CollectionState != "unavailable" {
		return errors.New("sentinel_software_health_invalid")
	}
	if len(h.Reason) > 128 {
		return errors.New("sentinel_software_health_invalid")
	}
	return nil
}

// Source failures still produce typed coverage observations. No actor, package
// removal, central publication or install state is invented from a failed read.
func runSoftwareInventory(ctx context.Context, cfg SoftwareInventoryConfig, revision uint64, hash string, queue *RecordOutbox, report func(SoftwareHealth)) error {
	if queue == nil || !cfg.Enabled {
		return errors.New("sentinel_software_runtime_scope_invalid")
	}
	if !scheduledWait(ctx, initialJitter(time.Second)) {
		return nil
	}
	for ctx.Err() == nil {
		capture, stop := context.WithTimeout(ctx, time.Duration(cfg.Timeout))
		snapshot, sourceErr := CollectSoftwareInventory(capture, cfg)
		stop()
		if ctx.Err() != nil {
			return nil
		}
		if sentinelrecords.ValidateSoftware(snapshot) != nil {
			return errors.New("sentinel_software_capture_invalid")
		}
		at := time.Now().UTC()
		_, queueErr := queue.Enqueue(ctx, sentinelrecords.Request{ConfigRevision: strconv.FormatUint(revision, 10), ConfigSHA256: hash, ObservedAt: at, Software: snapshot})
		health := SoftwareHealth{ObservedAt: at, State: "captured", CollectionState: snapshot.State, Reason: snapshot.Reason, PackageCount: len(snapshot.Packages), Queue: queue.collectorStats()}
		if sourceErr != nil {
			health.State = snapshot.State
		}
		if queueErr != nil {
			health.State = "queue_blocked"
			health.Reason = "local_queue_unconfirmed"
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
