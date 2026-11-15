package logintel

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVictoriaLogsSeverityAnalyticsUsesOneVolumeResponse(t *testing.T) {
	for _, variant := range []string{"valid", "duplicate", "unknown_severity", "outside_window", "unaligned", "negative"} {
		t.Run(variant, func(t *testing.T) {
			stamp := time.Now().UTC().Truncate(time.Minute)
			volumeCalls := 0
			backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				q := r.Form.Get("query")
				if strings.Contains(q, "s,severity)") {
					volumeCalls++
					row := map[string]string{"_time": stamp.Format(time.RFC3339), "severity": "critical", "total": "2"}
					switch variant {
					case "unknown_severity":
						row["severity"] = "foreign"
					case "outside_window":
						row["_time"] = stamp.Add(time.Minute).Format(time.RFC3339)
					case "unaligned":
						row["_time"] = stamp.Add(time.Second).Format(time.RFC3339)
					case "negative":
						row["total"] = "-1"
					}
					_ = json.NewEncoder(w).Encode(row)
					if variant == "duplicate" {
						_ = json.NewEncoder(w).Encode(row)
					} else if variant == "valid" {
						_ = json.NewEncoder(w).Encode(map[string]string{"_time": stamp.Format(time.RFC3339), "severity": "warning", "total": "1"})
					}
					return
				}
				if strings.Contains(q, "stats by (_time:") || strings.Contains(q, "stats by (severity)") || strings.Contains(q, "stats count()") {
					t.Error("independent volume request cannot share an index snapshot")
				}
				// Empty other field distributions are an explicit test fixture.
			})
			req := SearchRequest{Scope: Scope{WorkspaceID: backendTestWorkspace}, From: stamp, To: stamp.Add(time.Minute), AsOf: time.Now().UTC()}
			value, err := backend.Analytics(context.Background(), req, time.Minute)
			if variant != "valid" {
				if err == nil {
					t.Fatal("malformed severity response accepted")
				}
				return
			}
			if err != nil || volumeCalls != 1 || value.TotalEvents != 3 || len(value.Timeline) != 1 || value.Timeline[0].Count != 3 || len(value.SeverityTimeline) != 2 || value.CriticalEvents != 2 || value.WarningEvents != 1 {
				t.Fatal("single volume response did not reconcile", err)
			}
		})
	}
}

// Explicit opt-in, read-only existing host logs. Never inserts fixture events.
func TestVictoriaLogsOperatorReadOnly(t *testing.T) {
	local := os.Getenv("AETHER_LOG_OPERATOR_LOCAL")
	if local == "" {
		t.Skip("set AETHER_LOG_OPERATOR_LOCAL to the existing .local directory for read-only real-host verification")
	}
	password, err := os.ReadFile(filepath.Join(local, "logs-dev/password"))
	if err != nil {
		t.Fatal("local store credential unavailable")
	}
	identityBytes, err := os.ReadFile(filepath.Join(local, "sentinel-dev/enrollment.json"))
	if err != nil {
		t.Fatal("local enrollment unavailable")
	}
	var identity struct {
		WorkspaceID string `json:"workspace_id"`
		Site        string `json:"site"`
	}
	if json.Unmarshal(identityBytes, &identity) != nil || identity.WorkspaceID == "" || identity.Site == "" {
		t.Fatal("invalid local enrollment")
	}
	backend, err := NewVictoriaLogs("http://127.0.0.1:9428", strings.TrimSpace(string(password)), []string{"127.0.0.1"}, true)
	if err != nil {
		t.Fatal("local store configuration invalid")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	now := time.Now().UTC()
	req := SearchRequest{Scope: Scope{WorkspaceID: identity.WorkspaceID, Sites: []string{identity.Site}}, From: now.Add(-24 * time.Hour), To: now, AsOf: now, Limit: 100}
	analytics, err := backend.Analytics(ctx, req, 8*time.Minute)
	if err != nil {
		t.Fatal("real severity analytics failed", err)
	}
	page, err := backend.Search(ctx, req)
	if err != nil {
		t.Fatal("real host search failed", err)
	}
	if analytics.TotalEvents == 0 || page.Count == 0 {
		t.Fatalf("real host logs missing: analytics=%d search=%d returned=%d", analytics.TotalEvents, page.Count, len(page.Events))
	}
	severityTotal := 0
	for _, row := range analytics.SeverityTimeline {
		severityTotal += row.Count
	}
	if severityTotal != analytics.TotalEvents {
		t.Fatal("real severity totals disagree")
	}
	for _, e := range page.Events {
		if e.RawMessage != "" || e.RawBase64 != "" {
			t.Fatal("raw originals leaked into index")
		}
	}
	patterns := GroupPatterns(page.Events, req.From, req.To)
	req.Query = "parse_status:failed"
	failed, err := backend.Search(ctx, req)
	if err != nil {
		t.Fatal("real parse-status search failed", err)
	}
	parserCounts := map[string]int{}
	errorCounts := map[string]int{}
	for _, e := range failed.Events {
		parserCounts[e.ParserName]++
		if code, ok := e.IngestionMetadata["parse_error"].(string); ok {
			errorCounts[code]++
		}
	}
	t.Logf("REAL_HOST_READ_ONLY search_events=%d analytics_events=%d severity_total=%d returned=%d page_patterns=%d parse_failed=%d parser_page_counts=%v parse_error_page_counts=%v no_writes=true", page.Count, analytics.TotalEvents, severityTotal, len(page.Events), len(patterns), failed.Count, parserCounts, errorCounts)
}
