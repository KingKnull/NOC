// Package zeekintel governs passive Zeek sensor identity and per-run loss
// accounting (TEL-024, ADR-045).
//
// Two rules drive everything here:
//
//  1. A session identifier is only unique inside one analysis run. A Zeek UID
//     changes when the same capture is replayed, so joins use a namespaced key
//     (deployment, sensor, run, UID) and never a bare UID.
//  2. Loss and lag are what an operator must see, and they are never invented.
//     A sensor that cannot measure drops reports "unknown", and unknown is
//     never presented as zero.
//
// Nothing here decodes packets, runs scripts, correlates sessions across
// sensors or infers that unobserved traffic did not happen.
package zeekintel

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrInput = errors.New("invalid zeek sensor evidence")

const (
	// MaxScripts bounds one reviewed script set; only name, version and digest
	// are declared, never script bodies.
	MaxScripts = 32
	// MaxPaths bounds the declared visibility paths of one sensor.
	MaxPaths = 16
	// MaxWindow is the longest accepted capture window.
	MaxWindow = 24 * time.Hour
	// MaxLag is the largest capture lag accepted as measured.
	MaxLag = 3600
	// MaxSensorBytes bounds one serialized sensor record.
	MaxSensorBytes = 32768
)

// Script is one reviewed script in a sensor's script set. Bodies are never
// retained here: the digest is the identity.
type Script struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// SensorProposal enrolls one passive sensor with an immutable script set.
type SensorProposal struct {
	SensorKey     string   `json:"sensor_key"`
	Name          string   `json:"name"`
	Site          string   `json:"site"`
	Deployment    string   `json:"deployment"`
	EngineVersion string   `json:"engine_version"`
	Mode          string   `json:"mode"`
	Scripts       []Script `json:"scripts"`
	Paths         []string `json:"paths"`
	Reason        string   `json:"reason"`
}

var identity = func(value string) bool {
	if value == "" || len(value) > 120 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == ':', r == '-':
		default:
			return false
		}
	}
	return true
}

var engineVersion = func(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '.', r == ':', r == '+', r == '~', r == '-':
		default:
			return false
		}
	}
	return true
}

var digest = func(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func cleanText(value string, maximum int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= maximum && !strings.ContainsAny(value, "\x00\r\n")
}

// Validate rejects any sensor that is not an exactly declared, reviewed
// identity with a bounded script set and declared visibility.
func (s SensorProposal) Validate() error {
	if !identity(s.SensorKey) || !identity(s.Deployment) {
		return ErrInput
	}
	if !cleanText(s.Name, 120) || !cleanText(s.Site, 120) || !cleanText(s.Reason, 4000) {
		return ErrInput
	}
	if !engineVersion(s.EngineVersion) {
		return ErrInput
	}
	if s.Mode != "offline" && s.Mode != "passive" {
		return ErrInput
	}
	if len(s.Scripts) < 1 || len(s.Scripts) > MaxScripts {
		return ErrInput
	}
	seen := map[string]bool{}
	for _, script := range s.Scripts {
		if !cleanText(script.Name, 160) || !cleanText(script.Version, 64) || !digest(script.SHA256) {
			return ErrInput
		}
		if seen[script.Name] {
			return ErrInput
		}
		seen[script.Name] = true
	}
	if len(s.Paths) < 1 || len(s.Paths) > MaxPaths {
		return ErrInput
	}
	paths := map[string]bool{}
	for _, path := range s.Paths {
		if !cleanText(path, 160) || paths[path] {
			return ErrInput
		}
		paths[path] = true
	}
	return nil
}

// ScriptHash fingerprints the reviewed script set so a run receipt can always
// be tied to the exact scripts that produced it.
func ScriptHash(scripts []Script) string {
	parts := make([]string, 0, len(scripts))
	for _, script := range scripts {
		parts = append(parts, script.Name+"\x00"+script.Version+"\x00"+script.SHA256)
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x01")))
	return hex.EncodeToString(sum[:])
}

// Packets declares packet accounting. State "measured" requires exact counters
// and a drop count no larger than the total; state "unknown" requires counters
// to be absent, because a sensor that cannot measure must not report numbers.
type Packets struct {
	State   string `json:"state"`
	Total   int64  `json:"total"`
	Dropped int64  `json:"dropped"`
	// CaptureLagSeconds is the delay between capture and analysis. Zero is a
	// real measurement only when State is "measured".
	CaptureLagSeconds int64 `json:"capture_lag_seconds"`
}

// RunProposal is one analysis run's receipt.
type RunProposal struct {
	SensorKey     string   `json:"sensor_key"`
	RunKey        string   `json:"run_key"`
	Deployment    string   `json:"deployment"`
	EngineVersion string   `json:"engine_version"`
	ScriptHash    string   `json:"script_hash"`
	WindowFrom    string   `json:"window_from"`
	WindowTo      string   `json:"window_to"`
	ObservedAt    string   `json:"observed_at"`
	Packets       Packets  `json:"packets"`
	Paths         []string `json:"paths"`
	Reason        string   `json:"reason"`
}

// Validate rejects receipts whose window, identity or accounting is not
// exactly interpretable.
func (r RunProposal) Validate() error {
	if !identity(r.SensorKey) || !identity(r.RunKey) || !identity(r.Deployment) {
		return ErrInput
	}
	if !engineVersion(r.EngineVersion) || !digest(r.ScriptHash) {
		return ErrInput
	}
	from, err := time.Parse(time.RFC3339, r.WindowFrom)
	if err != nil {
		return ErrInput
	}
	to, err := time.Parse(time.RFC3339, r.WindowTo)
	if err != nil {
		return ErrInput
	}
	if !to.After(from) || to.Sub(from) > MaxWindow {
		return ErrInput
	}
	if _, err := time.Parse(time.RFC3339, r.ObservedAt); err != nil {
		return ErrInput
	}
	switch r.Packets.State {
	case "measured":
		if r.Packets.Total <= 0 || r.Packets.Dropped < 0 || r.Packets.Dropped > r.Packets.Total {
			return ErrInput
		}
		if r.Packets.CaptureLagSeconds < 0 || r.Packets.CaptureLagSeconds > MaxLag {
			return ErrInput
		}
	case "unknown":
		// An unmeasurable sensor reports no numbers at all.
		if r.Packets.Total != 0 || r.Packets.Dropped != 0 || r.Packets.CaptureLagSeconds != 0 {
			return ErrInput
		}
	default:
		return ErrInput
	}
	if len(r.Paths) < 1 || len(r.Paths) > MaxPaths {
		return ErrInput
	}
	paths := map[string]bool{}
	for _, path := range r.Paths {
		if !cleanText(path, 160) || paths[path] {
			return ErrInput
		}
		paths[path] = true
	}
	if !cleanText(r.Reason, 4000) {
		return ErrInput
	}
	return nil
}

// Loss is the accounted loss of one run. Permille is nil exactly when the
// sensor could not measure, so an unknown loss can never be read as zero.
type Loss struct {
	State             string `json:"state"`
	Total             int64  `json:"total"`
	Dropped           int64  `json:"dropped"`
	Permille          *int64 `json:"per_mille"`
	CaptureLagSeconds *int64 `json:"capture_lag_seconds"`
}

// Account derives loss without floating point so the reported arithmetic is
// exact and reproducible. Unknown accounting stays unknown.
func Account(packets Packets) Loss {
	loss := Loss{State: packets.State}
	if packets.State != "measured" {
		return loss
	}
	total, dropped := packets.Total, packets.Dropped
	perMille := (dropped*1000 + total/2) / total
	lag := packets.CaptureLagSeconds
	loss.Total, loss.Dropped, loss.Permille, loss.CaptureLagSeconds = total, dropped, &perMille, &lag
	return loss
}

// RunState derives the receipt state: a run with unmeasurable loss is
// "unknown_loss" and never "complete".
func RunState(packets Packets) string {
	if packets.State != "measured" {
		return "unknown_loss"
	}
	return "complete"
}

// SessionKey is the only safe way to name a session outside its analysis run.
// The key is deterministic and opaque; the same capture replayed under a new
// run key produces a different name, which is the point.
func SessionKey(deployment, sensorKey, runKey, uid string) (string, bool) {
	for _, part := range []string{deployment, sensorKey, runKey, uid} {
		if !cleanText(part, 200) {
			return "", false
		}
	}
	sum := sha256.Sum256([]byte("zeek\x00" + deployment + "\x00" + sensorKey + "\x00" + runKey + "\x00" + uid))
	return "zsk-" + hex.EncodeToString(sum[:])[:32], true
}

// Coverage summarises what one sensor actually delivered. It never claims
// complete visibility: unmeasured loss and stale receipts are reported as
// such.
type Coverage struct {
	SensorKey        string   `json:"sensor_key"`
	Runs             int      `json:"runs"`
	MeasuredRuns     int      `json:"measured_runs"`
	UnknownRuns      int      `json:"unknown_runs"`
	LatestWindowTo   string   `json:"latest_window_to"`
	LatestObservedAt string   `json:"latest_observed_at"`
	Stale            bool     `json:"stale"`
	WorstPermille    *int64   `json:"worst_per_mille"`
	MaxLagSeconds    *int64   `json:"max_capture_lag_seconds"`
	VisibleFrom      string   `json:"earliest_window_from"`
	EngineVersions   []string `json:"engine_versions"`
	ScriptHashes     []string `json:"script_hashes"`
}

// Summarise folds run receipts into coverage for one sensor key. Receipts for
// other sensors are ignored rather than mixed in.
func Summarise(sensorKey string, receipts []RunProposal, now time.Time, freshness time.Duration) Coverage {
	coverage := Coverage{SensorKey: sensorKey, EngineVersions: []string{}, ScriptHashes: []string{}}
	for _, receipt := range receipts {
		if receipt.SensorKey != sensorKey {
			continue
		}
		coverage.Runs++
		loss := Account(receipt.Packets)
		if loss.State == "measured" {
			coverage.MeasuredRuns++
			if loss.Permille != nil && (coverage.WorstPermille == nil || *loss.Permille > *coverage.WorstPermille) {
				coverage.WorstPermille = loss.Permille
			}
			if loss.CaptureLagSeconds != nil && (coverage.MaxLagSeconds == nil || *loss.CaptureLagSeconds > *coverage.MaxLagSeconds) {
				coverage.MaxLagSeconds = loss.CaptureLagSeconds
			}
		} else {
			coverage.UnknownRuns++
		}
		if receipt.WindowTo > coverage.LatestWindowTo {
			coverage.LatestWindowTo = receipt.WindowTo
		}
		if receipt.ObservedAt > coverage.LatestObservedAt {
			coverage.LatestObservedAt = receipt.ObservedAt
		}
		if coverage.VisibleFrom == "" || receipt.WindowFrom < coverage.VisibleFrom {
			coverage.VisibleFrom = receipt.WindowFrom
		}
		coverage.EngineVersions = appendUnique(coverage.EngineVersions, receipt.EngineVersion)
		coverage.ScriptHashes = appendUnique(coverage.ScriptHashes, receipt.ScriptHash)
	}
	sort.Strings(coverage.EngineVersions)
	sort.Strings(coverage.ScriptHashes)
	if coverage.Runs == 0 {
		return coverage
	}
	// Staleness uses the newest window end, not the wall clock of the sensor.
	if latest, err := time.Parse(time.RFC3339, coverage.LatestWindowTo); err != nil || now.Sub(latest) > freshness {
		coverage.Stale = true
	}
	return coverage
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

// Decimal renders an integer without importing fmt, keeping receipts and
// summaries byte-stable.
func Decimal(value int64) string { return strconv.FormatInt(value, 10) }
