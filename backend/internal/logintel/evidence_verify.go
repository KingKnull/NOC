package logintel

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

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
		if event.SchemaVersion != 1 || event.SourceID == "" || event.Timestamp.IsZero() || event.ReceivedTimestamp.IsZero() || event.EventID != entry.EventID || event.WorkspaceID != manifest.WorkspaceID || event.Site != entry.Site || event.SourceID != entry.SourceID || event.RawSHA256 != entry.RawSHA256 || event.ParserName != entry.ParserName || event.ParserVersion != entry.ParserVersion || evidenceStamp(event.Timestamp) != entry.Timestamp || evidenceStamp(event.ReceivedTimestamp) != entry.ReceivedTimestamp || event.RawBase64 != "" {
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
