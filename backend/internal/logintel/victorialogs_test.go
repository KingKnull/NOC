package logintel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const backendTestPassword = "backend-test-only-password-123456"
const backendTestWorkspace = "12345678-1234-1234-1234-123456789abc"
const backendOtherWorkspace = "22345678-1234-1234-1234-123456789abc"

func backendFixture(id string) Event {
	at := time.Now().UTC().Truncate(time.Second)
	return Event{SchemaVersion: 1, EventID: id, WorkspaceID: backendTestWorkspace, Site: "hq", Timestamp: at, ObservedTimestamp: at, ReceivedTimestamp: at, SourceID: "32345678-1234-1234-1234-123456789abc", SourceName: "linux", SourceType: "syslog", Hostname: "server01", Severity: "critical", SeverityCode: 2, Facility: 4, Priority: 34, Application: "sshd", EventCategory: "authentication", EventAction: "login", EventOutcome: "failure", Message: "Failed SSH password", RawMessage: "secret original password=secret", RawBase64: "c2VjcmV0", RawSHA256: strings.Repeat("a", 64), ParserName: "syslog", ParserVersion: "1", ParseStatus: "parsed", StructuredFields: map[string]any{}, IngestionMetadata: map[string]any{}}
}
func testBackend(t *testing.T, handler http.HandlerFunc) *VictoriaLogs {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	backend, err := NewVictoriaLogs(server.URL, backendTestPassword, []string{u.Hostname()}, true)
	if err != nil {
		t.Fatal(err)
	}
	return backend
}
func backendResponseEvent(t *testing.T, event Event) map[string]string {
	t.Helper()
	envelope, err := searchEnvelope(event)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for key, value := range envelope {
		out[key] = fmt.Sprint(value)
	}
	return out
}
func queryRequest(t *testing.T, event Event) SearchRequest {
	t.Helper()
	return SearchRequest{Scope: Scope{WorkspaceID: event.WorkspaceID, Sites: []string{event.Site}}, From: event.Timestamp.Add(-time.Minute), To: event.Timestamp.Add(time.Minute), AsOf: event.ReceivedTimestamp.Add(time.Second), Limit: 1, Query: "host:server01"}
}

func TestVictoriaLogsOriginAndRedirectProtection(t *testing.T) {
	for _, endpoint := range []string{"http://unapproved:9428", "https://user:pass@approved", "https://approved/path", "https://approved?x=y", "https://approved#fragment"} {
		if _, err := NewVictoriaLogs(endpoint, backendTestPassword, []string{"approved"}, false); err == nil {
			t.Fatalf("accepted %s", endpoint)
		}
	}
	backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/secret", http.StatusFound)
	})
	if backend.Health(context.Background()).Available {
		t.Fatal("redirect accepted")
	}
	if _, err := NewVictoriaLogs("https://approved", "short", []string{"approved"}, false); err == nil {
		t.Fatal("weak credential accepted")
	}
}

func TestVictoriaLogsWriteMasksRawAndVerifiesEveryIdentity(t *testing.T) {
	event := backendFixture("42345678-1234-1234-1234-123456789abc")
	inserted := false
	backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
		user, password, ok := r.BasicAuth()
		if !ok || user != "noc" || password != backendTestPassword {
			t.Error("missing backend auth")
		}
		if r.URL.Path == "/insert/jsonline" {
			body, _ := io.ReadAll(r.Body)
			if strings.Contains(string(body), "secret original") || strings.Contains(string(body), "c2VjcmV0") {
				t.Error("raw original leaked to search storage")
			}
			var envelope map[string]string
			if json.Unmarshal(body, &envelope) != nil {
				t.Error("invalid encoded envelope")
			}
			inserted = true
			w.WriteHeader(200)
			return
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		query := r.Form.Get("query")
		if !strings.Contains(query, `workspace_id:="`+event.WorkspaceID+`"`) || !strings.Contains(query, "search_sha256:=") {
			t.Error("write verification unscoped")
		}
		row := backendResponseEvent(t, event)
		_ = json.NewEncoder(w).Encode(map[string]string{"event_id": event.EventID, "search_sha256": row["search_sha256"]})
	})
	if err := backend.Write(context.Background(), []Event{event}); err != nil {
		t.Fatal(err)
	}
	if !inserted {
		t.Fatal("no real write")
	}
	copy := event
	copy.Message = "changed"
	if err := backend.Write(context.Background(), []Event{event, copy}); err == nil {
		t.Fatal("conflicting batch identity accepted")
	}
}

func TestVictoriaLogsSearchCursorScopeAndExactTotals(t *testing.T) {
	event := backendFixture("52345678-1234-1234-1234-123456789abc")
	second := event
	second.EventID = "62345678-1234-1234-1234-123456789abc"
	second.Timestamp = event.Timestamp.Add(-time.Second)
	backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		query := r.Form.Get("query")
		if !strings.Contains(query, `workspace_id:="`+event.WorkspaceID+`"`) || !strings.Contains(query, `site:="hq"`) {
			t.Error("search did not constrain scope")
		}
		if r.Form.Get("timeout") != "10s" || !strings.Contains(query, "allow_partial_response=false") {
			t.Error("query lacks budget/partial protection")
		}
		if strings.Contains(query, "stats count()") {
			_ = json.NewEncoder(w).Encode(map[string]string{"total": "2"})
			return
		}
		_ = json.NewEncoder(w).Encode(backendResponseEvent(t, event))
		_ = json.NewEncoder(w).Encode(backendResponseEvent(t, second))
	})
	request := queryRequest(t, event)
	result, err := backend.Search(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if result.Count != 2 || !result.CountExact || result.Complete || len(result.Events) != 1 || result.NextCursor == "" {
		t.Fatalf("incorrect page metadata: %+v", result)
	}
	request.Cursor = result.NextCursor
	request.AsOf = result.AsOf
	request.Scope.Sites = []string{"other"}
	if _, err = backend.Search(context.Background(), request); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("foreign scope cursor accepted: %v", err)
	}
	request.Scope.Sites = []string{"hq"}
	request.Query = "severity:warning"
	if _, err = backend.Search(context.Background(), request); !errors.Is(err, ErrInvalidQuery) {
		t.Fatalf("changed query cursor accepted: %v", err)
	}
}

func TestVictoriaLogsSearchBoundsPayloadAggregationToSelectedIdentities(t *testing.T) {
	first := backendFixture("52345678-1234-1234-1234-123456789abc")
	second := first
	second.EventID = "62345678-1234-1234-1234-123456789abc"
	second.Timestamp = first.Timestamp.Add(-time.Second)
	requests := 0
	backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		_ = r.ParseForm()
		query := r.Form.Get("query")
		if !strings.Contains(query, `workspace_id:="`+first.WorkspaceID+`"`) || !strings.Contains(query, `site:="hq"`) || !strings.Contains(query, "allow_partial_response=false") || r.Form.Get("timeout") != "10s" {
			t.Error("missing scope or bounded query protection")
		}
		if strings.Contains(query, "stats count()") {
			_ = json.NewEncoder(w).Encode(map[string]string{"total": "298774"})
			return
		}
		payloads := strings.Contains(query, "_aether_event")
		if payloads && (!strings.Contains(query, exactFilter("event_id", first.EventID)) || !strings.Contains(query, exactFilter("event_id", second.EventID))) {
			t.Error("full payload grouping was not constrained to the selected page")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !strings.HasSuffix(query, "sort by (timestamp,event_order) desc limit 2") {
			t.Error("page selection lost its bounded stable ordering")
		}
		for _, event := range []Event{first, second} {
			row := backendResponseEvent(t, event)
			if !payloads {
				row = map[string]string{"event_id": row["event_id"], "timestamp": row["timestamp"], "event_order": row["event_order"]}
			}
			_ = json.NewEncoder(w).Encode(row)
		}
	})
	result, err := backend.Search(context.Background(), queryRequest(t, first))
	if err != nil {
		t.Fatal(err)
	}
	if requests != 3 || result.Count != 298774 || !result.CountExact || result.Complete || result.NextCursor == "" || len(result.Events) != 1 || result.Events[0].EventID != first.EventID {
		t.Fatalf("incorrect bounded page: requests=%d result=%+v", requests, result)
	}
}

func TestVictoriaLogsSearchRejectsChangedPageIdentities(t *testing.T) {
	event := backendFixture("52345678-1234-1234-1234-123456789abc")
	for _, scenario := range []string{"invalid UUID", "invalid timestamp", "wrong event order", "missing payload", "foreign payload", "changed timestamp", "conflicting payload"} {
		t.Run(scenario, func(t *testing.T) {
			backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				query := r.Form.Get("query")
				if strings.Contains(query, "stats count()") {
					_ = json.NewEncoder(w).Encode(map[string]string{"total": "1"})
					return
				}
				row := backendResponseEvent(t, event)
				if !strings.Contains(query, "_aether_event") {
					switch scenario {
					case "invalid UUID":
						row["event_id"] = `untrusted" OR *`
					case "invalid timestamp":
						row["timestamp"] = "invalid"
					case "wrong event order":
						row["event_order"] = "wrong"
					}
					_ = json.NewEncoder(w).Encode(row)
					return
				}
				switch scenario {
				case "missing payload":
					return
				case "foreign payload":
					row["event_id"] = "62345678-1234-1234-1234-123456789abc"
				case "changed timestamp":
					row["timestamp"] = event.Timestamp.Add(time.Second).Format(orderedTimestampLayout)
				case "conflicting payload":
					_ = json.NewEncoder(w).Encode(row)
				}
				_ = json.NewEncoder(w).Encode(row)
			})
			if _, err := backend.Search(context.Background(), queryRequest(t, event)); err == nil {
				t.Fatal("unverified page identity accepted")
			}
		})
	}
}

func TestVictoriaLogsRejectsMalformedPartialAndForeignRows(t *testing.T) {
	event := backendFixture("72345678-1234-1234-1234-123456789abc")
	for _, scenario := range []string{"malformed", "foreign workspace", "foreign site", "wrong query", "duplicate", "wrong order", "raw original", "over budget"} {
		t.Run(scenario, func(t *testing.T) {
			backend := testBackend(t, func(w http.ResponseWriter, r *http.Request) {
				_ = r.ParseForm()
				if strings.Contains(r.Form.Get("query"), "stats count()") {
					_ = json.NewEncoder(w).Encode(map[string]string{"total": "2"})
					return
				}
				switch scenario {
				case "malformed":
					_, _ = io.WriteString(w, `{"event_id":`)
				case "foreign workspace":
					e := event
					e.WorkspaceID = backendOtherWorkspace
					_ = json.NewEncoder(w).Encode(backendResponseEvent(t, e))
				case "foreign site":
					e := event
					e.Site = "other"
					_ = json.NewEncoder(w).Encode(backendResponseEvent(t, e))
				case "wrong query":
					e := event
					e.Hostname = "server02"
					_ = json.NewEncoder(w).Encode(backendResponseEvent(t, e))
				case "duplicate":
					row := backendResponseEvent(t, event)
					_ = json.NewEncoder(w).Encode(row)
					_ = json.NewEncoder(w).Encode(row)
				case "wrong order":
					first := event
					first.Timestamp = event.Timestamp.Add(-time.Second)
					_ = json.NewEncoder(w).Encode(backendResponseEvent(t, first))
					_ = json.NewEncoder(w).Encode(backendResponseEvent(t, event))
				case "raw original":
					row := backendResponseEvent(t, event)
					raw, _ := json.Marshal(event)
					row["_aether_event"] = string(raw)
					_ = json.NewEncoder(w).Encode(row)
				case "over budget":
					_, _ = io.WriteString(w, strings.Repeat("x", 1025))
				}
			})
			if scenario == "over budget" {
				backend.MaxResponseBytes = 1024
			}
			if _, err := backend.Search(context.Background(), queryRequest(t, event)); err == nil {
				t.Fatal("unsafe/incomplete backend result accepted")
			}
		})
	}
}

func randomBackendUUID(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	id := hex.EncodeToString(raw)
	return id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:]
}

// This is deliberately a real service test, never a fixture labeled integration.
func TestVictoriaLogsLiveIngestionSearchIsolationDedupAndAnalytics(t *testing.T) {
	endpoint := os.Getenv("AETHER_LOG_TEST_URL")
	password := os.Getenv("AETHER_LOG_TEST_PASSWORD")
	if endpoint == "" {
		t.Skip("set AETHER_LOG_TEST_URL and AETHER_LOG_TEST_PASSWORD for real VictoriaLogs")
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	backend, err := NewVictoriaLogs(endpoint, password, []string{u.Hostname()}, u.Scheme == "http")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	event := backendFixture(randomBackendUUID(t))
	event.WorkspaceID = randomBackendUUID(t)
	second := event
	second.EventID = randomBackendUUID(t)
	second.Severity = "warning"
	second.Message = "Failed SSH password again"
	second.Timestamp = event.Timestamp.Add(-time.Second)
	blockedSite := event
	blockedSite.EventID = randomBackendUUID(t)
	blockedSite.Site = "restricted"
	foreign := event
	foreign.EventID = randomBackendUUID(t)
	foreign.WorkspaceID = randomBackendUUID(t)
	if err = backend.Write(ctx, []Event{event, second, blockedSite, foreign}); err != nil {
		t.Fatalf("actual write: %v", err)
	}
	if err = backend.Write(ctx, []Event{event, second}); err != nil {
		t.Fatalf("actual retry: %v", err)
	}
	request := queryRequest(t, event)
	result, err := backend.Search(ctx, request)
	if err != nil {
		t.Fatalf("actual search: %v", err)
	}
	if result.Count != 2 || !result.CountExact || len(result.Events) != 1 || result.Events[0].EventID != event.EventID || result.NextCursor == "" {
		t.Fatalf("dedup/isolation/page: %+v", result)
	}
	request.Cursor = result.NextCursor
	request.AsOf = result.AsOf
	next, err := backend.Search(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Events) != 1 || next.Events[0].EventID != second.EventID || !next.Complete {
		t.Fatalf("stable next page: %+v", next)
	}
	if _, err = backend.Get(ctx, request.Scope, foreign.EventID); !errors.Is(err, ErrEventNotFound) {
		t.Fatalf("cross workspace lookup: %v", err)
	}
	if _, err = backend.Get(ctx, request.Scope, blockedSite.EventID); !errors.Is(err, ErrEventNotFound) {
		t.Fatalf("cross site lookup: %v", err)
	}
	request.Cursor = ""
	analytics, err := backend.Analytics(ctx, request, time.Minute)
	if err != nil {
		t.Fatalf("actual analytics: %v", err)
	}
	if analytics.TotalEvents != 2 || analytics.CriticalEvents != 1 || analytics.WarningEvents != 1 || len(analytics.Hosts) != 1 || analytics.Hosts[0].Count != 2 {
		t.Fatalf("dedup analytics: %+v", analytics)
	}
	volume := 0
	for _, bucket := range analytics.Timeline {
		volume += bucket.Count
	}
	if volume != 2 {
		t.Fatalf("actual timeline count=%d", volume)
	}
	if !backend.Health(ctx).Available {
		t.Fatal("actual health unavailable")
	}
}
