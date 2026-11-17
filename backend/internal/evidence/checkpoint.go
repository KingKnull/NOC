// Package evidence authenticates bounded retention checkpoints using separately
// provisioned trust. It does not claim local files are immutable storage.
package evidence

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"noc.local/platform/internal/dbschema"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

const MaxBytes = 16 << 20
const MaxRecords = 20000

var UUID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type Record map[string]any
type Workspace struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	State          string `json:"state"`
	Version        int64  `json:"version"`
	ArchivedAt     string `json:"archived_at"`
	RetentionUntil string `json:"retention_until"`
}
type Member struct {
	UserID       string   `json:"user_id"`
	IdentityHash string   `json:"identity_hash"`
	Active       bool     `json:"active"`
	Role         string   `json:"role"`
	Sites        []string `json:"sites"`
}
type Credential struct {
	ConnectorID string `json:"connector_id"`
	Active      bool   `json:"active"`
}
type Payload struct {
	SchemaVersion      int                  `json:"schema_version"`
	DatabaseSchema     int                  `json:"database_schema"`
	InstallationID     string               `json:"installation_id"`
	CaptureID          string               `json:"capture_id"`
	CapturedAt         string               `json:"captured_at"`
	CapturedBy         string               `json:"captured_by"`
	Reason             string               `json:"reason"`
	SourceCursor       int64                `json:"source_cursor"`
	Workspace          Workspace            `json:"workspace"`
	Members            []Member             `json:"members"`
	Credentials        []Credential         `json:"credentials"`
	Policies           []Record             `json:"policies"`
	Holds              []Record             `json:"holds"`
	Runs               []Record             `json:"runs"`
	History            []Record             `json:"history"`
	Ledger             []Record             `json:"ledger"`
	TopologyConnectors *[]TopologyConnector `json:"topology_connectors,omitempty"`
}
type Source struct {
	SchemaVersion int     `json:"schema_version"`
	Kind          string  `json:"kind"`
	PayloadSHA256 string  `json:"payload_sha256"`
	Payload       Payload `json:"payload"`
}
type Envelope struct {
	SchemaVersion int             `json:"schema_version"`
	Kind          string          `json:"kind"`
	KeyID         string          `json:"key_id"`
	SignedAt      string          `json:"signed_at"`
	PayloadSHA256 string          `json:"payload_sha256"`
	Payload       json.RawMessage `json:"payload"`
	Signature     string          `json:"signature"`
}
type Verified struct {
	Payload        Payload `json:"payload"`
	PayloadSHA256  string  `json:"payload_sha256"`
	EnvelopeSHA256 string  `json:"envelope_sha256"`
	KeyID          string  `json:"key_id"`
	SignedAt       string  `json:"signed_at"`
	checkpoint     []byte
	publicKey      ed25519.PublicKey
}

// AuthenticatedCheckpoint returns a copy of the original signed bytes only for
// values produced by Verify. Changes to exported metadata cannot grant a
// commissioning operation the provenance of an earlier verified payload.
func (v Verified) AuthenticatedCheckpoint() ([]byte, error) {
	if len(v.checkpoint) == 0 || len(v.publicKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("signature-verified checkpoint provenance required")
	}
	bound, err := Verify(v.checkpoint, v.publicKey, v.EnvelopeSHA256, time.Now())
	if err != nil {
		return nil, err
	}
	a, err := Canonical(v.Payload)
	if err != nil {
		return nil, err
	}
	b, err := Canonical(bound.Payload)
	if err != nil || string(a) != string(b) || v.PayloadSHA256 != bound.PayloadSHA256 || v.KeyID != bound.KeyID || v.SignedAt != bound.SignedAt {
		return nil, fmt.Errorf("verified checkpoint metadata changed")
	}
	return append([]byte{}, v.checkpoint...), nil
}

var Fields = map[string][]string{
	"policies": {"id", "version", "created_at", "updated_at", "name", "reason", "state", "definition", "definition_hash", "base_policy_id", "requester_id", "approved_by", "approved_at", "review_reason"},
	"holds":    {"id", "version", "created_at", "updated_at", "target_kind", "target_id", "case_ref", "reason", "state", "placed_by", "placed_at", "release_reason", "release_requested_by", "release_requested_at", "release_hash", "released_by", "released_at", "review_reason"},
	"runs":     {"id", "version", "created_at", "updated_at", "state", "reason", "requester_id", "policy_id", "policy_version", "manifest", "manifest_hash", "approved_by", "approved_hash", "approved_at", "review_reason", "executed_at", "execution_reason", "ledger_id"},
	"history":  {"id", "sequence", "actor_id", "actor", "action", "resource_id", "resource_version", "recorded_at", "state", "definition_hash", "manifest_hash", "target_kind", "target_id", "reason", "release_reason", "review_reason", "execution_reason", "ledger_id"},
	"ledger":   {"id", "sequence", "run_id", "manifest_hash", "executed_by", "executed_at", "batch_count", "item_count", "previous_hash", "ledger_hash", "operation", "execution_reason"},
}

func Text(r Record, key string) string { v, _ := r[key].(string); return v }
func integer(r Record, key string, min, max int64) bool {
	v, exists := r[key]
	if !exists {
		return false
	}
	var n int64
	switch value := v.(type) {
	case json.Number:
		parsed, err := value.Int64()
		if err != nil {
			return false
		}
		n = parsed
	case int64:
		n = value
	case int:
		n = int64(value)
	case float64:
		n = int64(value)
		if value != float64(n) {
			return false
		}
	default:
		return false
	}
	return n >= min && n <= max
}
func Number(r Record, key string) int64 {
	switch n := r[key].(type) {
	case json.Number:
		v, _ := n.Int64()
		return v
	case int64:
		return n
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return 0
}
func Hash(raw []byte) string { v := sha256.Sum256(raw); return hex.EncodeToString(v[:]) }
func Canonical(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var decoded any
	if err = Strict(raw, &decoded); err != nil {
		return nil, err
	}
	return json.Marshal(decoded)
}
func Project(section string, r Record) Record {
	out := Record{}
	for _, key := range Fields[section] {
		if value, ok := r[key]; ok {
			out[key] = value
		}
	}
	return out
}
func IdentityHash(issuer, subject string) string {
	raw, _ := json.Marshal([]string{issuer, subject})
	return Hash(raw)
}

// Duplicate-key rejection applies recursively before typed decoding; signatures
// must not bless ambiguous JSON that consumers interpret differently.
func Strict(raw []byte, out any) error {
	if len(raw) > MaxBytes {
		return fmt.Errorf("evidence exceeds 16 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := walk(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("evidence requires one JSON value")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	d.DisallowUnknownFields()
	return d.Decode(out)
}
func walk(d *json.Decoder, depth int) error {
	if depth > 50 {
		return fmt.Errorf("evidence nesting exceeds bound")
	}
	token, err := d.Token()
	if err != nil {
		return err
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return nil
	}
	switch delimiter {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			keyToken, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok || seen[key] {
				return fmt.Errorf("duplicate or invalid evidence field")
			}
			seen[key] = true
			if err = walk(d, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for d.More() {
			if err = walk(d, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("invalid JSON container")
	}
	_, err = d.Token()
	return err
}
func checkKeys(row Record, allowed []string) error {
	known := map[string]bool{}
	for _, k := range allowed {
		known[k] = true
	}
	for k := range row {
		if !known[k] {
			return fmt.Errorf("unsupported evidence field %s", k)
		}
	}
	return nil
}
func nested(row Record, key string) Record {
	switch v := row[key].(type) {
	case map[string]any:
		return Record(v)
	case Record:
		return v
	}
	return nil
}
func array(row Record, key string) []Record {
	raw, _ := json.Marshal(row[key])
	var out []Record
	_ = Strict(raw, &out)
	return out
}
func in(value string, values ...string) bool {
	for _, v := range values {
		if value == v {
			return true
		}
	}
	return false
}
func clock(value string) bool { _, err := time.Parse(time.RFC3339Nano, value); return err == nil }
func (p Payload) Validate() error {
	if (p.SchemaVersion != 1 && p.SchemaVersion != 2) || !dbschema.CheckpointSupported(p.DatabaseSchema) || !UUID.MatchString(p.InstallationID) || !UUID.MatchString(p.CaptureID) || !UUID.MatchString(p.CapturedBy) || !clock(p.CapturedAt) || strings.TrimSpace(p.Reason) == "" || len(p.Reason) > 4000 || p.SourceCursor < 0 {
		return fmt.Errorf("invalid checkpoint identity/schema/time/reason")
	}
	if !UUID.MatchString(p.Workspace.ID) || p.Workspace.Version < 1 || !in(p.Workspace.State, "active", "suspended", "archived") || len(p.Workspace.Name) > 256 {
		return fmt.Errorf("invalid checkpoint workspace")
	}
	if p.Workspace.State == "archived" && (!clock(p.Workspace.ArchivedAt) || !clock(p.Workspace.RetentionUntil)) {
		return fmt.Errorf("archived workspace requires retained floor")
	}
	count := len(p.Members) + len(p.Credentials) + len(p.Policies) + len(p.Holds) + len(p.Runs) + len(p.History) + len(p.Ledger) + TopologyRecordCount(p.TopologyConnectors)
	if count > MaxRecords {
		return fmt.Errorf("checkpoint exceeds 20000 records; complete export required")
	}
	ids := map[string]bool{}
	for _, m := range p.Members {
		if !UUID.MatchString(m.UserID) || !digestPattern.MatchString(m.IdentityHash) || ids[m.UserID] || !in(m.Role, "admin", "lead", "engineer", "operator", "auditor", "viewer") || m.Sites == nil || len(m.Sites) > 100 {
			return fmt.Errorf("invalid/duplicate access baseline")
		}
		ids[m.UserID] = true
		sites := map[string]bool{}
		for _, site := range m.Sites {
			if strings.TrimSpace(site) == "" || len(site) > 256 || sites[site] {
				return fmt.Errorf("invalid/duplicate baseline site")
			}
			sites[site] = true
		}
	}
	captureAuthorized := false
	for _, m := range p.Members {
		if m.UserID == p.CapturedBy && m.Active && m.Role == "admin" && len(m.Sites) == 0 {
			captureAuthorized = true
		}
	}
	if !captureAuthorized {
		return fmt.Errorf("capture requires retained whole-workspace administrator baseline")
	}
	if err := validateTopologyPayload(p); err != nil {
		return err
	}
	ids = map[string]bool{}
	for _, c := range p.Credentials {
		if !UUID.MatchString(c.ConnectorID) || ids[c.ConnectorID] {
			return fmt.Errorf("invalid/duplicate connector baseline")
		}
		ids[c.ConnectorID] = true
	}
	groups := map[string][]Record{"policies": p.Policies, "holds": p.Holds, "runs": p.Runs, "history": p.History, "ledger": p.Ledger}
	policies := map[string]Record{}
	runs := map[string]Record{}
	for _, section := range []string{"policies", "holds", "runs", "history", "ledger"} {
		ids = map[string]bool{}
		for _, r := range groups[section] {
			if err := checkKeys(r, Fields[section]); err != nil {
				return err
			}
			if !UUID.MatchString(Text(r, "id")) || ids[Text(r, "id")] {
				return fmt.Errorf("invalid/duplicate %s identity", section)
			}
			ids[Text(r, "id")] = true
			if section != "history" && section != "ledger" && !integer(r, "version", 1, 1<<62) {
				return fmt.Errorf("invalid control version")
			}
			if section != "history" && section != "ledger" && (!clock(Text(r, "created_at")) || !clock(Text(r, "updated_at")) || strings.TrimSpace(Text(r, "reason")) == "") {
				return fmt.Errorf("control admission/update/reason evidence missing")
			}
			switch section {
			case "policies":
				if err := validatePolicy(r); err != nil {
					return err
				}
				policies[Text(r, "id")] = r
			case "holds":
				if !in(Text(r, "state"), "active", "release_requested", "released") || !in(Text(r, "target_kind"), "workspace", "asset", "incident", "problem", "inventory_snapshot") || !UUID.MatchString(Text(r, "target_id")) || !UUID.MatchString(Text(r, "placed_by")) {
					return fmt.Errorf("invalid hold evidence")
				}
				if Text(r, "target_kind") == "workspace" && Text(r, "target_id") != p.Workspace.ID {
					return fmt.Errorf("hold workspace mismatch")
				}
				if Text(r, "state") == "release_requested" && !digestPattern.MatchString(Text(r, "release_hash")) {
					return fmt.Errorf("release review fingerprint missing")
				}
				if strings.TrimSpace(Text(r, "case_ref")) == "" || !clock(Text(r, "placed_at")) {
					return fmt.Errorf("hold placement provenance missing")
				}
				if in(Text(r, "state"), "release_requested", "released") {
					if !UUID.MatchString(Text(r, "release_requested_by")) || !clock(Text(r, "release_requested_at")) || strings.TrimSpace(Text(r, "release_reason")) == "" {
						return fmt.Errorf("hold release request evidence missing")
					}
					raw, _ := Canonical(Record{"hold_id": Text(r, "id"), "target_kind": Text(r, "target_kind"), "target_id": Text(r, "target_id"), "release_reason": Text(r, "release_reason"), "requester_id": Text(r, "release_requested_by")})
					if Hash(raw) != Text(r, "release_hash") {
						return fmt.Errorf("hold release fingerprint mismatch")
					}
					if Text(r, "state") == "released" && (!UUID.MatchString(Text(r, "released_by")) || Text(r, "released_by") == Text(r, "release_requested_by") || !clock(Text(r, "released_at"))) {
						return fmt.Errorf("independent hold release missing")
					}
				}
			case "runs":
				if err := validateRun(r); err != nil {
					return err
				}
				if policies[Text(r, "policy_id")] == nil || Text(policies[Text(r, "policy_id")], "definition_hash") != Text(nested(r, "manifest"), "policy_definition_hash") {
					return fmt.Errorf("cleanup policy missing from complete checkpoint")
				}
				runs[Text(r, "id")] = r
			case "history":
				if !integer(r, "sequence", 1, 1<<62) || !clock(Text(r, "recorded_at")) || !UUID.MatchString(Text(r, "actor_id")) {
					return fmt.Errorf("invalid control history")
				}
			case "ledger":
				if err := validateLedger(p.Workspace.ID, r, runs); err != nil {
					return err
				}
			}
		}
	}
	if err := sequence(p.History, false); err != nil {
		return err
	}
	if err := sequence(p.Ledger, true); err != nil {
		return err
	}
	ledgerRuns := map[string]bool{}
	for _, r := range p.Ledger {
		if ledgerRuns[Text(r, "run_id")] {
			return fmt.Errorf("duplicate deletion run")
		}
		ledgerRuns[Text(r, "run_id")] = true
	}
	for id, r := range runs {
		if Text(r, "state") == "executed" && !ledgerRuns[id] {
			return fmt.Errorf("executed cleanup ledger missing")
		}
	}
	raw, err := Canonical(p)
	if err != nil {
		return err
	}
	if len(raw) > MaxBytes-4096 {
		return fmt.Errorf("complete checkpoint exceeds package bound")
	}
	return nil
}
func validatePolicy(r Record) error {
	if !in(Text(r, "state"), "draft", "approved", "superseded", "withdrawn") {
		return fmt.Errorf("invalid retention policy state")
	}
	d := nested(r, "definition")
	if !UUID.MatchString(Text(r, "requester_id")) {
		return fmt.Errorf("policy requester evidence missing")
	}
	if err := checkKeys(d, []string{"data_owner_id", "effective_at", "inventory_payload_days", "monitoring_evidence_days", "operational_evidence_days", "audit_days", "backup_days"}); err != nil {
		return err
	}
	if !UUID.MatchString(Text(d, "data_owner_id")) || !clock(Text(d, "effective_at")) {
		return fmt.Errorf("invalid policy definition")
	}
	if in(Text(r, "state"), "approved", "superseded") && (Text(r, "approved_by") != Text(d, "data_owner_id") || Text(r, "approved_by") == Text(r, "requester_id") || !clock(Text(r, "approved_at"))) {
		return fmt.Errorf("independent designated data-owner approval missing")
	}
	for _, key := range []string{"inventory_payload_days", "monitoring_evidence_days", "operational_evidence_days", "audit_days", "backup_days"} {
		if !integer(d, key, 1, 3650) {
			return fmt.Errorf("invalid policy retention tier")
		}
	}
	raw, err := Canonical(d)
	if err != nil || Text(r, "definition_hash") != Hash(raw) {
		return fmt.Errorf("policy definition fingerprint mismatch")
	}
	return nil
}
func validateRun(r Record) error {
	if !in(Text(r, "state"), "draft", "approved", "executed", "cancelled") || !UUID.MatchString(Text(r, "requester_id")) || !UUID.MatchString(Text(r, "policy_id")) || !integer(r, "policy_version", 1, 1<<62) {
		return fmt.Errorf("invalid cleanup run")
	}
	m := nested(r, "manifest")
	if err := checkKeys(m, []string{"operation", "policy_id", "policy_version", "policy_definition_hash", "created_at", "expires_at", "cutoff", "snapshots", "batch_count", "item_count"}); err != nil {
		return err
	}
	if Text(m, "operation") != "inventory_payload_compaction" || Text(m, "policy_id") != Text(r, "policy_id") || Number(m, "policy_version") != Number(r, "policy_version") || !clock(Text(m, "created_at")) || !clock(Text(m, "expires_at")) || !clock(Text(m, "cutoff")) {
		return fmt.Errorf("invalid cleanup manifest")
	}
	snapshots := array(m, "snapshots")
	if len(snapshots) < 1 || len(snapshots) > 10 {
		return fmt.Errorf("invalid snapshot cohort size")
	}
	ids := map[string]bool{}
	batches, items := int64(0), int64(0)
	for _, s := range snapshots {
		if err := checkKeys(s, []string{"snapshot_id", "connector_id", "state", "completed_at", "batches"}); err != nil {
			return err
		}
		id := Text(s, "snapshot_id")
		if !UUID.MatchString(id) || !UUID.MatchString(Text(s, "connector_id")) || ids[id] || !in(Text(s, "state"), "completed", "stale", "abandoned") || !clock(Text(s, "completed_at")) {
			return fmt.Errorf("invalid snapshot evidence")
		}
		ids[id] = true
		seen := map[int64]bool{}
		rows := array(s, "batches")
		if len(rows) < 1 || len(rows) > 250 {
			return fmt.Errorf("invalid batch cohort")
		}
		for _, b := range rows {
			if err := checkKeys(b, []string{"batch_index", "payload_hash", "item_count"}); err != nil {
				return err
			}
			index, n := Number(b, "batch_index"), Number(b, "item_count")
			if !integer(b, "batch_index", 0, 249) || seen[index] || !integer(b, "item_count", 0, 100) || !digestPattern.MatchString(Text(b, "payload_hash")) {
				return fmt.Errorf("invalid batch replay proof")
			}
			seen[index] = true
			batches++
			items += n
		}
	}
	if batches > 1000 || Number(m, "batch_count") != batches || Number(m, "item_count") != items {
		return fmt.Errorf("cleanup cohort counts mismatch")
	}
	if !integer(m, "batch_count", 1, 1000) || !integer(m, "item_count", 0, 100000) {
		return fmt.Errorf("invalid manifest counts")
	}
	created, _ := time.Parse(time.RFC3339Nano, Text(m, "created_at"))
	expires, _ := time.Parse(time.RFC3339Nano, Text(m, "expires_at"))
	cutoff, _ := time.Parse(time.RFC3339Nano, Text(m, "cutoff"))
	if !expires.After(created) || expires.After(created.Add(30*time.Minute)) || cutoff.After(created) {
		return fmt.Errorf("invalid original cleanup review interval")
	}
	raw, err := Canonical(m)
	if err != nil || Text(r, "manifest_hash") != Hash(raw) {
		return fmt.Errorf("cleanup manifest fingerprint mismatch")
	}
	if in(Text(r, "state"), "approved", "executed") && (Text(r, "approved_hash") != Text(r, "manifest_hash") || !UUID.MatchString(Text(r, "approved_by")) || Text(r, "approved_by") == Text(r, "requester_id")) {
		return fmt.Errorf("independent cleanup review missing")
	}
	if in(Text(r, "state"), "approved", "executed") && !clock(Text(r, "approved_at")) {
		return fmt.Errorf("cleanup approval clock missing")
	}
	if Text(r, "state") == "executed" && (!clock(Text(r, "executed_at")) || strings.TrimSpace(Text(r, "execution_reason")) == "") {
		return fmt.Errorf("cleanup execution provenance missing")
	}
	return nil
}
func validateLedger(ws string, r Record, runs map[string]Record) error {
	run := runs[Text(r, "run_id")]
	if run == nil || Text(run, "state") != "executed" || Text(run, "ledger_id") != Text(r, "id") || Text(run, "manifest_hash") != Text(r, "manifest_hash") || Text(run, "approved_by") != Text(r, "executed_by") || Text(r, "operation") != "inventory_payload_compaction" || !clock(Text(r, "executed_at")) {
		return fmt.Errorf("deletion ledger provenance mismatch")
	}
	m := nested(run, "manifest")
	if Number(r, "batch_count") != Number(m, "batch_count") || Number(r, "item_count") != Number(m, "item_count") {
		return fmt.Errorf("ledger counts mismatch")
	}
	expected := Hash([]byte(fmt.Sprintf("%d:%s:%s:%s:%s:%s", Number(r, "sequence"), ws, Text(r, "run_id"), Text(r, "manifest_hash"), Text(r, "executed_by"), Text(r, "previous_hash"))))
	if Text(r, "ledger_hash") != expected {
		return fmt.Errorf("ledger chain digest mismatch")
	}
	return nil
}
func sequence(rows []Record, ledger bool) error {
	ordered := append([]Record{}, rows...)
	sort.Slice(ordered, func(i, j int) bool { return Number(ordered[i], "sequence") < Number(ordered[j], "sequence") })
	previous := ""
	for i, r := range ordered {
		if Number(r, "sequence") != int64(i+1) {
			return fmt.Errorf("incomplete or duplicate evidence sequence")
		}
		if ledger {
			if Text(r, "previous_hash") != previous {
				return fmt.Errorf("deletion chain predecessor mismatch")
			}
			previous = Text(r, "ledger_hash")
		}
	}
	return nil
}
func NewSource(p Payload) (Source, error) {
	if err := p.Validate(); err != nil {
		return Source{}, err
	}
	raw, err := Canonical(p)
	return Source{1, "noc.retention-source", Hash(raw), p}, err
}
func ParseSource(raw []byte) (Source, error) {
	var s Source
	if err := Strict(raw, &s); err != nil {
		return s, err
	}
	if s.SchemaVersion != 1 || s.Kind != "noc.retention-source" {
		return s, fmt.Errorf("unsupported evidence source")
	}
	if err := s.Payload.Validate(); err != nil {
		return s, err
	}
	payload, err := Canonical(s.Payload)
	if err != nil || Hash(payload) != s.PayloadSHA256 {
		return s, fmt.Errorf("source payload fingerprint mismatch")
	}
	return s, nil
}
func message(e Envelope) []byte {
	return []byte("noc/evidence-checkpoint/v1\n" + e.Kind + "\n" + e.KeyID + "\n" + e.SignedAt + "\n" + e.PayloadSHA256)
}
func Seal(source Source, key ed25519.PrivateKey, now time.Time) ([]byte, error) {
	if len(key) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("Ed25519 private key required")
	}
	raw, err := Canonical(source)
	if err != nil {
		return nil, err
	}
	source, err = ParseSource(raw)
	if err != nil {
		return nil, err
	}
	captured, _ := time.Parse(time.RFC3339Nano, source.Payload.CapturedAt)
	if captured.After(now.Add(5 * time.Minute)) {
		return nil, fmt.Errorf("source capture clock is ahead of signer")
	}
	payload, _ := Canonical(source.Payload)
	pub := key.Public().(ed25519.PublicKey)
	e := Envelope{SchemaVersion: 1, Kind: "noc.retention-checkpoint", KeyID: Hash(pub), SignedAt: now.UTC().Format(time.RFC3339Nano), PayloadSHA256: source.PayloadSHA256, Payload: payload}
	e.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, message(e)))
	return json.Marshal(e)
}
func Verify(raw []byte, key ed25519.PublicKey, expectedEnvelopeHash string, now time.Time) (Verified, error) {
	var v Verified
	if len(key) != ed25519.PublicKeySize {
		return v, fmt.Errorf("Ed25519 public key required")
	}
	if !digestPattern.MatchString(expectedEnvelopeHash) || Hash(raw) != expectedEnvelopeHash {
		return v, fmt.Errorf("independently expected checkpoint digest mismatch")
	}
	var e Envelope
	if err := Strict(raw, &e); err != nil {
		return v, err
	}
	if e.SchemaVersion != 1 || e.Kind != "noc.retention-checkpoint" || e.KeyID != Hash(key) {
		return v, fmt.Errorf("unsupported checkpoint kind or trusted key")
	}
	signature, err := base64.StdEncoding.DecodeString(e.Signature)
	if err != nil || !ed25519.Verify(key, message(e), signature) {
		return v, fmt.Errorf("checkpoint signature verification failed")
	}
	var p Payload
	if err = Strict(e.Payload, &p); err != nil {
		return v, err
	}
	if err = p.Validate(); err != nil {
		return v, err
	}
	canonical, err := Canonical(p)
	if err != nil || Hash(canonical) != e.PayloadSHA256 {
		return v, fmt.Errorf("checkpoint payload digest mismatch")
	}
	signed, err := time.Parse(time.RFC3339Nano, e.SignedAt)
	captured, _ := time.Parse(time.RFC3339Nano, p.CapturedAt)
	if err != nil || signed.After(now.Add(5*time.Minute)) || captured.After(signed.Add(5*time.Minute)) {
		return v, fmt.Errorf("invalid checkpoint clocks")
	}
	return Verified{Payload: p, PayloadSHA256: e.PayloadSHA256, EnvelopeSHA256: expectedEnvelopeHash, KeyID: e.KeyID, SignedAt: e.SignedAt, checkpoint: append([]byte{}, raw...), publicKey: append(ed25519.PublicKey{}, key...)}, nil
}
func Read(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > MaxBytes {
		return nil, fmt.Errorf("evidence must be a bounded regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if len(raw) > MaxBytes {
		return nil, fmt.Errorf("evidence exceeds bound")
	}
	return raw, err
}
func Write(path string, raw []byte) error {
	if len(raw) > MaxBytes {
		return fmt.Errorf("evidence exceeds bound")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".noc-evidence-*")
	if err != nil {
		return err
	}
	temp := f.Name()
	defer os.Remove(temp)
	defer f.Close()
	if _, err = f.Write(raw); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Link(temp, path); err != nil {
		return err
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
func PrivateKey(path string) (ed25519.PrivateKey, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("private signing key must exclude group/other permissions")
	}
	raw, err := Read(path)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(raw)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, fmt.Errorf("invalid signing key PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("Ed25519 private key required")
	}
	return key, nil
}
func PublicKey(path string) (ed25519.PublicKey, error) {
	raw, err := Read(path)
	if err != nil {
		return nil, err
	}
	block, rest := pem.Decode(raw)
	if block == nil || len(bytes.TrimSpace(rest)) != 0 {
		return nil, fmt.Errorf("invalid trust key PEM")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("Ed25519 public key required")
	}
	return key, nil
}
