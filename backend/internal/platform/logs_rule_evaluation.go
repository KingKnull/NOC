package platform

import (
	"context"
	"fmt"
	"sort"
	"time"

	"noc.local/platform/internal/logintel"
)

const logHistoricalMaxWindows = 4096
const logHistoricalMaxWork = 2000000
const logRuleCatchupWindows = 16
const logRuleQueryBytes = 32 << 20

func (s *Server) logWindow(ctx context.Context, m Membership, from, to time.Time) ([]logintel.Event, error) {
	var asOf time.Time
	err := s.Store.With(ctx, m.ID, func(t *Tx) error { asOf = t.now; return t.RequireActive(ctx) })
	if err != nil {
		return nil, err
	}
	return s.logWindowAt(ctx, m, from, to, asOf)
}

func (s *Server) logWindowAt(ctx context.Context, m Membership, from, to, asOf time.Time) ([]logintel.Event, error) {
	return s.logWindowAtBounded(ctx, m, from, to, asOf, logintel.MaxRuleEvents)
}

// Anomaly detectors have a smaller event budget than rules. Exact counts let
// callers reject a known oversized window before spending their entire worker
// deadline paging it. Unknown counts still use the hard event/byte/page limits;
// no partial window is returned as complete evidence.
func (s *Server) logWindowAtBounded(ctx context.Context, m Membership, from, to, asOf time.Time, maxEvents int) ([]logintel.Event, error) {
	if maxEvents < 1 || maxEvents > logintel.MaxRuleEvents {
		return nil, logintel.ErrRuleBudget
	}
	req := logintel.SearchRequest{Scope: logintel.Scope{WorkspaceID: m.ID, Sites: m.Sites}, From: from, To: to, AsOf: asOf.UTC(), Limit: 200, Ascending: true}
	out := []logintel.Event{}
	cursors := map[string]bool{}
	identities := map[string]string{}
	totalBytes := 0
	for pageNumber := 0; pageNumber <= maxEvents/req.Limit+1; pageNumber++ {
		page, err := s.Logs.Backend.Search(ctx, req)
		if err != nil {
			return nil, err
		}
		if !page.Complete && page.NextCursor == "" {
			return nil, logintel.ErrRuleBudget
		}
		if page.AsOf.IsZero() {
			return nil, fmt.Errorf("missing log search snapshot")
		}
		if pageNumber == 0 {
			if page.AsOf.After(req.AsOf) {
				return nil, fmt.Errorf("log search snapshot advanced")
			}
			req.AsOf = page.AsOf
		} else if !page.AsOf.Equal(req.AsOf) {
			return nil, fmt.Errorf("log search snapshot changed")
		}
		for _, event := range page.Events {
			if event.WorkspaceID != m.ID || event.EventID == "" || event.Timestamp.Before(from) || !event.Timestamp.Before(to) {
				return nil, logintel.ErrIdentityConflict
			}
			if len(m.Sites) > 0 {
				allowed := false
				for _, site := range m.Sites {
					if event.Site == site {
						allowed = true
					}
				}
				if !allowed {
					return nil, logintel.ErrIdentityConflict
				}
			}
			fingerprint := HashToken(string(Marshal(event)))
			if previous, exists := identities[event.EventID]; exists {
				if previous != fingerprint {
					return nil, logintel.ErrIdentityConflict
				}
				continue
			}
			identities[event.EventID] = fingerprint
			totalBytes += len(Marshal(event))
			if len(out) >= maxEvents || totalBytes > logRuleQueryBytes {
				return nil, logintel.ErrRuleBudget
			}
			out = append(out, event)
		}
		// Validate the returned identities/scope/clock before acting on the
		// count, so an oversized claim cannot hide invalid backend evidence.
		if page.CountExact && page.Count > maxEvents {
			return nil, logintel.ErrRuleBudget
		}
		if page.NextCursor == "" {
			return out, nil
		}
		if cursors[page.NextCursor] {
			return nil, fmt.Errorf("nonadvancing log cursor")
		}
		cursors[page.NextCursor] = true
		req.Cursor = page.NextCursor
	}
	return nil, logintel.ErrRuleBudget
}

type logHistoricalEvaluation struct {
	logintel.Evaluation
	Windows            int `json:"windows"`
	UniqueEvents       int `json:"unique_events"`
	CooldownSuppressed int `json:"cooldown_suppressed"`
}

// Simulations use only local cooldown state and never call domain publication.
// The first and last windows are clipped to the explicit historical interval.
func evaluateLogHistory(ctx context.Context, rule logintel.Rule, events []logintel.Event, from, to time.Time, capabilities []string) (logHistoricalEvaluation, error) {
	result := logHistoricalEvaluation{Evaluation: logintel.Evaluation{Detections: []logintel.Detection{}, Suppressed: []logintel.SuppressedMatch{}, WindowStart: from, WindowEnd: to}, UniqueEvents: len(events)}
	window, step := time.Duration(rule.WindowSeconds)*time.Second, time.Duration(rule.IntervalSeconds)*time.Second
	if step <= 0 || window <= 0 || from.IsZero() || !to.After(from) || to.Sub(from) > 24*time.Hour {
		return result, logintel.ErrRuleBudget
	}
	if (to.Sub(from)+step-1)/step > logHistoricalMaxWindows {
		return result, logintel.ErrRuleBudget
	}
	sort.Slice(events, func(i, j int) bool { return events[i].Timestamp.Before(events[j].Timestamp) })
	previous := map[string]logintel.Detection{}
	work := 0
	for end := from.Add(min(step, window)); ; end = end.Add(step) {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if end.After(to) {
			end = to
		}
		start := end.Add(-window)
		if start.Before(from) {
			start = from
		}
		left := sort.Search(len(events), func(i int) bool { return !events[i].Timestamp.Before(start) })
		right := sort.Search(len(events), func(i int) bool { return !events[i].Timestamp.Before(end) })
		work += right - left
		if work > logHistoricalMaxWork || result.Windows >= logHistoricalMaxWindows {
			return result, logintel.ErrRuleBudget
		}
		evaluation, err := logintel.EvaluateWithCoverage(rule, events[left:right], start, end, capabilities)
		if err != nil {
			return result, err
		}
		result.Windows++
		result.Coverage = evaluation.Coverage
		result.Examined += evaluation.Examined
		result.Eligible += evaluation.Eligible
		result.IgnoredLate += evaluation.IgnoredLate
		result.IgnoredSkewed += evaluation.IgnoredSkewed
		result.Suppressed = append(result.Suppressed, evaluation.Suppressed...)
		for _, detection := range evaluation.Detections {
			key := detection.Site + "\x00" + detection.GroupKey
			if old, exists := previous[key]; exists && logintel.CooldownActive(old, detection, rule.CooldownSeconds) {
				result.CooldownSuppressed++
				continue
			}
			previous[key] = detection
			result.Detections = append(result.Detections, detection)
			if len(result.Detections)+len(result.Suppressed) > logintel.MaxRuleEvents {
				return result, logintel.ErrRuleBudget
			}
		}
		if end.Equal(to) {
			return result, nil
		}
	}
}

func logRuleDefinitionValid(record Object, rule logintel.Rule) bool {
	if rule.ID != Str(record, "id") || rule.WorkspaceID != Str(record, "workspace_id") || rule.Site != Str(record, "site") || rule.Status != Str(record, "state") {
		return false
	}
	// Lifecycle transitions do not alter the reviewed configuration fingerprint.
	rule.Status = "draft"
	return logintel.RuleHash(rule) == Str(record, "definition_sha256")
}
