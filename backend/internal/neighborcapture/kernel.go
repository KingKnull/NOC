package neighborcapture

import (
	"fmt"
	"math"
	"time"
)

// KernelStats is one reset-on-read AF_PACKET socket sample. Counters are
// observations modulo 2^32, widened for encoding only. Received includes drops
// and may include packets still queued after the processing window ended.
// Neither counter proves total network/protocol traffic or loss.
type KernelStats struct {
	SchemaVersion      int       `json:"schema_version"`
	State              string    `json:"state"`
	CounterBits        int       `json:"counter_bits"`
	Received           *uint64   `json:"received,omitempty"`
	Dropped            *uint64   `json:"dropped,omitempty"`
	WindowStartedAt    time.Time `json:"window_started_at"`
	WindowEndedAt      time.Time `json:"window_ended_at"`
	ReceiveBufferBytes int       `json:"receive_buffer_bytes"`
	Reason             string    `json:"reason,omitempty"`
}

func (k KernelStats) validate(r Result, o Options) error {
	if k.SchemaVersion != 1 || k.CounterBits != 32 || k.ReceiveBufferBytes < 1 || k.ReceiveBufferBytes > 512<<10 || k.WindowStartedAt.IsZero() || k.WindowEndedAt.IsZero() || k.WindowStartedAt.After(r.StartedAt) || r.StartedAt.Sub(k.WindowStartedAt) > time.Second || k.WindowEndedAt.Before(r.EndedAt) || k.WindowEndedAt.Sub(r.EndedAt) > time.Second || k.WindowEndedAt.Before(k.WindowStartedAt) || k.WindowEndedAt.Sub(k.WindowStartedAt) > o.Duration+2*time.Second {
		return fmt.Errorf("kernel socket sample is outside its bounded capture window/ABI")
	}
	switch k.State {
	case "measured":
		if k.Received == nil || k.Dropped == nil || *k.Received > math.MaxUint32 || *k.Dropped > math.MaxUint32 || k.Reason != "" {
			return fmt.Errorf("kernel socket measured sample lacks bounded uint32 observations")
		}
		// Independent uint32 counters can wrap. Do not infer received>=frames,
		// dropped<=received, exact outstanding backlog or exhaustive totals.
	case "unsupported":
		if k.Received != nil || k.Dropped != nil || k.Reason != "packet_statistics_unsupported" {
			return fmt.Errorf("unsupported kernel accounting must remain explicitly unknown")
		}
	case "unavailable":
		if k.Received != nil || k.Dropped != nil || k.Reason != "packet_statistics_read_failed" && k.Reason != "packet_statistics_invalid_length" {
			return fmt.Errorf("unavailable kernel accounting must retain bounded failure diagnostics")
		}
	default:
		return fmt.Errorf("unknown kernel socket accounting state")
	}
	return nil
}

// Fixtures and historical originals omit this interface and preserve a nil
// sample as unknown. Production native readers always implement accounting.
type packetAccountant interface{ Accounting() (KernelStats, error) }
