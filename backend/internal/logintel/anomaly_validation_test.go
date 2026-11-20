package logintel

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func validationExample(t *testing.T) AnomalyValidationCohort {
	t.Helper()
	raw, err := os.ReadFile("../../../docs/log-intelligence/anomaly-cohort.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var cohort AnomalyValidationCohort
	if err := json.Unmarshal(raw, &cohort); err != nil {
		t.Fatal(err)
	}
	return cohort
}
func TestAnomalyValidationMeasuresFrozenHeldOutWindows(t *testing.T) {
	report, err := ValidateAnomalyCohort(context.Background(), validationExample(t))
	if err != nil {
		t.Fatal(err)
	}
	if report.TruePositive != 1 || report.TrueNegative != 1 || report.FalsePositive != 0 || report.FalseNegative != 0 || report.Unclassified != 0 {
		t.Fatalf("unexpected synthetic confusion matrix: %+v", report)
	}
	if report.FalsePositiveRate == nil || *report.FalsePositiveRate != 0 || report.MissRate == nil || *report.MissRate != 0 {
		t.Fatal("incorrect rates")
	}
	if len(report.CohortSHA256) != 64 || len(report.ConfigSHA256) != 64 || !strings.Contains(report.Limitations, "operator-declared") {
		t.Fatal("missing provenance and limitations")
	}
}
func TestAnomalyValidationNeverCountsAbstentionAsNormal(t *testing.T) {
	cohort := validationExample(t)
	cohort.Cases[0].Window.Events = nil
	report, err := ValidateAnomalyCohort(context.Background(), cohort)
	if err != nil {
		t.Fatal(err)
	}
	if report.Unclassified != 1 || report.TrueNegative != 0 || report.FalsePositiveRate != nil {
		t.Fatal("missing evidence became a normal classification or an invented zero rate")
	}
}

func TestAnomalyValidationPublicBenchmarkAndCompleteTemplateHistory(t *testing.T) {
	cohort := validationExample(t)
	cohort.DatasetSource = "public_benchmark"
	cohort.Config.Type = TypeNovelty
	cohort.Training.Events[0].Message = "early retained template"
	for i := 1; i < len(cohort.Training.Events); i++ {
		cohort.Training.Events[i].Message = "later training template"
	}
	cohort.Cases[0].Window.Events[0].Message = "early retained template"
	for i := range cohort.Cases[1].Window.Events {
		cohort.Cases[1].Window.Events[i].Message = "previously unseen held out template"
	}
	report, err := ValidateAnomalyCohort(context.Background(), cohort)
	if err != nil {
		t.Fatal(err)
	}
	if report.DatasetSource != "public_benchmark" || !strings.Contains(report.Limitations, "publisher-declared") || report.TrueNegative != 1 || report.TruePositive != 1 || report.Unclassified != 0 {
		t.Fatalf("benchmark provenance or early template history lost: %+v", report)
	}
	// Repeated evaluation cannot learn from held-out templates.
	again, err := ValidateAnomalyCohort(context.Background(), cohort)
	if err != nil || again.TruePositive != 1 || again.CohortSHA256 != report.CohortSHA256 {
		t.Fatalf("held-out labels changed frozen training: %+v %v", again, err)
	}
}
func TestAnomalyValidationRejectsLabelAndTrainingLeakage(t *testing.T) {
	mutations := map[string]func(*AnomalyValidationCohort){
		"future_received_training": func(c *AnomalyValidationCohort) {
			c.Training.Events[0].ReceivedTimestamp = c.Training.To.Add(time.Minute)
		},
		"training_overlap":   func(c *AnomalyValidationCohort) { c.Cases[0].Window.From = c.Training.To.Add(-time.Minute) },
		"duplicate_evidence": func(c *AnomalyValidationCohort) { c.Cases[0].Window.Events[0].EventID = c.Training.Events[0].EventID },
		"foreign_workspace": func(c *AnomalyValidationCohort) {
			c.Cases[0].Window.Events[0].WorkspaceID = "10000000-0000-4000-8000-000000000098"
		},
		"foreign_site":           func(c *AnomalyValidationCohort) { c.Cases[0].Window.Events[0].Site = "elsewhere" },
		"missing_label":          func(c *AnomalyValidationCohort) { c.Cases[0].Label = "" },
		"unreviewed_operational": func(c *AnomalyValidationCohort) { c.DatasetSource = "reviewed_operational" },
		"partial_window":         func(c *AnomalyValidationCohort) { c.Cases[0].Window.To = c.Cases[0].Window.To.Add(time.Second) },
		"ML_detector":            func(c *AnomalyValidationCohort) { c.Config.Type = "machine-learning" },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			cohort := validationExample(t)
			mutate(&cohort)
			if _, err := ValidateAnomalyCohort(context.Background(), cohort); err == nil {
				t.Fatal("ambiguous cohort accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ValidateAnomalyCohort(ctx, validationExample(t)); err == nil {
		t.Fatal("canceled validation returned a report")
	}
}
