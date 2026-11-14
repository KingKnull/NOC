package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestTelemetryCapacityPolicyIsCompleteExactAndBounded(t *testing.T) {
	p := defaultTelemetryCapacity()
	raw := string(Marshal(p))
	got, err := parseTelemetryCapacity(strings.NewReader(raw))
	if err != nil || got != p || got.hash() != p.hash() {
		t.Fatal(got, err)
	}
	cases := map[string]string{
		"missing root":     strings.Replace(raw, `"version":1,`, "", 1),
		"missing nested":   strings.Replace(raw, `"sample_burst":20000,`, "", 1),
		"null root":        strings.Replace(raw, `"version":1`, `"version":null`, 1),
		"null nested":      strings.Replace(raw, `"sample_burst":20000`, `"sample_burst":null`, 1),
		"root alias":       strings.Replace(raw, `"version"`, `"Version"`, 1),
		"nested alias":     strings.Replace(raw, `"sample_burst"`, `"Sample_Burst"`, 1),
		"duplicate":        strings.Replace(raw, `"version":1`, `"version":1,"version":1`, 1),
		"nested duplicate": strings.Replace(raw, `"sample_burst":20000`, `"sample_burst":20000,"sample_burst":20000`, 1),
		"unknown":          strings.Replace(raw, `"version":1`, `"version":1,"extra":0`, 1),
		"fraction":         strings.Replace(raw, `"version":1`, `"version":1.0`, 1),
		"exponent":         strings.Replace(raw, `"version":1`, `"version":1e0`, 1),
		"trailing":         raw + " {}", "overflow": strings.Replace(raw, `"sample_burst":20000`, `"sample_burst":9223372036854775808`, 1),
		"too large": raw + strings.Repeat(" ", 8193), "invalid UTF8": raw + string([]byte{255}),
	}
	for name, value := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseTelemetryCapacity(strings.NewReader(value)); err == nil {
				t.Fatal("accepted", value)
			}
		})
	}
	reader := &capacityCountingReader{}
	if _, err := parseTelemetryCapacity(reader); err == nil || reader.read != 8193 {
		t.Fatal(reader.read, err)
	}
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", "")
	if loaded, err := telemetryCapacityFromEnv(); err != nil || loaded != p {
		t.Fatal(loaded, err)
	}
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOC_TELEMETRY_CAPACITY_FILE", path)
	if loaded, err := telemetryCapacityFromEnv(); err != nil || loaded != p {
		t.Fatal(loaded, err)
	}
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := telemetryCapacityFromEnv(); err == nil {
		t.Fatal("file inherited defaults")
	}
}

type capacityCountingReader struct{ read int }

func (r *capacityCountingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = ' '
	}
	r.read += len(p)
	return len(p), nil
}

func TestTelemetryCapacityIntegerRefillAndRollback(t *testing.T) {
	p := defaultTelemetryCapacity()
	l := p.Collector
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	old := telemetryBucket{p.hash(), 0, 0, now}
	got, delay, err := prepareTelemetryBucket(&old, p.hash(), l, now.Add(1500*time.Microsecond), 0, 0)
	if err != nil || delay != nil || got.Samples != 750000 || got.Bytes != 1572864000 {
		t.Fatal(got, delay, err)
	}
	if refillTelemetry(0, 1, 10000000, now, now.Add(time.Duration(math.MaxInt64))) != 10000000*telemetryTokenUnit {
		t.Fatal("long idle not saturated")
	}
	if telemetryCeilSeconds(time.Duration(math.MaxInt64)) != 9223372037 {
		t.Fatal("retry rounding overflow")
	}
	old.Samples = 3 * telemetryTokenUnit
	old.Bytes = l.ByteBurst * telemetryTokenUnit
	rollback := now.Add(-time.Hour)
	got, delay, err = prepareTelemetryBucket(&old, p.hash(), l, rollback, 2, 100)
	if err != nil || delay != nil || got.Samples != telemetryTokenUnit || got.Updated != now {
		t.Fatal(got, delay, err)
	}
	old.Samples = 0
	_, delay, err = prepareTelemetryBucket(&old, p.hash(), l, rollback, 1, 100)
	if err != nil || delay == nil || delay.RetryAfter != 3601 {
		t.Fatal(delay, err)
	}
	for name, edit := range map[string]func(*telemetryBucket){"negative": func(b *telemetryBucket) { b.Samples = -1 }, "zero clock": func(b *telemetryBucket) { b.Updated = time.Time{} }, "hash": func(b *telemetryBucket) { b.Policy = "bad" }, "overburst": func(b *telemetryBucket) { b.Samples = l.SampleBurst*telemetryTokenUnit + 1 }} {
		t.Run(name, func(t *testing.T) {
			b := old
			edit(&b)
			if _, _, err := prepareTelemetryBucket(&b, p.hash(), l, now, 1, 100); !errors.Is(err, errTelemetryRetained) {
				t.Fatal(err)
			}
		})
	}
	changed := old
	changed.Policy = HashToken("different")
	if _, _, err := prepareTelemetryBucket(&changed, p.hash(), l, now, 1, 100); !errors.Is(err, errTelemetryPolicy) {
		t.Fatal(err)
	}
	if _, _, err := prepareTelemetryBucket(nil, p.hash(), l, now, l.SampleBurst+1, 1); !errors.Is(err, errTelemetryBatchCapacity) {
		t.Fatal(err)
	}
}

const capacityCollector = "30000000-0000-4000-8000-000000000061"

func capacitySamples(count int, collector string, unique bool) []TelemetrySample {
	samples := make([]TelemetrySample, count)
	for i := range samples {
		name := "same"
		if unique {
			name = fmt.Sprint(i)
		}
		samples[i] = TelemetrySample{Metric: map[string]string{"__name__": "telegraf_cpu_" + name, "workspace_id": CoreWorkspace, "connector_id": collector}}
	}
	return samples
}
func capacityReserve(store *Store, collector string, p TelemetryCapacityPolicy, samples []TelemetrySample, wire int) error {
	return store.With(context.Background(), CoreWorkspace, func(tx *Tx) error { return tx.reserveTelemetry(context.Background(), collector, p, samples, wire) })
}
func capacitySnapshot(store *Store) []byte {
	store.mu.Lock()
	defer store.mu.Unlock()
	return Marshal(store.mem)
}

func TestTelemetryCapacityWholeBatchScopeAndAtomicConcurrentReservation(t *testing.T) {
	store := NewMemory()
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	store.Clock = func() time.Time { return now }
	p := defaultTelemetryCapacity()
	p.Workspace.SampleBurst = 2000
	p.Collector.SampleBurst = 2000
	sample := capacitySamples(1000, capacityCollector, false)
	var wg sync.WaitGroup
	outcomes := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); outcomes <- capacityReserve(store, capacityCollector, p, sample, 100) }()
	}
	wg.Wait()
	close(outcomes)
	success, rejected := 0, 0
	for err := range outcomes {
		if err == nil {
			success++
		} else {
			var limited *telemetryCapacityError
			if !errors.As(err, &limited) {
				t.Fatal(err)
			}
			rejected++
		}
	}
	if success != 2 || rejected != 6 {
		t.Fatal(success, rejected)
	}
	for i, key := range []string{"workspace", "collector:" + capacityCollector} {
		limits := []TelemetryCapacityLimits{p.Workspace, p.Collector}[i]
		b := store.mem.TelemetryBuckets[CoreWorkspace+":"+key]
		if b.Samples != 0 || b.Bytes != (limits.ByteBurst-int64(200))*telemetryTokenUnit {
			t.Fatal(b)
		}
	}
	if len(store.mem.TelemetrySeries) != 1 {
		t.Fatal("timestamps/attempts inflated cardinality")
	}
	before := capacitySnapshot(store)
	if err := capacityReserve(store, capacityCollector, p, sample, 100); err == nil || !bytes.Equal(before, capacitySnapshot(store)) {
		t.Fatal("rejected request changed quota state", err)
	}
	store = NewMemory()
	store.Clock = func() time.Time { return now }
	if err := capacityReserve(store, capacityCollector, defaultTelemetryCapacity(), capacitySamples(2000, capacityCollector, true), 262144); err != nil {
		t.Fatal("protocol envelope narrowed", err)
	}
	before = capacitySnapshot(store)
	bad := capacitySamples(1, capacityCollector, false)
	bad[0].Metric["workspace_id"] = ID()
	if err := capacityReserve(store, capacityCollector, p, bad, 100); err == nil || !bytes.Equal(before, capacitySnapshot(store)) {
		t.Fatal("foreign scope changed state", err)
	}
}

func TestTelemetryCapacityCardinalityExpiryRelevantScopeAndPermanentCost(t *testing.T) {
	store := NewMemory()
	now := time.Date(2026, 11, 13, 10, 0, 0, 0, time.UTC)
	store.Clock = func() time.Time { return now }
	p := defaultTelemetryCapacity()
	p.Collector.MaxSeries = 1000
	p.SeriesRetentionSeconds = 86400
	if err := capacityReserve(store, capacityCollector, p, capacitySamples(1, capacityCollector, false), 1); err != nil {
		t.Fatal(err)
	}
	store.mem.TelemetrySeries = map[string]telemetrySeriesEntry{}
	for i := 0; i < 1000; i++ {
		store.mem.TelemetrySeries[CoreWorkspace+":"+capacityCollector+":"+HashToken(fmt.Sprint(i))] = telemetrySeriesEntry{CoreWorkspace, capacityCollector, now.Add(-time.Hour)}
	}
	other := ID()
	store.mem.TelemetrySeries[CoreWorkspace+":"+other+":"+HashToken("other")] = telemetrySeriesEntry{CoreWorkspace, other, now.Add(-23 * time.Hour)}
	expired := CoreWorkspace + ":" + other + ":" + HashToken("expired")
	store.mem.TelemetrySeries[expired] = telemetrySeriesEntry{CoreWorkspace, other, now.Add(-25 * time.Hour)}
	before := capacitySnapshot(store)
	err := capacityReserve(store, capacityCollector, p, capacitySamples(1, capacityCollector, true), 100)
	var limited *telemetryCapacityError
	if !errors.As(err, &limited) || limited.Reason != "collector_series_capacity" || limited.RetryAfter != 23*3600 || !bytes.Equal(before, capacitySnapshot(store)) {
		t.Fatal(limited, err, "expiry/rejection changed state")
	}
	if err := capacityReserve(store, capacityCollector, p, capacitySamples(1001, capacityCollector, true), 100); !errors.Is(err, errTelemetryBatchCapacity) || !bytes.Equal(before, capacitySnapshot(store)) {
		t.Fatal(err)
	}
	now = now.Add(23 * time.Hour)
	if err := capacityReserve(store, capacityCollector, p, capacitySamples(1, capacityCollector, true), 100); err != nil {
		t.Fatal("exact expiry boundary not released", err)
	}
	if len(store.mem.TelemetrySeries) != 1 {
		t.Fatal(len(store.mem.TelemetrySeries))
	}
	for _, edit := range []func(map[string]telemetrySeriesEntry){
		func(m map[string]telemetrySeriesEntry) {
			m[CoreWorkspace+":"+capacityCollector+":"+HashToken("bad")] = telemetrySeriesEntry{CoreWorkspace, capacityCollector, time.Time{}}
		},
		func(m map[string]telemetrySeriesEntry) {
			m[CoreWorkspace+":"+capacityCollector+":invalid"] = telemetrySeriesEntry{CoreWorkspace, capacityCollector, now.Add(-40 * 24 * time.Hour)}
		},
		func(m map[string]telemetrySeriesEntry) {
			m[CoreWorkspace+":"+capacityCollector+":"+HashToken("foreign")] = telemetrySeriesEntry{ID(), capacityCollector, now}
		},
	} {
		clean := capacitySnapshot(store)
		edit(store.mem.TelemetrySeries)
		bad := capacitySnapshot(store)
		if err := capacityReserve(store, capacityCollector, p, capacitySamples(1, capacityCollector, true), 100); !errors.Is(err, errTelemetryRetained) || !bytes.Equal(bad, capacitySnapshot(store)) {
			t.Fatal(err)
		}
		if err := json.Unmarshal(clean, store.mem); err != nil {
			t.Fatal(err)
		}
	}
}

type capacityScanFailure struct {
	pgx.Tx
	err error
}

func (t capacityScanFailure) QueryRow(context.Context, string, ...any) pgx.Row {
	return capacityFailedRow{t.err}
}

type capacityFailedRow struct{ err error }

func (r capacityFailedRow) Scan(...any) error { return r.err }
func TestTelemetryCapacitySQLAggregateFailureNeverBecomesEmptyRegistry(t *testing.T) {
	expected := io.ErrUnexpectedEOF
	tx := Tx{WS: CoreWorkspace, sql: capacityScanFailure{err: expected}}
	if _, err := tx.telemetrySeriesStats(context.Background(), capacityCollector, time.Now()); !errors.Is(err, expected) {
		t.Fatal(err)
	}
}

func TestTelemetryCapacityMissingRetainedScopeCannotRestartAtFullBurst(t *testing.T) {
	store := NewMemory()
	now := time.Now().UTC()
	store.Clock = func() time.Time { return now }
	p := defaultTelemetryCapacity()
	if err := capacityReserve(store, capacityCollector, p, capacitySamples(1, capacityCollector, false), 1); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"workspace", "collector:" + capacityCollector} {
		original := capacitySnapshot(store)
		delete(store.mem.TelemetryBuckets, CoreWorkspace+":"+scope)
		before := capacitySnapshot(store)
		if err := capacityReserve(store, capacityCollector, p, capacitySamples(1, capacityCollector, false), 1); !errors.Is(err, errTelemetryRetained) || !bytes.Equal(before, capacitySnapshot(store)) {
			t.Fatal("missing scope reset budget", scope, err)
		}
		if err := json.Unmarshal(original, store.mem); err != nil {
			t.Fatal(err)
		}
	}
}
