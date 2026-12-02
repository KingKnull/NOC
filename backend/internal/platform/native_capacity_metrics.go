package platform

import (
	"strings"
	"time"
)

func (s *Server) appendNativeCapacityMetrics(out *strings.Builder) {
	configured := 0
	if s.Sentinel != nil && s.Sentinel.Journal != nil {
		configured = 1
	}
	metricGauge(out, "noc_sentinel_journal_configured", "Whether this process owns a configured native original journal; not availability or freshness.", configured)
	if configured == 0 {
		return
	}
	observation := s.Sentinel.Journal.CapacityObservation()
	metricGauge(out, "noc_sentinel_journal_capacity_bytes", "Configured native original encrypted-file byte ceiling; not filesystem free space.", observation.MaxBytes)
	metricGauge(out, "noc_sentinel_journal_capacity_files", "Configured admission file-count ceiling including conservative pending/orphan paths, not unique receipts.", observation.MaxFiles)
	valid := 0
	if observation.Valid {
		valid = 1
	}
	metricGauge(out, "noc_sentinel_journal_observation_valid", "Whether this handle's last complete metadata observation/confirmed append remains valid; not a live probe, freshness or content authentication.", valid)
	if !observation.ObservedAt.IsZero() {
		metricGauge(out, "noc_sentinel_journal_observation_timestamp_seconds", "Actual last complete observation/confirmed append time; reads and exact retries never refresh it.", float64(observation.ObservedAt.UnixMilli())/1000)
		metricGauge(out, "noc_sentinel_journal_observation_age_seconds", "Age of the last complete observation; stale or other-handle changes must not be interpreted as current healthy storage.", max(0, time.Since(observation.ObservedAt).Seconds()))
	}
	if !observation.Valid {
		return
	}
	metricGauge(out, "noc_sentinel_journal_observed_bytes", "Encrypted file lengths at the recorded observation, including conservative pending paths; not current disk blocks or admission permission.", observation.EncryptedBytes)
	metricGauge(out, "noc_sentinel_journal_observed_files", "Observed encrypted/pending paths, not accepted receipts; another handle can change the directory without refreshing this sample.", observation.Files)
	metricGauge(out, "noc_sentinel_journal_observed_pending_files", "Conservative pending paths at the recorded observation; never removed by metrics.", observation.PendingFiles)
}
