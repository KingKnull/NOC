package logintel

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

func detectorInputBounded(ctx context.Context, in AnomalyInput) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(in.Events) > MaxAnomalyEvents || len(in.Baselines) > MaxAnomalySignals || len(in.Templates) > MaxAnomalyGroups*4 {
		return ErrAnomalyBudget
	}
	return nil
}

func observationID(event Event) string {
	if event.EventID != "" {
		return event.EventID
	}
	// Some older component callers have no ID; include full normalized evidence
	// rather than merging different events with the same second timestamp.
	raw, _ := json.Marshal(event)
	hash := sha256.Sum256(raw)
	return fmt.Sprintf("%x", hash[:])
}

func retainedBaseline(baselines []Baseline, key string, now time.Time) (Baseline, bool) {
	for _, b := range baselines {
		if b.Key == key && !b.Superseded && (b.ExpiresAt.IsZero() || now.Before(b.ExpiresAt)) {
			b.Series = append([]float64(nil), b.Series...)
			b.Observations = append([]BaselineObservation(nil), b.Observations...)
			return b, true
		}
	}
	return Baseline{}, false
}

// The exclusive historical watermark prevents overlapping reads from folding
// evidence twice even after old identities leave the bounded retained history.
// Evidence behind the watermark does not rewrite prior accepted observations.
func mergeObservations(ctx context.Context, prior Baseline, fresh []BaselineObservation, cutoff time.Time, freeze bool) ([]BaselineObservation, error) {
	if len(prior.Observations) > MaxBaselineSeries {
		return nil, ErrAnomalyBudget
	}
	out := append([]BaselineObservation(nil), prior.Observations...)
	seen := map[string]BaselineObservation{}
	for _, item := range out {
		seen[item.ID] = item
	}
	for _, item := range fresh {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !item.At.Before(cutoff) {
			continue
		}
		if old, ok := seen[item.ID]; ok {
			if old != item {
				return nil, fmt.Errorf("historical observation identity changed")
			}
			continue
		}
		if freeze || !prior.HistoryThrough.IsZero() && item.At.Before(prior.HistoryThrough) {
			continue
		}
		seen[item.ID] = item
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At.Equal(out[j].At) {
			return out[i].ID < out[j].ID
		}
		return out[i].At.Before(out[j].At)
	})
	if len(out) > MaxBaselineSeries {
		out = out[len(out)-MaxBaselineSeries:]
	}
	return out, nil
}

func observationBaseline(prior Baseline, key string, values map[string]string, observations []BaselineObservation, cfg Config, now, cutoff time.Time) Baseline {
	samples := make([]float64, len(observations))
	for i, item := range observations {
		samples[i] = item.Value
	}
	b := LearnBaseline(key, values, samples, cfg.MinSamples, now, time.Duration(cfg.LearningSeconds)*time.Second)
	b.Observations = observations
	b.HistoryThrough = cutoff
	b.BucketSeconds = cfg.WindowSeconds
	if !prior.TrainedAt.IsZero() {
		b.TrainedAt, b.ExpiresAt, b.Version = prior.TrainedAt, prior.ExpiresAt, prior.Version+1
	}
	return b
}

// Occurrences depend on the exact sorted evidence identities, not a poll clock.
func evidenceAnomalyID(kind, group string, events []Event) string {
	ids := make([]string, len(events))
	for i, event := range events {
		ids[i] = observationID(event)
	}
	sort.Strings(ids)
	raw, _ := json.Marshal([]any{kind, group, ids})
	hash := sha256.Sum256(raw)
	return uuidFromBytes(hash[:16])
}

func evidenceWindow(events []Event, fallback time.Time) (time.Time, time.Time) {
	from, to := fallback, fallback
	for i, event := range events {
		if i == 0 || event.Timestamp.Before(from) {
			from = event.Timestamp
		}
		if i == 0 || event.Timestamp.After(to) {
			to = event.Timestamp
		}
	}
	return from, to.Add(time.Nanosecond)
}
