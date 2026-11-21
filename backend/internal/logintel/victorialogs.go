package logintel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ErrSearchBudget = errors.New("log search exceeds configured budget")
var ErrBackendUnavailable = errors.New("log storage unavailable")
var logUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// VictoriaLogs is reachable only through an approved installation-owned origin.
// Operators cannot select a URL, tenant header, backend field or LogsQL pipe.
type VictoriaLogs struct {
	URL, Password    string
	Client           *http.Client
	MaxSearchWindow  time.Duration
	MaxResponseBytes int64
}

func NewVictoriaLogs(endpoint, password string, allowed []string, internalHTTP bool) (*VictoriaLogs, error) {
	if endpoint == "" {
		return nil, nil
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("invalid log store origin")
	}
	permitted := false
	for _, host := range allowed {
		if strings.EqualFold(strings.TrimSpace(host), u.Hostname()) {
			permitted = true
		}
	}
	if !permitted || (u.Scheme != "https" && !(internalHTTP && u.Scheme == "http")) {
		return nil, fmt.Errorf("log store requires an approved HTTPS origin or explicit private HTTP")
	}
	if len(password) < 24 || strings.ContainsAny(password, "\r\n") {
		return nil, fmt.Errorf("invalid log store credential")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	client := &http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &VictoriaLogs{URL: strings.TrimSuffix(endpoint, "/"), Password: password, Client: client, MaxSearchWindow: 31 * 24 * time.Hour, MaxResponseBytes: 16 << 20}, nil
}

func exactFilter(field, value string) string { return field + ":=" + strconv.Quote(value) }
func scopeFilter(scope Scope) (string, error) {
	if !logUUID.MatchString(scope.WorkspaceID) || len(scope.Sites) > 256 {
		return "", queryError("invalid authorized scope")
	}
	filter := exactFilter("workspace_id", scope.WorkspaceID)
	if len(scope.Sites) > 0 {
		sites := append([]string(nil), scope.Sites...)
		sort.Strings(sites)
		parts := []string{}
		for _, site := range sites {
			if len(site) > 256 || !validQueryText(site) {
				return "", queryError("invalid authorized site")
			}
			parts = append(parts, exactFilter("site", site))
		}
		filter += " AND (" + strings.Join(parts, " OR ") + ")"
	}
	return filter, nil
}

// Alphabetic hex prevents LogsQL natural sorting from changing UUID key order.
func eventOrder(id string) string {
	var out strings.Builder
	for _, ch := range id {
		switch {
		case ch >= '0' && ch <= '9':
			out.WriteByte(byte(ch - '0' + 'a'))
		case ch >= 'a' && ch <= 'f':
			out.WriteByte(byte(ch - 'a' + 'k'))
		default:
			out.WriteRune(ch)
		}
	}
	return out.String()
}
func payloadHash(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }

func searchEnvelope(event Event) (map[string]any, error) {
	if !logUUID.MatchString(event.WorkspaceID) || !logUUID.MatchString(event.EventID) || event.Timestamp.IsZero() || event.ReceivedTimestamp.IsZero() || event.SchemaVersion != 1 || len(event.Site) > 256 || !validQueryText(event.Site) {
		return nil, fmt.Errorf("invalid normalized log event")
	}
	// Exact originals belong to the encrypted journal/evidence, not the index.
	event.RawMessage = ""
	event.RawBase64 = ""
	// Full collector cursors and offsets are protected-original provenance.
	// Copy before removing them so indexing never mutates a retained original.
	metadata := make(map[string]any, len(event.IngestionMetadata))
	for key, value := range event.IngestionMetadata {
		if key != "collector_metadata" {
			metadata[key] = value
		}
	}
	event.IngestionMetadata = metadata
	raw, err := json.Marshal(event)
	if err != nil || len(raw) > 256<<10 {
		return nil, fmt.Errorf("normalized log event exceeds indexing budget")
	}
	envelope := map[string]any{"_aether_event": string(raw), "search_sha256": payloadHash(raw), "workspace_id": event.WorkspaceID, "site": event.Site, "event_id": event.EventID, "event_order": eventOrder(event.EventID), "_time": event.Timestamp.UTC().Format(orderedTimestampLayout), "_msg": event.Message, "timestamp": event.Timestamp.UTC().Format(orderedTimestampLayout), "received_timestamp": event.ReceivedTimestamp.UTC().Format(orderedTimestampLayout)}
	for _, field := range queryFieldAliases {
		if field == "message" || field == "raw_message" || field == "timestamp" || field == "received_timestamp" {
			continue
		}
		if value, ok := FieldValue(event, field); ok {
			envelope[field] = value
		}
	}
	flattenStructured(envelope, "structured_fields.", event.StructuredFields, 0)
	return envelope, nil
}
func flattenStructured(out map[string]any, prefix string, fields map[string]any, depth int) {
	if depth > 8 {
		return
	}
	for key, value := range fields {
		name := prefix + key
		if !structuredQueryField.MatchString(name) {
			continue
		}
		switch typed := value.(type) {
		case map[string]any:
			flattenStructured(out, name+".", typed, depth+1)
		case string, bool, float64, int, int64, uint64, json.Number:
			out[name] = fmt.Sprint(value)
		}
	}
}

func (v *VictoriaLogs) do(ctx context.Context, path string, form url.Values, body io.Reader, contentType string) (*http.Response, error) {
	endpoint := v.URL + path
	if len(form) > 0 {
		endpoint += "?" + form.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	request.SetBasicAuth("noc", v.Password)
	request.Header.Set("Content-Type", contentType)
	response, err := v.Client.Do(request)
	if err != nil {
		return nil, ErrBackendUnavailable
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		response.Body.Close()
		return nil, ErrBackendUnavailable
	}
	return response, nil
}

func (v *VictoriaLogs) Write(ctx context.Context, events []Event) error {
	if len(events) < 1 || len(events) > 256 {
		return fmt.Errorf("log write batch must contain 1..256 events")
	}
	var body bytes.Buffer
	encoder := json.NewEncoder(&body)
	expected := map[string]map[string]string{}
	for _, event := range events {
		envelope, err := searchEnvelope(event)
		if err != nil {
			return err
		}
		if expected[event.WorkspaceID] == nil {
			expected[event.WorkspaceID] = map[string]string{}
		}
		hash := envelope["search_sha256"].(string)
		if old, ok := expected[event.WorkspaceID][event.EventID]; ok && old != hash {
			return fmt.Errorf("conflicting event identity in log batch")
		}
		expected[event.WorkspaceID][event.EventID] = hash
		if err = encoder.Encode(envelope); err != nil {
			return fmt.Errorf("invalid log write batch")
		}
		if body.Len() > 8<<20 {
			return ErrSearchBudget
		}
	}
	response, err := v.do(ctx, "/insert/jsonline", url.Values{"_stream_fields": {"workspace_id,site,source_id"}}, &body, "application/stream+json")
	if err != nil {
		return err
	}
	_, readErr := io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	response.Body.Close()
	if readErr != nil {
		return ErrBackendUnavailable
	}
	// JSONline may skip a malformed record while returning 2xx. Verify exact
	// masked payload hashes for every scoped ID before claiming store acceptance.
	for workspace, ids := range expected {
		parts := []string{}
		for id, hash := range ids {
			parts = append(parts, "("+exactFilter("event_id", id)+" AND "+exactFilter("search_sha256", hash)+")")
		}
		sort.Strings(parts)
		query := exactFilter("workspace_id", workspace) + " AND (" + strings.Join(parts, " OR ") + ") | uniq by (event_id,search_sha256)"
		verified := false
		for attempt := 0; attempt < 5; attempt++ {
			rows, e := v.queryRows(ctx, query, len(ids)+1, url.Values{})
			if e != nil {
				return e
			}
			seen := map[string]bool{}
			for _, row := range rows {
				if hash, ok := ids[row["event_id"]]; ok && hash == row["search_sha256"] {
					seen[row["event_id"]] = true
				} else {
					return ErrBackendUnavailable
				}
			}
			if len(seen) == len(ids) {
				verified = true
				break
			}
			timer := time.NewTimer(time.Duration(attempt+1) * 100 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ErrBackendUnavailable
			case <-timer.C:
			}
		}
		if !verified {
			return ErrBackendUnavailable
		}
	}
	return nil
}

func (v *VictoriaLogs) queryRows(ctx context.Context, query string, maxRows int, parameters url.Values) ([]map[string]string, error) {
	if parameters == nil {
		parameters = url.Values{}
	}
	parameters.Set("query", "options(allow_partial_response=false,concurrency=1) "+query)
	parameters.Set("timeout", "10s")
	encoded := parameters.Encode()
	response, err := v.do(ctx, "/select/logsql/query", nil, strings.NewReader(encoded), "application/x-www-form-urlencoded")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	maxBytes := v.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = 16 << 20
	}
	reader := &io.LimitedReader{R: response.Body, N: maxBytes + 1}
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 512<<10)
	rows := []map[string]string{}
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		if len(rows) >= maxRows {
			return nil, ErrSearchBudget
		}
		var row map[string]string
		if json.Unmarshal(line, &row) != nil || row == nil {
			return nil, ErrBackendUnavailable
		}
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, ErrBackendUnavailable
	}
	if reader.N <= 0 {
		return nil, ErrSearchBudget
	}
	return rows, nil
}

type searchCursor struct {
	Version   int       `json:"v"`
	Binding   string    `json:"binding"`
	Timestamp time.Time `json:"timestamp"`
	EventID   string    `json:"id"`
}

func searchBinding(request SearchRequest) string {
	copy := request
	copy.Cursor = ""
	copy.Scope.Sites = append([]string(nil), copy.Scope.Sites...)
	sort.Strings(copy.Scope.Sites)
	raw, _ := json.Marshal(copy)
	return payloadHash(raw)
}
func encodeSearchCursor(request SearchRequest, event Event) string {
	raw, _ := json.Marshal(searchCursor{1, searchBinding(request), event.Timestamp, event.EventID})
	return base64.RawURLEncoding.EncodeToString(raw)
}
func decodeSearchCursor(request SearchRequest) (searchCursor, error) {
	var cursor searchCursor
	if len(request.Cursor) > 2048 {
		return cursor, queryError("invalid cursor")
	}
	raw, err := base64.RawURLEncoding.DecodeString(request.Cursor)
	if err != nil {
		return cursor, queryError("invalid cursor")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&cursor) != nil || cursor.Version != 1 || cursor.Binding != searchBinding(request) || !logUUID.MatchString(cursor.EventID) || cursor.Timestamp.Before(request.From) || !cursor.Timestamp.Before(request.To) {
		return cursor, queryError("cursor query or authority changed")
	}
	return cursor, nil
}
func (v *VictoriaLogs) searchFilter(request SearchRequest) (SearchRequest, string, error) {
	scope, err := scopeFilter(request.Scope)
	if err != nil {
		return request, "", err
	}
	query, err := ParseQuery(request.Query)
	if err != nil {
		return request, "", err
	}
	if request.Limit == 0 {
		request.Limit = 100
	}
	if request.Limit < 1 || request.Limit > 200 {
		return request, "", ErrSearchBudget
	}
	if request.From.IsZero() || request.To.IsZero() || !request.From.Before(request.To) {
		return request, "", queryError("explicit valid time window required")
	}
	window := v.MaxSearchWindow
	if window <= 0 {
		window = 31 * 24 * time.Hour
	}
	if request.To.Sub(request.From) > window {
		return request, "", ErrSearchBudget
	}
	if request.AsOf.IsZero() {
		if request.Cursor != "" {
			return request, "", queryError("cursor requires original as_of")
		}
		request.AsOf = time.Now().UTC()
	}
	if request.AsOf.After(time.Now().Add(time.Minute)) {
		return request, "", queryError("as_of is in the future")
	}
	filter := scope + " AND timestamp:>=" + strconv.Quote(request.From.UTC().Format(orderedTimestampLayout)) + " AND timestamp:<" + strconv.Quote(request.To.UTC().Format(orderedTimestampLayout)) + " AND received_timestamp:<=" + strconv.Quote(request.AsOf.UTC().Format(orderedTimestampLayout)) + " AND (" + query.LogsQL(request.CaseSensitive) + ")"
	return request, filter, nil
}
func searchParameters(request SearchRequest) url.Values {
	return url.Values{"start": {request.From.UTC().Format(time.RFC3339Nano)}, "end": {request.To.UTC().Format(time.RFC3339Nano)}}
}

// Keep full event payloads out of the window-wide uniqueness aggregation. On
// retained host history that aggregation can exceed the store's memory budget
// even for a one-event page. Narrow identities first; independently verify the
// exact payload set before exposing any result or advancing its cursor.
func (v *VictoriaLogs) searchPageRows(ctx context.Context, request SearchRequest, filter, direction string) ([]map[string]string, error) {
	limit := request.Limit + 1
	suffix := " | sort by (timestamp,event_order)" + direction + " limit " + strconv.Itoa(limit)
	keys, err := v.queryRows(ctx, filter+" | uniq by (timestamp,event_order,event_id)"+suffix, limit, searchParameters(request))
	if err != nil || len(keys) == 0 {
		return keys, err
	}
	ids := make([]string, 0, len(keys))
	seen := map[string]bool{}
	for _, key := range keys {
		id := key["event_id"]
		at, err := time.Parse(orderedTimestampLayout, key["timestamp"])
		if err != nil || at.UTC().Format(orderedTimestampLayout) != key["timestamp"] || !logUUID.MatchString(id) || seen[id] || key["event_order"] != eventOrder(id) {
			return nil, ErrBackendUnavailable
		}
		seen[id] = true
		ids = append(ids, exactFilter("event_id", id))
	}
	query := filter + " AND (" + strings.Join(ids, " OR ") + ") | uniq by (timestamp,event_order,event_id,_aether_event)" + suffix
	rows, err := v.queryRows(ctx, query, limit, searchParameters(request))
	if err != nil {
		return nil, err
	}
	if len(rows) != len(keys) {
		return nil, ErrBackendUnavailable
	}
	for i, row := range rows {
		for _, field := range []string{"timestamp", "event_order", "event_id"} {
			if row[field] != keys[i][field] {
				return nil, ErrBackendUnavailable
			}
		}
	}
	return rows, nil
}

func (v *VictoriaLogs) Search(ctx context.Context, request SearchRequest) (SearchResult, error) {
	started := time.Now()
	request, filter, err := v.searchFilter(request)
	if err != nil {
		return SearchResult{}, err
	}
	pageFilter := filter
	if request.Cursor != "" {
		cursor, err := decodeSearchCursor(request)
		if err != nil {
			return SearchResult{}, err
		}
		comparison := "<"
		if request.Ascending {
			comparison = ">"
		}
		stamp := strconv.Quote(cursor.Timestamp.UTC().Format(orderedTimestampLayout))
		pageFilter += " AND (timestamp:" + comparison + stamp + " OR (timestamp:=" + stamp + " AND event_order:" + comparison + strconv.Quote(eventOrder(cursor.EventID)) + "))"
	}
	// Validate the cursor before I/O; total means the complete selected window.
	count, err := v.exactCount(ctx, filter, searchParameters(request))
	if err != nil {
		return SearchResult{}, err
	}
	direction := " desc"
	if request.Ascending {
		direction = ""
	}
	rows, err := v.searchPageRows(ctx, request, pageFilter, direction)
	if err != nil {
		return SearchResult{}, err
	}
	result := SearchResult{Events: []Event{}, Count: count, CountExact: true, Complete: len(rows) <= request.Limit, AsOf: request.AsOf}
	seen := map[string]bool{}
	for _, row := range rows {
		event, err := decodeStoredEvent(row, request.Scope)
		if err != nil {
			return SearchResult{}, err
		}
		if seen[event.EventID] {
			return SearchResult{}, ErrBackendUnavailable
		}
		seen[event.EventID] = true
		if event.Timestamp.Before(request.From) || !event.Timestamp.Before(request.To) || event.ReceivedTimestamp.After(request.AsOf) || !mustMatchQuery(request.Query, event, request.CaseSensitive) {
			return SearchResult{}, ErrBackendUnavailable
		}
		if len(result.Events) > 0 {
			previous := result.Events[len(result.Events)-1]
			cmp := compareEvents(previous, event)
			if !request.Ascending && cmp <= 0 || request.Ascending && cmp >= 0 {
				return SearchResult{}, ErrBackendUnavailable
			}
		}
		if len(result.Events) == request.Limit {
			result.NextCursor = encodeSearchCursor(request, result.Events[len(result.Events)-1])
			break
		}
		result.Events = append(result.Events, event)
	}
	result.DurationMS = time.Since(started).Milliseconds()
	return result, nil
}
func compareEvents(a, b Event) int {
	if a.Timestamp.Before(b.Timestamp) {
		return -1
	}
	if a.Timestamp.After(b.Timestamp) {
		return 1
	}
	return strings.Compare(eventOrder(a.EventID), eventOrder(b.EventID))
}
func mustMatchQuery(input string, event Event, cs bool) bool {
	q, err := ParseQuery(input)
	return err == nil && q.Match(event, cs)
}
func decodeStoredEvent(row map[string]string, scope Scope) (Event, error) {
	var event Event
	raw := row["_aether_event"]
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	decoder.DisallowUnknownFields()
	if raw == "" || decoder.Decode(&event) != nil || event.SchemaVersion != 1 || event.EventID != row["event_id"] || event.WorkspaceID != scope.WorkspaceID || event.Timestamp.IsZero() || event.ReceivedTimestamp.IsZero() || !logUUID.MatchString(event.EventID) {
		return event, ErrBackendUnavailable
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		return Event{}, ErrBackendUnavailable
	}
	if len(scope.Sites) > 0 {
		allowed := false
		for _, site := range scope.Sites {
			if event.Site == site {
				allowed = true
			}
		}
		if !allowed {
			return Event{}, ErrBackendUnavailable
		}
	}
	if event.RawMessage != "" || event.RawBase64 != "" {
		return Event{}, ErrBackendUnavailable
	}
	if stamp, exists := row["timestamp"]; exists && stamp != event.Timestamp.UTC().Format(orderedTimestampLayout) {
		return Event{}, ErrBackendUnavailable
	}
	if order, exists := row["event_order"]; exists && order != eventOrder(event.EventID) {
		return Event{}, ErrBackendUnavailable
	}
	return event, nil
}
func (v *VictoriaLogs) exactCount(ctx context.Context, filter string, parameters url.Values) (int, error) {
	rows, err := v.queryRows(ctx, filter+" | uniq by (event_id) | stats count() as total", 1, parameters)
	if err != nil {
		return 0, err
	}
	if len(rows) != 1 {
		return 0, ErrBackendUnavailable
	}
	total, err := strconv.ParseInt(rows[0]["total"], 10, 64)
	if err != nil || total < 0 || uint64(total) > uint64(^uint(0)>>1) {
		return 0, ErrBackendUnavailable
	}
	return int(total), nil
}
func (v *VictoriaLogs) Get(ctx context.Context, scope Scope, id string) (Event, error) {
	filter, err := scopeFilter(scope)
	if err != nil {
		return Event{}, err
	}
	if !logUUID.MatchString(id) {
		return Event{}, ErrEventNotFound
	}
	rows, err := v.queryRows(ctx, filter+" AND "+exactFilter("event_id", id)+" | uniq by (event_id,_aether_event) limit 2", 2, nil)
	if err != nil {
		return Event{}, err
	}
	if len(rows) == 0 {
		return Event{}, ErrEventNotFound
	}
	if len(rows) != 1 {
		return Event{}, ErrBackendUnavailable
	}
	return decodeStoredEvent(rows[0], scope)
}
func (v *VictoriaLogs) Health(ctx context.Context) BackendHealth {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.URL+"/health", nil)
	if err != nil {
		return BackendHealth{Backend: "victorialogs", Detail: "unavailable"}
	}
	request.SetBasicAuth("noc", v.Password)
	response, err := v.Client.Do(request)
	if err != nil {
		return BackendHealth{Backend: "victorialogs", Detail: "unavailable"}
	}
	defer response.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	return BackendHealth{Backend: "victorialogs", Available: response.StatusCode == 200 && err == nil}
}

type Analytics struct {
	TotalEvents      int               `json:"total_events"`
	EventsPerSecond  float64           `json:"events_per_second"`
	CriticalEvents   int               `json:"critical_events"`
	WarningEvents    int               `json:"warning_events"`
	Sources          []AnalyticsCount  `json:"sources"`
	Hosts            []AnalyticsCount  `json:"hosts"`
	Severities       []AnalyticsCount  `json:"severities"`
	Categories       []AnalyticsCount  `json:"categories"`
	Applications     []AnalyticsCount  `json:"applications"`
	SourceIPs        []AnalyticsCount  `json:"source_ips"`
	DestinationIPs   []AnalyticsCount  `json:"destination_ips"`
	Timeline         []AnalyticsBucket `json:"timeline"`
	SeverityTimeline []SeverityBucket  `json:"severity_timeline"`
	Complete         bool              `json:"complete"`
	AsOf             time.Time         `json:"as_of"`
}
type AnalyticsCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}
type AnalyticsBucket struct {
	Timestamp time.Time `json:"timestamp"`
	Count     int       `json:"count"`
}
type SeverityBucket struct {
	Timestamp time.Time `json:"timestamp"`
	Severity  string    `json:"severity"`
	Count     int       `json:"count"`
}

// Analytics uses exact stored-event identities; no sampled rows become totals.
func (v *VictoriaLogs) Analytics(ctx context.Context, request SearchRequest, bucket time.Duration) (Analytics, error) {
	request, filter, err := v.searchFilter(request)
	if err != nil {
		return Analytics{}, err
	}
	if bucket < time.Minute || bucket > 24*time.Hour || request.To.Sub(request.From)/bucket > 500 {
		return Analytics{}, ErrSearchBudget
	}
	out := Analytics{Complete: true, AsOf: request.AsOf, Timeline: []AnalyticsBucket{}, SeverityTimeline: []SeverityBucket{}}
	// One aggregate response owns both the volume and its severity breakdown.
	// A receipt cutoff does not freeze index visibility: older received events
	// can still be indexed between two independent requests during backlog replay.
	severityRows, err := v.queryRows(ctx, filter+" | stats by (_time:"+strconv.FormatInt(int64(bucket/time.Second), 10)+"s,severity) count_uniq(event_id) as total | sort by (_time,severity) limit 4519", 4519, searchParameters(request))
	if err != nil {
		return out, err
	}
	totals := map[time.Time]int{}
	severities := map[string]int{}
	seen := map[string]bool{}
	for _, row := range severityRows {
		stamp, e := time.Parse(time.RFC3339Nano, row["_time"])
		count, e2 := strconv.Atoi(row["total"])
		key := stamp.UTC().Format(time.RFC3339Nano) + "/" + row["severity"]
		if e != nil || e2 != nil || count < 0 || seen[key] || stamp.Before(request.From.Truncate(bucket)) || !stamp.Before(request.To) || !stamp.Equal(stamp.Truncate(bucket)) || out.TotalEvents+count < out.TotalEvents {
			return out, ErrBackendUnavailable
		}
		switch row["severity"] {
		case "emergency", "alert", "critical", "error", "warning", "notice", "info", "debug", "unknown":
		default:
			return out, ErrBackendUnavailable
		}
		seen[key] = true
		totals[stamp] += count
		severities[row["severity"]] += count
		out.TotalEvents += count
		out.SeverityTimeline = append(out.SeverityTimeline, SeverityBucket{Timestamp: stamp, Severity: row["severity"], Count: count})
	}
	for stamp, count := range totals {
		out.Timeline = append(out.Timeline, AnalyticsBucket{Timestamp: stamp, Count: count})
	}
	sort.Slice(out.Timeline, func(i, j int) bool { return out.Timeline[i].Timestamp.Before(out.Timeline[j].Timestamp) })
	out.Severities = []AnalyticsCount{}
	for severity, count := range severities {
		out.Severities = append(out.Severities, AnalyticsCount{Value: severity, Count: count})
	}
	sort.Slice(out.Severities, func(i, j int) bool {
		if out.Severities[i].Count != out.Severities[j].Count {
			return out.Severities[i].Count > out.Severities[j].Count
		}
		return out.Severities[i].Value < out.Severities[j].Value
	})
	out.CriticalEvents = severities["critical"] + severities["alert"] + severities["emergency"]
	out.WarningEvents = severities["warning"]
	out.EventsPerSecond = float64(out.TotalEvents) / request.To.Sub(request.From).Seconds()
	for _, spec := range []struct {
		field  string
		target *[]AnalyticsCount
	}{{"source_name", &out.Sources}, {"hostname", &out.Hosts}, {"event_category", &out.Categories}, {"application", &out.Applications}, {"source_ip", &out.SourceIPs}, {"destination_ip", &out.DestinationIPs}} {
		rows, e := v.queryRows(ctx, filter+" | stats by ("+spec.field+") count_uniq(event_id) as total | sort by (total desc,"+spec.field+") limit 21", 21, searchParameters(request))
		if e != nil {
			return out, e
		}
		*spec.target = []AnalyticsCount{}
		for _, row := range rows {
			count, e := strconv.Atoi(row["total"])
			if e != nil || count < 0 {
				return out, ErrBackendUnavailable
			}
			if len(*spec.target) < 20 {
				*spec.target = append(*spec.target, AnalyticsCount{row[spec.field], count})
			}
		}
	}
	return out, nil
}
