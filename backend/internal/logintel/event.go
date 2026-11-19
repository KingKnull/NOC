// Package logintel implements deterministic log collection, search and detection.
package logintel

import (
	"context"
	"time"
)

// Scope is supplied by current application authority, never by event content.
type Scope struct {
	WorkspaceID string   `json:"workspace_id"`
	Sites       []string `json:"sites"`
}

type Event struct {
	SchemaVersion     int            `json:"schema_version"`
	EventID           string         `json:"event_id"`
	Timestamp         time.Time      `json:"timestamp"`
	ObservedTimestamp time.Time      `json:"observed_timestamp"`
	ReceivedTimestamp time.Time      `json:"received_timestamp"`
	WorkspaceID       string         `json:"workspace_id"`
	Site              string         `json:"site"`
	SourceID          string         `json:"source_id"`
	SourceName        string         `json:"source_name"`
	SourceType        string         `json:"source_type"`
	AssetID           string         `json:"asset_id,omitempty"`
	Hostname          string         `json:"hostname"`
	SourceIP          string         `json:"source_ip"`
	DestinationIP     string         `json:"destination_ip,omitempty"`
	TransportPeerIP   string         `json:"transport_peer_ip"`
	Facility          int            `json:"facility"`
	Severity          string         `json:"severity"`
	SeverityCode      int            `json:"severity_code"`
	Priority          int            `json:"priority"`
	Application       string         `json:"application"`
	Service           string         `json:"service,omitempty"`
	ProcessName       string         `json:"process_name,omitempty"`
	ProcessID         string         `json:"process_id,omitempty"`
	UserName          string         `json:"user_name,omitempty"`
	EventCategory     string         `json:"event_category"`
	EventAction       string         `json:"event_action"`
	EventOutcome      string         `json:"event_outcome"`
	EventCode         string         `json:"event_code,omitempty"`
	Message           string         `json:"message"`
	RawMessage        string         `json:"raw_message"`
	RawSHA256         string         `json:"raw_sha256"`
	RawBase64         string         `json:"raw_base64,omitempty"`
	StructuredFields  map[string]any `json:"structured_fields"`
	ParserName        string         `json:"parser_name"`
	ParserVersion     string         `json:"parser_version"`
	ParseStatus       string         `json:"parse_status"`
	IngestionMetadata map[string]any `json:"ingestion_metadata"`
}

type SearchRequest struct {
	Scope         Scope
	Query         string
	From          time.Time
	To            time.Time
	AsOf          time.Time
	Limit         int
	Cursor        string
	CaseSensitive bool
	Ascending     bool
}
type SearchResult struct {
	Events     []Event   `json:"events"`
	NextCursor string    `json:"next_cursor,omitempty"`
	Count      int       `json:"count"`
	CountExact bool      `json:"count_exact"`
	Complete   bool      `json:"complete"`
	AsOf       time.Time `json:"as_of"`
	DurationMS int64     `json:"duration_ms"`
}
type BackendHealth struct {
	Available bool   `json:"available"`
	Backend   string `json:"backend"`
	Detail    string `json:"detail,omitempty"`
}
type Backend interface {
	Write(context.Context, []Event) error
	Search(context.Context, SearchRequest) (SearchResult, error)
	Get(context.Context, Scope, string) (Event, error)
	Health(context.Context) BackendHealth
}
