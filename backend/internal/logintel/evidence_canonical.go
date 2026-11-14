package logintel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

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
	if err = protectedJSONLimit(raw, &decoded, max(200000, len(raw)/8)); err != nil {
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
