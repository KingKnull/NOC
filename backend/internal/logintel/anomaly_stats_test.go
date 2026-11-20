package logintel

import (
	"math"
	"testing"
	"time"
)

func TestMedianMADRobustZ(t *testing.T) {
	xs := []float64{1, 2, 3, 4, 100}
	if got := Median(xs); got != 3 {
		t.Fatalf("median=%v want 3", got)
	}
	mad := MAD(xs, 3)
	if mad != 1 {
		t.Fatalf("mad=%v want 1", mad)
	}
	z := RobustZ(100, 3, mad)
	if z < 50 {
		t.Fatalf("robust z=%v want large", z)
	}
	if RobustZ(3, 3, mad) != 0 {
		t.Fatal("z at median must be 0")
	}
	if RobustZ(5, 3, 0) != 100 {
		t.Fatal("zero MAD spike must be finite large")
	}
}

func TestLearnBaselineColdStart(t *testing.T) {
	b := LearnBaseline("k", nil, []float64{1, 2}, 10, time.Now(), 0)
	if b.State != StateLearning {
		t.Fatalf("state=%s want learning", b.State)
	}
	b = LearnBaseline("k", nil, nil, 10, time.Now(), 0)
	if b.State != StateInsufficientData {
		t.Fatalf("state=%s want insufficient_data", b.State)
	}
	samples := make([]float64, 20)
	for i := range samples {
		samples[i] = 10
	}
	b = LearnBaseline("k", nil, samples, 10, time.Now(), time.Hour)
	if b.State != StateReady || b.Median != 10 {
		t.Fatalf("baseline=%+v", b)
	}
}

func TestScoreExplainable(t *testing.T) {
	s, bd := Score(10, 0.5, 0.5, 3.5)
	if s <= 0 || s > 100 {
		t.Fatalf("score=%v", s)
	}
	if bd["deviation"]+bd["rarity"]+bd["criticality"] != s {
		t.Fatalf("breakdown mismatch %v vs %v", bd, s)
	}
	if SeverityFor(80) != SeverityCritical || SeverityFor(50) != SeverityWarning || SeverityFor(10) != SeverityInfo {
		t.Fatal("severity mapping wrong")
	}
}

func TestConfigValidate(t *testing.T) {
	good := Config{Type: TypeVolume, WindowSeconds: 300, Threshold: 3.5, MinSamples: 10}
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := Config{Type: "nope", WindowSeconds: 300, Threshold: 3.5, MinSamples: 10}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
	bad2 := Config{Type: TypeVolume, WindowSeconds: 300, Threshold: 3.5, MinSamples: 10, GroupBy: []string{"evil"}}
	if err := bad2.Validate(); err == nil {
		t.Fatal("expected group_by error")
	}
}

func TestCorrelateRequiresSharedIdentity(t *testing.T) {
	now := time.Now()
	a := Anomaly{ID: "a", Hostname: "h1", WindowStart: now, WindowEnd: now.Add(time.Minute), DetectedAt: now}
	b := Anomaly{ID: "b", Hostname: "h1", WindowStart: now, WindowEnd: now.Add(time.Minute), DetectedAt: now}
	c := Anomaly{ID: "c", Hostname: "h2", WindowStart: now, WindowEnd: now.Add(time.Minute), DetectedAt: now}
	invs := Correlate([]Anomaly{a, b, c})
	if len(invs) != 1 || len(invs[0].AnomalyIDs) != 2 {
		t.Fatalf("invs=%+v", invs)
	}
	// Different host, same time: must NOT correlate.
	if invs := Correlate([]Anomaly{a, c}); len(invs) != 0 {
		t.Fatalf("unrelated correlated: %+v", invs)
	}
}

func TestEWMAAndCUSUM(t *testing.T) {
	e := EWMAUpdate(10, 20, 0.5)
	if math.Abs(e-15) > 1e-9 {
		t.Fatalf("ewma=%v", e)
	}
	// One observation above the mean charges the positive accumulator and
	// leaves the negative one at its floor of zero.
	p, n := CUSUMUpdate(0, 0, 20, 10, 1)
	if math.Abs(p-9) > 1e-9 || n != 0 {
		t.Fatalf("cusum pos=%v neg=%v", p, n)
	}
	// One observation below the mean is the mirror image.
	p, n = CUSUMUpdate(0, 0, 0, 10, 1)
	if p != 0 || math.Abs(n+9) > 1e-9 {
		t.Fatalf("cusum pos=%v neg=%v", p, n)
	}
}

func TestExtendBaselineKeepsSeriesAndNeverInventsSamples(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	prior := LearnBaseline("volume|hostname=a", map[string]string{"hostname": "a"}, []float64{10, 10, 11, 9, 10, 10}, 5, now.Add(-time.Hour), time.Hour)
	prior.BucketSeconds = 300
	prior.LastBucketEnd = now.Add(-time.Minute)
	next := ExtendBaseline(prior, []float64{10}, now, 5, now)
	if next.State != StateReady {
		t.Fatalf("state=%s", next.State)
	}
	if len(next.Series) != 7 || next.Series[6] != 10 {
		t.Fatalf("series not extended: %v", next.Series)
	}
	if next.SampleCount != 7 || next.Version != prior.Version+1 {
		t.Fatalf("counters not advanced: %+v", next)
	}
	if !next.LastBucketEnd.Equal(now) {
		t.Fatalf("last bucket end=%v", next.LastBucketEnd)
	}
	if next.ExpiresAt.IsZero() || !next.ExpiresAt.Equal(prior.ExpiresAt) {
		t.Fatalf("expiry not preserved: %v", next.ExpiresAt)
	}
	// An expired baseline stays expired rather than silently becoming usable.
	expired := prior
	expired.ExpiresAt = now.Add(-time.Second)
	if got := ExtendBaseline(expired, []float64{10}, now, 5, now); got.State != StateExpired {
		t.Fatalf("expired baseline state=%s", got.State)
	}
	// The retained series is capped, and the newest values survive the cap.
	long := LearnBaseline("k", nil, make([]float64, MaxBaselineSeries), 2, now, 0)
	grown := ExtendBaseline(long, []float64{1, 2, 3}, now, 2, now)
	if len(grown.Series) != MaxBaselineSeries || grown.Series[len(grown.Series)-1] != 3 {
		t.Fatalf("series not capped: len=%d last=%v", len(grown.Series), grown.Series[len(grown.Series)-1])
	}
}

func TestBucketAlignmentIsAbsoluteAndMonotonic(t *testing.T) {
	size := 5 * time.Minute
	a := time.Date(2026, 6, 1, 12, 3, 0, 0, time.UTC)
	// Same clock interval, different caller window: the bucket number must match.
	// 12:03 sits in the 12:00 bucket, so the second stamp must stay inside it.
	if bucketOf(a, time.Time{}, size) != bucketOf(a.Add(-2*time.Minute), time.Time{}, size) {
		t.Fatal("bucket identity depends on the caller window")
	}
	if bucketOf(a, time.Time{}, size) == bucketOf(a.Add(size), time.Time{}, size) {
		t.Fatal("adjacent intervals share a bucket number")
	}
	if got := bucketStart(bucketOf(a, time.Time{}, size), size); !got.Equal(time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("bucket start=%v", got)
	}
	if got := bucketEnd(bucketOf(a, time.Time{}, size), size); !got.Equal(time.Date(2026, 6, 1, 12, 5, 0, 0, time.UTC)) {
		t.Fatalf("bucket end=%v", got)
	}
	// Only complete buckets are scored: an event one second into a bucket does
	// not make that bucket the last complete one.
	partial := time.Date(2026, 6, 1, 12, 5, 1, 0, time.UTC)
	if lastCompleteIndex(partial, size) != bucketOf(time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC), time.Time{}, size) {
		t.Fatal("partially elapsed bucket treated as complete")
	}
}

func TestLearningBaselineRetainsSamplesSoItCanConverge(t *testing.T) {
	now := time.Now().UTC()
	first := LearnBaseline("volume|hostname=a", nil, []float64{1, 2}, 5, now, time.Hour)
	if first.State != StateLearning {
		t.Fatalf("state=%s", first.State)
	}
	if len(first.Series) != 2 || first.SampleCount != 2 {
		t.Fatalf("learning baseline dropped its samples: %+v", first)
	}
	// Fold one more cycle in; it must become ready exactly when the minimum is met.
	second := ExtendBaseline(first, []float64{1, 2, 1}, now.Add(time.Minute), 5, now.Add(time.Minute))
	if second.State != StateReady || second.SampleCount != 5 {
		t.Fatalf("state=%s samples=%d", second.State, second.SampleCount)
	}
	// Insufficient data stays explicit when nothing was observed at all.
	empty := LearnBaseline("k", nil, nil, 5, now, 0)
	if empty.State != StateInsufficientData || empty.Series != nil {
		t.Fatalf("empty baseline=%+v", empty)
	}
}

func TestScoreWeightsAndSaturationAreDocumented(t *testing.T) {
	// Full credit on all three components is exactly 100 and never more.
	total, bd := Score(1000, 1, 1, 3.5)
	if total != 100 {
		t.Fatalf("saturated score=%v breakdown=%v", total, bd)
	}
	if bd["deviation"] != 60 || bd["rarity"] != 20 || bd["criticality"] != 20 {
		t.Fatalf("weights changed: %v", bd)
	}
	// Half of twice-threshold is half deviation credit: 15 of 60.
	half, _ := Score(3.5, 0, 0, 3.5)
	if half != 30 {
		t.Fatalf("half-threshold score=%v want 30", half)
	}
	// A negative deviation is not rewarded differently from a positive one.
	neg, _ := Score(-3.5, 0, 0, 3.5)
	if neg != half {
		t.Fatalf("signed score %v vs %v", neg, half)
	}
	// A zero threshold must not divide by zero or silently saturate.
	if zero, _ := Score(1, 0, 0, 0); zero != 30 {
		t.Fatalf("zero-threshold score=%v", zero)
	}
	// A criticality-only score can never reach critical severity.
	if max, _ := Score(0, 0, 1, 3.5); SeverityFor(max) == SeverityCritical {
		t.Fatalf("criticality alone reached critical: %v", max)
	}
}

func TestAssetCriticalityOnlyUsesDeclaredContext(t *testing.T) {
	cases := map[string]float64{
		"":          0.6,
		"unknown":   0.6,
		"medium":    0.6,
		"tier3":     0.6,
		"low":       0.3,
		"tier-4":    0.3,
		"high":      0.8,
		"TIER_2":    0.8,
		"critical":  1,
		"tier-1":    1,
	}
	for declared, want := range cases {
		e := Event{StructuredFields: map[string]any{"asset_criticality": declared}}
		if got := assetCriticality(e); got != want {
			t.Fatalf("asset_criticality=%q got %v want %v", declared, got, want)
		}
	}
	if got := assetCriticality(Event{}); got != 0.6 {
		t.Fatalf("missing fields got %v", got)
	}
	if got := criticalityFor(nil); got != 0.6 {
		t.Fatalf("empty group got %v", got)
	}
	// The first declared criticality wins over later undeclared events.
	group := []Event{
		{StructuredFields: map[string]any{"asset_criticality": "critical"}},
		{StructuredFields: map[string]any{"asset_criticality": "low"}},
	}
	if got := criticalityFor(group); got != 1 {
		t.Fatalf("group got %v", got)
	}
}

func TestEveryConfiguredWindowReconstructsTheBucketThatContainsIt(t *testing.T) {
	// A bucket number is only meaningful if bucketStart/bucketEnd rebuild the
	// interval that actually contains the timestamp. time.Truncate rounds from
	// Go's year-1 zero time rather than the Unix epoch, so this used to hold for
	// a given window only at timestamps where the two happen to agree: the sizes
	// dividing 62,135,596,800 always agreed, and 86,292 of the 86,391 accepted
	// sizes disagreed at most instants. A 5-minute window passed while 301s
	// placed events after their own bucket, which is why a single "nice" window
	// (or a timestamp on an exact boundary) hides the defect: several stamps are
	// checked, including ones that are and are not bucket boundaries.
	stamps := []time.Time{
		time.Date(2026, 11, 20, 10, 7, 23, 0, time.UTC),
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		time.Date(1969, 12, 31, 23, 59, 30, 0, time.UTC), // before the epoch
	}
	for _, size := range []time.Duration{
		10 * time.Second, 7 * time.Second, 17 * time.Second, 61 * time.Second,
		301 * time.Second, 3607 * time.Second, 86399 * time.Second,
		5 * time.Minute, 6 * time.Hour, 24 * time.Hour,
	} {
		for _, stamp := range stamps {
			index := bucketOf(stamp, time.Time{}, size)
			start, end := bucketStart(index, size), bucketEnd(index, size)
			if stamp.Before(start) || !stamp.Before(end) {
				t.Fatalf("window=%s stamp=%s falls outside its own bucket [%s,%s)",
					size, stamp.Format(time.RFC3339), start.Format(time.RFC3339), end.Format(time.RFC3339))
			}
			if end.Sub(start) != size {
				t.Fatalf("window=%s bucket spans %s", size, end.Sub(start))
			}
			// Adjacent instants must land in the same bucket unless they cross an
			// exact boundary, and the bucket must be stable across repeated calls.
			if again := bucketOf(stamp, time.Time{}, size); again != index {
				t.Fatalf("window=%s bucketOf is not deterministic", size)
			}
			if next := bucketOf(end, time.Time{}, size); next != index+1 {
				t.Fatalf("window=%s bucket end maps to %d, want %d", size, next, index+1)
			}
		}
	}
}

func TestBucketIndexIsMonotonicAcrossTheWholeAcceptedWindowRange(t *testing.T) {
	// Every integer window from 10s to 86400s is accepted by Config.Validate, so
	// the containment invariant is checked over the whole range, not a sample.
	stamp := time.Date(2026, 11, 20, 10, 7, 23, 0, time.UTC)
	for seconds := 10; seconds <= 86400; seconds++ {
		size := time.Duration(seconds) * time.Second
		index := bucketOf(stamp, time.Time{}, size)
		if start := bucketStart(index, size); stamp.Before(start) || !stamp.Before(bucketEnd(index, size)) {
			t.Fatalf("window=%ds places %s outside its own bucket starting %s", seconds, stamp.Format(time.RFC3339), start.Format(time.RFC3339))
		}
	}
}
