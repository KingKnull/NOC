package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"noc.local/platform/internal/evidence"
)

const MaxTelemetryWorkloadBytes = 512 << 10

type telemetryWorkload struct {
	Format                string                    `json:"format"`
	Name                  string                    `json:"name"`
	OutageSeconds         int64                     `json:"outage_seconds"`
	RecoveryTargetSeconds int64                     `json:"recovery_target_seconds"`
	AdmissionPolicy       json.RawMessage           `json:"admission_policy"`
	StorageDomains        []telemetryWorkloadDomain `json:"storage_domains"`
	Workspaces            []telemetryWorkloadSpace  `json:"workspaces"`
}

type telemetryWorkloadDomain struct {
	ID             string `json:"domain_id"`
	Instances      int64  `json:"instances"`
	AvailableBytes int64  `json:"available_bytes_per_instance"`
	ReserveBytes   int64  `json:"reserve_bytes_per_instance"`
}

type telemetryWorkloadSpace struct {
	ID       string                     `json:"workspace_id"`
	Profiles []telemetryWorkloadProfile `json:"profiles"`
}

type telemetryWorkloadProfile struct {
	ID                string `json:"profile_id"`
	Domain            string `json:"storage_domain_id"`
	Collectors        int64  `json:"collectors_per_instance"`
	Interval          int64  `json:"batch_interval_milliseconds"`
	Metrics           int64  `json:"metrics_per_batch"`
	Samples           int64  `json:"normalized_samples_per_batch"`
	WireBytes         int64  `json:"wire_bytes_per_batch"`
	BatchSeries       int64  `json:"distinct_series_per_batch"`
	RetainedSeries    int64  `json:"retained_series_per_collector"`
	InitialBacklog    int64  `json:"initial_backlog_batches_per_collector"`
	InitialWAL        int64  `json:"initial_wal_bytes_per_collector"`
	WALPerBatch       int64  `json:"wal_bytes_per_batch"`
	StorageBudget     int64  `json:"storage_budget_bytes_per_collector"`
	StopHeadroom      int64  `json:"stop_headroom_bytes_per_collector"`
	LiveAttempts      int64  `json:"live_attempts_per_delivery_ppm"`
	RecoveryAttempts  int64  `json:"recovery_attempts_per_delivery_ppm"`
	RecoveryRate      int64  `json:"recovery_delivery_batches_per_second_ppm"`
	OutageAttemptRate int64  `json:"outage_attempt_batches_per_second_ppm"`
}

var workloadKey = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

// Exact rational arithmetic is deliberately independent of retained admission
// state. A declared-parameter model never reserves credits or qualifies capacity.
func workloadRatio(n, d int64) *big.Rat  { return new(big.Rat).SetFrac64(n, d) }
func workloadAdd(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }
func workloadMul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(a, b) }
func workloadSub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }
func workloadCeil(value *big.Rat) *big.Int {
	q, remainder := new(big.Int), new(big.Int)
	q.QuoRem(value.Num(), value.Denom(), remainder)
	if remainder.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
}
func workloadQuantity(value *big.Rat, unit string) Object {
	return Object{"exact": value.RatString(), "decimal_6": value.FloatString(6), "unit": unit}
}

func parseTelemetryWorkload(raw []byte) (telemetryWorkload, TelemetryCapacityPolicy, error) {
	var input telemetryWorkload
	var policy TelemetryCapacityPolicy
	invalid := fmt.Errorf("invalid complete telemetry workload JSON")
	if len(raw) > MaxTelemetryWorkloadBytes || !utf8.Valid(raw) ||
		!exactTelemetryKeys(raw, "format", "name", "outage_seconds", "recovery_target_seconds", "admission_policy", "storage_domains", "workspaces") ||
		evidence.Strict(raw, &input) != nil {
		return input, policy, invalid
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(raw, &fields)
	var domains, spaces []json.RawMessage
	_ = json.Unmarshal(fields["storage_domains"], &domains)
	_ = json.Unmarshal(fields["workspaces"], &spaces)
	if input.Format != "noc-telemetry-workload-v1" || strings.TrimSpace(input.Name) == "" || len(input.Name) > 256 ||
		strings.ContainsAny(input.Name, "\r\n\x00") || input.OutageSeconds < 1 || input.OutageSeconds > 7*86400 ||
		input.RecoveryTargetSeconds < 1 || input.RecoveryTargetSeconds > 86400 ||
		len(domains) < 1 || len(domains) > 512 || len(spaces) < 1 || len(spaces) > 64 {
		return input, policy, invalid
	}
	var err error
	policy, err = parseTelemetryCapacity(bytes.NewReader(input.AdmissionPolicy))
	if err != nil {
		return input, policy, err
	}
	knownDomains := map[string]telemetryWorkloadDomain{}
	usedDomains := map[string]bool{}
	for i, domain := range input.StorageDomains {
		if !exactTelemetryKeys(domains[i], "domain_id", "instances", "available_bytes_per_instance", "reserve_bytes_per_instance") ||
			!workloadKey.MatchString(domain.ID) || domain.Instances < 1 || domain.Instances > 1000000 ||
			domain.AvailableBytes < 1 || domain.AvailableBytes > 1<<50 || domain.ReserveBytes < 1 || domain.ReserveBytes > 1<<50 {
			return input, policy, invalid
		}
		if _, exists := knownDomains[domain.ID]; exists {
			return input, policy, fmt.Errorf("duplicate workload storage domain")
		}
		knownDomains[domain.ID] = domain
	}
	knownSpaces := map[string]bool{}
	profiles, collectors := int64(0), int64(0)
	for i, space := range input.Workspaces {
		if !exactTelemetryKeys(spaces[i], "workspace_id", "profiles") || !validID.MatchString(space.ID) || knownSpaces[space.ID] || len(space.Profiles) < 1 || len(space.Profiles) > 128 {
			return input, policy, invalid
		}
		knownSpaces[space.ID] = true
		var spaceFields map[string]json.RawMessage
		_ = json.Unmarshal(spaces[i], &spaceFields)
		var rows []json.RawMessage
		_ = json.Unmarshal(spaceFields["profiles"], &rows)
		knownProfiles := map[string]bool{}
		for j, profile := range space.Profiles {
			if !exactTelemetryKeys(rows[j], "profile_id", "storage_domain_id", "collectors_per_instance", "batch_interval_milliseconds", "metrics_per_batch", "normalized_samples_per_batch", "wire_bytes_per_batch", "distinct_series_per_batch", "retained_series_per_collector", "initial_backlog_batches_per_collector", "initial_wal_bytes_per_collector", "wal_bytes_per_batch", "storage_budget_bytes_per_collector", "stop_headroom_bytes_per_collector", "live_attempts_per_delivery_ppm", "recovery_attempts_per_delivery_ppm", "recovery_delivery_batches_per_second_ppm", "outage_attempt_batches_per_second_ppm") ||
				!workloadKey.MatchString(profile.ID) || knownProfiles[profile.ID] || profile.Collectors < 1 || profile.Collectors > 1000000 ||
				profile.Interval < 1 || profile.Interval > 86400000 || profile.Metrics < 1 || profile.Metrics > 1000000 ||
				profile.Samples < 1 || profile.Samples > 1000000 || profile.WireBytes < 1 || profile.WireBytes > 64<<20 ||
				profile.BatchSeries < 1 || profile.BatchSeries > profile.Samples || profile.RetainedSeries < profile.BatchSeries || profile.RetainedSeries > 1000000000 ||
				profile.InitialBacklog < 0 || profile.InitialBacklog > 1000000000000 || profile.InitialWAL < 0 || profile.InitialWAL > 1<<50 ||
				(profile.InitialBacklog > 0 && profile.InitialWAL == 0) ||
				profile.WALPerBatch < 1 || profile.WALPerBatch > 1<<40 || profile.StorageBudget < 1 || profile.StorageBudget > 1<<50 ||
				profile.StopHeadroom < 1 || profile.StopHeadroom >= profile.StorageBudget ||
				profile.LiveAttempts < 1000000 || profile.LiveAttempts > 100000000 || profile.RecoveryAttempts < 1000000 || profile.RecoveryAttempts > 100000000 ||
				profile.RecoveryRate < 0 || profile.RecoveryRate > 1000000000000 || profile.OutageAttemptRate < 0 || profile.OutageAttemptRate > 1000000000000 {
				return input, policy, invalid
			}
			domain, exists := knownDomains[profile.Domain]
			if !exists {
				return input, policy, fmt.Errorf("workload profile refers to an unknown storage domain")
			}
			profiles++
			count := profile.Collectors * domain.Instances
			if profiles > 512 || count > 1000000-collectors {
				return input, policy, fmt.Errorf("telemetry workload population exceeds bounded model")
			}
			collectors += count
			knownProfiles[profile.ID] = true
			usedDomains[profile.Domain] = true
		}
	}
	if len(usedDomains) != len(knownDomains) {
		return input, policy, fmt.Errorf("unused workload storage domain")
	}
	return input, policy, nil
}

type workloadTotals struct {
	LiveSamples, LiveBytes, RecoverySamples, RecoveryBytes, OutageSamples, OutageBytes *big.Rat
	BurstSamples, BurstBytes, Series                                                   *big.Rat
	Collectors                                                                         int64
}

func newWorkloadTotals() *workloadTotals {
	return &workloadTotals{workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), workloadRatio(0, 1), 0}
}

func (total *workloadTotals) add(profile telemetryWorkloadProfile, count int64) {
	live := workloadMul(workloadRatio(1000, profile.Interval), workloadRatio(profile.LiveAttempts, 1000000))
	recovery := workloadMul(workloadRatio(profile.RecoveryRate, 1000000), workloadRatio(profile.RecoveryAttempts, 1000000))
	outage := workloadRatio(profile.OutageAttemptRate, 1000000)
	factor := workloadRatio(count, 1)
	for _, dimension := range []struct {
		target **big.Rat
		rate   *big.Rat
		cost   int64
	}{
		{&total.LiveSamples, live, profile.Samples}, {&total.LiveBytes, live, profile.WireBytes},
		{&total.RecoverySamples, recovery, profile.Samples}, {&total.RecoveryBytes, recovery, profile.WireBytes},
		{&total.OutageSamples, outage, profile.Samples}, {&total.OutageBytes, outage, profile.WireBytes},
		{&total.BurstSamples, workloadRatio(1, 1), profile.Samples}, {&total.BurstBytes, workloadRatio(1, 1), profile.WireBytes},
		{&total.Series, workloadRatio(1, 1), profile.RetainedSeries},
	} {
		*dimension.target = workloadAdd(*dimension.target, workloadMul(workloadMul(dimension.rate, workloadRatio(dimension.cost, 1)), factor))
	}
	total.Collectors += count
}

func (total *workloadTotals) report() Object {
	return Object{"collectors": total.Collectors,
		"live_attempt_samples": workloadQuantity(total.LiveSamples, "samples/second"), "live_attempt_bytes": workloadQuantity(total.LiveBytes, "bytes/second"),
		"recovery_attempt_samples": workloadQuantity(total.RecoverySamples, "samples/second"), "recovery_attempt_bytes": workloadQuantity(total.RecoveryBytes, "bytes/second"),
		"outage_attempt_samples": workloadQuantity(total.OutageSamples, "samples/second"), "outage_attempt_bytes": workloadQuantity(total.OutageBytes, "bytes/second"),
		"synchronized_first_attempt_samples": workloadQuantity(total.BurstSamples, "samples"), "synchronized_first_attempt_bytes": workloadQuantity(total.BurstBytes, "bytes"),
		"retained_series": workloadQuantity(total.Series, "series")}
}

type workloadDomainTotals struct {
	Definition   telemetryWorkloadDomain
	Growth, Stop *big.Rat
	Collectors   int64
}

// AnalyzeTelemetryWorkload is a pure, bounded declared-parameter calculation.
// Necessary allowance checks and fluid recovery estimates are not benchmarks.
func AnalyzeTelemetryWorkload(reader io.Reader) (Object, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, MaxTelemetryWorkloadBytes+1))
	if err != nil {
		return nil, fmt.Errorf("telemetry workload input unavailable")
	}
	input, policy, err := parseTelemetryWorkload(raw)
	if err != nil {
		return nil, err
	}
	constraints := []Object{}
	check := func(code, subject, unit string, value, limit *big.Rat) {
		if value.Cmp(limit) > 0 {
			constraints = append(constraints, Object{"code": code, "subject": subject, "relation": "at_most", "value": workloadQuantity(value, unit), "limit": workloadQuantity(limit, unit)})
		}
	}
	checkRates := func(subject string, totals *workloadTotals, limits TelemetryCapacityLimits) {
		for _, dimension := range []struct {
			code, unit string
			value      *big.Rat
			limit      int64
		}{
			{"live_samples", "samples/second", totals.LiveSamples, limits.SamplesPerSecond}, {"live_bytes", "bytes/second", totals.LiveBytes, limits.BytesPerSecond},
			{"recovery_samples", "samples/second", totals.RecoverySamples, limits.SamplesPerSecond}, {"recovery_bytes", "bytes/second", totals.RecoveryBytes, limits.BytesPerSecond},
			{"outage_samples", "samples/second", totals.OutageSamples, limits.SamplesPerSecond}, {"outage_bytes", "bytes/second", totals.OutageBytes, limits.BytesPerSecond},
			{"synchronized_first_samples", "samples", totals.BurstSamples, limits.SampleBurst}, {"synchronized_first_bytes", "bytes", totals.BurstBytes, limits.ByteBurst},
			{"retained_series", "series", totals.Series, int64(limits.MaxSeries)},
		} {
			check(dimension.code, subject, dimension.unit, dimension.value, workloadRatio(dimension.limit, 1))
		}
	}
	domains := map[string]*workloadDomainTotals{}
	for _, domain := range input.StorageDomains {
		domains[domain.ID] = &workloadDomainTotals{domain, workloadRatio(0, 1), workloadRatio(0, 1), 0}
	}
	spaces := []Object{}
	fleet := newWorkloadTotals()
	for _, space := range input.Workspaces {
		totals := newWorkloadTotals()
		profiles := []Object{}
		for _, profile := range space.Profiles {
			domain := domains[profile.Domain]
			count := profile.Collectors * domain.Definition.Instances
			subject := space.ID + "/" + profile.ID
			perCollector := newWorkloadTotals()
			perCollector.add(profile, 1)
			checkRates(subject, perCollector, policy.Collector)
			for _, envelope := range []struct {
				code, unit   string
				value, limit int64
			}{
				{"protocol_metrics", "metrics/batch", profile.Metrics, 100}, {"protocol_samples", "samples/batch", profile.Samples, 2000},
				{"protocol_bytes", "bytes/batch", profile.WireBytes, 262144}, {"numeric_fields_envelope", "samples/batch", profile.Samples, profile.Metrics * 128},
				{"batch_collector_series", "series/batch", profile.BatchSeries, int64(policy.Collector.MaxSeries)},
			} {
				check(envelope.code, subject, envelope.unit, workloadRatio(envelope.value, 1), workloadRatio(envelope.limit, 1))
			}
			newBatches := new(big.Rat).SetInt(workloadCeil(workloadRatio(input.OutageSeconds*1000, profile.Interval)))
			backlog := workloadAdd(newBatches, workloadRatio(profile.InitialBacklog, 1))
			growth := workloadMul(newBatches, workloadRatio(profile.WALPerBatch, 1))
			walAfter := workloadAdd(workloadRatio(profile.InitialWAL, 1), growth)
			check("collector_wal_stop_headroom", subject, "bytes", walAfter, workloadRatio(profile.StorageBudget-profile.StopHeadroom, 1))
			domain.Growth = workloadAdd(domain.Growth, workloadMul(growth, workloadRatio(profile.Collectors, 1)))
			if domain.Stop.Cmp(workloadRatio(profile.StopHeadroom, 1)) < 0 {
				domain.Stop = workloadRatio(profile.StopHeadroom, 1)
			}
			domain.Collectors += profile.Collectors
			net := workloadSub(workloadRatio(profile.RecoveryRate, 1000000), workloadRatio(1000, profile.Interval))
			var recovery any
			if net.Sign() <= 0 {
				constraints = append(constraints, Object{"code": "recovery_not_faster_than_live", "subject": subject, "relation": "must_exceed", "value": workloadQuantity(workloadRatio(profile.RecoveryRate, 1000000), "batches/second"), "limit": workloadQuantity(workloadRatio(1000, profile.Interval), "batches/second")})
			} else {
				seconds := new(big.Rat).SetInt(workloadCeil(new(big.Rat).Quo(backlog, net)))
				recovery = workloadQuantity(seconds, "seconds")
				check("ideal_recovery_target", subject, "seconds", seconds, workloadRatio(input.RecoveryTargetSeconds, 1))
			}
			profiles = append(profiles, Object{"profile_id": profile.ID, "storage_domain_id": profile.Domain, "collector_count": count,
				"per_collector": perCollector.report(), "outage_new_batches_per_collector": workloadQuantity(newBatches, "batches"),
				"backlog_batches_per_collector": workloadQuantity(backlog, "batches"), "outage_wal_growth_per_collector": workloadQuantity(growth, "bytes"),
				"wal_after_outage_per_collector": workloadQuantity(walAfter, "bytes"), "net_backlog_clearance_per_collector": workloadQuantity(net, "batches/second"),
				"conditional_ideal_recovery_seconds_ceiling": recovery})
			totals.add(profile, count)
			fleet.add(profile, count)
		}
		checkRates(space.ID, totals, policy.Workspace)
		spaces = append(spaces, Object{"workspace_id": space.ID, "totals": totals.report(), "profiles": profiles})
	}
	diskReports := []Object{}
	for _, definition := range input.StorageDomains {
		domain := domains[definition.ID]
		allowance := workloadSub(workloadRatio(definition.AvailableBytes-definition.ReserveBytes, 1), domain.Stop)
		check("shared_filesystem_stop_headroom", definition.ID, "bytes", domain.Growth, allowance)
		diskReports = append(diskReports, Object{"domain_id": definition.ID, "instances": definition.Instances, "collectors_per_instance": domain.Collectors,
			"outage_growth_per_instance": workloadQuantity(domain.Growth, "bytes"), "available_growth_before_stop_per_instance": workloadQuantity(allowance, "bytes"),
			"largest_collector_stop_headroom": workloadQuantity(domain.Stop, "bytes"),
			"fleet_outage_growth":             workloadQuantity(workloadMul(domain.Growth, workloadRatio(definition.Instances, 1)), "bytes")})
	}
	return Object{"format": "noc-telemetry-workload-analysis-v1", "input_sha256": HashToken(string(raw)), "admission_policy_sha256": policy.hash(),
		"declared_workload": input, "fleet_totals": fleet.report(), "workspaces": spaces, "storage_domains": diskReports,
		"necessary_constraints_satisfied": len(constraints) == 0, "constraint_count": len(constraints), "constraints": constraints,
		"qualification_state": "unqualified", "production_ready": false, "full_g1_accepted": false, "enforces_quota": false,
		"assumptions": []string{
			"All parameters are declarations; the model establishes no measured capacity or infrastructure support.",
			"Each storage-domain instance has the same declared profile mix; shared availability and reserve are counted once, including cross-workspace sharing.",
			"Every listed profile is affected for the whole outage; new complete batches use a conservative ceiling over the collection interval.",
			"WAL bytes per batch include the declared allocation/metadata envelope; initial filesystem availability already excludes current WAL usage.",
			"Recovery throughput is total successful service including new live arrivals; net backlog clearance subtracts live generation before estimating time.",
			"Attempt multipliers are long-run mean costs; every failed/replayed external write costs full sample/byte units. Outage attempt rates are separate declarations.",
			"Synchronized first attempts assume full initial token bursts. Timing, retry peaks, fairness, lock/query latency and granularity are not guaranteed by fluid checks.",
			"Conditional ideal recovery time requires the declared throughput and all allowance/storage constraints; it is not an observed deadline or source freshness.",
			"Unmodeled writers, workspace traffic, database/query/operator work, storage retention/holds, hard quotas, power loss and HA require separate qualification.",
		}}, nil
}
