package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

// These helpers belong only to the opt-in installed-component scenario. Their
// source/fixture tests cannot qualify the actual transport or supported estate.
func monitoringLoopStageRecord(runID, manifest, stage string, detail Object, at time.Time) (Object, error) {
	if !inventoryHash.MatchString(runID) || !inventoryHash.MatchString(manifest) || at.IsZero() || len(detail) == 0 {
		return nil, fmt.Errorf("current runner identity and source manifest required")
	}
	known := false
	for _, candidate := range []string{"prerequisites", "database", "enrollment", "fault_and_acceptance", "replay", "delivery_and_engagement", "recovery_and_closure", "store_query", "complete"} {
		known = known || stage == candidate
	}
	if !known {
		return nil, fmt.Errorf("unknown monitoring stage")
	}
	return Object{"format": "monitoring-loop-stage-v2", "run_id": runID, "source_manifest_sha256": manifest, "stage": stage, "recorded_at": Stamp(at), "detail": detail}, nil
}

func monitoringLoopQuota(ctx context.Context, store *Store, connector string) (Object, error) {
	var result Object
	err := store.With(ctx, CoreWorkspace, func(tx *Tx) error {
		result = Object{}
		for i, key := range []string{"workspace", "collector:" + connector} {
			bucket, err := tx.telemetryBucket(ctx, key)
			if err != nil {
				return err
			}
			if bucket == nil {
				return errTelemetryRetained
			}
			result[[]string{"workspace", "collector"}[i]] = Object{"policy_sha256": bucket.Policy, "sample_tokens": bucket.Samples, "byte_tokens": bucket.Bytes, "updated_at": Stamp(bucket.Updated)}
		}
		stats, err := tx.telemetrySeriesStats(ctx, connector, time.Time{})
		if err != nil {
			return err
		}
		result["series_counts"] = Object{"workspace": stats.WorkspaceRetained, "collector": stats.CollectorRetained}
		return nil
	})
	return result, err
}

// Independently derive each attempted-write debit from retained SQL clocks.
// The lab is bounded to four minutes; multiplication is safe for this profile.
// Do not call the admission implementation to calculate its own expected result.
func monitoringLoopQuotaDebit(before, after Object, policy TelemetryCapacityPolicy, samples, wire int) bool {
	if policy.validate() != nil || samples < 1 || samples > 2000 || wire < 1 || wire > 262144 || len(before) != 3 || len(after) != 3 || string(Marshal(before["series_counts"])) != string(Marshal(after["series_counts"])) {
		return false
	}
	counts := monitoringProfile(before, "series_counts")
	if len(counts) != 2 || !monitoringLoopInteger(counts["workspace"]) || !monitoringLoopInteger(counts["collector"]) || Num(counts, "collector") < 1 || Num(counts, "workspace") < Num(counts, "collector") || Num(counts, "workspace") > int64(policy.Workspace.MaxSeries) || Num(counts, "collector") > int64(policy.Collector.MaxSeries) {
		return false
	}
	for i, scope := range []string{"workspace", "collector"} {
		old, next := monitoringProfile(before, scope), monitoringProfile(after, scope)
		start, e1 := time.Parse(time.RFC3339Nano, Str(old, "updated_at"))
		end, e2 := time.Parse(time.RFC3339Nano, Str(next, "updated_at"))
		if len(old) != 4 || len(next) != 4 || e1 != nil || e2 != nil || Stamp(start) != Str(old, "updated_at") || Stamp(end) != Str(next, "updated_at") || start.IsZero() || end.Before(start) || end.Sub(start) > 4*time.Minute || Str(old, "policy_sha256") != policy.hash() || Str(next, "policy_sha256") != policy.hash() {
			return false
		}
		limits := []TelemetryCapacityLimits{policy.Workspace, policy.Collector}[i]
		for _, dimension := range []struct {
			key               string
			rate, burst, cost int64
		}{{"sample_tokens", limits.SamplesPerSecond, limits.SampleBurst, int64(samples)}, {"byte_tokens", limits.BytesPerSecond, limits.ByteBurst, int64(wire)}} {
			balance := Num(old, dimension.key)
			if !monitoringLoopInteger(old[dimension.key]) || !monitoringLoopInteger(next[dimension.key]) || balance < 0 || balance > dimension.burst*1000000 {
				return false
			}
			expected := min(dimension.burst*1000000, balance+end.Sub(start).Microseconds()*dimension.rate) - dimension.cost*1000000
			if expected < 0 || Num(next, dimension.key) != expected {
				return false
			}
		}
	}
	return true
}

func monitoringLoopInteger(value any) bool {
	var integer int64
	return value != nil && json.Unmarshal(Marshal(value), &integer) == nil
}

func TestMonitoringLoopQuotaEvidenceRequiresActualWholeAttemptCosts(t *testing.T) {
	store := NewMemory()
	now := time.Now().UTC()
	store.Clock = func() time.Time { return now }
	policy := defaultTelemetryCapacity()
	if err := capacityReserve(store, capacityCollector, policy, capacitySamples(1000, capacityCollector, false), 100000); err != nil {
		t.Fatal(err)
	}
	before, err := monitoringLoopQuota(context.Background(), store, capacityCollector)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Millisecond)
	if err := capacityReserve(store, capacityCollector, policy, capacitySamples(20, capacityCollector, false), 100000); err != nil {
		t.Fatal(err)
	}
	after, err := monitoringLoopQuota(context.Background(), store, capacityCollector)
	if err != nil || !monitoringLoopQuotaDebit(before, after, policy, 20, 100000) {
		t.Fatal(before, after, err)
	}
	for name, change := range map[string]func(Object){
		"refund": func(v Object) {
			monitoringProfile(v, "collector")["sample_tokens"] = Num(monitoringProfile(v, "collector"), "sample_tokens") + 1000000
		},
		"bytes":    func(v Object) { monitoringProfile(v, "workspace")["byte_tokens"] = 0 },
		"fraction": func(v Object) { monitoringProfile(v, "collector")["sample_tokens"] = 1.5 },
		"missing":  func(v Object) { delete(monitoringProfile(v, "collector"), "sample_tokens") },
		"count":    func(v Object) { monitoringProfile(v, "series_counts")["collector"] = 2 },
		"clock":    func(v Object) { monitoringProfile(v, "collector")["updated_at"] = Stamp(now.Add(-time.Hour)) },
	} {
		t.Run(name, func(t *testing.T) {
			v := Clone(after)
			change(v)
			if monitoringLoopQuotaDebit(before, v, policy, 20, 100000) {
				t.Fatal("incomplete/incorrect attempted-write evidence accepted")
			}
		})
	}
}

func TestMonitoringLoopStageRecordsRequireCurrentRunAndSource(t *testing.T) {
	for _, input := range [][3]string{{"", HashToken("source"), "complete"}, {HashToken("run"), "bad", "complete"}, {HashToken("run"), HashToken("source"), "invented"}} {
		if _, err := monitoringLoopStageRecord(input[0], input[1], input[2], Object{}, time.Now()); err == nil {
			t.Fatal("invalid run/source/stage accepted")
		}
	}
	row, err := monitoringLoopStageRecord(HashToken("run"), HashToken("source"), "database", Object{"schema_version": 21}, time.Now())
	if err != nil || Str(row, "format") != "monitoring-loop-stage-v2" || Str(row, "source_manifest_sha256") != HashToken("source") {
		t.Fatal(row, err)
	}
	for _, detail := range []Object{nil, {}} {
		if _, err := monitoringLoopStageRecord(HashToken("run"), HashToken("source"), "database", detail, time.Now()); err == nil {
			t.Fatal("empty stage evidence accepted")
		}
	}
}
