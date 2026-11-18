package neighborcapture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"noc.local/platform/internal/topology"
)

const MaxCaptureBytes = 16 << 20
const MaxCaptureFrames = 10000
const MaxCaptureDuration = 300 * time.Second

type Options struct {
	Profile       topology.Definition `json:"profile"`
	ProfileHash   string              `json:"profile_hash"`
	BatchID       string              `json:"batch_id"`
	Binding       Binding             `json:"binding"`
	Duration      time.Duration       `json:"duration"`
	MaxFrames     int                 `json:"max_frames"`
	MaxBytes      int                 `json:"max_bytes"`
	MaxFrameBytes int                 `json:"max_frame_bytes"`
}

func (o Options) Validate() error {
	if o.Profile.Validate() != nil || o.Binding.Validate() != nil || o.Duration < time.Millisecond || o.Duration > MaxCaptureDuration || o.MaxFrames < 1 || o.MaxFrames > MaxCaptureFrames || o.MaxBytes < 64 || o.MaxBytes > MaxCaptureBytes || o.MaxFrameBytes < 64 || o.MaxFrameBytes > MaxEthernetFrameBytes {
		return ErrOptions
	}
	raw, err := json.Marshal(topology.Object(o.Profile))
	if err != nil || Hash(raw) != o.ProfileHash {
		return fmt.Errorf("%w: exact approved profile definition hash required", ErrOptions)
	}
	bound := false
	for _, id := range o.Profile.LocalChassis {
		bound = bound || id == o.Binding.LocalChassis
	}
	if !bound {
		return fmt.Errorf("%w: local chassis is outside the approved definition", ErrOptions)
	}
	// Reuse the exact API's UUID/profile-hash/time/empty-array validation.
	b := topology.Batch{SchemaVersion: 1, BatchID: o.BatchID, ProfileHash: o.ProfileHash, ObservedAt: time.Now(), Complete: false, Observations: []topology.Observation{}}
	if b.Validate(o.Profile, b.ObservedAt) != nil {
		return ErrOptions
	}
	return nil
}

type FrameEvidence struct {
	SHA256               string               `json:"sha256"`
	RawFrame             []byte               `json:"raw_frame"`
	SourceMAC            string               `json:"source_mac"`
	ReceivedAt           time.Time            `json:"received_at"`
	HoldDelayNanoseconds int64                `json:"hold_delay_nanoseconds"`
	SourceRowID          string               `json:"source_row_id"`
	Observation          topology.Observation `json:"observation"`
}

const (
	SocketAccountingMeasured    = "measured"
	SocketAccountingUnsupported = "unsupported"
	SocketAccountingUnknown     = "unknown"
)

type Stats struct {
	Kernel              *KernelStats `json:"kernel,omitempty"`
	FramesRead          int          `json:"frames_read"`
	BytesCopied         int          `json:"bytes_copied"`
	WireBytesSeen       int64        `json:"wire_bytes_seen"`
	Ignored             int          `json:"ignored"`
	Malformed           int          `json:"malformed"`
	Unsupported         int          `json:"unsupported"`
	Duplicates          int          `json:"duplicates"`
	CollapsedRows       int          `json:"collapsed_rows"`
	Outgoing            int          `json:"outgoing"`
	TruncatedFrames     int          `json:"truncated_frames"`
	Observations        int          `json:"observations"`
	SocketAccounting    string       `json:"socket_accounting,omitempty"`
	SocketPackets       *uint64      `json:"socket_packets,omitempty"`
	SocketDrops         *uint64      `json:"socket_drops,omitempty"`
	SocketAccountReason string       `json:"socket_account_reason,omitempty"`
	StopReason          string       `json:"stop_reason"`
}

type Result struct {
	Batch     topology.Batch  `json:"batch"`
	Frames    []FrameEvidence `json:"frames"`
	Stats     Stats           `json:"stats"`
	StartedAt time.Time       `json:"started_at"`
	EndedAt   time.Time       `json:"ended_at"`
}

func ceilSeconds(d time.Duration) int { return int((d + time.Second - 1) / time.Second) }

// Validate binds retained raw bytes, local identities, protocol decoding and
// normalized exact batch rows after restart. It establishes artifact consistency,
// not packet authenticity or current server approval.
func (r Result) Validate(o Options) error {
	if err := o.Validate(); err != nil {
		return err
	}
	if r.StartedAt.IsZero() || r.EndedAt.IsZero() || r.EndedAt.Before(r.StartedAt) || r.EndedAt.Sub(r.StartedAt) > o.Duration+time.Second || r.Batch.Complete || r.Batch.BatchID != o.BatchID || r.Batch.ProfileHash != o.ProfileHash || !r.Batch.ObservedAt.Equal(r.EndedAt) || r.Frames == nil || len(r.Frames) != len(r.Batch.Observations) || r.Batch.Validate(o.Profile, r.EndedAt) != nil {
		return fmt.Errorf("invalid capture window/batch/provenance binding")
	}
	s := r.Stats
	if s.Kernel != nil {
		if err := s.Kernel.validate(r, o); err != nil {
			return err
		}
		if s.Kernel.State == "unavailable" {
			return fmt.Errorf("failed kernel accounting is not a successful deliverable")
		}
	}
	if s.FramesRead < 0 || s.FramesRead > o.MaxFrames || s.BytesCopied < 0 || s.BytesCopied > o.MaxBytes || s.BytesCopied > s.FramesRead*o.MaxFrameBytes || s.WireBytesSeen < int64(s.BytesCopied) || s.Observations != len(r.Frames) {
		return fmt.Errorf("invalid bounded capture counters")
	}
	for _, count := range []int{s.Ignored, s.Malformed, s.Unsupported, s.Duplicates, s.CollapsedRows, s.Outgoing, s.TruncatedFrames, s.Observations} {
		if count < 0 || count > s.FramesRead {
			return fmt.Errorf("invalid bounded capture category")
		}
	}
	if s.FramesRead != s.Ignored+s.Malformed+s.Unsupported+s.Duplicates+s.CollapsedRows+s.Outgoing+s.TruncatedFrames+s.Observations || s.TruncatedFrames == 0 && s.WireBytesSeen != int64(s.BytesCopied) {
		return fmt.Errorf("capture counters differ from bounded intake")
	}
	switch s.SocketAccounting {
	case "":
		// Captures persisted before socket accounting was introduced remain
		// readable. Empty state is never emitted by the current capture path.
		if s.SocketPackets != nil || s.SocketDrops != nil || s.SocketAccountReason != "" {
			return fmt.Errorf("legacy capture contains partial socket accounting")
		}
	case SocketAccountingMeasured:
		if s.SocketPackets == nil || s.SocketDrops == nil || s.SocketAccountReason != "" {
			return fmt.Errorf("measured socket accounting is incomplete")
		}
	case SocketAccountingUnsupported:
		if s.SocketPackets != nil || s.SocketDrops != nil || s.SocketAccountReason != "kernel_option_unsupported" {
			return fmt.Errorf("unsupported socket accounting is inconsistent")
		}
	case SocketAccountingUnknown:
		if s.SocketPackets != nil || s.SocketDrops != nil || s.SocketAccountReason != "reader_unavailable" && s.SocketAccountReason != "counter_query_failed" && s.SocketAccountReason != "counter_response_invalid" {
			return fmt.Errorf("unknown socket accounting is inconsistent")
		}
	default:
		return fmt.Errorf("invalid socket accounting state")
	}
	if s.StopReason != "duration" && s.StopReason != "frame_limit" && s.StopReason != "byte_limit" && s.StopReason != "observation_limit" {
		return fmt.Errorf("capture did not finish with a supported finite boundary")
	}
	if s.StopReason == "frame_limit" && s.FramesRead != o.MaxFrames || s.StopReason == "byte_limit" && s.BytesCopied != o.MaxBytes || s.StopReason == "observation_limit" && len(r.Frames) != 100 {
		return fmt.Errorf("capture stop reason differs from measured finite boundary")
	}
	bytes := 0
	seen := map[string]bool{}
	for i, f := range r.Frames {
		if len(f.RawFrame) > o.MaxFrameBytes || f.ReceivedAt.Before(r.StartedAt) || f.ReceivedAt.After(r.EndedAt) || f.HoldDelayNanoseconds < 0 || time.Duration(f.HoldDelayNanoseconds) > o.Duration+time.Second {
			return fmt.Errorf("invalid bounded original frame/time")
		}
		wall := r.EndedAt.Sub(f.ReceivedAt)
		difference := wall - time.Duration(f.HoldDelayNanoseconds)
		if difference < -time.Millisecond || difference > time.Millisecond {
			return fmt.Errorf("capture wall clock differs from measured monotonic hold delay")
		}
		parsed, err := Parse(f.RawFrame, o.Binding)
		parsed.Observation.SourceRowID = RowID(o.Profile.ObserverAssetID, parsed.Observation)
		if err != nil || parsed.SHA256 != f.SHA256 || parsed.SourceMAC != f.SourceMAC || f.SourceRowID != parsed.Observation.SourceRowID || seen[f.SourceRowID] {
			return fmt.Errorf("raw frame/provenance differs")
		}
		seen[f.SourceRowID] = true
		age := ceilSeconds(time.Duration(f.HoldDelayNanoseconds))
		parsed.Observation.AgeSeconds = &age
		expected, _ := json.Marshal(parsed.Observation)
		actual, err := json.Marshal(f.Observation)
		batch, err2 := json.Marshal(r.Batch.Observations[i])
		if err != nil || err2 != nil || string(expected) != string(actual) || string(actual) != string(batch) {
			return fmt.Errorf("frame and batch observation differ")
		}
		permitted := false
		for _, p := range o.Profile.Protocols {
			permitted = permitted || p == parsed.Observation.Protocol
		}
		if !permitted {
			return fmt.Errorf("captured protocol is outside approved definition")
		}
		bytes += len(f.RawFrame)
	}
	if bytes > s.BytesCopied {
		return fmt.Errorf("retained frame bytes exceed measured intake")
	}
	return nil
}

var errCaptureDeadline = errors.New("finite capture window ended")
var errPacketStatsUnsupported = errors.New("packet socket statistics unsupported")
var errPacketStatsInvalid = errors.New("invalid packet socket statistics response")

type packetStatsReader interface {
	PacketSocketStats() (uint64, uint64, error)
}

func recordSocketAccounting(stats *Stats, reader packetReader) {
	stats.SocketAccounting = SocketAccountingUnknown
	stats.SocketAccountReason = "reader_unavailable"
	provider, ok := reader.(packetStatsReader)
	if !ok {
		return
	}
	packets, drops, err := provider.PacketSocketStats()
	if errors.Is(err, errPacketStatsUnsupported) {
		stats.SocketAccounting = SocketAccountingUnsupported
		stats.SocketAccountReason = "kernel_option_unsupported"
		return
	}
	if errors.Is(err, errPacketStatsInvalid) {
		stats.SocketAccountReason = "counter_response_invalid"
		return
	}
	if err != nil {
		stats.SocketAccountReason = "counter_query_failed"
		return
	}
	stats.SocketAccounting = SocketAccountingMeasured
	stats.SocketAccountReason = ""
	stats.SocketPackets = &packets
	stats.SocketDrops = &drops
}

// The legacy fields are a compatibility view of the same kernel sample, not a
// second PACKET_STATISTICS call: that socket option resets its counters on read.
func recordLegacySocketAccounting(stats *Stats, kernel KernelStats) {
	switch kernel.State {
	case "measured":
		stats.SocketAccounting = SocketAccountingMeasured
		stats.SocketPackets = kernel.Received
		stats.SocketDrops = kernel.Dropped
	case "unsupported":
		stats.SocketAccounting = SocketAccountingUnsupported
		stats.SocketAccountReason = "kernel_option_unsupported"
	case "unavailable":
		stats.SocketAccounting = SocketAccountingUnknown
		if kernel.Reason == "packet_statistics_invalid_length" {
			stats.SocketAccountReason = "counter_response_invalid"
		} else {
			stats.SocketAccountReason = "counter_query_failed"
		}
	default:
		stats.SocketAccounting = SocketAccountingUnknown
		stats.SocketAccountReason = "reader_unavailable"
	}
}

// Reader is deliberately internal: production Capture always opens the exact
// selected native interface; fixture readers cannot replace it through config.
type packetReader interface {
	Read(context.Context, time.Time, []byte) (int, bool, error)
	Close() error
}

func captureWithReader(ctx context.Context, o Options, reader packetReader) (result Result, err error) {
	defer func() {
		if accountant, ok := reader.(packetAccountant); ok {
			kernel, accountingErr := accountant.Accounting()
			result.Stats.Kernel = &kernel
			recordLegacySocketAccounting(&result.Stats, kernel)
			if accountingErr == nil {
				accountingErr = kernel.validate(result, o)
			}
			if accountingErr != nil {
				err = errors.Join(err, fmt.Errorf("finalize kernel packet accounting: %w", accountingErr))
				result.Stats.StopReason = "accounting_error"
			}
		} else {
			recordSocketAccounting(&result.Stats, reader)
		}
		if closeErr := reader.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close passive capture socket: %w", closeErr))
			result.Stats.StopReason = "close_error"
		}
		if err == nil {
			err = result.Validate(o)
		}
	}()
	start := time.Now()
	deadline := start.Add(o.Duration)
	result = Result{StartedAt: start.UTC(), Frames: []FrameEvidence{}, Batch: topology.Batch{SchemaVersion: 1, BatchID: o.BatchID, ProfileHash: o.ProfileHash, Complete: false, Observations: []topology.Observation{}}}
	received := []time.Time{}
	seen := map[string]bool{}
	rows := map[string]int{}
	buffer := make([]byte, o.MaxFrameBytes)
	for {
		if err = ctx.Err(); err != nil {
			result.Stats.StopReason = "context"
			break
		}
		if !time.Now().Before(deadline) {
			result.Stats.StopReason = "duration"
			break
		}
		if result.Stats.FramesRead == o.MaxFrames {
			result.Stats.StopReason = "frame_limit"
			break
		}
		remaining := o.MaxBytes - result.Stats.BytesCopied
		if remaining == 0 {
			result.Stats.StopReason = "byte_limit"
			break
		}
		if len(result.Frames) == 100 {
			result.Stats.StopReason = "observation_limit"
			break
		}
		readBuffer := buffer
		if remaining < len(readBuffer) {
			readBuffer = readBuffer[:remaining]
		}
		var n int
		var outgoing bool
		n, outgoing, err = reader.Read(ctx, deadline, readBuffer)
		if errors.Is(err, errCaptureDeadline) {
			err = nil
			result.Stats.StopReason = "duration"
			break
		}
		if err != nil {
			result.Stats.StopReason = "error"
			break
		}
		if n < 0 {
			err = fmt.Errorf("invalid native receive length")
			result.Stats.StopReason = "error"
			break
		}
		at := time.Now()
		result.Stats.FramesRead++
		result.Stats.WireBytesSeen += int64(n)
		copied := n
		if copied > len(readBuffer) {
			copied = len(readBuffer)
		}
		result.Stats.BytesCopied += copied
		if n > len(readBuffer) {
			result.Stats.TruncatedFrames++
			continue
		}
		if outgoing {
			result.Stats.Outgoing++
			continue
		}
		parsed, e := Parse(readBuffer[:n], o.Binding)
		if e != nil {
			switch {
			case errors.Is(e, ErrIgnored):
				result.Stats.Ignored++
			case errors.Is(e, ErrUnsupported):
				result.Stats.Unsupported++
			default:
				result.Stats.Malformed++
			}
			continue
		}
		allowed := false
		for _, p := range o.Profile.Protocols {
			allowed = allowed || p == parsed.Observation.Protocol
		}
		if !allowed {
			result.Stats.Ignored++
			continue
		}
		parsed.Observation.SourceRowID = RowID(o.Profile.ObserverAssetID, parsed.Observation)
		frame := FrameEvidence{SHA256: parsed.SHA256, RawFrame: append([]byte{}, readBuffer[:n]...), SourceMAC: parsed.SourceMAC, ReceivedAt: at.UTC(), SourceRowID: parsed.Observation.SourceRowID, Observation: parsed.Observation}
		if index, exists := rows[parsed.Observation.SourceRowID]; exists {
			if seen[parsed.SHA256] {
				result.Stats.Duplicates++
			} else {
				result.Stats.CollapsedRows++
			}
			// Refresh actual receipt even for an exact repeat. TTL zero and later
			// changed advertisements must replace the earlier reported state.
			result.Frames[index] = frame
			received[index] = at
		} else {
			rows[parsed.Observation.SourceRowID] = len(result.Frames)
			result.Frames = append(result.Frames, frame)
			received = append(received, at)
			result.Stats.Observations++
		}
		seen[parsed.SHA256] = true
	}
	end := time.Now()
	result.EndedAt = end.UTC()
	result.Batch.ObservedAt = result.EndedAt
	for i := range result.Frames {
		delay := end.Sub(received[i])
		if delay < 0 {
			err = errors.Join(err, fmt.Errorf("capture monotonic clock regressed"))
			continue
		}
		result.Frames[i].HoldDelayNanoseconds = int64(delay)
		age := ceilSeconds(delay)
		result.Frames[i].Observation.AgeSeconds = &age
		result.Batch.Observations = append(result.Batch.Observations, result.Frames[i].Observation)
	}
	return result, err
}
