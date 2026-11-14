package logintel

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	platformEvidence "noc.local/platform/internal/evidence"
)

const MaxEvidenceBytes = 16 << 20
const MaxEvidenceEvents = 100
const evidenceFormat = "noc/log-evidence/v1"

type AcquisitionMetadata struct {
	InstallationID   string    `json:"installation_id"`
	ActorID          string    `json:"actor_id"`
	CaseID           string    `json:"case_id"`
	Reason           string    `json:"reason"`
	CustodyReference string    `json:"custody_reference"`
	Query            string    `json:"query"`
	From             time.Time `json:"from"`
	To               time.Time `json:"to"`
	AsOf             time.Time `json:"as_of"`
	AcquiredAt       time.Time `json:"acquired_at"`
	ExpectedEventIDs []string  `json:"expected_event_ids"`
}
type EvidenceEntry struct {
	Ordinal           string `json:"ordinal"`
	EventID           string `json:"event_id"`
	SourceID          string `json:"source_id"`
	Site              string `json:"site"`
	Timestamp         string `json:"timestamp"`
	ReceivedTimestamp string `json:"received_timestamp"`
	ParserName        string `json:"parser_name"`
	ParserVersion     string `json:"parser_version"`
	RawSHA256         string `json:"raw_sha256"`
	NormalizedSHA256  string `json:"normalized_sha256"`
	RawBytes          string `json:"raw_bytes"`
	NormalizedBytes   string `json:"normalized_bytes"`
	PreviousHash      string `json:"previous_hash"`
	EntryHash         string `json:"entry_hash"`
}
type CustodyRecord struct {
	Sequence      string `json:"sequence"`
	Action        string `json:"action"`
	ActorID       string `json:"actor_id"`
	Timestamp     string `json:"timestamp"`
	Reason        string `json:"reason"`
	Reference     string `json:"reference"`
	ContentSHA256 string `json:"content_sha256"`
	PreviousHash  string `json:"previous_hash"`
	Hash          string `json:"hash"`
}
type EvidenceManifest struct {
	Format           string          `json:"format"`
	Canonicalization string          `json:"canonicalization"`
	InstallationID   string          `json:"installation_id"`
	WorkspaceID      string          `json:"workspace_id"`
	AcquisitionID    string          `json:"acquisition_id"`
	CaseID           string          `json:"case_id"`
	ActorID          string          `json:"actor_id"`
	Reason           string          `json:"reason"`
	CustodyReference string          `json:"custody_reference"`
	CapturedAt       string          `json:"captured_at"`
	Query            string          `json:"query"`
	From             string          `json:"from"`
	To               string          `json:"to"`
	AsOf             string          `json:"as_of"`
	AllowedSites     []string        `json:"allowed_sites"`
	Completeness     string          `json:"completeness"`
	ExpectedCount    string          `json:"expected_count"`
	EventCount       string          `json:"event_count"`
	OriginalBytes    string          `json:"original_bytes"`
	NormalizedBytes  string          `json:"normalized_bytes"`
	InventorySHA256  string          `json:"inventory_sha256"`
	CensusSHA256     string          `json:"census_sha256"`
	Entries          []EvidenceEntry `json:"entries"`
	Custody          []CustodyRecord `json:"custody"`
}
type EvidenceRecord struct {
	EventID          string `json:"event_id"`
	OriginalBase64   string `json:"original_base64"`
	NormalizedBase64 string `json:"normalized_base64"`
}
type EvidenceBundle struct {
	Manifest       EvidenceManifest `json:"manifest"`
	ManifestSHA256 string           `json:"manifest_sha256"`
	Records        []EvidenceRecord `json:"records"`
}
type EvidenceVerification struct {
	State               string   `json:"state"`
	ManifestSHA256      string   `json:"manifest_sha256"`
	InventorySHA256     string   `json:"inventory_sha256"`
	EventCount          int      `json:"event_count"`
	ContentIntegrity    bool     `json:"content_integrity"`
	OrderComplete       bool     `json:"order_complete"`
	OriginalsComplete   bool     `json:"originals_complete"`
	InputCensusVerified bool     `json:"input_census_verified"`
	SignatureVerified   bool     `json:"signature_verified"`
	SourceTruthVerified bool     `json:"source_truth_verified"`
	Limitations         []string `json:"limitations"`
}
type SignedEvidence struct {
	Context         string         `json:"context"`
	Format          string         `json:"format"`
	InstallationID  string         `json:"installation_id"`
	WorkspaceID     string         `json:"workspace_id"`
	AcquisitionID   string         `json:"acquisition_id"`
	ManifestSHA256  string         `json:"manifest_sha256"`
	InventorySHA256 string         `json:"inventory_sha256"`
	SignedAt        string         `json:"signed_at"`
	KeyID           string         `json:"key_id"`
	Signature       string         `json:"signature"`
	Bundle          EvidenceBundle `json:"bundle"`
}

// The manifest schema deliberately uses strings for all integer quantities.
// Its supported JCS values are strings, booleans, null, arrays and objects;
// numeric metadata is rejected instead of approximating ECMAScript rounding.
func canonicalLogJSON(value any) ([]byte, error) {
	if !evidenceStringsValid(reflect.ValueOf(value), 0) {
		return nil, fmt.Errorf("invalid UTF-8 evidence metadata")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var decoded any
	if err = protectedJSONLimit(raw, &decoded,max(200000,len(raw)/8)); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	var write func(any) error
	quote := func(text string) error {
		if !utf8.ValidString(text) {
			return fmt.Errorf("invalid UTF-8 evidence metadata")
		}
		var b bytes.Buffer
		encoder := json.NewEncoder(&b)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(text); err != nil {
			return err
		}
		quoted := strings.TrimSuffix(b.String(), "\n")
		quoted = strings.ReplaceAll(quoted, `\u2028`, "\u2028")
		quoted = strings.ReplaceAll(quoted, `\u2029`, "\u2029")
		out.WriteString(quoted)
		return nil
	}
	write = func(v any) error {
		switch x := v.(type) {
		case nil:
			out.WriteString("null")
		case bool:
			if x {
				out.WriteString("true")
			} else {
				out.WriteString("false")
			}
		case string:
			return quote(x)
		case []any:
			out.WriteByte('[')
			for i, element := range x {
				if i > 0 {
					out.WriteByte(',')
				}
				if err := write(element); err != nil {
					return err
				}
			}
			out.WriteByte(']')
		case map[string]any:
			keys := make([]string, 0, len(x))
			for key := range x {
				keys = append(keys, key)
			}
			sort.Slice(keys, func(i, j int) bool {
				a, b := utf16.Encode([]rune(keys[i])), utf16.Encode([]rune(keys[j]))
				for n := 0; n < len(a) && n < len(b); n++ {
					if a[n] != b[n] {
						return a[n] < b[n]
					}
				}
				return len(a) < len(b)
			})
			out.WriteByte('{')
			for i, key := range keys {
				if i > 0 {
					out.WriteByte(',')
				}
				if err := quote(key); err != nil {
					return err
				}
				out.WriteByte(':')
				if err := write(x[key]); err != nil {
					return err
				}
			}
			out.WriteByte('}')
		default:
			return fmt.Errorf("evidence manifest numeric values must be canonical decimal strings")
		}
		return nil
	}
	if err = write(decoded); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func evidenceStringsValid(value reflect.Value, depth int) bool {
	if depth > 24 {
		return false
	}
	if !value.IsValid() {
		return true
	}
	switch value.Kind() {
	case reflect.String:
		return utf8.ValidString(value.String())
	case reflect.Interface, reflect.Pointer:
		if value.IsNil() {
			return true
		}
		return evidenceStringsValid(value.Elem(), depth+1)
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).PkgPath == "" && !evidenceStringsValid(value.Field(i), depth+1) {
				return false
			}
		}
	case reflect.Array, reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			if !evidenceStringsValid(value.Index(i), depth+1) {
				return false
			}
		}
	case reflect.Map:
		iterator := value.MapRange()
		for iterator.Next() {
			if !evidenceStringsValid(iterator.Key(), depth+1) || !evidenceStringsValid(iterator.Value(), depth+1) {
				return false
			}
		}
	}
	return true
}

func evidenceScopeAllowed(scope Scope, manifest EvidenceManifest) bool {
	if scope.WorkspaceID != manifest.WorkspaceID {
		return false
	}
	if len(scope.Sites) == 0 {
		return true
	}
	if len(manifest.AllowedSites) == 0 {
		return false
	}
	for _, declared := range manifest.AllowedSites {
		allowed := false
		for _, site := range scope.Sites {
			if site == declared {
				allowed = true
			}
		}
		if !allowed {
			return false
		}
	}
	for _, entry := range manifest.Entries {
		if !scopedEvent(scope, Event{WorkspaceID: manifest.WorkspaceID, Site: entry.Site}) {
			return false
		}
	}
	return true
}
func evidenceHash(raw []byte) string { hash := sha256.Sum256(raw); return hex.EncodeToString(hash[:]) }
func evidenceStamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(orderedTimestampLayout)
}
func manifestDigest(manifest EvidenceManifest) (string, error) {
	raw, err := canonicalLogJSON(manifest)
	if err != nil {
		return "", err
	}
	return evidenceHash(raw), nil
}
func evidenceEntryDigest(entry EvidenceEntry) (string, error) {
	entry.EntryHash = ""
	raw, err := canonicalLogJSON(entry)
	if err != nil {
		return "", err
	}
	return evidenceHash(append([]byte("noc/log-evidence-entry/v1\x00"), raw...)), nil
}
func custodyDigest(record CustodyRecord) (string, error) {
	record.Hash = ""
	raw, err := canonicalLogJSON(record)
	if err != nil {
		return "", err
	}
	return evidenceHash(append([]byte("noc/log-evidence-custody/v1\x00"), raw...)), nil
}
func inventoryDigest(entries []EvidenceEntry) (string, error) {
	var data bytes.Buffer
	data.WriteString("noc/log-evidence-inventory/v1\x00")
	for _, entry := range entries {
		raw, err := canonicalLogJSON(entry)
		if err != nil {
			return "", err
		}
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(raw)))
		data.Write(length[:])
		data.Write(raw)
	}
	return evidenceHash(data.Bytes()), nil
}
func canonicalIDs(ids []string) ([]string, error) {
	if len(ids) < 1 || len(ids) > MaxEvidenceEvents {
		return nil, ErrSearchBudget
	}
	out := append([]string{}, ids...)
	sort.Strings(out)
	for i, id := range out {
		if !journalID.MatchString(id) || i > 0 && id == out[i-1] {
			return nil, fmt.Errorf("invalid or duplicate evidence event identity")
		}
	}
	return out, nil
}
func censusDigest(ids []string) (string, error) {
	sorted, err := canonicalIDs(ids)
	if err != nil {
		return "", err
	}
	raw, err := canonicalLogJSON(sorted)
	if err != nil {
		return "", err
	}
	return evidenceHash(append([]byte("noc/log-evidence-census/v1\x00"), raw...)), nil
}

func (j *Journal) evidencePath(ws, id string) (string, error) {
	if !journalID.MatchString(ws) || !journalID.MatchString(id) {
		return "", ErrEventNotFound
	}
	return filepath.Join(j.opts.Directory, ".evidence", ws, id+".evidence"), nil
}
func (j *Journal) readEvidenceFile(ctx context.Context, ws, id string) (EvidenceBundle, error) {
	path, err := j.evidencePath(ws, id)
	if err != nil {
		return EvidenceBundle{}, err
	}
	raw, err := privateReadContext(ctx, path, MaxEvidenceBytes+1024)
	if err != nil {
		return EvidenceBundle{}, err
	}
	plain, err := j.decryptProtected(raw, evidenceFormat+"/"+ws+"/"+id)
	if err != nil {
		return EvidenceBundle{}, err
	}
	bundle, err := ParseEvidence(plain)
	if err != nil {
		return bundle, err
	}
	if bundle.Manifest.WorkspaceID != ws || bundle.Manifest.AcquisitionID != id {
		return EvidenceBundle{}, fmt.Errorf("evidence ciphertext scope mismatch")
	}
	return bundle, nil
}

// Preserve freezes a bounded ID selection under the same journal lock as
// deletion. Full-query completeness requires an independent frozen census.
func (j *Journal) Preserve(ctx context.Context, scope Scope, id string, eventIDs []string, metadata AcquisitionMetadata) (EvidenceBundle, error) {
	var bundle EvidenceBundle
	err := j.withLock(ctx, func() error {
		path, err := j.evidencePath(scope.WorkspaceID, id)
		if err != nil {
			return err
		}
		selected, err := canonicalIDs(eventIDs)
		if err != nil {
			return err
		}
		if metadata.InstallationID == "" || len(metadata.InstallationID) > 128 || metadata.ActorID == "" || len(metadata.ActorID) > 128 || strings.TrimSpace(metadata.Reason) == "" || len(metadata.Reason) > 2048 || len(metadata.CaseID) > 128 || len(metadata.CustodyReference) > 512 || len(scope.Sites) > 256 {
			return fmt.Errorf("evidence acquisition requires bounded installation, actor, reason and scope")
		}
		parsedQuery, err := ParseQuery(metadata.Query)
		if err != nil {
			return err
		}
		if metadata.Query != "" && (metadata.From.IsZero() || !metadata.To.After(metadata.From) || metadata.AsOf.IsZero()) {
			return fmt.Errorf("query acquisition requires frozen time bounds and cutoff")
		}
		census, err := censusDigest(selected)
		if err != nil {
			return err
		}
		completeness := "selected_ids_only"
		if metadata.ExpectedEventIDs != nil {
			expected, err := canonicalIDs(metadata.ExpectedEventIDs)
			if err != nil {
				return err
			}
			if strings.Join(expected, "/") != strings.Join(selected, "/") {
				return fmt.Errorf("evidence selection differs from independent frozen census")
			}
			completeness = "complete_frozen_census"
		}
		if existing, err := j.readEvidenceFile(ctx, scope.WorkspaceID, id); err == nil {
			if !evidenceScopeAllowed(scope, existing.Manifest) {
				return ErrEventNotFound
			}
			if existing.Manifest.CensusSHA256 != census || existing.Manifest.ActorID != metadata.ActorID || existing.Manifest.CaseID != metadata.CaseID || existing.Manifest.Reason != metadata.Reason || existing.Manifest.Query != metadata.Query || existing.Manifest.From != evidenceStamp(metadata.From) || existing.Manifest.To != evidenceStamp(metadata.To) || existing.Manifest.AsOf != evidenceStamp(metadata.AsOf) || existing.Manifest.InstallationID != metadata.InstallationID || existing.Manifest.CustodyReference != metadata.CustodyReference || existing.Manifest.Completeness != completeness {
				return ErrIdentityConflict
			}
			for _, entry := range existing.Manifest.Entries {
				if !scopedEvent(scope, Event{WorkspaceID: existing.Manifest.WorkspaceID, Site: entry.Site}) {
					return ErrEventNotFound
				}
			}
			bundle = existing
			return nil
		} else if !errors.Is(err, ErrEventNotFound) {
			return err
		}
		events := make([]Event, 0, len(selected))
		for _, eventID := range selected {
			event, err := j.getContext(ctx, scope.WorkspaceID, eventID)
			if err != nil {
				return err
			}
			if !scopedEvent(scope, event) {
				return ErrEventNotFound
			}
			if !parsedQuery.Match(event, false) {
				return fmt.Errorf("evidence event does not match frozen query")
			}
			if !metadata.From.IsZero() && event.Timestamp.Before(metadata.From) || !metadata.To.IsZero() && !event.Timestamp.Before(metadata.To) || !metadata.AsOf.IsZero() && event.ReceivedTimestamp.After(metadata.AsOf) {
				return fmt.Errorf("evidence event falls outside frozen selection")
			}
			events = append(events, event)
		}
		sort.Slice(events, func(i, j int) bool {
			if events[i].Timestamp.Equal(events[j].Timestamp) {
				return events[i].EventID < events[j].EventID
			}
			return events[i].Timestamp.Before(events[j].Timestamp)
		})
		captured := metadata.AcquiredAt
		if captured.IsZero() {
			captured = time.Now()
		}
		if captured.After(time.Now().Add(5 * time.Minute)) {
			return fmt.Errorf("evidence acquisition clock is in the future")
		}
		sites := append([]string{}, scope.Sites...)
		sort.Strings(sites)
		manifest := EvidenceManifest{Format: evidenceFormat, Canonicalization: "RFC8785-string-metadata-v1", InstallationID: metadata.InstallationID, WorkspaceID: scope.WorkspaceID, AcquisitionID: id, CaseID: metadata.CaseID, ActorID: metadata.ActorID, Reason: metadata.Reason, CustodyReference: metadata.CustodyReference, CapturedAt: evidenceStamp(captured), Query: metadata.Query, From: evidenceStamp(metadata.From), To: evidenceStamp(metadata.To), AsOf: evidenceStamp(metadata.AsOf), AllowedSites: sites, Completeness: completeness, ExpectedCount: strconv.Itoa(len(selected)), EventCount: strconv.Itoa(len(events)), CensusSHA256: census, Entries: []EvidenceEntry{}, Custody: []CustodyRecord{}}
		bundle.Records = []EvidenceRecord{}
		var originalTotal, normalizedTotal int
		previous := ""
		for ordinal, event := range events {
			if err := ctx.Err(); err != nil {
				return err
			}
			original, _ := base64.StdEncoding.DecodeString(event.RawBase64)
			normalized := event
			normalized.RawBase64 = ""
			raw, err := json.Marshal(normalized)
			if err != nil {
				return err
			}
			originalTotal += len(original)
			normalizedTotal += len(raw)
			if originalTotal+normalizedTotal > MaxEvidenceBytes/2 {
				return ErrSearchBudget
			}
			entry := EvidenceEntry{Ordinal: strconv.Itoa(ordinal), EventID: event.EventID, SourceID: event.SourceID, Site: event.Site, Timestamp: evidenceStamp(event.Timestamp), ReceivedTimestamp: evidenceStamp(event.ReceivedTimestamp), ParserName: event.ParserName, ParserVersion: event.ParserVersion, RawSHA256: event.RawSHA256, NormalizedSHA256: evidenceHash(raw), RawBytes: strconv.Itoa(len(original)), NormalizedBytes: strconv.Itoa(len(raw)), PreviousHash: previous}
			entry.EntryHash, err = evidenceEntryDigest(entry)
			if err != nil {
				return err
			}
			previous = entry.EntryHash
			manifest.Entries = append(manifest.Entries, entry)
			bundle.Records = append(bundle.Records, EvidenceRecord{EventID: event.EventID, OriginalBase64: event.RawBase64, NormalizedBase64: base64.StdEncoding.EncodeToString(raw)})
		}
		manifest.OriginalBytes = strconv.Itoa(originalTotal)
		manifest.NormalizedBytes = strconv.Itoa(normalizedTotal)
		manifest.InventorySHA256, err = inventoryDigest(manifest.Entries)
		if err != nil {
			return err
		}
		custody := CustodyRecord{Sequence: "0", Action: "acquire", ActorID: metadata.ActorID, Timestamp: manifest.CapturedAt, Reason: metadata.Reason, Reference: metadata.CustodyReference, ContentSHA256: manifest.InventorySHA256}
		custody.Hash, err = custodyDigest(custody)
		if err != nil {
			return err
		}
		manifest.Custody = append(manifest.Custody, custody)
		bundle.Manifest = manifest
		bundle.ManifestSHA256, err = manifestDigest(manifest)
		if err != nil {
			return err
		}
		plain, err := canonicalLogJSON(bundle)
		if err != nil {
			return err
		}
		if len(plain) > MaxEvidenceBytes {
			return ErrSearchBudget
		}
		if _, err = VerifyEvidence(bundle, bundle.ManifestSHA256); err != nil {
			return err
		}
		raw, err := j.encryptProtected(plain, evidenceFormat+"/"+scope.WorkspaceID+"/"+id)
		if err != nil {
			return err
		}
		if err = j.reserveQuota(ctx, scope.WorkspaceID, int64(len(raw)), true); err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return syncPublish(path, raw)
	})
	return bundle, err
}
func (j *Journal) ReadEvidence(ctx context.Context, scope Scope, id string) (EvidenceBundle, error) {
	if err := ctx.Err(); err != nil {
		return EvidenceBundle{}, err
	}
	bundle, err := j.readEvidenceFile(ctx, scope.WorkspaceID, id)
	if err != nil {
		return bundle, err
	}
	if !evidenceScopeAllowed(scope, bundle.Manifest) {
		return EvidenceBundle{}, ErrEventNotFound
	}
	for _, entry := range bundle.Manifest.Entries {
		if !scopedEvent(scope, Event{WorkspaceID: scope.WorkspaceID, Site: entry.Site}) {
			return EvidenceBundle{}, ErrEventNotFound
		}
	}
	return bundle, nil
}

func ParseEvidence(raw []byte) (EvidenceBundle, error) {
	var bundle EvidenceBundle
	if len(raw) < 1 || len(raw) > MaxEvidenceBytes || !utf8.Valid(raw) {
		return bundle, ErrSearchBudget
	}
	if err := protectedJSON(raw, &bundle); err != nil {
		return bundle, err
	}
	if _, err := VerifyEvidence(bundle, bundle.ManifestSHA256); err != nil {
		return bundle, err
	}
	return bundle, nil
}
func validDigest(hash string) bool {
	raw, err := hex.DecodeString(hash)
	return err == nil && len(raw) == 32 && strings.ToLower(hash) == hash
}
func parseCount(text string, maximum int) (int, error) {
	value, err := strconv.Atoi(text)
	if err != nil || value < 0 || value > maximum || strconv.Itoa(value) != text {
		return 0, fmt.Errorf("invalid canonical evidence count")
	}
	return value, nil
}
func VerifyEvidence(bundle EvidenceBundle, expectedManifestSHA256 string) (EvidenceVerification, error) {
	return VerifyEvidenceWithCensus(bundle, expectedManifestSHA256, nil)
}
func VerifyEvidenceWithCensus(bundle EvidenceBundle, expectedManifestSHA256 string, expectedEventIDs []string) (EvidenceVerification, error) {
	result := EvidenceVerification{State: "unverified", Limitations: []string{"Hashes and signatures do not prove source truthfulness.", "Query completeness requires an independently frozen source census."}}
	manifest := bundle.Manifest
	if !validDigest(expectedManifestSHA256) || bundle.ManifestSHA256 != expectedManifestSHA256 {
		return result, fmt.Errorf("independently expected manifest digest required")
	}
	digest, err := manifestDigest(manifest)
	if err != nil || digest != expectedManifestSHA256 {
		return result, fmt.Errorf("evidence manifest digest mismatch")
	}
	if manifest.Format != evidenceFormat || manifest.Canonicalization != "RFC8785-string-metadata-v1" || !journalID.MatchString(manifest.WorkspaceID) || !journalID.MatchString(manifest.AcquisitionID) || manifest.InstallationID == "" || manifest.ActorID == "" || manifest.Reason == "" || len(manifest.AllowedSites) > 256 {
		return result, fmt.Errorf("invalid evidence manifest identity/format")
	}
	count, err := parseCount(manifest.EventCount, MaxEvidenceEvents)
	if err != nil || count < 1 || len(manifest.Entries) != count || len(bundle.Records) != count {
		return result, fmt.Errorf("incomplete evidence inventory")
	}
	expectedCount, err := parseCount(manifest.ExpectedCount, MaxEvidenceEvents)
	if err != nil || expectedCount != count {
		return result, fmt.Errorf("evidence census count mismatch")
	}
	if manifest.Completeness != "selected_ids_only" && manifest.Completeness != "complete_frozen_census" {
		return result, fmt.Errorf("unsupported evidence completeness claim")
	}
	if at, err := time.Parse(orderedTimestampLayout, manifest.CapturedAt); err != nil || evidenceStamp(at) != manifest.CapturedAt {
		return result, fmt.Errorf("noncanonical evidence timestamp")
	}
	previous := ""
	ids := []string{}
	seen := map[string]bool{}
	originalTotal, normalizedTotal := 0, 0
	var lastTimestamp, lastID string
	for i, entry := range manifest.Entries {
		if len(bundle.Records[i].OriginalBase64) > MaxEventBytes*4/3+8 || len(bundle.Records[i].NormalizedBase64) > (1<<20)*4/3+8 {
			return result, ErrSearchBudget
		}
		if entry.Ordinal != strconv.Itoa(i) || !journalID.MatchString(entry.EventID) || seen[entry.EventID] || entry.PreviousHash != previous || bundle.Records[i].EventID != entry.EventID {
			return result, fmt.Errorf("missing, duplicate or reordered evidence entry")
		}
		seen[entry.EventID] = true
		ids = append(ids, entry.EventID)
		at, err := time.Parse(orderedTimestampLayout, entry.Timestamp)
		if err != nil || evidenceStamp(at) != entry.Timestamp || i > 0 && (entry.Timestamp < lastTimestamp || entry.Timestamp == lastTimestamp && entry.EventID <= lastID) {
			return result, fmt.Errorf("invalid chronological evidence order")
		}
		lastTimestamp, lastID = entry.Timestamp, entry.EventID
		received, err := time.Parse(orderedTimestampLayout, entry.ReceivedTimestamp)
		if err != nil || evidenceStamp(received) != entry.ReceivedTimestamp {
			return result, fmt.Errorf("invalid acquisition receipt timestamp")
		}
		if len(manifest.AllowedSites) > 0 {
			allowed := false
			for _, site := range manifest.AllowedSites {
				if site == entry.Site {
					allowed = true
				}
			}
			if !allowed {
				return result, fmt.Errorf("evidence exceeds declared site scope")
			}
		}
		raw, err := base64.StdEncoding.DecodeString(bundle.Records[i].OriginalBase64)
		if err != nil || len(raw) > MaxEventBytes || evidenceHash(raw) != entry.RawSHA256 {
			return result, fmt.Errorf("original evidence bytes changed")
		}
		snapshot, err := base64.StdEncoding.DecodeString(bundle.Records[i].NormalizedBase64)
		if err != nil || len(snapshot) > 1<<20 || evidenceHash(snapshot) != entry.NormalizedSHA256 {
			return result, fmt.Errorf("normalized snapshot changed")
		}
		if bytesCount, err := parseCount(entry.RawBytes, MaxEventBytes); err != nil || bytesCount != len(raw) {
			return result, fmt.Errorf("original evidence length mismatch")
		}
		if bytesCount, err := parseCount(entry.NormalizedBytes, 1<<20); err != nil || bytesCount != len(snapshot) {
			return result, fmt.Errorf("normalized evidence length mismatch")
		}
		var event Event
		if err = protectedJSON(snapshot, &event); err != nil {
			return result, err
		}
		if event.EventID != entry.EventID || event.WorkspaceID != manifest.WorkspaceID || event.Site != entry.Site || event.SourceID != entry.SourceID || event.RawSHA256 != entry.RawSHA256 || event.ParserName != entry.ParserName || event.ParserVersion != entry.ParserVersion || evidenceStamp(event.Timestamp) != entry.Timestamp || evidenceStamp(event.ReceivedTimestamp) != entry.ReceivedTimestamp || event.RawBase64 != "" {
			return result, fmt.Errorf("snapshot identity/provenance mismatch")
		}
		if !entryTimeWithin(manifest, at, received) {
			return result, fmt.Errorf("evidence outside declared frozen interval")
		}
		entryHash, err := evidenceEntryDigest(entry)
		if err != nil || entryHash != entry.EntryHash {
			return result, fmt.Errorf("evidence chain mismatch")
		}
		previous = entry.EntryHash
		originalTotal += len(raw)
		normalizedTotal += len(snapshot)
		if originalTotal+normalizedTotal > MaxEvidenceBytes {
			return result, ErrSearchBudget
		}
	}
	if total, err := parseCount(manifest.OriginalBytes, MaxEvidenceBytes); err != nil || total != originalTotal {
		return result, fmt.Errorf("original total mismatch")
	}
	if total, err := parseCount(manifest.NormalizedBytes, MaxEvidenceBytes); err != nil || total != normalizedTotal {
		return result, fmt.Errorf("snapshot total mismatch")
	}
	root, err := inventoryDigest(manifest.Entries)
	if err != nil || root != manifest.InventorySHA256 {
		return result, fmt.Errorf("evidence inventory root mismatch")
	}
	census, err := censusDigest(ids)
	if err != nil || census != manifest.CensusSHA256 {
		return result, fmt.Errorf("evidence selected census mismatch")
	}
	if len(manifest.Custody) < 1 || len(manifest.Custody) > 1000 {
		return result, fmt.Errorf("evidence custody is absent or unbounded")
	}
	previous = ""
	for i, record := range manifest.Custody {
		if record.Sequence != strconv.Itoa(i) || record.PreviousHash != previous || record.ActorID == "" || record.Reason == "" || record.ContentSHA256 != root {
			return result, fmt.Errorf("custody sequence/content mismatch")
		}
		if _, err := time.Parse(orderedTimestampLayout, record.Timestamp); err != nil {
			return result, fmt.Errorf("invalid custody timestamp")
		}
		digest, err := custodyDigest(record)
		if err != nil || digest != record.Hash {
			return result, fmt.Errorf("custody chain mismatch")
		}
		previous = digest
	}
	if expectedEventIDs != nil {
		expected, err := censusDigest(expectedEventIDs)
		if err != nil || expected != census {
			return result, fmt.Errorf("independent evidence census mismatch")
		}
		result.InputCensusVerified = true
	}
	result.State = "content_verified"
	result.ManifestSHA256 = digest
	result.InventorySHA256 = root
	result.EventCount = count
	result.ContentIntegrity = true
	result.OrderComplete = true
	result.OriginalsComplete = true
	return result, nil
}
func entryTimeWithin(manifest EvidenceManifest, at, received time.Time) bool {
	for _, value := range []struct {
		text string
		kind int
	}{{manifest.From, 0}, {manifest.To, 1}, {manifest.AsOf, 2}} {
		if value.text == "" {
			continue
		}
		bound, err := time.Parse(orderedTimestampLayout, value.text)
		if err != nil || evidenceStamp(bound) != value.text {
			return false
		}
		if value.kind == 0 && at.Before(bound) || value.kind == 1 && !at.Before(bound) || value.kind == 2 && received.After(bound) {
			return false
		}
	}
	return true
}

func signedMessage(envelope SignedEvidence) ([]byte, error) {
	envelope.Signature = ""
	envelope.Bundle = EvidenceBundle{}
	return canonicalLogJSON(envelope)
}
func SealEvidence(bundle EvidenceBundle, key ed25519.PrivateKey, now time.Time) (SignedEvidence, error) {
	var envelope SignedEvidence
	if len(key) != ed25519.PrivateKeySize {
		return envelope, fmt.Errorf("Ed25519 private key required")
	}
	if _, err := VerifyEvidence(bundle, bundle.ManifestSHA256); err != nil {
		return envelope, err
	}
	captured, _ := time.Parse(orderedTimestampLayout, bundle.Manifest.CapturedAt)
	if captured.After(now.Add(5 * time.Minute)) {
		return envelope, fmt.Errorf("acquisition clock exceeds signer")
	}
	public := key.Public().(ed25519.PublicKey)
	envelope = SignedEvidence{Context: "noc/log-evidence-signature/v1", Format: evidenceFormat, InstallationID: bundle.Manifest.InstallationID, WorkspaceID: bundle.Manifest.WorkspaceID, AcquisitionID: bundle.Manifest.AcquisitionID, ManifestSHA256: bundle.ManifestSHA256, InventorySHA256: bundle.Manifest.InventorySHA256, SignedAt: evidenceStamp(now), KeyID: platformEvidence.Hash(public), Bundle: bundle}
	message, err := signedMessage(envelope)
	if err != nil {
		return envelope, err
	}
	envelope.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, message))
	return envelope, nil
}
func ParseSignedEvidence(raw []byte) (SignedEvidence, error) {
	var envelope SignedEvidence
	if len(raw) < 1 || len(raw) > MaxEvidenceBytes || !utf8.Valid(raw) {
		return envelope, ErrSearchBudget
	}
	if err := protectedJSON(raw, &envelope); err != nil {
		return envelope, err
	}
	return envelope, nil
}
func SignedEvidenceBytes(envelope SignedEvidence) ([]byte, error) { return canonicalLogJSON(envelope) }
func VerifySignedEvidence(envelope SignedEvidence, key ed25519.PublicKey, expectedEnvelopeSHA256 string, now time.Time) (EvidenceVerification, error) {
	var result EvidenceVerification
	if len(key) != ed25519.PublicKeySize || !validDigest(expectedEnvelopeSHA256) {
		return result, fmt.Errorf("independent signing key and artifact digest required")
	}
	raw, err := SignedEvidenceBytes(envelope)
	if err != nil || evidenceHash(raw) != expectedEnvelopeSHA256 {
		return result, fmt.Errorf("signed artifact digest mismatch")
	}
	if envelope.Context != "noc/log-evidence-signature/v1" || envelope.Format != evidenceFormat || envelope.KeyID != platformEvidence.Hash(key) || envelope.InstallationID != envelope.Bundle.Manifest.InstallationID || envelope.WorkspaceID != envelope.Bundle.Manifest.WorkspaceID || envelope.AcquisitionID != envelope.Bundle.Manifest.AcquisitionID || envelope.ManifestSHA256 != envelope.Bundle.ManifestSHA256 || envelope.InventorySHA256 != envelope.Bundle.Manifest.InventorySHA256 {
		return result, fmt.Errorf("signed evidence context/scope mismatch")
	}
	at, err := time.Parse(orderedTimestampLayout, envelope.SignedAt)
	if err != nil || at.After(now.Add(5*time.Minute)) {
		return result, fmt.Errorf("invalid evidence signing timestamp")
	}
	captured, _ := time.Parse(orderedTimestampLayout, envelope.Bundle.Manifest.CapturedAt)
	if captured.After(at.Add(5 * time.Minute)) {
		return result, fmt.Errorf("signing predates acquisition")
	}
	message, err := signedMessage(envelope)
	if err != nil {
		return result, err
	}
	signature, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil || !ed25519.Verify(key, message, signature) {
		return result, fmt.Errorf("evidence signature verification failed")
	}
	result, err = VerifyEvidence(envelope.Bundle, envelope.ManifestSHA256)
	if err != nil {
		return result, err
	}
	result.SignatureVerified = true
	result.State = "signature_and_content_verified"
	return result, nil
}
