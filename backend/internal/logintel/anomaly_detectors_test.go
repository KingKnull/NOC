package logintel

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Synthetic fixtures only: deterministic events used to prove detector
// behaviour. They are never ingested and must not be mistaken for telemetry.

func fixtureEvents(now time.Time, host string, buckets, perBucket int, category, action, outcome string) []Event {
	out := make([]Event, 0, buckets*perBucket)
	for b := 0; b < buckets; b++ {
		for i := 0; i < perBucket; i++ {
			at := now.Add(-time.Duration(buckets-b) * time.Minute)
			out = append(out, Event{
				EventID:   AnomalyID("fix", host, at.Add(time.Duration(i)*time.Millisecond)),
				Timestamp: at, Hostname: host, SourceID: "source-" + host,
				EventCategory: category, EventAction: action, EventOutcome: outcome,
				Message: "fixture event for " + host, Severity: "info",
			})
		}
	}
	return out
}

func baseConfig(kind string) Config {
	return Config{ID: "det-" + kind, Type: kind, GroupBy: []string{"hostname"}, WindowSeconds: 60,
		Threshold: 3.5, MinSamples: 10, LearningSeconds: 3600, Severity: SeverityWarning, Enabled: true}
}

func TestVolumeDetectorSpikeAndQuiet(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	from := now.Add(-60 * time.Minute)
	steady := fixtureEvents(now, "host1", 55, 5, "system", "heartbeat", "success")
	if _, err := (volumeDetector{}).Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeVolume), Events: steady, From: from, To: now, Now: now}); err != nil {
		t.Fatal(err)
	}
	quiet, _ := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeVolume), Events: steady, From: from, To: now, Now: now})
	if quiet.State != StateReady {
		t.Fatalf("steady state=%s", quiet.State)
	}
	if len(quiet.Anomalies) != 0 {
		t.Fatalf("steady volume produced anomalies: %+v", quiet.Anomalies)
	}
	// Sudden burst in the final bucket.
	burst := append([]Event(nil), steady...)
	for i := 0; i < 400; i++ {
		burst = append(burst, Event{
			EventID:   AnomalyID("burst", "host1", now.Add(-time.Duration(i)*time.Millisecond)),
			Timestamp: now.Add(-30 * time.Second), Hostname: "host1", SourceID: "source-host1",
			EventCategory: "system", EventAction: "flood", EventOutcome: "failure", Message: "burst",
		})
	}
	res, err := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeVolume), Events: burst, From: from, To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) != 1 {
		t.Fatalf("expected one volume anomaly, got %+v", res.Anomalies)
	}
	a := res.Anomalies[0]
	if a.Severity != SeverityCritical {
		t.Fatalf("severity=%s", a.Severity)
	}
	if a.ExpectedBaseline <= 0 || a.ObservedValue <= a.ExpectedBaseline {
		t.Fatalf("baseline/observed not comparable: %+v", a)
	}
	if !strings.Contains(a.Explanation, "not a compromise probability") {
		t.Fatalf("explanation must state the score meaning: %s", a.Explanation)
	}
	if a.AnomalyScore <= 0 || a.ScoreBreakdown["deviation"] == 0 {
		t.Fatalf("score breakdown missing: %+v", a)
	}
	if a.ModelVersion != ModelVersion || a.DetectionMethod == "" {
		t.Fatalf("provenance missing: %+v", a)
	}
}

func TestVolumeDetectorColdStartNeverClaimsReady(t *testing.T) {
	now := time.Now().UTC()
	events := fixtureEvents(now, "host1", 3, 1, "system", "boot", "success")
	res, err := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeVolume), Events: events, From: now.Add(-10 * time.Minute), To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if res.State == StateReady {
		t.Fatal("cold start must not report ready")
	}
	if len(res.Anomalies) != 0 {
		t.Fatalf("cold start must not emit anomalies: %+v", res.Anomalies)
	}
	for _, b := range res.Baselines {
		if b.State == StateReady {
			t.Fatalf("baseline ready on %d samples: %+v", b.SampleCount, b)
		}
	}
}

func TestFrequencyDetectorRepeatedFailures(t *testing.T) {
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	from := now.Add(-40 * time.Minute)
	events := fixtureEvents(now, "sshd-host", 40, 0, "authentication", "ssh_login", "failure")
	for b := 0; b < 39; b++ {
		events = append(events, Event{EventID: AnomalyID("f", "a", now.Add(-time.Duration(40-b)*time.Minute)),
			Timestamp: now.Add(-time.Duration(40-b) * time.Minute), Hostname: "sshd-host", EventCategory: "authentication",
			EventAction: "ssh_login", EventOutcome: "failure", Message: "fixture"})
	}
	for i := 0; i < 60; i++ {
		events = append(events, Event{EventID: AnomalyID("f2", "b", now.Add(-time.Duration(i)*time.Second)),
			Timestamp: now.Add(-10 * time.Second), Hostname: "sshd-host", EventCategory: "authentication",
			EventAction: "ssh_login", EventOutcome: "failure", Message: "fixture"})
	}
	res, err := frequencyDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeFrequency), Events: events, From: from, To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) != 1 {
		t.Fatalf("expected one frequency anomaly, got %d (%+v)", len(res.Anomalies), res.Anomalies)
	}
	if res.Anomalies[0].ObservedValue < 2 {
		t.Fatalf("observed=%v", res.Anomalies[0].ObservedValue)
	}
}

func TestNoveltyDetectorNewTemplate(t *testing.T) {
	now := time.Now().UTC()
	from := now.Add(-30 * time.Minute)
	// Both events must fall inside the detector window: an event older than
	// WindowSeconds is counted as history and produces no recent template, so
	// placing it outside would silently reduce the expectation to one.
	known := []Event{{EventID: AnomalyID("k", "t", now.Add(-10*time.Minute)), Timestamp: now.Add(-10 * time.Second),
		Hostname: "h", Application: "app", SourceType: "linux", Message: "worker started successfully", Severity: "info"}}
	knownTemplate := TemplateID("linux", "app", Fingerprint("worker started successfully"))
	prior := []TemplateStat{{ID: knownTemplate, Template: Fingerprint("worker started successfully"), Count: 500, LastSeen: now.Add(-time.Hour), FirstSeen: now.Add(-24 * time.Hour), State: "active"}}
	novel := []Event{{EventID: AnomalyID("n", "t", now), Timestamp: now.Add(-time.Second), Hostname: "h", Application: "app",
		SourceType: "linux", Message: "kernel module bpf_probe loaded by unknown caller", Severity: "warning"}}
	res, err := noveltyDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeNovelty), Events: append(known, novel...), From: from, To: now, Now: now, Templates: prior})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) != 1 {
		t.Fatalf("expected exactly the novel template, got %+v", res.Anomalies)
	}
	if !strings.Contains(res.Anomalies[0].Template, "<*>") && !strings.Contains(res.Anomalies[0].Template, "kernel module") {
		t.Fatalf("template=%q", res.Anomalies[0].Template)
	}
	if res.Anomalies[0].TemplateID == knownTemplate {
		t.Fatal("novel template reused the known identity")
	}
	if len(res.Templates) != 2 {
		t.Fatalf("expected both templates tracked, got %d", len(res.Templates))
	}
	// Cold start: no history means learning, never an anomaly.
	cold, err := noveltyDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeNovelty), Events: novel, From: from, To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if cold.State != StateLearning || len(cold.Anomalies) != 0 {
		t.Fatalf("cold start leaked anomaly: state=%s %+v", cold.State, cold.Anomalies)
	}
}

func TestStatisticalDetectorNumericDeviation(t *testing.T) {
	now := time.Now().UTC()
	from := now.Add(-60 * time.Minute)
	mk := func(at time.Time, bytes float64, id string) Event {
		return Event{EventID: AnomalyID("s", id, at), Timestamp: at, Hostname: "web1", EventCategory: "network",
			StructuredFields: map[string]any{"bytes": bytes}, Message: "fixture"}
	}
	events := []Event{}
	for i := 0; i < 40; i++ {
		events = append(events, mk(now.Add(-time.Duration(50-i)*time.Minute), 1000, "past"+string(rune('a'+i%26))))
	}
	events = append(events, mk(now.Add(-time.Minute), 900000, "current"))
	res, err := statisticalDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeStatistical), Events: events, From: from, To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) != 1 || res.Anomalies[0].GroupValues["field"] != "bytes" {
		t.Fatalf("expected bytes deviation, got %+v", res.Anomalies)
	}
}

func TestBehavioralDetectorNewSourceIP(t *testing.T) {
	now := time.Now().UTC()
	from := now.Add(-2 * time.Hour)
	events := []Event{}
	for i := 0; i < 30; i++ {
		events = append(events, Event{EventID: AnomalyID("b", "p", now.Add(-time.Duration(i+10)*time.Minute)),
			Timestamp: now.Add(-time.Duration(i+10) * time.Minute), Hostname: "app1", UserName: "alice",
			SourceIP: "10.0.0.5", EventCategory: "authentication", EventAction: "ssh_login", EventOutcome: "success", Message: "fixture"})
	}
	events = append(events, Event{EventID: AnomalyID("b", "new", now), Timestamp: now.Add(-time.Minute), Hostname: "app1",
		UserName: "alice", SourceIP: "203.0.113.9", EventCategory: "authentication", EventAction: "ssh_login", EventOutcome: "success", Message: "fixture"})
	res, err := behavioralDetector{}.Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeBehavioral), Events: events, From: from, To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) != 1 {
		t.Fatalf("expected one behavioural anomaly, got %+v", res.Anomalies)
	}
	if !strings.Contains(res.Anomalies[0].Explanation, "203.0.113.9") {
		t.Fatalf("explanation must name the observation: %s", res.Anomalies[0].Explanation)
	}
}

func TestSequenceDetectorFailureBurstThenSuccess(t *testing.T) {
	now := time.Now().UTC()
	events := []Event{}
	at := now.Add(-20 * time.Minute)
	// The built-in "auth failure burst then success" sequence requires five
	// failures before the success (Steps[0].MinCount), not merely "a burst".
	for i := 0; i < 5; i++ {
		events = append(events, Event{EventID: AnomalyID("q", "f", at), Timestamp: at, Hostname: "bastion", UserName: "alice",
			EventCategory: "authentication", EventAction: "ssh_login", EventOutcome: "failure", Message: "fixture"})
		at = at.Add(time.Minute)
	}
	events = append(events, Event{EventID: AnomalyID("q", "s", at), Timestamp: at, Hostname: "bastion", UserName: "alice",
		EventCategory: "authentication", EventAction: "ssh_login", EventOutcome: "success", Message: "fixture"})
	cfg := baseConfig(TypeSequence)
	res, err := sequenceDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: events, From: now.Add(-time.Hour), To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) == 0 {
		t.Fatal("expected the documented authentication sequence to match")
	}
	sequence := res.Anomalies[0]
	if len(sequence.EventIDs) < 2 {
		t.Fatalf("supporting events missing: %+v", sequence.EventIDs)
	}
	// A lone success with no failures must not match.
	quiet, err := sequenceDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: events[len(events)-1:], From: now.Add(-time.Hour), To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(quiet.Anomalies) != 0 {
		t.Fatalf("single success matched a sequence: %+v", quiet.Anomalies)
	}
}

// A first step needing more than two observations is the case that regressed:
// matchSequence consumed one repeat and then gave up, so any MinCount above two
// was unsatisfiable and the documented "five failures then a success" sequence
// could never fire. This pins the exact count boundary.
func TestSequenceFirstStepConsumesItsWholeMinimum(t *testing.T) {
	now := time.Now().UTC()
	build := func(failures int) []Event {
		events := make([]Event, 0, failures+1)
		at := now.Add(-20 * time.Minute)
		for i := 0; i < failures; i++ {
			events = append(events, Event{EventID: AnomalyID("q", "f", at), Timestamp: at, Hostname: "bastion", UserName: "alice",
				EventCategory: "authentication", EventAction: "ssh_login", EventOutcome: "failure", Message: "fixture"})
			at = at.Add(time.Minute)
		}
		return append(events, Event{EventID: AnomalyID("q", "s", at), Timestamp: at, Hostname: "bastion", UserName: "alice",
			EventCategory: "authentication", EventAction: "ssh_login", EventOutcome: "success", Message: "fixture"})
	}
	cfg := baseConfig(TypeSequence)
	for _, failures := range []int{5, 6, 9} {
		res, err := sequenceDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: build(failures), From: now.Add(-time.Hour), To: now, Now: now})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Anomalies) != 1 {
			t.Fatalf("%d failures: expected the sequence to match, got %+v", failures, res.Anomalies)
		}
		// Every failure consumed into the chain must be shipped as evidence.
		if got := len(res.Anomalies[0].EventIDs); got < 6 {
			t.Fatalf("%d failures: chain lost supporting events: %d ids", failures, got)
		}
	}
	// One short of the documented minimum must not match.
	res, err := sequenceDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: build(4), From: now.Add(-time.Hour), To: now, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Anomalies) != 0 {
		t.Fatalf("four failures matched a five-failure sequence: %+v", res.Anomalies)
	}
}

func TestDetectorsRespectCancellationAndBudget(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	now := time.Now().UTC()
	events := fixtureEvents(now, "h", 5, 2, "system", "x", "success")
	if _, err := (volumeDetector{}).Detect(ctx, AnomalyInput{Config: baseConfig(TypeVolume), Events: events, From: now.Add(-10 * time.Minute), To: now, Now: now}); err == nil {
		t.Fatal("cancelled context must abort detection")
	}
	big := make([]Event, MaxAnomalyEvents+1)
	if _, err := (volumeDetector{}).Detect(context.Background(), AnomalyInput{Config: baseConfig(TypeVolume), Events: big, From: now.Add(-time.Hour), To: now, Now: now}); err != ErrAnomalyBudget {
		t.Fatalf("expected budget error, got %v", err)
	}
}

func TestAnomalyIDIsStableAndUUIDShaped(t *testing.T) {
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	id := AnomalyID("volume|hostname=a", "hostname=a", at)
	if id != AnomalyID("volume|hostname=a", "hostname=a", at) {
		t.Fatal("identity must be deterministic")
	}
	if id == AnomalyID("volume|hostname=a", "hostname=a", at.Add(time.Minute)) {
		t.Fatal("different windows must not collide")
	}
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		t.Fatalf("not uuid shaped: %s", id)
	}
}

func TestConfigRejectsUnsafeSequences(t *testing.T) {
	cfg := baseConfig(TypeSequence)
	cfg.Sequences = []AnomalySequenceSpec{{Name: "", Steps: []AnomalySequenceStep{{Category: "authentication"}}, MinOccurs: 1}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("unnamed sequence accepted")
	}
	cfg.Sequences = []AnomalySequenceSpec{{Name: "empty", MinOccurs: 1}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("empty step list accepted")
	}
	cfg.Sequences = DefaultAnomalySequences()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestVolumeDetectorIsIncrementalAcrossCycles(t *testing.T) {
	base := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	size := time.Minute
	cfg := baseConfig(TypeVolume)
	cfg.WindowSeconds = 60
	cfg.MinSamples = 4
	var events []Event
	for i := 0; i < 8; i++ {
		at := base.Add(time.Duration(i) * size)
		for j := 0; j < 5; j++ {
			events = append(events, Event{EventID: AnomalyID("inc", at.Format(time.RFC3339), at.Add(time.Duration(j)*time.Second)),
				Timestamp: at.Add(time.Duration(j) * time.Second), Hostname: "h", EventCategory: "system", Message: "fixture"})
		}
	}
	first, err := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: events[:30], From: base, To: base.Add(6 * size), Now: base.Add(6 * size)})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Baselines) != 1 {
		t.Fatalf("expected one baseline, got %d", len(first.Baselines))
	}
	firstBaseline := first.Baselines[0]
	if firstBaseline.State != StateReady {
		t.Fatalf("state=%s samples=%d", firstBaseline.State, firstBaseline.SampleCount)
	}
	// A later cycle that only supplies newer buckets must keep the earlier
	// series instead of relearning from scratch.
	second, err := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: events[len(events)-20:],
		From: base.Add(6 * size), To: base.Add(10 * size), Now: base.Add(10 * size), Baselines: first.Baselines})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Baselines) != 1 {
		t.Fatalf("expected one baseline, got %d", len(second.Baselines))
	}
	if len(second.Baselines[0].Series) <= len(firstBaseline.Series) {
		t.Fatalf("series did not grow: %d -> %d", len(firstBaseline.Series), len(second.Baselines[0].Series))
	}
	// Replaying the same evidence must not extend the series again (idempotent).
	third, err := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: events[len(events)-20:],
		From: base.Add(6 * size), To: base.Add(10 * size), Now: base.Add(10 * size), Baselines: second.Baselines})
	if err != nil {
		t.Fatal(err)
	}
	if len(third.Baselines[0].Series) != len(second.Baselines[0].Series) {
		t.Fatalf("replayed evidence extended the baseline: %d -> %d", len(second.Baselines[0].Series), len(third.Baselines[0].Series))
	}
	// A superseded (operator-reset) baseline is never reused.
	reset := first.Baselines
	reset[0].Superseded = true
	fresh, err := volumeDetector{}.Detect(context.Background(), AnomalyInput{Config: cfg, Events: events[len(events)-20:],
		From: base.Add(6 * size), To: base.Add(10 * size), Now: base.Add(10 * size), Baselines: reset})
	if err != nil {
		t.Fatal(err)
	}
	if len(fresh.Baselines[0].Series) >= len(second.Baselines[0].Series) {
		t.Fatalf("reset baseline reused prior series: %d", len(fresh.Baselines[0].Series))
	}
}
