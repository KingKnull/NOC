package logintel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

// Cohorts are supplied by an operator, never inferred from anomaly scores.
// Evaluation is read-only and cannot enable detectors or publish alerts.
type AnomalyValidationWindow struct {
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Events []Event   `json:"events"`
}
type AnomalyValidationCase struct {
	ID     string                  `json:"id"`
	Label  string                  `json:"label"`
	Window AnomalyValidationWindow `json:"window"`
}
type AnomalyValidationCohort struct {
	Format        string                  `json:"format"`
	DatasetSource string                  `json:"dataset_source"`
	ReviewedBy    string                  `json:"reviewed_by,omitempty"`
	WorkspaceID   string                  `json:"workspace_id"`
	Site          string                  `json:"site,omitempty"`
	Config        Config                  `json:"config"`
	Training      AnomalyValidationWindow `json:"training"`
	Cases         []AnomalyValidationCase `json:"cases"`
}
type AnomalyValidationResult struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	Prediction     string `json:"prediction"`
	State          string `json:"state"`
	Anomalies      int    `json:"anomalies"`
	EvidenceSHA256 string `json:"evidence_sha256"`
}
type AnomalyValidationReport struct {
	Format            string                    `json:"format"`
	DatasetSource     string                    `json:"dataset_source"`
	ReviewedBy        string                    `json:"reviewed_by,omitempty"`
	CohortSHA256      string                    `json:"cohort_sha256"`
	ConfigSHA256      string                    `json:"config_sha256"`
	ModelVersion      string                    `json:"model_version"`
	TruePositive      int                       `json:"true_positive"`
	TrueNegative      int                       `json:"true_negative"`
	FalsePositive     int                       `json:"false_positive"`
	FalseNegative     int                       `json:"false_negative"`
	Unclassified      int                       `json:"unclassified"`
	FalsePositiveRate *float64                  `json:"false_positive_rate"`
	MissRate          *float64                  `json:"miss_rate"`
	Results           []AnomalyValidationResult `json:"results"`
	Limitations       string                    `json:"limitations"`
}

func anomalyJSONDigest(value any) string {
	raw, _ := json.Marshal(value)
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// ValidateAnomalyCohort freezes training statistics and evaluates disjoint
// labeled windows independently. A detector that cannot classify abstains;
// absent denominators produce null rates, never an invented zero miss rate.
func ValidateAnomalyCohort(ctx context.Context, cohort AnomalyValidationCohort) (AnomalyValidationReport, error) {
	report := AnomalyValidationReport{Format: "noc/log-anomaly-validation-report/v1", DatasetSource: cohort.DatasetSource, ReviewedBy: cohort.ReviewedBy, ModelVersion: ModelVersion, Results: []AnomalyValidationResult{}, Limitations: "Labels and training normality are operator-declared, not independently verified. Rates apply only to these frozen held-out windows. Unclassified windows are excluded from rate denominators and must be reviewed separately. This is not production qualification, a compromise probability, or a throughput benchmark."}
	if cohort.Format != "noc/log-anomaly-cohort/v1" {
		return report, fmt.Errorf("unsupported cohort format")
	}
	if cohort.DatasetSource != "synthetic" && cohort.DatasetSource != "reviewed_operational" && cohort.DatasetSource != "public_benchmark" {
		return report, fmt.Errorf("dataset_source must be synthetic, reviewed_operational or public_benchmark")
	}
	if len(cohort.ReviewedBy) > 256 || cohort.DatasetSource == "reviewed_operational" && cohort.ReviewedBy == "" {
		return report, fmt.Errorf("reviewed operational labels require a bounded reviewer identity")
	}
	if cohort.DatasetSource == "public_benchmark" {
		report.Limitations = "Public benchmark labels are publisher-declared, not locally reviewed operational truth. Training normality is not guaranteed. Rates apply only to these frozen held-out windows. Unclassified windows are excluded from rate denominators and must be reviewed separately. This is not production qualification, a compromise probability, or a throughput benchmark."
	}
	if !logUUID.MatchString(cohort.WorkspaceID) || len(cohort.Site) > 256 {
		return report, fmt.Errorf("a bounded workspace/site scope is required")
	}
	if err := cohort.Config.Validate(); err != nil {
		return report, err
	}
	if len(cohort.Cases) < 1 || len(cohort.Cases) > 128 {
		return report, fmt.Errorf("cohort requires 1..128 labeled windows")
	}
	if !cohort.Training.From.Before(cohort.Training.To) || cohort.Training.To.Sub(cohort.Training.From) > 31*24*time.Hour {
		return report, fmt.Errorf("training requires a positive window of at most 31 days")
	}
	eventIDs := map[string]bool{}
	total := 0
	checkEvents := func(window AnomalyValidationWindow) error {
		total += len(window.Events)
		if total > MaxAnomalyEvents {
			return ErrAnomalyBudget
		}
		for _, event := range window.Events {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !logUUID.MatchString(event.EventID) || eventIDs[event.EventID] {
				return fmt.Errorf("cohort event identities must be unique and UUID-shaped")
			}
			eventIDs[event.EventID] = true
			if event.WorkspaceID != cohort.WorkspaceID || cohort.Site != "" && event.Site != cohort.Site {
				return fmt.Errorf("cohort contains foreign workspace/site evidence")
			}
			if event.Timestamp.Before(window.From) || !event.Timestamp.Before(window.To) {
				return fmt.Errorf("cohort event is outside its labeled window")
			}
			if event.ReceivedTimestamp.IsZero() || event.ReceivedTimestamp.After(window.To) {
				return fmt.Errorf("cohort evidence was not available by the evaluation cutoff")
			}
		}
		return nil
	}
	if err := checkEvents(cohort.Training); err != nil {
		return report, err
	}
	previousEnd := cohort.Training.To
	caseIDs := map[string]bool{}
	size := time.Duration(cohort.Config.WindowSeconds) * time.Second
	for _, item := range cohort.Cases {
		if item.ID == "" || len(item.ID) > 128 || caseIDs[item.ID] {
			return report, fmt.Errorf("case identities must be unique bounded strings")
		}
		caseIDs[item.ID] = true
		if item.Label != "normal" && item.Label != "anomalous" {
			return report, fmt.Errorf("each held-out window needs a normal or anomalous label")
		}
		if item.Window.From.Before(previousEnd) || item.Window.To.Sub(item.Window.From) != size || item.Window.To.Unix()%int64(cohort.Config.WindowSeconds) != 0 || item.Window.To.Nanosecond() != 0 {
			return report, fmt.Errorf("held-out windows must be ordered, disjoint, after training, and exactly one complete detector bucket")
		}
		previousEnd = item.Window.To
		if err := checkEvents(item.Window); err != nil {
			return report, err
		}
	}
	detector := Detectors()[cohort.Config.Type]
	trained, err := detector.Detect(ctx, AnomalyInput{Config: cohort.Config, Events: cohort.Training.Events, From: cohort.Training.From, To: cohort.Training.To, Now: cohort.Training.To})
	if err != nil {
		return report, err
	}
	if cohort.Config.Type == TypeNovelty {
		// The detector returns templates for its current bucket. Build the
		// frozen archive from EVERY training event, not just its final bucket.
		// No case events or labels participate in this history.
		trained.Templates = nil
		templates := map[string]*TemplateStat{}
		for _, event := range cohort.Training.Events {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			fingerprint := Fingerprint(event.Message)
			id := TemplateID(event.SourceType, event.Application, fingerprint)
			stat := templates[id]
			if stat == nil {
				if len(templates) >= MaxAnomalyGroups*4 {
					return report, ErrAnomalyBudget
				}
				stat = &TemplateStat{ID: id, Template: fingerprint, Application: event.Application, SourceType: event.SourceType, FirstSeen: event.Timestamp, LastSeen: event.Timestamp, State: "active", Version: 1}
				templates[id] = stat
			}
			stat.Count++
			if event.Timestamp.Before(stat.FirstSeen) {
				stat.FirstSeen = event.Timestamp
			}
			if event.Timestamp.After(stat.LastSeen) {
				stat.LastSeen = event.Timestamp
			}
		}
		for _, stat := range templates {
			trained.Templates = append(trained.Templates, *stat)
		}
	}
	for _, item := range cohort.Cases {
		var frozen AnomalyResult
		encoded, err := json.Marshal(trained)
		if err != nil {
			return report, err
		}
		if err := json.Unmarshal(encoded, &frozen); err != nil {
			return report, err
		}
		result, err := detector.Detect(ctx, AnomalyInput{Config: cohort.Config, Events: item.Window.Events, From: item.Window.From, To: item.Window.To, Now: item.Window.To, Baselines: frozen.Baselines, Templates: frozen.Templates})
		if err != nil {
			return report, err
		}
		prediction := "unclassified"
		if result.State == StateReady {
			if len(result.Anomalies) > 0 {
				prediction = "anomalous"
			} else {
				prediction = "normal"
			}
		}
		report.Results = append(report.Results, AnomalyValidationResult{ID: item.ID, Label: item.Label, Prediction: prediction, State: result.State, Anomalies: len(result.Anomalies), EvidenceSHA256: anomalyJSONDigest(item.Window.Events)})
		switch {
		case prediction == "unclassified":
			report.Unclassified++
		case prediction == "anomalous" && item.Label == "anomalous":
			report.TruePositive++
		case prediction == "normal" && item.Label == "normal":
			report.TrueNegative++
		case prediction == "anomalous":
			report.FalsePositive++
		default:
			report.FalseNegative++
		}
	}
	if count := report.FalsePositive + report.TrueNegative; count > 0 {
		rate := float64(report.FalsePositive) / float64(count)
		report.FalsePositiveRate = &rate
	}
	if count := report.FalseNegative + report.TruePositive; count > 0 {
		rate := float64(report.FalseNegative) / float64(count)
		report.MissRate = &rate
	}
	report.CohortSHA256 = anomalyJSONDigest(cohort)
	report.ConfigSHA256 = anomalyJSONDigest(cohort.Config)
	return report, nil
}
