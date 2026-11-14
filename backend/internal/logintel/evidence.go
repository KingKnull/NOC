package logintel

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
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
		if err = j.recoverPending(ctx, scope.WorkspaceID, id, true); err != nil {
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
