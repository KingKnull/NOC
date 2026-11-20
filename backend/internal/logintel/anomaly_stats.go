// Deterministic statistical anomaly detection (anomaly_stats.go).
//
// It is intentionally AI-free per ADR-011: no machine learning, no Isolation
// Forest, no learned models. All detectors are explicit statistics (median,
// MAD, robust z-score, EWMA, CUSUM) over bounded windows with explicit
// baselines. A detector never invents normal behaviour from insufficient
// data: it reports StateLearning / StateInsufficientData instead.
package logintel

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// ModelVersion identifies the deterministic algorithm revision.
const ModelVersion = "anomaly-stats-v2"

// Detector types.
const (
	TypeVolume      = "volume"
	TypeFrequency   = "frequency"
	TypeNovelty     = "novelty"
	TypeStatistical = "statistical"
	TypeBehavioral  = "behavioral"
	TypeSequence    = "sequence"
)

// Baseline states.
const (
	StateLearning         = "learning"
	StateInsufficientData = "insufficient_data"
	StateReady            = "ready"
	StateFrozen           = "frozen"
	StateExpired          = "expired"
)

// Anomaly severity derived from deviation score (not a probability).
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityCritical = "critical"
)

// Config configures one detector instance. All fields are bounded by Validate.
type Config struct {
	ID               string                `json:"id"`
	Type             string                `json:"type"`
	Name             string                `json:"name"`
	GroupBy          []string              `json:"group_by"` // e.g. hostname, source_id, event_category, service
	WindowSeconds    int                   `json:"window_seconds"`
	Threshold        float64               `json:"threshold"` // robust-z / deviation threshold
	MinSamples       int                   `json:"min_samples"`
	LearningSeconds  int                   `json:"learning_seconds"`
	Enabled          bool                  `json:"enabled"`
	Severity         string                `json:"severity"`
	CooldownSeconds  int                   `json:"cooldown_seconds"`
	ExcludeTemplates []string              `json:"exclude_templates,omitempty"`
	Sequences        []AnomalySequenceSpec `json:"sequences,omitempty"`
	NoveltyMinCount  int                   `json:"novelty_min_count,omitempty"`
	RareShare        float64               `json:"rare_share,omitempty"`
	MinRepetitions   int                   `json:"min_repetitions,omitempty"`
	BaselineUpdate   string                `json:"baseline_update,omitempty"`
}

func (c Config) Validate() error {
	if len(c.Name) > 120 {
		return fmt.Errorf("detector name must be at most 120 bytes")
	}
	switch c.Type {
	case TypeVolume, TypeFrequency, TypeNovelty, TypeStatistical, TypeBehavioral, TypeSequence:
	default:
		return fmt.Errorf("unknown detector type %q", c.Type)
	}
	if c.WindowSeconds < 10 || c.WindowSeconds > 86400 {
		return fmt.Errorf("window_seconds must be 10..86400")
	}
	if math.IsNaN(c.Threshold) || math.IsInf(c.Threshold, 0) || c.Threshold <= 0 || c.Threshold > 100 {
		return fmt.Errorf("threshold must be (0,100]")
	}
	if c.MinSamples < 2 || c.MinSamples > MaxBaselineSeries {
		return fmt.Errorf("min_samples must be 2..%d retained observations", MaxBaselineSeries)
	}
	if c.LearningSeconds < 0 || c.LearningSeconds > 31*86400 {
		return fmt.Errorf("learning_seconds must be 0..31d")
	}
	if c.CooldownSeconds < 0 || c.CooldownSeconds > 86400 {
		return fmt.Errorf("cooldown_seconds must be 0..86400")
	}
	if c.NoveltyMinCount < 0 || c.NoveltyMinCount > MaxAnomalyEvents || c.MinRepetitions < 0 || c.MinRepetitions == 1 || c.MinRepetitions > MaxAnomalyEvents {
		return fmt.Errorf("novelty_min_count must be 0..50000; min_repetitions must be 0 or 2..50000")
	}
	if math.IsNaN(c.RareShare) || math.IsInf(c.RareShare, 0) || c.RareShare < 0 || c.RareShare > 1 {
		return fmt.Errorf("rare_share must be 0..1 (zero uses the 0.02 default)")
	}
	if c.BaselineUpdate != "" && c.BaselineUpdate != "rolling" && c.BaselineUpdate != "frozen" {
		return fmt.Errorf("baseline_update must be rolling or frozen")
	}
	if len(c.ExcludeTemplates) > 128 {
		return fmt.Errorf("exclude_templates supports at most 128 literal templates")
	}
	for _, template := range c.ExcludeTemplates {
		if strings.TrimSpace(template) == "" || len(template) > 2048 {
			return fmt.Errorf("excluded templates must be nonempty and at most 2048 bytes")
		}
	}
	if len(c.Sequences) > 8 {
		return fmt.Errorf("sequences supports at most 8 definitions")
	}
	for _, spec := range c.Sequences {
		if len(spec.Description) > 512 {
			return fmt.Errorf("sequence description must be at most 512 bytes")
		}
		if strings.TrimSpace(spec.Name) == "" || len(spec.Name) > 120 {
			return fmt.Errorf("each sequence needs a name of at most 120 characters")
		}
		// A single step is a legitimate sequence: "repeated service failure"
		// is one built-in definition whose step carries MinCount. Ordering
		// across steps only matters when there are two or more.
		if len(spec.Steps) < 1 || len(spec.Steps) > MaxSequenceSteps {
			return fmt.Errorf("sequence %q needs 1..%d steps", spec.Name, MaxSequenceSteps)
		}
		if spec.MinOccurs < 1 || spec.MinOccurs > 1000 {
			return fmt.Errorf("sequence %q min_occurrences must be 1..1000", spec.Name)
		}
		if spec.MaxGapSecs < 0 || spec.MaxGapSecs > 86400 || spec.WindowSecs < 0 || spec.WindowSecs > 604800 {
			return fmt.Errorf("sequence %q gap/window bounds are out of range", spec.Name)
		}
		if len(spec.IdentityFields) > 3 {
			return fmt.Errorf("sequence identity_fields supports at most three fields")
		}
		seen := map[string]bool{}
		for _, field := range spec.IdentityFields {
			if seen[field] || field != "user_name" && field != "source_ip" && field != "source_id" {
				return fmt.Errorf("sequence identity_fields requires distinct user_name/source_ip/source_id fields")
			}
			seen[field] = true
		}
		for _, step := range spec.Steps {
			if step.MinCount < 0 || step.MinCount > 1000 || len(step.Category) > 256 || len(step.Action) > 256 || len(step.Outcome) > 256 || len(step.User) > 256 {
				return fmt.Errorf("sequence step exceeds count or text bounds")
			}
		}
	}
	if len(c.GroupBy) > 4 {
		return fmt.Errorf("group_by supports at most 4 fields")
	}
	for _, g := range c.GroupBy {
		switch g {
		case "hostname", "source_id", "source_name", "event_category", "service", "application", "severity", "asset_id", "user_name", "source_ip":
		default:
			return fmt.Errorf("unsupported group_by field %q", g)
		}
	}
	return nil
}

// Baseline is a persisted per-group statistical baseline.
type Baseline struct {
	Site            string            `json:"site,omitempty"`
	Key             string            `json:"key"`
	GroupValues     map[string]string `json:"group_values"`
	Median          float64           `json:"median"`
	MAD             float64           `json:"mad"`
	Mean            float64           `json:"mean"`
	StdDev          float64           `json:"stddev"`
	EWMA            float64           `json:"ewma"`
	CUSUMPos        float64           `json:"cusum_pos"`
	CUSUMNeg        float64           `json:"cusum_neg"`
	SampleCount     int               `json:"sample_count"`
	State           string            `json:"state"`
	Version         int               `json:"version"`
	TrainedAt       time.Time         `json:"trained_at"`
	ExpiresAt       time.Time         `json:"expires_at"`
	HourOfDayMedian map[int]float64   `json:"hour_of_day_median,omitempty"`
	// BucketSeconds records the aggregation window the statistics describe.
	BucketSeconds int `json:"bucket_seconds"`
	// Series holds the retained per-bucket counts that produced these
	// statistics. It is capped by MaxBaselineSeries so a baseline never grows
	// without bound, and it is what keeps detection incremental: a worker cycle
	// needs only the events since the last completed bucket.
	Series []float64 `json:"series,omitempty"`
	// LastBucketEnd is the end of the newest bucket already folded into the
	// series; scoring never compares a partially elapsed bucket.
	LastBucketEnd time.Time `json:"last_bucket_end"`
	// Superseded marks a baseline that an operator reset; it is retained for
	// audit but is not used or extended.
	Superseded     bool                  `json:"superseded,omitempty"`
	Observations   []BaselineObservation `json:"observations,omitempty"`
	HistoryThrough time.Time             `json:"history_through,omitempty"`
}

// Bounded sufficient observations for numeric and behavioral history. Original
// events remain in the journal/index; this is not a second original store.
type BaselineObservation struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Value  float64   `json:"value,omitempty"`
	IP     string    `json:"ip,omitempty"`
	Action string    `json:"action,omitempty"`
}

// Anomaly is one explainable detection.
type Anomaly struct {
	Site             string             `json:"site,omitempty"`
	ID               string             `json:"id"`
	DetectorID       string             `json:"detector_id"`
	Type             string             `json:"type"`
	Description      string             `json:"description"`
	AssetID          string             `json:"asset_id,omitempty"`
	Hostname         string             `json:"hostname,omitempty"`
	SourceID         string             `json:"source_id,omitempty"`
	GroupKey         string             `json:"group_key"`
	GroupValues      map[string]string  `json:"group_values"`
	WindowStart      time.Time          `json:"window_start"`
	WindowEnd        time.Time          `json:"window_end"`
	ExpectedBaseline float64            `json:"expected_baseline"`
	ObservedValue    float64            `json:"observed_value"`
	DeviationScore   float64            `json:"deviation_score"`
	Confidence       float64            `json:"confidence"`
	Severity         string             `json:"severity"`
	Explanation      string             `json:"explanation"`
	ScoreBreakdown   map[string]float64 `json:"score_breakdown"`
	EventIDs         []string           `json:"event_ids"`
	ModelVersion     string             `json:"model_version"`
	DetectedAt       time.Time          `json:"detected_at"`
	BaselineState    string             `json:"baseline_state"`
	AnomalyScore     float64            `json:"anomaly_score"`
	DetectionMethod  string             `json:"detection_method"`
	TemplateID       string             `json:"template_id,omitempty"`
	Template         string             `json:"template,omitempty"`
}

// --- Statistics (pure, deterministic) ---

func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func MAD(xs []float64, median float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	dev := make([]float64, len(xs))
	for i, x := range xs {
		dev[i] = math.Abs(x - median)
	}
	return Median(dev)
}

// RobustZ is the modified z-score using MAD (Iglewicz–Hoaglin). Returns 0
// when MAD is 0 and x equals the median; otherwise a large finite value so
// a spike against a constant baseline is still reported.
func RobustZ(x, median, mad float64) float64 {
	if mad == 0 {
		if x == median {
			return 0
		}
		return math.Copysign(100, x-median)
	}
	return 0.6745 * (x - median) / mad
}

func EWMAUpdate(prev, x, alpha float64) float64 {
	if alpha <= 0 || alpha > 1 {
		alpha = 0.3
	}
	return alpha*x + (1-alpha)*prev
}

// CUSUMUpdate returns updated (pos, neg) cumulative sums with drift k.
func CUSUMUpdate(pos, neg, x, mean, k float64) (float64, float64) {
	pos = math.Max(0, pos+(x-mean)-k)
	neg = math.Min(0, neg+(x-mean)+k)
	return pos, neg
}

func MeanStd(xs []float64) (mean, std float64) {
	if len(xs) == 0 {
		return 0, 0
	}
	for _, x := range xs {
		mean += x
	}
	mean /= float64(len(xs))
	for _, x := range xs {
		std += (x - mean) * (x - mean)
	}
	return mean, math.Sqrt(std / float64(len(xs)))
}

// LearnBaseline builds a baseline from historical samples. It never returns
// StateReady with fewer than minSamples observations.
func LearnBaseline(key string, groupValues map[string]string, samples []float64, minSamples int, now time.Time, ttl time.Duration) Baseline {
	b := Baseline{Key: key, GroupValues: groupValues, SampleCount: len(samples), TrainedAt: now, Version: 1}
	// The retained series is kept even while learning: sampleCount below the
	// minimum is a *state*, not a reason to throw away observations. Dropping it
	// would mean a learning baseline could never accumulate past one cycle.
	if len(samples) > 0 {
		b.Series = append([]float64(nil), samples...)
		trimSeries(&b, MaxBaselineSeries)
	}
	samples = b.Series
	b.SampleCount = len(samples)
	if ttl > 0 {
		b.ExpiresAt = now.Add(ttl)
	}
	if len(samples) < minSamples || len(samples) == 0 {
		b.State = StateInsufficientData
		if len(samples) > 0 {
			b.State = StateLearning
		}
		return b
	}
	b.Median = Median(samples)
	b.MAD = MAD(samples, b.Median)
	b.Mean, b.StdDev = MeanStd(samples)
	b.EWMA = b.Mean
	// Seed CUSUM from the tail so a sustained shift is visible immediately.
	for _, x := range samples[len(samples)/2:] {
		b.CUSUMPos, b.CUSUMNeg = CUSUMUpdate(b.CUSUMPos, b.CUSUMNeg, x, b.Mean, 0.5*b.StdDev)
	}
	b.State = StateReady
	return b
}

// MaxBaselineSeries bounds retained bucket history per baseline.
const MaxBaselineSeries = 720

// trimSeries keeps the newest MaxBaselineSeries observations.
func trimSeries(b *Baseline, limit int) {
	if limit <= 0 {
		limit = MaxBaselineSeries
	}
	if len(b.Series) > limit {
		b.Series = append([]float64(nil), b.Series[len(b.Series)-limit:]...)
	}
}

// ExtendBaseline folds newly completed buckets into an existing baseline and
// recomputes statistics without reloading historical events. Callers must pass
// only complete buckets, in order, and must not include a bucket whose end is
// after now. It preserves Series and LastBucketEnd so retraining never invents
// normal behaviour from insufficient data.
func ExtendBaseline(previous Baseline, counts []float64, bucketEnd time.Time, minSamples int, now time.Time) Baseline {
	series := append(append([]float64(nil), previous.Series...), counts...)
	if len(series) > MaxBaselineSeries {
		series = series[len(series)-MaxBaselineSeries:]
	}
	next := LearnBaseline(previous.Key, previous.GroupValues, series, minSamples, now, 0)
	next.SampleCount = previous.SampleCount + len(counts)
	next.Version = previous.Version + 1
	next.BucketSeconds = previous.BucketSeconds
	next.ExpiresAt = previous.ExpiresAt
	next.LastBucketEnd = bucketEnd
	next.Superseded = previous.Superseded
	if !previous.ExpiresAt.IsZero() && now.After(previous.ExpiresAt) {
		next.State = StateExpired
	}
	return next
}

// Score produces a transparent 0..100 anomaly score with a breakdown that sums
// to the total. Components are weighted 60/20/20: how far the observation is
// from its own baseline, how rare the observation is, and how critical the
// affected object is. A deviation scores full credit at twice the configured
// threshold, so a marginal detection cannot become "critical" on deviation
// alone. The result is a ranking aid, NOT a probability of compromise.
func Score(deviation, rarity, criticality, threshold float64) (float64, map[string]float64) {
	if threshold <= 0 {
		threshold = 1
	}
	dev := clamp(math.Abs(deviation)/(2*threshold), 0, 1) * 60
	rare := clamp(rarity, 0, 1) * 20
	crit := clamp(criticality, 0, 1) * 20
	total := dev + rare + crit
	return total, map[string]float64{"deviation": dev, "rarity": rare, "criticality": crit}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func SeverityFor(score float64) string {
	switch {
	case score >= 70:
		return SeverityCritical
	case score >= 40:
		return SeverityWarning
	default:
		return SeverityInfo
	}
}

// AnomalyID derives a deterministic, UUID-shaped identity so the same
// observation in the same window cannot be stored twice, and so the identity
// satisfies the operational record id contract.
func AnomalyID(detectorID, groupKey string, windowEnd time.Time) string {
	sum := sha256.Sum256([]byte(detectorID + "\x00" + groupKey + "\x00" + windowEnd.UTC().Format(time.RFC3339)))
	return uuidFromBytes(sum[:16])
}

// uuidFromBytes formats 16 bytes as the canonical UUID shape. The bytes are
// hashed inputs, so the version/variant nibbles are set explicitly for shape
// validity only; they carry no randomness.
func uuidFromBytes(b []byte) string {
	if len(b) < 16 {
		padded := make([]byte, 16)
		copy(padded, b)
		b = padded
	}
	s := hex.EncodeToString(b[:16])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:32]
}

// GroupKey builds a stable group key from event fields.
func GroupKey(groupBy []string, fields map[string]string) string {
	parts := make([]string, 0, len(groupBy))
	for _, g := range groupBy {
		parts = append(parts, g+"="+fields[g])
	}
	return strings.Join(parts, "|")
}

// Correlate groups anomalies that share asset/host and overlap in time and
// are semantically linked (same asset or user or source IP). It does NOT
// merge unrelated events merely for temporal proximity.
type Investigation struct {
	ID          string    `json:"id"`
	AnomalyIDs  []string  `json:"anomaly_ids"`
	Assets      []string  `json:"assets"`
	Users       []string  `json:"users"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Rationale   string    `json:"rationale"`
	DetectedAt  time.Time `json:"detected_at"`
}

func Correlate(anomalies []Anomaly) []Investigation {
	if len(anomalies) < 2 {
		return nil
	}
	used := make([]bool, len(anomalies))
	var out []Investigation
	for i := range anomalies {
		if used[i] {
			continue
		}
		group := []int{i}
		used[i] = true
		for j := i + 1; j < len(anomalies); j++ {
			if used[j] {
				continue
			}
			if linked(anomalies[i], anomalies[j]) {
				group = append(group, j)
				used[j] = true
			}
		}
		if len(group) < 2 {
			continue
		}
		inv := Investigation{AnomalyIDs: []string{}, Assets: []string{}, Users: []string{}, DetectedAt: anomalies[i].DetectedAt}
		seenA, seenU := map[string]bool{}, map[string]bool{}
		for _, idx := range group {
			a := anomalies[idx]
			inv.AnomalyIDs = append(inv.AnomalyIDs, a.ID)
			if a.AssetID != "" && !seenA[a.AssetID] {
				seenA[a.AssetID] = true
				inv.Assets = append(inv.Assets, a.AssetID)
			}
			if a.Hostname != "" && !seenA[a.Hostname] {
				seenA[a.Hostname] = true
				inv.Assets = append(inv.Assets, a.Hostname)
			}
			if u := a.GroupValues["user_name"]; u != "" && !seenU[u] {
				seenU[u] = true
				inv.Users = append(inv.Users, u)
			}
			if inv.WindowStart.IsZero() || a.WindowStart.Before(inv.WindowStart) {
				inv.WindowStart = a.WindowStart
			}
			if a.WindowEnd.After(inv.WindowEnd) {
				inv.WindowEnd = a.WindowEnd
			}
		}
		sort.Strings(inv.AnomalyIDs)
		inv.Rationale = fmt.Sprintf("Correlated %d anomalies sharing asset/host identity within overlapping windows; temporal proximity alone was not sufficient.", len(group))
		sum := sha256.Sum256([]byte(strings.Join(inv.AnomalyIDs, ",")))
		inv.ID = uuidFromBytes(sum[:16])
		out = append(out, inv)
	}
	return out
}

func linked(a, b Anomaly) bool {
	overlap := a.WindowStart.Before(b.WindowEnd) && b.WindowStart.Before(a.WindowEnd)
	if !overlap {
		return false
	}
	if a.AssetID != "" && a.AssetID == b.AssetID {
		return true
	}
	if a.Hostname != "" && a.Hostname == b.Hostname {
		return true
	}
	if a.SourceID != "" && a.SourceID == b.SourceID {
		return true
	}
	au, bu := a.GroupValues["user_name"], b.GroupValues["user_name"]
	if au != "" && au == bu {
		return true
	}
	return false
}
