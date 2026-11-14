package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"noc.local/platform/internal/evidence"
)

const telemetryTokenUnit int64 = 1000000

type TelemetryCapacityLimits struct {
	SamplesPerSecond int64 `json:"samples_per_second"`
	SampleBurst      int64 `json:"sample_burst"`
	BytesPerSecond   int64 `json:"bytes_per_second"`
	ByteBurst        int64 `json:"byte_burst"`
	MaxSeries        int   `json:"max_series"`
}
type TelemetryCapacityPolicy struct {
	Version                int                     `json:"version"`
	Workspace              TelemetryCapacityLimits `json:"workspace"`
	Collector              TelemetryCapacityLimits `json:"collector"`
	SeriesRetentionSeconds int64                   `json:"series_retention_seconds"`
}

func defaultTelemetryCapacity() TelemetryCapacityPolicy {
	return TelemetryCapacityPolicy{1, TelemetryCapacityLimits{5000, 20000, 8 << 20, 16 << 20, 200000}, TelemetryCapacityLimits{500, 5000, 1 << 20, 2 << 20, 10000}, 30 * 86400}
}
func (p TelemetryCapacityPolicy) validate() error {
	if p.Version != 1 || p.SeriesRetentionSeconds < 86400 || p.SeriesRetentionSeconds > 31*86400 {
		return fmt.Errorf("invalid telemetry capacity policy version/retention")
	}
	for _, l := range []TelemetryCapacityLimits{p.Workspace, p.Collector} {
		if l.SamplesPerSecond < 1 || l.SamplesPerSecond > 1000000 || l.SampleBurst < 1000 || l.SampleBurst > 10000000 || l.BytesPerSecond < 1 || l.BytesPerSecond > 1<<30 || l.ByteBurst < 262144 || l.ByteBurst > 1<<30 || l.MaxSeries < 1000 || l.MaxSeries > 1000000 {
			return fmt.Errorf("invalid telemetry capacity rates/bursts/cardinality")
		}
	}
	if p.Collector.SamplesPerSecond > p.Workspace.SamplesPerSecond || p.Collector.SampleBurst > p.Workspace.SampleBurst || p.Collector.BytesPerSecond > p.Workspace.BytesPerSecond || p.Collector.ByteBurst > p.Workspace.ByteBurst || p.Collector.MaxSeries > p.Workspace.MaxSeries {
		return fmt.Errorf("collector capacity must fit workspace capacity")
	}
	return nil
}
func telemetryCapacityFromEnv() (TelemetryCapacityPolicy, error) {
	p := defaultTelemetryCapacity()
	if path := os.Getenv("NOC_TELEMETRY_CAPACITY_FILE"); path != "" {
		f, e := os.Open(path)
		if e != nil {
			return p, fmt.Errorf("telemetry capacity policy unavailable")
		}
		defer f.Close()
		return parseTelemetryCapacity(f)
	}
	return p, p.validate()
}

// A supplied file is a complete deployment profile, never a defaults overlay.
func parseTelemetryCapacity(reader io.Reader) (TelemetryCapacityPolicy, error) {
	var p TelemetryCapacityPolicy
	raw, err := io.ReadAll(io.LimitReader(reader, 8193))
	invalid := fmt.Errorf("invalid telemetry capacity policy JSON")
	if err != nil || len(raw) > 8192 || !utf8.Valid(raw) || !exactTelemetryKeys(raw, "version", "workspace", "collector", "series_retention_seconds") || evidence.Strict(raw, &p) != nil {
		return p, invalid
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	for _, scope := range []string{"workspace", "collector"} {
		if !exactTelemetryKeys(fields[scope], "samples_per_second", "sample_burst", "bytes_per_second", "byte_burst", "max_series") {
			return p, invalid
		}
	}
	return p, p.validate()
}

func exactTelemetryKeys(raw []byte, keys ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(keys) || !telemetryQueryKeys(raw, keys...) {
		return false
	}
	for _, key := range keys {
		value, ok := fields[key]
		if !ok || strings.TrimSpace(string(value)) == "null" {
			return false
		}
	}
	return true
}
func (p TelemetryCapacityPolicy) hash() string { return HashToken(string(Marshal(p))) }

type telemetryBucket struct {
	Policy  string    `json:"policy"`
	Samples int64     `json:"samples"`
	Bytes   int64     `json:"bytes"`
	Updated time.Time `json:"updated"`
}
type telemetryCapacityError struct {
	Reason     string
	RetryAfter int64
}

func (e *telemetryCapacityError) Error() string { return "telemetry capacity exhausted: " + e.Reason }

var errTelemetryPolicy = errors.New("telemetry admission policy differs from retained quota state")
var errTelemetryRetained = errors.New("invalid retained telemetry admission state")
var errTelemetryBatchCapacity = errors.New("whole batch cannot fit configured telemetry capacity")

func telemetryCeilSeconds(duration time.Duration) int64 {
	seconds := int64(duration / time.Second)
	if duration%time.Second > 0 {
		seconds++
	}
	return seconds
}

// Credits are millionths of samples/bytes. Saturate before multiplication to
// preserve integer accuracy and avoid overflow after a long idle interval.
func refillTelemetry(tokens, rate, burst int64, updated, now time.Time) int64 {
	cap := burst * telemetryTokenUnit
	if now.Before(updated) || tokens == cap {
		return tokens
	}
	us := now.Sub(updated).Microseconds()
	needed := (cap - tokens + rate - 1) / rate
	if us >= needed {
		return cap
	}
	return tokens + us*rate
}
func telemetryWait(deficit, rate int64, updated, now time.Time) int64 {
	wait := (deficit + rate*telemetryTokenUnit - 1) / (rate * telemetryTokenUnit)
	if updated.After(now) {
		wait += telemetryCeilSeconds(updated.Sub(now))
	}
	if wait < 1 {
		wait = 1
	}
	return wait
}
func prepareTelemetryBucket(old *telemetryBucket, policy string, limits TelemetryCapacityLimits, now time.Time, samples, bytes int64) (telemetryBucket, *telemetryCapacityError, error) {
	b := telemetryBucket{policy, limits.SampleBurst * telemetryTokenUnit, limits.ByteBurst * telemetryTokenUnit, now}
	if old != nil {
		b = *old
		if !inventoryHash.MatchString(b.Policy) || b.Updated.IsZero() || b.Samples < 0 || b.Bytes < 0 {
			return b, nil, errTelemetryRetained
		}
		if b.Policy != policy {
			return b, nil, errTelemetryPolicy
		}
		if b.Samples > limits.SampleBurst*telemetryTokenUnit || b.Bytes > limits.ByteBurst*telemetryTokenUnit {
			return b, nil, errTelemetryRetained
		}
		b.Samples = refillTelemetry(b.Samples, limits.SamplesPerSecond, limits.SampleBurst, b.Updated, now)
		b.Bytes = refillTelemetry(b.Bytes, limits.BytesPerSecond, limits.ByteBurst, b.Updated, now)
	}
	if samples > limits.SampleBurst || bytes > limits.ByteBurst {
		return b, nil, errTelemetryBatchCapacity
	}
	wait := int64(0)
	reason := ""
	if b.Samples < samples*telemetryTokenUnit {
		wait = telemetryWait(samples*telemetryTokenUnit-b.Samples, limits.SamplesPerSecond, b.Updated, now)
		reason = "sample_rate"
	}
	if b.Bytes < bytes*telemetryTokenUnit {
		delay := telemetryWait(bytes*telemetryTokenUnit-b.Bytes, limits.BytesPerSecond, b.Updated, now)
		if delay > wait {
			wait = delay
			reason = "byte_rate"
		}
	}
	if wait > 0 {
		return b, &telemetryCapacityError{reason, wait}, nil
	}
	b.Samples -= samples * telemetryTokenUnit
	b.Bytes -= bytes * telemetryTokenUnit
	if now.After(b.Updated) {
		b.Updated = now
	}
	return b, nil, nil
}

func (t *Tx) telemetryBucket(ctx context.Context, key string) (*telemetryBucket, error) {
	if t.sql != nil {
		var b telemetryBucket
		err := t.sql.QueryRow(ctx, `SELECT policy_hash,sample_tokens,byte_tokens,updated_at FROM telemetry_admission_buckets WHERE workspace_id=$1 AND scope_key=$2`, t.WS, key).Scan(&b.Policy, &b.Samples, &b.Bytes, &b.Updated)
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return &b, err
	}
	b, ok := t.mem.TelemetryBuckets[t.WS+":"+key]
	if !ok {
		return nil, nil
	}
	return &b, nil
}
func (t *Tx) putTelemetryBucket(ctx context.Context, key string, b telemetryBucket) error {
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, `INSERT INTO telemetry_admission_buckets(workspace_id,scope_key,policy_hash,sample_tokens,byte_tokens,updated_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(workspace_id,scope_key) DO UPDATE SET policy_hash=EXCLUDED.policy_hash,sample_tokens=EXCLUDED.sample_tokens,byte_tokens=EXCLUDED.byte_tokens,updated_at=EXCLUDED.updated_at`, t.WS, key, b.Policy, b.Samples, b.Bytes, b.Updated)
		return err
	}
	if t.mem.TelemetryBuckets == nil {
		t.mem.TelemetryBuckets = map[string]telemetryBucket{}
	}
	t.mem.TelemetryBuckets[t.WS+":"+key] = b
	return nil
}

// Reserve whole-batch write capacity in a separate durable transaction. A
// failed or ambiguous external write never refunds these attempted-write costs.
// Workspace serialization makes the two scopes and series registry atomic.
func (t *Tx) reserveTelemetry(ctx context.Context, collector string, policy TelemetryCapacityPolicy, samples []TelemetrySample, wireBytes int) error {
	if err := policy.validate(); err != nil {
		return err
	}
	if len(samples) > 2000 || len(samples) < 1 || wireBytes < 1 || wireBytes > 262144 || !validID.MatchString(collector) {
		return fmt.Errorf("invalid telemetry reservation cost")
	}
	now := t.now
	if t.sql != nil {
		if err := t.sql.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now); err != nil {
			return err
		}
	}
	keys := []string{"workspace", "collector:" + collector}
	limits := []TelemetryCapacityLimits{policy.Workspace, policy.Collector}
	buckets := make([]telemetryBucket, 2)
	oldBuckets := make([]*telemetryBucket, 2)
	var limited *telemetryCapacityError
	for i, key := range keys {
		old, err := t.telemetryBucket(ctx, key)
		if err != nil {
			return err
		}
		b, delay, err := prepareTelemetryBucket(old, policy.hash(), limits[i], now, int64(len(samples)), int64(wireBytes))
		if err != nil {
			return err
		}
		buckets[i] = b
		oldBuckets[i] = old
		if delay != nil && (limited == nil || delay.RetryAfter > limited.RetryAfter) {
			delay.Reason = key[:min(len(key), 9)] + "_" + delay.Reason
			limited = delay
		}
	}
	if limited != nil {
		return limited
	}
	unique := map[string]bool{}
	for _, sample := range samples {
		if sample.Metric["workspace_id"] != t.WS || sample.Metric["connector_id"] != collector {
			return fmt.Errorf("telemetry capacity scope differs")
		}
		unique[HashToken(string(Marshal(sample.Metric)))] = true
	}
	hashes := make([]string, 0, len(unique))
	for hash := range unique {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)
	if len(hashes) > policy.Collector.MaxSeries || len(hashes) > policy.Workspace.MaxSeries {
		return errTelemetryBatchCapacity
	}
	cutoff := now.Add(-time.Duration(policy.SeriesRetentionSeconds) * time.Second)
	stats, err := t.telemetrySeriesStats(ctx, collector, cutoff)
	if err != nil {
		return err
	}
	if oldBuckets[0] == nil && (oldBuckets[1] != nil || stats.WorkspaceRetained > 0) || oldBuckets[1] == nil && stats.CollectorRetained > 0 {
		return errTelemetryRetained
	}
	newCount := 0
	if t.sql != nil {
		var existing int
		if err := t.sql.QueryRow(ctx, `SELECT count(*) FROM telemetry_series_registry WHERE workspace_id=$1 AND connector_id=$2 AND series_hash=ANY($3::text[]) AND last_attempt_at>$4`, t.WS, collector, hashes, cutoff).Scan(&existing); err != nil {
			return err
		}
		newCount = len(hashes) - existing
	} else {
		for _, hash := range hashes {
			entry, exists := t.mem.TelemetrySeries[t.WS+":"+collector+":"+hash]
			if !exists || !entry.LastAttempt.After(cutoff) {
				newCount++
			}
		}
	}
	var limitedSeries *telemetryCapacityError
	for i, count := range []int{stats.WorkspaceCount, stats.CollectorCount} {
		if count+newCount <= limits[i].MaxSeries {
			continue
		}
		earliest := []*time.Time{stats.WorkspaceEarliest, stats.CollectorEarliest}[i]
		wait := policy.SeriesRetentionSeconds
		if earliest != nil {
			wait = max(int64(1), telemetryCeilSeconds(earliest.Add(time.Duration(policy.SeriesRetentionSeconds)*time.Second).Sub(now)))
		}
		if limitedSeries == nil || wait > limitedSeries.RetryAfter {
			limitedSeries = &telemetryCapacityError{[]string{"workspace_series_capacity", "collector_series_capacity"}[i], wait}
		}
	}
	if limitedSeries != nil {
		return limitedSeries
	}
	// Expiry is committed only with a successful whole-batch reservation.
	if t.sql != nil {
		if _, err := t.sql.Exec(ctx, "DELETE FROM telemetry_series_registry WHERE workspace_id=$1 AND last_attempt_at<=$2", t.WS, cutoff); err != nil {
			return err
		}
	} else {
		for key, entry := range t.mem.TelemetrySeries {
			if entry.Workspace == t.WS && !entry.LastAttempt.After(cutoff) {
				delete(t.mem.TelemetrySeries, key)
			}
		}
	}
	for i, key := range keys {
		if err := t.putTelemetryBucket(ctx, key, buckets[i]); err != nil {
			return err
		}
	}
	if t.sql != nil {
		_, err := t.sql.Exec(ctx, `INSERT INTO telemetry_series_registry(workspace_id,connector_id,series_hash,last_attempt_at) SELECT $1,$2,unnest($3::text[]),$4 ON CONFLICT(workspace_id,connector_id,series_hash) DO UPDATE SET last_attempt_at=greatest(telemetry_series_registry.last_attempt_at,EXCLUDED.last_attempt_at)`, t.WS, collector, hashes, now)
		return err
	}
	if t.mem.TelemetrySeries == nil {
		t.mem.TelemetrySeries = map[string]telemetrySeriesEntry{}
	}
	for _, hash := range hashes {
		key := t.WS + ":" + collector + ":" + hash
		old := t.mem.TelemetrySeries[key]
		at := now
		if old.LastAttempt.After(at) {
			at = old.LastAttempt
		}
		t.mem.TelemetrySeries[key] = telemetrySeriesEntry{t.WS, collector, at}
	}
	return nil
}

type telemetrySeriesEntry struct {
	Workspace, Collector string
	LastAttempt          time.Time
}

// Aggregate NULL clocks are meaningful for an empty active registry. Genuine
// query/scan errors always propagate. Validate BEFORE deleting expired entries.
const telemetrySeriesStatsSQL = `SELECT
 count(*) FILTER(WHERE last_attempt_at>$3),
 count(*) FILTER(WHERE last_attempt_at>$3 AND connector_id=$2),
 min(last_attempt_at) FILTER(WHERE last_attempt_at>$3),
 min(last_attempt_at) FILTER(WHERE last_attempt_at>$3 AND connector_id=$2),
 count(*) FILTER(WHERE NOT isfinite(last_attempt_at) OR last_attempt_at='0001-01-01 00:00:00+00'::timestamptz),
 count(*),count(*) FILTER(WHERE connector_id=$2)
 FROM telemetry_series_registry WHERE workspace_id=$1`

type telemetryRegistryStats struct {
	WorkspaceCount, CollectorCount       int
	WorkspaceRetained, CollectorRetained int
	WorkspaceEarliest, CollectorEarliest *time.Time
}

func (t *Tx) telemetrySeriesStats(ctx context.Context, collector string, cutoff time.Time) (telemetryRegistryStats, error) {
	var stats telemetryRegistryStats
	if t.sql != nil {
		var invalid int
		if err := t.sql.QueryRow(ctx, telemetrySeriesStatsSQL, t.WS, collector, cutoff).Scan(&stats.WorkspaceCount, &stats.CollectorCount, &stats.WorkspaceEarliest, &stats.CollectorEarliest, &invalid, &stats.WorkspaceRetained, &stats.CollectorRetained); err != nil {
			return stats, err
		}
		if invalid != 0 {
			return stats, errTelemetryRetained
		}
		return stats, nil
	}
	for key, entry := range t.mem.TelemetrySeries {
		if entry.Workspace != t.WS && !strings.HasPrefix(key, t.WS+":") {
			continue
		}
		parts := strings.Split(key, ":")
		if len(parts) != 3 || parts[0] != t.WS || entry.Workspace != t.WS || parts[1] != entry.Collector || !validID.MatchString(entry.Collector) || !inventoryHash.MatchString(parts[2]) || entry.LastAttempt.IsZero() {
			return stats, errTelemetryRetained
		}
		stats.WorkspaceRetained++
		if entry.Collector == collector {
			stats.CollectorRetained++
		}
		if !entry.LastAttempt.After(cutoff) {
			continue
		}
		stats.WorkspaceCount++
		at := entry.LastAttempt
		if stats.WorkspaceEarliest == nil || at.Before(*stats.WorkspaceEarliest) {
			stats.WorkspaceEarliest = &at
		}
		if entry.Collector == collector {
			stats.CollectorCount++
			if stats.CollectorEarliest == nil || at.Before(*stats.CollectorEarliest) {
				stats.CollectorEarliest = &at
			}
		}
	}
	return stats, nil
}
