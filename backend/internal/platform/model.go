package platform

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"
)

type Object map[string]any

var ErrNotFound = errors.New("resource not found")
var ErrConflict = errors.New("resource version or state conflicts")
var ErrSeparation = errors.New("a different authorized person must approve this request")
var ErrIdempotency = errors.New("idempotency key reused with different content")
var validID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var Tables = []string{"assets", "services", "alerts", "incidents", "maintenance", "runbooks", "handovers", "connectors", "notifications", "policies", "oncall_schedules", "notification_routes", "inventory_candidates", "monitoring_templates", "asset_service_links", "problems"}

func ID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", s[:8], s[8:12], s[12:16], s[16:20], s[20:])
}
func Token() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func Str(o Object, k string) string { v, _ := o[k].(string); return v }
func Num(o Object, k string) int64 {
	switch n := o[k].(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}
func Stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
func Clone(o Object) Object {
	b, _ := json.Marshal(o)
	var v Object
	_ = json.Unmarshal(b, &v)
	return v
}
func tableOK(table string) bool {
	for _, v := range Tables {
		if v == table {
			return true
		}
	}
	return false
}
func NewObject(now time.Time, data Object) Object {
	o := Clone(data)
	o["id"] = ID()
	o["version"] = int64(1)
	o["created_at"] = Stamp(now)
	o["updated_at"] = Stamp(now)
	return o
}

type Principal struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Username    string       `json:"username"`
	CSRF        string       `json:"csrf_token"`
	Memberships []Membership `json:"workspaces"`
}
type Membership struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Role  string   `json:"role"`
	Sites []string `json:"sites"`
	State string   `json:"state"`
}
type User struct {
	ID, Name, Username, Hash, Issuer, Subject string
	Active                                    bool
}
type Session struct {
	UserID, TokenHash, CSRF string
	Expires                 time.Time
}
type Event struct {
	SchemaVersion int               `json:"schema_version"`
	SourceEventID string            `json:"source_event_id"`
	SourceAssetID string            `json:"source_asset_id"`
	ConditionKey  string            `json:"condition_key"`
	OccurrenceID  string            `json:"occurrence_id"`
	State         string            `json:"state"`
	StateVersion  *int64            `json:"state_version,omitempty"`
	OccurredAt    time.Time         `json:"occurred_at"`
	Severity      string            `json:"severity"`
	SignalKind    string            `json:"signal_kind,omitempty"`
	Summary       string            `json:"summary"`
	Labels        map[string]string `json:"labels,omitempty"`
	Evidence      Object            `json:"evidence,omitempty"`
}
type Receipt struct {
	ID, Workspace, Connector, EventID, Hash, Status, Reason string
	Event                                                   Event
	Created                                                 time.Time
}
type Job struct {
	ID, Workspace, ReceiptID, Owner string
	Generation                      int64
	LeaseUntil, Due                 time.Time
	AcceptedAt                      time.Time
	Attempts                        int
	State                           string
}
type PageOptions struct {
	Limit                                               int
	Cursor, Query, Status, Site, Severity, Acknowledged string
	AllowedSites                                        []string
	AssetID, ServiceID, KnownError                      string
	OwnerID, Priority, RuleID, Group                    string
	Sort, Authority                                     string
}
type Page struct {
	Items      []Object `json:"items"`
	NextCursor string   `json:"next_cursor,omitempty"`
	Sort       string   `json:"sort,omitempty"`
	AsOf       string   `json:"as_of,omitempty"`
}
type Change struct {
	Cursor int64  `json:"cursor"`
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	At     string `json:"at"`
	Site   string `json:"site,omitempty"`
}

type Config struct {
	SentinelAddr, SentinelServerCertFile, SentinelServerKeyFile       string
	SentinelCACertFile, SentinelCAKeyFile                             string
	SentinelJournalDirectory, SentinelStorageKeyFile                  string
	CollectorRepairPublicKeyID                                        string
	CollectorRepairPublicKeyFile                                      string
	Addr, DatabaseURL, MigrationURL, PublicURL, FrontendDir, AuthMode string
	BootstrapUsername, BootstrapPassword, BootstrapSubject            string
	DevReviewerUsername, DevReviewerPassword                          string
	OIDCIssuer, OIDCClientID, OIDCClientSecret                        string
	Dev, Seed, RunWorker                                              bool
}
