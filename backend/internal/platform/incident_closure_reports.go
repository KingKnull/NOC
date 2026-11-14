package platform

import (
	"math/big"
	"time"
)

func newClosureSummary() Object {
	return Object{"samples": 0, "not_currently_closed": 0, "missing_closure": 0,
		"invalid_closure": 0, "invalid_reopening": 0, "total_nanoseconds": "0", "mean_recorded_seconds": nil}
}

// Closure is a current recorded transition, independent of restoration approval.
// Reopening retains old clocks; a closed row with an old closure cannot count.
func recordIncidentClosure(item Object, opened, asOf time.Time, counts Object, total *big.Int) {
	item["recorded_closure_seconds"], item["recorded_closure_nanoseconds"] = nil, nil
	status := "sample"
	closed, err := time.Parse(time.RFC3339Nano, Str(item, "closed_at"))
	switch {
	case Str(item, "state") != "closed":
		status = "not_currently_closed"
	case item["closed_at"] == nil || item["closed_at"] == "":
		status = "missing_closure"
	case err != nil || closed.Before(opened) || closed.After(asOf):
		status = "invalid_closure"
	default:
		if raw := item["reopened_at"]; raw != nil && raw != "" {
			reopened, err := time.Parse(time.RFC3339Nano, Str(item, "reopened_at"))
			if err != nil || reopened.Before(opened) || reopened.After(asOf) {
				status = "invalid_reopening"
			} else if closed.Before(reopened) {
				status = "invalid_closure"
			}
		}
	}
	countKey := status
	if status == "sample" {
		countKey = "samples"
		ns := exactElapsedNanoseconds(opened, closed)
		item["recorded_closure_nanoseconds"], item["recorded_closure_seconds"] = ns.String(), exactSeconds(ns)
		total.Add(total, ns)
	}
	counts[countKey] = Num(counts, countKey) + 1
	item["closure_measurement_status"] = status
}

func finishClosureSummary(counts Object, total *big.Int) {
	counts["total_nanoseconds"] = total.String()
	if samples := Num(counts, "samples"); samples > 0 {
		mean := new(big.Rat).SetFrac(total, big.NewInt(samples*1_000_000_000))
		counts["mean_recorded_seconds"] = Object{"numerator": mean.Num().String(), "denominator": mean.Denom().String()}
	}
}
