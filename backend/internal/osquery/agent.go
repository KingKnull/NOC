package osquery

// TEL-023 M3: the agent side of the contract.
//
// An agent does three things and nothing else: it builds a capture from the
// declared revision, it decides whether that capture is due yet, and it reports
// what actually happened - including "I could not run this" - so the server never
// has to guess. Everything a host cannot know (whether a fact is fresh, whether
// absence is a fact) is left to the server.
//
// Two rules are encoded here rather than left to the agent's discretion:
//
//  1. A capture is only due at or after the declared interval. Running early
//     would produce a snapshot that looks like a new observation when it is the
//     same one re-reported, which is exactly the double-counting the
//     differential and projection layers refuse.
//  2. A failure is reported as an error state, never omitted. A query that did
//     not run is not a query that found nothing, and the server treats those as
//     different facts.

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// ErrAgent is returned when a capture cannot be built from what the agent knows.
var ErrAgent = errors.New("invalid osquery agent capture")

// Schedule is one query's declared rhythm, as the agent understands it.
type Schedule struct {
	QueryID   string
	Interval  time.Duration
	LastRunAt time.Time
}

// Due reports the captures the agent should run now, in a stable order. A query
// that has never run is due immediately; a query that ran early is not due until
// its declared interval has elapsed from the *last successful* start.
func Due(queries []Query, last map[string]time.Time, now time.Time) []Query {
	due := make([]Query, 0, len(queries))
	for _, query := range queries {
		interval := time.Duration(query.Interval) * time.Second
		if interval <= 0 {
			continue
		}
		if previous, ok := last[query.ID]; ok && now.Sub(previous) < interval {
			continue
		}
		due = append(due, query)
	}
	sort.Slice(due, func(i, j int) bool { return due[i].ID < due[j].ID })
	return due
}

// Execution is what the agent managed to do for one declared query.
type Execution struct {
	QueryID string
	// Result is the evidence to report. State must be one of "value", "missing"
	// or "error"; "absent" is a server-side derivation and an agent that claims
	// it is refused.
	Result Result
}

// Capture builds one run from a set of executions.
//
// Every declared query appears in the capture. A query the agent could not
// execute is reported as "error" with a reason, never dropped: a missing entry
// would make the server's reconciliation report it absent, which claims the
// host did not report rather than that it failed. Those are different facts.
func Capture(pack Queries, packID, hostKey, hostname, platform string, started, finished time.Time,
	executions []Execution) (RunProposal, error) {
	if len(hostKey) < 1 || len(hostKey) > 255 || strings.ContainsAny(hostKey, " \t\r\n\x00") {
		return RunProposal{}, ErrAgent
	}
	if !cleanText(hostname, 255) || !platformOK(platform) {
		return RunProposal{}, ErrAgent
	}
	if !finished.After(started) {
		return RunProposal{}, ErrAgent
	}
	byID := map[string]Execution{}
	for _, execution := range executions {
		if _, declared := QuerySet(pack.List)[execution.QueryID]; !declared {
			// A host cannot extend what it was asked.
			return RunProposal{}, ErrAgent
		}
		if _, duplicate := byID[execution.QueryID]; duplicate {
			return RunProposal{}, ErrAgent
		}
		byID[execution.QueryID] = execution
	}
	results := make([]Result, 0, len(pack.List))
	for _, query := range pack.List {
		execution, ran := byID[query.ID]
		if !ran {
			results = append(results, Result{QueryID: query.ID, State: "error",
				Reason: "the agent did not execute this declared query"})
			continue
		}
		result := execution.Result
		result.QueryID = query.ID
		if result.State != "value" && result.State != "missing" && result.State != "error" {
			return RunProposal{}, ErrAgent
		}
		if result.State == "error" && result.Reason == "" {
			// An error with no reason is not interpretable evidence.
			return RunProposal{}, ErrAgent
		}
		results = append(results, result)
	}
	proposal := RunProposal{
		PackID: packID, HostKey: hostKey, Hostname: hostname, Platform: platform,
		StartedAt: started.UTC().Format(time.RFC3339), FinishedAt: finished.UTC().Format(time.RFC3339),
		Results: results, Reason: "Scheduled osquery collection",
	}
	if err := proposal.Validate(); err != nil {
		return RunProposal{}, ErrAgent
	}
	return proposal, nil
}

// PacketShape reports the bounded shape of a result for logging decisions,
// without retaining any row content.
func PacketShape(result Result) string {
	switch result.State {
	case "value":
		if len(result.Rows) > 0 {
			return "value"
		}
		return "value_empty"
	case "missing":
		return "missing"
	case "error":
		return "error"
	default:
		return "uninterpretable"
	}
}
