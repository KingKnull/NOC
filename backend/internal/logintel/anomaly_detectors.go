package logintel

// Log Intelligence detectors (anomaly_detectors.go).
//
// Every detector implements AnomalyDetector and is a pure function of bounded,
// already-authorized events plus persisted baselines. Detection never mutates
// events, never claims a compromise probability, and never reports readiness
// from insufficient samples. AI-free per ADR-011 (docs/decisions/ADR-011).

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrAnomalyBudget reports a bounded work limit rather than silently truncating.
var ErrAnomalyBudget = errors.New("anomaly detection work limit exceeded")

const (
	// MaxAnomalyEvents bounds the events one detector may examine per cycle.
	MaxAnomalyEvents = 50000
	// MaxAnomalyBuckets bounds derived time buckets per detector.
	MaxAnomalyBuckets = 2048
	// MaxAnomalySignals bounds baselines/anomalies a detector may emit.
	MaxAnomalySignals = 2000
	// MaxAnomalyGroups bounds distinct group keys per detector.
	MaxAnomalyGroups = 512
	// MaxSequenceSteps bounds a configured sequence definition.
	MaxSequenceSteps = 8
)

// AnomalySequenceStep is one ordered step of a configured sequence. Empty fields
// wildcards. Matching is exact on the normalized event fields, never lexical
// guessing.
type AnomalySequenceStep struct {
	Category string `json:"category,omitempty"`
	Action   string `json:"action,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
	User     string `json:"user,omitempty"`
	// MinCount is how many qualifying events this step consumes; it defaults to
	// 1 and is why "five failures then a success" is one sequence definition.
	MinCount int `json:"min_count,omitempty"`
}

// AnomalySequenceSpec is one configured sequence detector definition.
type AnomalySequenceSpec struct {
	Name           string                `json:"name"`
	Steps          []AnomalySequenceStep `json:"steps"`
	MaxGapSecs     int                   `json:"max_gap_seconds"`
	WindowSecs     int                   `json:"window_seconds"`
	MinOccurs      int                   `json:"min_occurrences"`
	Description    string                `json:"description,omitempty"`
	IdentityFields []string              `json:"identity_fields,omitempty"`
}

// DefaultAnomalySequences are the built-in deterministic sequences. They mirror the
// operational examples in the specification and are visible to operators.
func DefaultAnomalySequences() []AnomalySequenceSpec {
	return []AnomalySequenceSpec{
		{Name: "auth failure burst then success", Description: "Repeated authentication failures followed by a success for the same user and host.", IdentityFields: []string{"user_name"}, MaxGapSecs: 600, WindowSecs: 1800, MinOccurs: 1, Steps: []AnomalySequenceStep{
			{Category: "authentication", Outcome: "failure", MinCount: 5},
			{Category: "authentication", Outcome: "success", MinCount: 1},
		}},
		{Name: "login then privilege escalation", Description: "Authentication success followed by an unauthorized or privileged action for the same user and host.", IdentityFields: []string{"user_name"}, MaxGapSecs: 900, WindowSecs: 3600, MinOccurs: 1, Steps: []AnomalySequenceStep{
			{Category: "authentication", Outcome: "success", MinCount: 1},
			{Category: "authentication", Action: "sudo", MinCount: 1},
		}},
		{Name: "repeated service failure", Description: "Repeated service crash or failure records for one host.", MaxGapSecs: 300, WindowSecs: 1800, MinOccurs: 1, Steps: []AnomalySequenceStep{
			{Category: "system", Action: "service_crash", Outcome: "failure", MinCount: 3},
		}},
	}
}

// AnomalyInput is the bounded evidence a detector may use.
type AnomalyInput struct {
	Config    Config
	Events    []Event
	From      time.Time
	To        time.Time
	Now       time.Time
	Baselines []Baseline
	Templates []TemplateStat
}

// AnomalyResult carries explainable detections plus the baselines/templates
// the caller should persist. Skipped explains why nothing was produced.
type AnomalyResult struct {
	Anomalies []Anomaly
	Baselines []Baseline
	Templates []TemplateStat
	Examined  int
	State     string
	Skipped   string
}

// AnomalyDetector is the common detector contract.
type AnomalyDetector interface {
	Kind() string
	Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error)
}

// TemplateStat is the persisted lifecycle record of one extracted template.
type TemplateStat struct {
	Site        string    `json:"site,omitempty"`
	Namespace   string    `json:"namespace,omitempty"`
	OriginalID  string    `json:"original_id,omitempty"`
	ID          string    `json:"id"`
	Template    string    `json:"template"`
	Application string    `json:"application"`
	SourceType  string    `json:"source_type"`
	Count       int       `json:"count"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	State       string    `json:"state"`
	Version     int       `json:"version"`
}

// Detectors returns every built-in detector keyed by type.
func Detectors() map[string]AnomalyDetector {
	all := []AnomalyDetector{volumeDetector{}, frequencyDetector{}, noveltyDetector{}, statisticalDetector{}, behavioralDetector{}, sequenceDetector{}}
	out := make(map[string]AnomalyDetector, len(all))
	for _, d := range all {
		out[d.Kind()] = d
	}
	return out
}

// --- shared helpers ---

// groupValue reads one supported grouping field from an event. Unknown fields
// never appear because Config.Validate rejects them.
func groupValue(e Event, field string) string {
	switch field {
	case "hostname":
		return e.Hostname
	case "source_id":
		return e.SourceID
	case "source_name":
		return e.SourceName
	case "event_category":
		return e.EventCategory
	case "event_action":
		return e.EventAction
	case "event_outcome":
		return e.EventOutcome
	case "service":
		return e.Service
	case "application":
		return e.Application
	case "severity":
		return e.Severity
	case "asset_id":
		return e.AssetID
	case "user_name":
		return e.UserName
	case "source_ip":
		return e.SourceIP
	}
	return ""
}

func anomalyGroup(e Event, fields []string) (map[string]string, string) {
	values := map[string]string{}
	for _, f := range fields {
		values[f] = groupValue(e, f)
	}
	return values, GroupKey(fields, values)
}

func defaultGroupBy(cfg Config) []string {
	if len(cfg.GroupBy) > 0 {
		return cfg.GroupBy
	}
	return []string{"hostname"}
}

// bucketOf returns the absolute bucket number for t at the given size. Absolute
// alignment is what makes persisted baseline series reusable across cycles: a
// bucket means the same clock interval in every evaluation.
//
// It must floor against the Unix epoch, because bucketStart/bucketEnd rebuild
// the interval as index*size seconds since the epoch. time.Time.Truncate instead
// rounds against Go's zero time (year 1), which lies 62,135,596,800s — 719,162
// whole days — before the epoch, so the two agree only when size divides
// 62,135,596,800. Of the 86,391 integer window sizes the API accepts between 10s
// and 86400s only 99 satisfy that; for the other 86,292 the reconstructed bucket
// does not contain its own timestamp. Events then fold into a bucket that starts
// after them, LastBucketEnd advances past unread evidence, and a persisted
// series silently loses samples every cycle.
func bucketOf(t, _ time.Time, size time.Duration) int {
	secs := bucketSeconds(size)
	unix := t.Unix()
	index := unix / secs
	if unix < 0 && unix%secs != 0 {
		// Floor, not truncate toward zero, so buckets before 1970 stay aligned.
		index--
	}
	return int(index)
}

// bucketSeconds normalises a window to whole seconds. bucketOf, bucketStart and
// bucketEnd all derive from it so the index and the interval it rebuilds can
// never disagree about how wide a bucket is.
func bucketSeconds(size time.Duration) int64 {
	if size <= 0 {
		size = time.Minute
	}
	secs := int64(size / time.Second)
	if secs < 1 {
		secs = 1
	}
	return secs
}

// bucketEnd is the exclusive end of an absolute bucket: the next bucket's
// start. It must advance by exactly one width, otherwise the interval is empty
// and containment is unsatisfiable.
func bucketEnd(index int, size time.Duration) time.Time {
	return time.Unix((int64(index)+1)*bucketSeconds(size), 0).UTC()
}

// bucketStart is the inclusive start of an absolute bucket.
func bucketStart(index int, size time.Duration) time.Time {
	return time.Unix(int64(index)*bucketSeconds(size), 0).UTC()
}

// priorSeriesFor finds the persisted baseline for a detector group and returns
// its retained bucket series plus the newest bucket already folded into it.
// Reusing it keeps worker cycles incremental: only new complete buckets are
// added instead of re-reading the whole learning history from the event store.
// A superseded (operator-reset) or expired baseline is ignored, so a reset
// genuinely starts learning again.
func priorSeriesFor(baselines []Baseline, key string, now time.Time) ([]float64, time.Time, bool) {
	for _, b := range baselines {
		if b.Key != key || b.Superseded || b.LastBucketEnd.IsZero() {
			continue
		}
		if !b.ExpiresAt.IsZero() && !now.Before(b.ExpiresAt) {
			continue
		}
		return b.Series, b.LastBucketEnd, true
	}
	return nil, time.Time{}, false
}

// lastCompleteIndex returns the index of the newest fully elapsed bucket. A
// bucket is complete when its end is at or before To, so the in-progress
// bucket is never used as evidence.
//
// To always lies inside the bucket that is still accumulating, so the newest
// complete bucket is exactly one behind it -- including when To falls on a
// boundary, where that bucket has only just opened. Shifting To back by 1ns
// instead returns the in-progress bucket for every To that is not a boundary,
// which let a half-filled window be compared against a full baseline.
func lastCompleteIndex(to time.Time, size time.Duration) int {
	return bucketOf(to, time.Time{}, size) - 1
}

func anomalyIdentity(a Anomaly) Anomaly {
	if a.Hostname == "" {
		a.Hostname = a.GroupValues["hostname"]
	}
	if a.AssetID == "" {
		a.AssetID = a.GroupValues["asset_id"]
	}
	if a.SourceID == "" {
		a.SourceID = a.GroupValues["source_id"]
	}
	if a.ModelVersion == "" {
		a.ModelVersion = ModelVersion
	}
	return a
}

func eventRefs(e []Event, limit int) []string {
	out := make([]string, 0, limit)
	for _, v := range e {
		if len(out) == limit {
			break
		}
		out = append(out, v.EventID)
	}
	return out
}

// confidence expresses evidence quality, not probability of compromise.
func confidence(samples, minSamples int, complete bool) float64 {
	if minSamples < 1 {
		minSamples = 1
	}
	c := math.Min(1, float64(samples)/float64(minSamples*3))
	if !complete {
		c *= 0.75
	}
	return math.Round(c*100) / 100
}

// --- 7.1 volume ---

type volumeDetector struct{}

func (volumeDetector) Kind() string { return TypeVolume }

func (volumeDetector) Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error) {
	cfg := in.Config
	if err := detectorInputBounded(ctx, in); err != nil {
		return AnomalyResult{}, err
	}
	fields := defaultGroupBy(cfg)
	size := time.Duration(cfg.WindowSeconds) * time.Second
	res := AnomalyResult{Examined: len(in.Events)}
	if len(in.Events) == 0 {
		res.State = StateInsufficientData
		res.Skipped = "no events in the evaluation window"
		return res, nil
	}
	if len(in.Events) > MaxAnomalyEvents {
		return res, ErrAnomalyBudget
	}
	type bucket struct {
		events []Event
	}
	groups := map[string]map[int]*bucket{}
	groupValues := map[string]map[string]string{}
	buckets := 0
	for _, e := range in.Events {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		values, key := anomalyGroup(e, fields)
		if _, ok := groups[key]; !ok {
			if len(groups) >= MaxAnomalyGroups {
				return res, ErrAnomalyBudget
			}
			groups[key] = map[int]*bucket{}
			groupValues[key] = values
		}
		index := bucketOf(e.Timestamp, in.From, size)
		b := groups[key][index]
		if b == nil {
			b = &bucket{}
			groups[key][index] = b
			// Bound the number of distinct intervals, not the absolute bucket
			// number (which is a large epoch-derived value).
			buckets++
			if buckets > MaxAnomalyBuckets*MaxAnomalyGroups {
				return res, ErrAnomalyBudget
			}
		}
		b.events = append(b.events, e)
	}
	// Only complete buckets are compared. The partially elapsed bucket is
	// excluded so a half-filled window can never look like a drop; this costs
	// at most one window of detection latency, reported as such.
	lastIndex := lastCompleteIndex(in.To, size)
	res.State = StateLearning
	for key, byIndex := range groups {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		current := 0
		var currentEvents []Event
		if b := byIndex[lastIndex]; b != nil {
			current, currentEvents = len(b.events), b.events
		}
		var freshIndexes []int
		for index := range byIndex {
			if index >= lastIndex {
				continue
			}
			freshIndexes = append(freshIndexes, index)
		}
		sort.Ints(freshIndexes)
		series, lastEnd, priorOK := priorSeriesFor(in.Baselines, "volume|"+key, in.Now)
		prior, _ := retainedBaseline(in.Baselines, "volume|"+key, in.Now)
		series = append([]float64(nil), series...)
		for _, index := range freshIndexes {
			if cfg.BaselineUpdate == "frozen" && prior.State == StateReady {
				break
			}
			end := bucketEnd(index, size)
			if priorOK && !end.After(lastEnd) {
				// Already folded into the persisted baseline in an earlier cycle.
				continue
			}
			series = append(series, float64(len(byIndex[index].events)))
			lastEnd = end
		}
		baseline := LearnBaseline("volume|"+key, groupValues[key], series, cfg.MinSamples, in.Now, time.Duration(cfg.LearningSeconds)*time.Second)
		if priorOK {
			baseline.TrainedAt, baseline.ExpiresAt = prior.TrainedAt, prior.ExpiresAt
		}
		baseline.BucketSeconds = int(size / time.Second)
		baseline.LastBucketEnd = lastEnd
		res.Baselines = append(res.Baselines, baseline)
		if baseline.State != StateReady {
			continue
		}
		res.State = StateReady
		z := RobustZ(float64(current), baseline.Median, baseline.MAD)
		direction := "increase"
		if z < 0 {
			direction = "decrease"
		}
		if math.Abs(z) < cfg.Threshold {
			continue
		}
		criticality := 0.6
		if b := byIndex[lastIndex]; b != nil {
			criticality = criticalityFor(b.events)
		}
		score, breakdown := Score(z, 0.2, criticality, cfg.Threshold)
		res.Anomalies = append(res.Anomalies, anomalyIdentity(Anomaly{
			ID:               AnomalyID(cfg.Type+"|"+key, key, bucketStart(lastIndex, size)),
			DetectorID:       cfg.ID,
			Type:             cfg.Type,
			Description:      fmt.Sprintf("Log volume %s for %s", direction, describeGroup(groupValues[key])),
			GroupKey:         key,
			GroupValues:      groupValues[key],
			WindowStart:      bucketStart(lastIndex, size),
			WindowEnd:        bucketEnd(lastIndex, size),
			ExpectedBaseline: baseline.Median,
			ObservedValue:    float64(current),
			DeviationScore:   z,
			Confidence:       confidence(baseline.SampleCount, cfg.MinSamples, true),
			Severity:         SeverityFor(score),
			AnomalyScore:     score,
			ScoreBreakdown:   breakdown,
			Explanation: fmt.Sprintf("Observed %d events in the %ds interval ending %s against a learned median of %.1f events per equal interval (MAD %.2f from %d retained intervals). Robust z-score %.2f crosses the %.2f threshold. The partially elapsed interval is excluded, so detection lags at most one window. This is a ranking aid from deterministic statistics, not a compromise probability.",
				current, int(size/time.Second), bucketEnd(lastIndex, size).Format(time.RFC3339), baseline.Median, baseline.MAD, len(baseline.Series), z, cfg.Threshold),
			EventIDs:        eventRefs(currentEvents, 5),
			ModelVersion:    ModelVersion,
			DetectedAt:      in.Now,
			BaselineState:   baseline.State,
			DetectionMethod: "median/MAD robust z-score over fixed complete intervals",
		}))
		if len(res.Baselines)+len(res.Anomalies) > MaxAnomalySignals {
			return res, ErrAnomalyBudget
		}
	}
	return res, nil
}

func describeGroup(values map[string]string) string {
	if len(values) == 0 {
		return "the workspace"
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		v := values[k]
		if v == "" {
			v = "unknown"
		}
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, ", ")
}

// assetCriticality derives the criticality weight from declared asset context
// only. A detector never guesses that an unknown host is critical.
func assetCriticality(event Event) float64 {
	tier := strings.ToLower(strings.TrimSpace(fmt.Sprint(event.StructuredFields["asset_criticality"])))
	switch tier {
	case "critical", "tier1", "tier_1", "tier-1":
		return 1
	case "high", "tier2", "tier_2", "tier-2":
		return 0.8
	case "", "<nil>", "medium", "tier3", "tier_3", "tier-3":
		// Declared medium and undeclared are both 0.6: the default is not a
		// promotion, and it is not a guess that the host is unimportant.
		return 0.6
	case "low", "tier4", "tier_4", "tier-4":
		return 0.3
	}
	return 0.6
}

// criticalityFor reads the first declared criticality in a group's events.
func criticalityFor(events []Event) float64 {
	for _, e := range events {
		if value := assetCriticality(e); value != 0.6 {
			return value
		}
	}
	return 0.6
}

// --- 7.2 frequency ---

type frequencyDetector struct{}

func (frequencyDetector) Kind() string { return TypeFrequency }

func (frequencyDetector) Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error) {
	cfg := in.Config
	if err := detectorInputBounded(ctx, in); err != nil {
		return AnomalyResult{}, err
	}
	fields := append(defaultGroupBy(cfg), "event_category", "event_action", "event_outcome")
	res := AnomalyResult{Examined: len(in.Events)}
	if len(in.Events) == 0 {
		res.State = StateInsufficientData
		res.Skipped = "no events in the evaluation window"
		return res, nil
	}
	if len(in.Events) > MaxAnomalyEvents {
		return res, ErrAnomalyBudget
	}
	size := time.Duration(cfg.WindowSeconds) * time.Second
	groups := map[string]map[int][]Event{}
	values := map[string]map[string]string{}
	for _, e := range in.Events {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		v, key := anomalyGroup(e, fields)
		if groups[key] == nil {
			if len(groups) >= MaxAnomalyGroups {
				return res, ErrAnomalyBudget
			}
			groups[key] = map[int][]Event{}
			values[key] = v
		}
		index := bucketOf(e.Timestamp, in.From, size)
		if groups[key][index] == nil && len(groups[key]) >= MaxAnomalyBuckets {
			return res, ErrAnomalyBudget
		}
		groups[key][index] = append(groups[key][index], e)
	}
	lastIndex := lastCompleteIndex(in.To, size)
	res.State = StateLearning
	emitted := 0
	for key, byIndex := range groups {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		freshIndexes := make([]int, 0, len(byIndex))
		for index := range byIndex {
			if index < lastIndex {
				freshIndexes = append(freshIndexes, index)
			}
		}
		sort.Ints(freshIndexes)
		series, lastEnd, priorOK := priorSeriesFor(in.Baselines, "frequency|"+key, in.Now)
		prior, _ := retainedBaseline(in.Baselines, "frequency|"+key, in.Now)
		series = append([]float64(nil), series...)
		for _, index := range freshIndexes {
			if cfg.BaselineUpdate == "frozen" && prior.State == StateReady {
				break
			}
			end := bucketEnd(index, size)
			if priorOK && !end.After(lastEnd) {
				continue
			}
			series = append(series, float64(len(byIndex[index])))
			lastEnd = end
		}
		baseline := LearnBaseline("frequency|"+key, values[key], series, cfg.MinSamples, in.Now, time.Duration(cfg.LearningSeconds)*time.Second)
		if priorOK {
			baseline.TrainedAt, baseline.ExpiresAt = prior.TrainedAt, prior.ExpiresAt
		}
		baseline.BucketSeconds = int(size / time.Second)
		baseline.LastBucketEnd = lastEnd
		res.Baselines = append(res.Baselines, baseline)
		if baseline.State != StateReady {
			continue
		}
		res.State = StateReady
		current := byIndex[lastIndex]
		// Only repetitions are frequency anomalies; isolated events are volume's
		// business, and a single unique event is never labelled as repetition.
		minimum := cfg.MinRepetitions
		if minimum == 0 {
			minimum = 2
		}
		if len(current) < minimum {
			continue
		}
		z := RobustZ(float64(len(current)), baseline.Median, baseline.MAD)
		if z < cfg.Threshold {
			continue
		}
		score, breakdown := Score(z, 0.5, criticalityFor(current), cfg.Threshold)
		res.Anomalies = append(res.Anomalies, anomalyIdentity(Anomaly{
			ID:               AnomalyID(cfg.Type+"|"+key, key, bucketStart(lastIndex, size)),
			DetectorID:       cfg.ID,
			Type:             cfg.Type,
			Description:      fmt.Sprintf("Repeated %s events for %s", strings.ReplaceAll(groupAction(values[key]), "_", " "), describeGroup(values[key])),
			GroupKey:         key,
			GroupValues:      values[key],
			WindowStart:      bucketStart(lastIndex, size),
			WindowEnd:        bucketEnd(lastIndex, size),
			ExpectedBaseline: baseline.Median,
			ObservedValue:    float64(len(current)),
			DeviationScore:   z,
			Confidence:       confidence(baseline.SampleCount, cfg.MinSamples, true),
			Severity:         SeverityFor(score),
			AnomalyScore:     score,
			ScoreBreakdown:   breakdown,
			Explanation: fmt.Sprintf("%d matching events occurred in the last %ds window against a learned median of %.1f per equal window (MAD %.2f). Robust z-score %.2f crosses the %.2f threshold. Repetition is a signal to investigate, not proof of hostile intent.",
				len(current), int(size/time.Second), baseline.Median, baseline.MAD, z, cfg.Threshold),
			EventIDs:        eventRefs(current, 5),
			ModelVersion:    ModelVersion,
			DetectedAt:      in.Now,
			BaselineState:   baseline.State,
			DetectionMethod: "per-window repetition count against median/MAD baseline",
		}))
		emitted++
		if emitted > MaxAnomalySignals/2 {
			return res, ErrAnomalyBudget
		}
	}
	return res, nil
}

func groupAction(values map[string]string) string {
	parts := []string{}
	for _, k := range []string{"event_category", "event_action", "event_outcome"} {
		if v := values[k]; v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return "log"
	}
	return strings.Join(parts, "/")
}

// --- 7.3 novelty ---

type noveltyDetector struct{}

func (noveltyDetector) Kind() string { return TypeNovelty }

func (noveltyDetector) Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error) {
	cfg := in.Config
	if err := detectorInputBounded(ctx, in); err != nil {
		return AnomalyResult{}, err
	}
	res := AnomalyResult{Examined: len(in.Events)}
	if len(in.Events) == 0 {
		res.State = StateInsufficientData
		res.Skipped = "no events in the evaluation window"
		return res, nil
	}
	if len(in.Events) > MaxAnomalyEvents {
		return res, ErrAnomalyBudget
	}
	known := map[string]TemplateStat{}
	for _, t := range in.Templates {
		known[t.ID] = t
	}
	size := time.Duration(cfg.WindowSeconds) * time.Second
	cutoff := in.To.Add(-size)
	type aggregate struct {
		template TemplateStat
		events   []Event
	}
	recent := map[string]*aggregate{}
	historical := map[string]int{}
	for _, e := range in.Events {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		template := Fingerprint(e.Message)
		id := TemplateID(e.SourceType, e.Application, template)
		if known[id].ID == "" && len(known) >= MaxAnomalyGroups*4 {
			return res, ErrAnomalyBudget
		}
		if e.Timestamp.Before(cutoff) {
			historical[id]++
			continue
		}
		a := recent[id]
		if a == nil {
			if len(recent) >= MaxAnomalyGroups*2 {
				return res, ErrAnomalyBudget
			}
			first := e.Timestamp
			state := "active"
			previous := known[id]
			if previous.ID == "" && historical[id] == 0 {
				state = "new"
			}
			if previous.ID != "" && previous.FirstSeen.Before(first) {
				first = previous.FirstSeen
			}
			a = &aggregate{template: TemplateStat{ID: id, Template: template, Application: e.Application, SourceType: e.SourceType, FirstSeen: first, State: state, Version: previous.Version + 1}}
			recent[id] = a
		}
		a.template.Count++
		a.template.LastSeen = e.Timestamp
		if a.template.FirstSeen.IsZero() || e.Timestamp.Before(a.template.FirstSeen) {
			a.template.FirstSeen = e.Timestamp
		}
		a.events = append(a.events, e)
	}
	// Total recent events drive rarity as a share of observed volume.
	totalRecent := 0
	for _, a := range recent {
		totalRecent += len(a.events)
	}
	res.State = StateReady
	if len(in.Templates) == 0 && len(historical) == 0 {
		// Cold start: report templates for lifecycle tracking but no anomaly.
		res.State = StateLearning
		res.Skipped = "no template history yet; templates tracked without novelty scoring"
	}
	for id, a := range recent {
		res.Templates = append(res.Templates, a.template)
		if res.State == StateLearning {
			continue
		}
		minimum := cfg.NoveltyMinCount
		if minimum == 0 {
			minimum = 1
		}
		if a.template.Count < minimum {
			continue
		}
		rareShare := cfg.RareShare
		if rareShare == 0 {
			rareShare = 0.02
		}
		prior := known[id]
		seen := prior.Count + historical[id]
		var reason string
		var rarity float64
		switch {
		case seen == 0:
			reason = "template never observed in the retained baseline"
			rarity = 1
		case float64(a.template.Count)/float64(maxInt(totalRecent, 1)) < rareShare && seen < cfg.MinSamples:
			reason = fmt.Sprintf("rare template observed only %d time(s) historically", seen)
			rarity = 0.6
		default:
			continue
		}
		if cfg.ExcludeTemplates != nil && containsFold(cfg.ExcludeTemplates, a.template.Template) {
			continue
		}
		score, breakdown := Score(1, rarity, criticalityFor(a.events), 1)
		windowStart, windowEnd := evidenceWindow(a.events, in.To)
		res.Anomalies = append(res.Anomalies, anomalyIdentity(Anomaly{
			ID:              evidenceAnomalyID(cfg.Type, id, a.events),
			DetectorID:      cfg.ID,
			Type:            cfg.Type,
			Description:     "Previously unseen log template",
			GroupKey:        id,
			GroupValues:     map[string]string{"source_type": a.template.SourceType, "application": a.template.Application},
			WindowStart:     windowStart,
			WindowEnd:       windowEnd,
			ObservedValue:   float64(a.template.Count),
			DeviationScore:  1,
			Confidence:      confidence(seen, cfg.MinSamples, true),
			Severity:        SeverityFor(score),
			AnomalyScore:    score,
			ScoreBreakdown:  breakdown,
			Explanation:     fmt.Sprintf("The template %q (%s) was not present in the retained template baseline. %d events matched it in the last %ds. New templates are frequently benign (application upgrades, new services) and must be reviewed, not assumed malicious.", truncateTemplate(a.template.Template), reason, a.template.Count, int(size/time.Second)),
			EventIDs:        eventRefs(a.events, 5),
			ModelVersion:    ModelVersion,
			DetectedAt:      in.Now,
			BaselineState:   StateReady,
			DetectionMethod: "template lifecycle comparison (fixed lexical tokenizer)",
			TemplateID:      id,
			Template:        a.template.Template,
		}))
		if len(res.Anomalies) > MaxAnomalySignals {
			return res, ErrAnomalyBudget
		}
	}
	return res, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func containsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return true
		}
	}
	return false
}

func truncateTemplate(t string) string {
	if len(t) > 160 {
		return t[:157] + "..."
	}
	return t
}

// TemplateID is the stable identity of an extracted template.
func TemplateID(sourceType, application, template string) string {
	digest := sha256.Sum256([]byte(sourceType + "\x00" + application + "\x00" + template))
	return uuidFromBytes(digest[:16])
}

// --- 7.4 statistical ---

type statisticalDetector struct{}

func (statisticalDetector) Kind() string { return TypeStatistical }

// statisticalFields are the numeric structured fields that carry operational
// meaning. Arbitrary fields are not numerically profiled: many JSON logs carry
// identifiers that would produce meaningless deviations.
var statisticalFields = []string{"bytes", "bytes_sent", "bytes_received", "duration_ms", "duration", "response_time_ms", "status_code", "payload_bytes", "packet_count", "session_duration"}

func (statisticalDetector) Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error) {
	cfg := in.Config
	res := AnomalyResult{Examined: len(in.Events), State: StateLearning}
	if err := detectorInputBounded(ctx, in); err != nil {
		return res, err
	}
	if len(in.Events) == 0 {
		res.State = StateInsufficientData
		res.Skipped = "no events in the evaluation window"
		return res, nil
	}
	cutoff := in.To.Add(-time.Duration(cfg.WindowSeconds) * time.Second)
	type numericGroup struct {
		values     map[string]string
		historical []BaselineObservation
		current    []float64
		events     []Event
	}
	groups := map[string]*numericGroup{}
	for _, event := range in.Events {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		for _, field := range statisticalFields {
			value, ok := numericValue(event.StructuredFields[field])
			if !ok {
				continue
			}
			values, key := anomalyGroup(event, defaultGroupBy(cfg))
			values["field"] = field
			key += "|field=" + field
			group := groups[key]
			if group == nil {
				if len(groups) >= MaxAnomalyGroups {
					return res, ErrAnomalyBudget
				}
				group = &numericGroup{values: values}
				groups[key] = group
			}
			if event.Timestamp.Before(cutoff) {
				group.historical = append(group.historical, BaselineObservation{ID: observationID(event), At: event.Timestamp, Value: value})
			} else {
				group.current = append(group.current, value)
				group.events = append(group.events, event)
			}
		}
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group := groups[key]
		prior, _ := retainedBaseline(in.Baselines, "statistical|"+key, in.Now)
		history, err := mergeObservations(ctx, prior, group.historical, cutoff, cfg.BaselineUpdate == "frozen" && prior.State == StateReady)
		if err != nil {
			return res, err
		}
		baseline := observationBaseline(prior, "statistical|"+key, group.values, history, cfg, in.Now, cutoff)
		res.Baselines = append(res.Baselines, baseline)
		if baseline.State != StateReady || len(group.current) == 0 {
			continue
		}
		res.State = StateReady
		observed := Mean(group.current)
		z := RobustZ(observed, baseline.Median, baseline.MAD)
		if math.Abs(z) < cfg.Threshold {
			continue
		}
		score, breakdown := Score(z, 0.1, criticalityFor(group.events), cfg.Threshold)
		windowStart, windowEnd := evidenceWindow(group.events, in.To)
		res.Anomalies = append(res.Anomalies, anomalyIdentity(Anomaly{
			ID: evidenceAnomalyID(cfg.Type, key, group.events), DetectorID: cfg.ID, Type: cfg.Type,
			Description: fmt.Sprintf("Unusual %s for %s", group.values["field"], describeGroup(group.values)), GroupKey: key, GroupValues: group.values,
			WindowStart: windowStart, WindowEnd: windowEnd, ExpectedBaseline: baseline.Median, ObservedValue: math.Round(observed*100) / 100, DeviationScore: z,
			Confidence: confidence(baseline.SampleCount, cfg.MinSamples, true), Severity: SeverityFor(score), AnomalyScore: score, ScoreBreakdown: breakdown,
			Explanation: fmt.Sprintf("Mean %s over %d recent events is %.2f against retained median %.2f (MAD %.2f) from %d prior samples. Robust z-score %.2f crosses %.2f. Current evidence does not train its own baseline; the score is not a compromise probability.", group.values["field"], len(group.current), observed, baseline.Median, baseline.MAD, baseline.SampleCount, z, cfg.Threshold),
			EventIDs:    eventRefs(group.events, 5), ModelVersion: ModelVersion, DetectedAt: in.Now, BaselineState: baseline.State, DetectionMethod: "median/MAD robust z-score on retained numeric observations",
		}))
	}
	return res, nil
}

func numericValue(raw any) (float64, bool) {
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case string:
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	}
	return 0, false
}

// --- 7.5 behavioral ---

type behavioralDetector struct{}

func (behavioralDetector) Kind() string { return TypeBehavioral }

func (behavioralDetector) Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error) {
	cfg := in.Config
	res := AnomalyResult{Examined: len(in.Events), State: StateLearning}
	if err := detectorInputBounded(ctx, in); err != nil {
		return res, err
	}
	if len(in.Events) == 0 {
		res.State = StateInsufficientData
		res.Skipped = "no events in the evaluation window"
		return res, nil
	}
	cutoff := in.To.Add(-time.Duration(cfg.WindowSeconds) * time.Second)
	type userGroup struct {
		historical []BaselineObservation
		current    []Event
	}
	groups := map[string]*userGroup{}
	for _, event := range in.Events {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if event.UserName == "" || event.Hostname == "" || event.EventCategory != "authentication" && event.EventCategory != "iam" {
			continue
		}
		key := "user=" + event.UserName
		group := groups[key]
		if group == nil {
			if len(groups) >= MaxAnomalyGroups {
				return res, ErrAnomalyBudget
			}
			group = &userGroup{}
			groups[key] = group
		}
		if event.Timestamp.Before(cutoff) {
			group.historical = append(group.historical, BaselineObservation{ID: observationID(event), At: event.Timestamp, IP: event.SourceIP, Action: event.EventAction})
		} else {
			group.current = append(group.current, event)
		}
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		group := groups[key]
		user := strings.TrimPrefix(key, "user=")
		prior, _ := retainedBaseline(in.Baselines, "behavioral|"+key, in.Now)
		history, err := mergeObservations(ctx, prior, group.historical, cutoff, cfg.BaselineUpdate == "frozen" && prior.State == StateReady)
		if err != nil {
			return res, err
		}
		baseline := observationBaseline(prior, "behavioral|"+key, map[string]string{"user_name": user}, history, cfg, in.Now, cutoff)
		baseline.Median = float64(len(history))
		res.Baselines = append(res.Baselines, baseline)
		if baseline.State != StateReady || len(group.current) == 0 {
			continue
		}
		res.State = StateReady
		hours := map[int]bool{}
		ips := map[string]bool{}
		privilege := false
		for _, item := range history {
			hours[item.At.UTC().Hour()] = true
			if item.IP != "" {
				ips[item.IP] = true
			}
			privilege = privilege || item.Action == "privilege_change" || item.Action == "sudo_unauthorized" || item.Action == "sudo"
		}
		for _, event := range group.current {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			reason := ""
			switch {
			case event.SourceIP != "" && !ips[event.SourceIP]:
				reason = fmt.Sprintf("source IP %s was not observed for this user in %d retained prior events", event.SourceIP, len(history))
			case !hours[event.Timestamp.UTC().Hour()] && len(hours) >= 4:
				reason = fmt.Sprintf("activity at %02d:00 UTC is outside the retained observed hours", event.Timestamp.UTC().Hour())
			case (event.EventAction == "privilege_change" || event.EventAction == "sudo_unauthorized" || event.EventAction == "sudo") && !privilege:
				reason = "unexpected administrative activity with no retained prior privilege action"
			default:
				continue
			}
			values := map[string]string{"user_name": user, "hostname": event.Hostname, "source_ip": event.SourceIP}
			score, breakdown := Score(1, 0.5, criticalityFor([]Event{event}), 1)
			windowStart, windowEnd := evidenceWindow([]Event{event}, in.To)
			res.Anomalies = append(res.Anomalies, anomalyIdentity(Anomaly{
				ID: evidenceAnomalyID(cfg.Type, key, []Event{event}), DetectorID: cfg.ID, Type: cfg.Type, Description: "Behavioral deviation for " + user, GroupKey: key, GroupValues: values,
				WindowStart: windowStart, WindowEnd: windowEnd, ObservedValue: 1, DeviationScore: 1, Confidence: confidence(len(history), cfg.MinSamples, true), Severity: SeverityFor(score), AnomalyScore: score, ScoreBreakdown: breakdown,
				Explanation: reason + ". Identity and activity are compared with retained observations, not a policy or compromise probability.", EventIDs: []string{event.EventID}, ModelVersion: ModelVersion, DetectedAt: in.Now, BaselineState: baseline.State, DetectionMethod: "retained user profile (observed hours, source IPs, privilege actions)",
			}))
			if len(res.Baselines)+len(res.Anomalies) > MaxAnomalySignals {
				return res, ErrAnomalyBudget
			}
		}
	}
	return res, nil
}

// --- 7.6 sequence ---

type sequenceDetector struct{}

func (sequenceDetector) Kind() string { return TypeSequence }

func stepMatches(step AnomalySequenceStep, e Event) bool {
	if step.Category != "" && !strings.EqualFold(step.Category, e.EventCategory) {
		return false
	}
	if step.Action != "" && !strings.EqualFold(step.Action, e.EventAction) {
		return false
	}
	if step.Outcome != "" && !strings.EqualFold(step.Outcome, e.EventOutcome) {
		return false
	}
	if step.User != "" && !strings.EqualFold(step.User, e.UserName) {
		return false
	}
	return true
}

func (sequenceDetector) Detect(ctx context.Context, in AnomalyInput) (AnomalyResult, error) {
	cfg := in.Config
	res := AnomalyResult{Examined: len(in.Events), State: StateReady}
	if err := detectorInputBounded(ctx, in); err != nil {
		return res, err
	}
	if len(in.Events) == 0 {
		res.State = StateInsufficientData
		res.Skipped = "no events in the evaluation window"
		return res, nil
	}
	specs := cfg.Sequences
	if len(specs) == 0 {
		specs = DefaultAnomalySequences()
	}
	ordered := append([]Event(nil), in.Events...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Timestamp.Equal(ordered[j].Timestamp) {
			return observationID(ordered[i]) < observationID(ordered[j])
		}
		return ordered[i].Timestamp.Before(ordered[j].Timestamp)
	})
	missing := 0
	for _, spec := range specs {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		if len(spec.Steps) == 0 || len(spec.Steps) > MaxSequenceSteps {
			return res, fmt.Errorf("sequence %q has unsupported steps", spec.Name)
		}
		gap := time.Duration(spec.MaxGapSecs) * time.Second
		if gap == 0 {
			gap = 5 * time.Minute
		}
		width := time.Duration(spec.WindowSecs) * time.Second
		if width == 0 {
			width = time.Duration(cfg.WindowSeconds) * time.Second
		}
		groups := map[string][]Event{}
		values := map[string]map[string]string{}
		for _, event := range ordered {
			if err := ctx.Err(); err != nil {
				return res, err
			}
			if event.Hostname == "" {
				missing++
				continue
			}
			identity := map[string]string{"hostname": event.Hostname, "site": event.Site}
			complete := true
			for _, field := range spec.IdentityFields {
				value := groupValue(event, field)
				if value == "" {
					complete = false
					break
				}
				identity[field] = value
			}
			if !complete {
				missing++
				continue
			}
			raw, _ := json.Marshal(identity)
			key := string(raw)
			if groups[key] == nil {
				if len(groups) >= MaxAnomalyGroups {
					return res, ErrAnomalyBudget
				}
				values[key] = identity
			}
			groups[key] = append(groups[key], event)
		}
		keys := make([]string, 0, len(groups))
		for key := range groups {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, identityKey := range keys {
			events := groups[identityKey]
			occurrences := 0
			var firstChain []Event
			for i := 0; i < len(events); i++ {
				if err := ctx.Err(); err != nil {
					return res, err
				}
				chain, ok := matchSequence(ctx, events, i, spec.Steps, gap, width)
				if !ok {
					if err := ctx.Err(); err != nil {
						return res, err
					}
					continue
				}
				occurrences++
				if firstChain == nil {
					firstChain = chain
				}
				i = indexOf(events, chain[len(chain)-1])
				if occurrences >= spec.MinOccurs {
					break
				}
			}
			if occurrences < spec.MinOccurs {
				continue
			}
			groupValues := values[identityKey]
			groupValues["sequence"] = spec.Name
			key := "sequence=" + spec.Name + "|identity=" + identityKey
			score, breakdown := Score(1, 0.6, criticalityFor(firstChain), 1)
			windowStart, windowEnd := evidenceWindow(firstChain, in.To)
			res.Anomalies = append(res.Anomalies, anomalyIdentity(Anomaly{
				ID: evidenceAnomalyID(cfg.Type, key, firstChain), DetectorID: cfg.ID, Type: cfg.Type, Description: "Abnormal event sequence: " + spec.Name, GroupKey: key, GroupValues: groupValues,
				WindowStart: windowStart, WindowEnd: windowEnd, ObservedValue: float64(occurrences), DeviationScore: 1, Confidence: 0.9, Severity: SeverityFor(score), AnomalyScore: score, ScoreBreakdown: breakdown,
				Explanation: fmt.Sprintf("Sequence %q matched %d nonoverlapping occurrences for %s; complete chain at most %s, consecutive matching-event gap at most %s. Steps: %s. This does not assert causality or compromise probability.", spec.Name, occurrences, describeGroup(groupValues), width, gap, describeSteps(spec.Steps)),
				EventIDs:    eventRefs(firstChain, 10), ModelVersion: ModelVersion, DetectedAt: in.Now, BaselineState: StateReady, DetectionMethod: "configured ordered sequence with whole-chain duration and explicit identity binding",
			}))
			if len(res.Anomalies) > MaxAnomalySignals {
				return res, ErrAnomalyBudget
			}
		}
	}
	if len(res.Anomalies) == 0 {
		res.Skipped = "no configured sequence matched in the retained window"
	}
	if missing > 0 {
		res.Skipped = fmt.Sprintf("%d sequence evidence assignments omitted for missing required host/identity; %s", missing, res.Skipped)
	}
	return res, nil
}

// matchSequence walks the ordered events from start and returns the consumed
// chain when every step is satisfied in order within the gap bound.
func matchSequence(ctx context.Context, events []Event, start int, steps []AnomalySequenceStep, gap, width time.Duration) ([]Event, bool) {
	if start >= len(events) || !stepMatches(steps[0], events[start]) {
		return nil, false
	}
	chain := []Event{events[start]}
	cursor := start + 1
	for step := range steps {
		if step == 0 {
			need := steps[0].MinCount
			if need < 1 {
				need = 1
			}
			// The first event is already in the chain, so consume the rest of
			// the step's MinCount. This must keep looping: the inner scan only
			// advances to the next matching event, and bailing out as soon as
			// one more was found would cap the step at two no matter what the
			// definition asked for.
			for need > 1 {
				advanced := false
				for cursor < len(events) && events[cursor].Timestamp.Sub(chain[len(chain)-1].Timestamp) <= gap && events[cursor].Timestamp.Sub(chain[0].Timestamp) <= width {
					if ctx.Err() != nil {
						return nil, false
					}
					if stepMatches(steps[0], events[cursor]) {
						chain = append(chain, events[cursor])
						cursor++
						need--
						advanced = true
						break
					}
					cursor++
				}
				if !advanced {
					return nil, false
				}
			}
			continue
		}
		need := steps[step].MinCount
		if need < 1 {
			need = 1
		}
		for need > 0 {
			found := false
			for cursor < len(events) {
				if ctx.Err() != nil {
					return nil, false
				}
				if events[cursor].Timestamp.Sub(chain[len(chain)-1].Timestamp) > gap || events[cursor].Timestamp.Sub(chain[0].Timestamp) > width {
					break
				}
				if stepMatches(steps[step], events[cursor]) {
					chain = append(chain, events[cursor])
					cursor++
					need--
					found = true
					break
				}
				cursor++
			}
			if !found {
				return nil, false
			}
		}
	}
	return chain, true
}

func indexOf(events []Event, target Event) int {
	for i := range events {
		if events[i].EventID == target.EventID {
			return i
		}
	}
	return len(events) - 1
}

func describeSteps(steps []AnomalySequenceStep) string {
	parts := make([]string, 0, len(steps))
	for _, s := range steps {
		part := []string{}
		if s.Category != "" {
			part = append(part, s.Category)
		}
		if s.Action != "" {
			part = append(part, s.Action)
		}
		if s.Outcome != "" {
			part = append(part, s.Outcome)
		}
		if s.User != "" {
			part = append(part, "user="+s.User)
		}
		if len(part) == 0 {
			part = []string{"any"}
		}
		parts = append(parts, strings.Join(part, "/"))
	}
	return strings.Join(parts, " -> ")
}

// Mean is the arithmetic mean used for statistical windows.
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	total := 0.0
	for _, x := range xs {
		total += x
	}
	return total / float64(len(xs))
}
