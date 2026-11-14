package platform

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

// These admission/replay cases precede durable attempted-write accounting.
// Verify exactly that independent reservation, then retain COMPLETE snapshot
// equality across the operational commit. Never exclude quota fields from the
// shared collectorDomainSnapshot used by read-only/authority/backtest checks.
func collectorReservationSnapshot(t *testing.T, f *fixture, before []byte, batch TelegrafBatch, store *testTelemetryStore) []byte {
	t.Helper()
	var expected MemoryState
	if err := json.Unmarshal(before, &expected); err != nil {
		t.Fatal(err)
	}
	now := f.store.Clock()
	policy := f.s.TelemetryCapacity
	if len(store.Samples) < 2 {
		t.Fatal("expected two fixture samples at write boundary")
	}
	samples := store.Samples[len(store.Samples)-2:]
	if expected.TelemetryBuckets == nil {
		expected.TelemetryBuckets = map[string]telemetryBucket{}
	}
	for i, key := range []string{"workspace", "collector:" + f.connector} {
		limits := []TelemetryCapacityLimits{policy.Workspace, policy.Collector}[i]
		old, exists := expected.TelemetryBuckets[CoreWorkspace+":"+key]
		balanceSamples, balanceBytes := limits.SampleBurst*telemetryTokenUnit, limits.ByteBurst*telemetryTokenUnit
		if exists {
			if old.Policy != policy.hash() {
				t.Fatal("reservation changed policy")
			}
			if old.Updated.Equal(now) {
				balanceSamples, balanceBytes = old.Samples, old.Bytes
			} else {
				// This fixture either repeats one clock or leaves both scopes idle
				// long enough to refill fully; assert that premise independently.
				if now.Sub(old.Updated)*time.Duration(limits.SamplesPerSecond) < time.Duration(limits.SampleBurst)*time.Second || now.Sub(old.Updated)*time.Duration(limits.BytesPerSecond) < time.Duration(limits.ByteBurst)*time.Second {
					t.Fatal("fixture did not allow complete refill")
				}
			}
		}
		expected.TelemetryBuckets[CoreWorkspace+":"+key] = telemetryBucket{Policy: policy.hash(), Samples: balanceSamples - 2*telemetryTokenUnit, Bytes: balanceBytes - int64(len(Marshal(batch)))*telemetryTokenUnit, Updated: now}
	}
	if expected.TelemetrySeries == nil {
		expected.TelemetrySeries = map[string]telemetrySeriesEntry{}
	}
	for _, sample := range samples {
		if sample.Metric["workspace_id"] != CoreWorkspace || sample.Metric["connector_id"] != f.connector {
			t.Fatal("reserved foreign series")
		}
		key := CoreWorkspace + ":" + f.connector + ":" + HashToken(string(Marshal(sample.Metric)))
		expected.TelemetrySeries[key] = telemetrySeriesEntry{Workspace: CoreWorkspace, Collector: f.connector, LastAttempt: now}
	}
	reserved := collectorDomainSnapshot(t, f)
	if !bytes.Equal(Marshal(&expected), reserved) {
		t.Fatal("write reservation changed other records or did not debit exact samples/bytes and series scope")
	}
	return reserved
}
