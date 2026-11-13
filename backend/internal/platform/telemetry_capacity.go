package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"time"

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
		var raw json.RawMessage
		decoder := json.NewDecoder(f)
		if decoder.Decode(&raw) != nil || len(raw) > 8192 || evidence.Strict(raw, &p) != nil {
			return p, fmt.Errorf("invalid telemetry capacity policy JSON")
		}
		// No trailing JSON or silently inherited/omitted fields.
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			return p, fmt.Errorf("invalid telemetry capacity policy JSON")
		}
	}
	return p, p.validate()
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
		wait += int64((updated.Sub(now) + time.Second - 1) / time.Second)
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
		if b.Policy != policy {
			return b, nil, errTelemetryPolicy
		}
		if b.Updated.IsZero() || b.Samples < 0 || b.Samples > limits.SampleBurst*telemetryTokenUnit || b.Bytes < 0 || b.Bytes > limits.ByteBurst*telemetryTokenUnit {
			return b, nil, fmt.Errorf("invalid retained telemetry bucket")
		}
		b.Samples = refillTelemetry(b.Samples, limits.SamplesPerSecond, limits.SampleBurst, b.Updated, now)
		b.Bytes = refillTelemetry(b.Bytes, limits.BytesPerSecond, limits.ByteBurst, b.Updated, now)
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
	if len(samples) > 1000 || len(samples) < 1 || wireBytes < 1 || wireBytes > 262144 || !validID.MatchString(collector) {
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
	cutoff := now.Add(-time.Duration(policy.SeriesRetentionSeconds) * time.Second)
	var workspaceCount, collectorCount, newCount int
	var earliest time.Time
	if t.sql != nil {
		if _, err := t.sql.Exec(ctx, "DELETE FROM telemetry_series_registry WHERE workspace_id=$1 AND last_attempt_at<=$2", t.WS, cutoff); err != nil {
			return err
		}
		if err := t.sql.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE connector_id=$2),min(last_attempt_at) FROM telemetry_series_registry WHERE workspace_id=$1`, t.WS, collector).Scan(&workspaceCount, &collectorCount, &earliest); err != nil {
			// min is null for a fresh registry.
			if workspaceCount != 0 {
				return err
			}
		}
		var existing int
		if err := t.sql.QueryRow(ctx, `SELECT count(*) FROM telemetry_series_registry WHERE workspace_id=$1 AND connector_id=$2 AND series_hash=ANY($3::text[])`, t.WS, collector, hashes).Scan(&existing); err != nil {
			return err
		}
		newCount = len(hashes) - existing
	} else {
		for key, entry := range t.mem.TelemetrySeries {
			if entry.Workspace != t.WS {
				continue
			}
			if !entry.LastAttempt.After(cutoff) {
				delete(t.mem.TelemetrySeries, key)
				continue
			}
			workspaceCount++
			if entry.Collector == collector {
				collectorCount++
			}
			if earliest.IsZero() || entry.LastAttempt.Before(earliest) {
				earliest = entry.LastAttempt
			}
		}
		for _, hash := range hashes {
			if _, ok := t.mem.TelemetrySeries[t.WS+":"+collector+":"+hash]; !ok {
				newCount++
			}
		}
	}
	if workspaceCount+newCount > policy.Workspace.MaxSeries || collectorCount+newCount > policy.Collector.MaxSeries {
		wait := int64(policy.SeriesRetentionSeconds)
		if !earliest.IsZero() {
			wait = int64((earliest.Add(time.Duration(policy.SeriesRetentionSeconds)*time.Second).Sub(now) + time.Second - 1) / time.Second)
		}
		if wait < 1 {
			wait = 1
		}
		return &telemetryCapacityError{"series_capacity", wait}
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
