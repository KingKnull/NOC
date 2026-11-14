// Package sentinelrecords defines bounded native typed originals. Captured
// observations and receipts confer neither asset ownership nor publication.
package sentinelrecords

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	ProtocolVersion  = 1
	Format           = "aether/sentinel-record/v1"
	CategorySoftware = "software_inventory"
	CategoryFIM      = "file_integrity"
	Stream           = "events"
	MaxBytes         = 4 << 20
	MaxPackages      = 16384
)

var ErrInvalid = errors.New("sentinel_typed_record_invalid")
var uuid = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)
var packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]{0,255}$`)
var architecture = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
var packageVersion = regexp.MustCompile(`^[0-9][A-Za-z0-9.+:~_-]{0,255}$`)
var reason = regexp.MustCompile(`^[a-z][a-z0-9_]{0,127}$`)

type Package struct {
	Manager      string `json:"manager"`
	Name         string `json:"name"`
	Architecture string `json:"architecture"`
	Version      string `json:"version"`
	Status       string `json:"status"`
}

type SoftwareSnapshot struct {
	Manager          string    `json:"manager"`
	SourceID         string    `json:"source_id"`
	SourceGeneration string    `json:"source_generation"`
	State            string    `json:"state"`
	Reason           string    `json:"reason,omitempty"`
	Packages         []Package `json:"packages"`
}

type Request struct {
	ProtocolVersion   int                    `json:"protocol_version"`
	Format            string                 `json:"format"`
	Category          string                 `json:"category"`
	Stream            string                 `json:"stream"`
	EventID           string                 `json:"event_id"`
	AgentID           string                 `json:"agent_id"`
	ProducerID        string                 `json:"producer_id"`
	Sequence          string                 `json:"sequence"`
	CertificateSHA256 string                 `json:"certificate_sha256"`
	ConfigRevision    string                 `json:"config_revision"`
	ConfigSHA256      string                 `json:"config_sha256"`
	ObservedAt        time.Time              `json:"observed_at"`
	Software          SoftwareSnapshot       `json:"software,omitzero"`
	FileIntegrity     *FileIntegritySnapshot `json:"file_integrity,omitempty"`
}

type Receipt struct {
	ProtocolVersion int    `json:"protocol_version"`
	Format          string `json:"format"`
	Category        string `json:"category"`
	Stream          string `json:"stream"`
	EventID         string `json:"event_id"`
	AgentID         string `json:"agent_id"`
	ProducerID      string `json:"producer_id"`
	Sequence        string `json:"sequence"`
	SHA256          string `json:"sha256"`
	ReceiptID       string `json:"receipt_id"`
	State           string `json:"state"`
}

func Hash(raw []byte) string       { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func IsUUID(value string) bool     { return uuid.MatchString(value) }
func IsSHA256(value string) bool   { return digest.MatchString(value) }
func IsCategory(value string) bool { return value == CategorySoftware || value == CategoryFIM }
func Decimal(value string) bool {
	n, e := strconv.ParseUint(value, 10, 64)
	return e == nil && n > 0 && strconv.FormatUint(n, 10) == value
}
func NewUUID() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	s := hex.EncodeToString(b[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:], nil
}
func PackageKey(p Package) string {
	return Hash([]byte("noc/software-component/v1\n" + p.Manager + "\n" + p.Name + "\n" + p.Architecture))
}
func ValidateSoftware(s SoftwareSnapshot) error {
	if s.Manager != "dpkg" || s.SourceID != "dpkg-status" || len(s.Packages) > MaxPackages || s.Packages == nil {
		return ErrInvalid
	}
	if s.State == "complete" {
		if !IsSHA256(s.SourceGeneration) || s.Reason != "" {
			return ErrInvalid
		}
	} else if s.State == "partial" || s.State == "unavailable" {
		if !reason.MatchString(s.Reason) || s.SourceGeneration != "" && !IsSHA256(s.SourceGeneration) || s.State == "unavailable" && len(s.Packages) != 0 {
			return ErrInvalid
		}
	} else {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, p := range s.Packages {
		if p.Manager != s.Manager || !packageName.MatchString(p.Name) || !architecture.MatchString(p.Architecture) || !packageVersion.MatchString(p.Version) || p.Status != "installed" {
			return ErrInvalid
		}
		key := PackageKey(p)
		if seen[key] {
			return ErrInvalid
		}
		seen[key] = true
	}
	return nil
}
func Validate(r Request) error {
	if r.ProtocolVersion != ProtocolVersion || r.Format != Format || !IsCategory(r.Category) || r.Stream != Stream || !IsUUID(r.EventID) || !IsUUID(r.AgentID) || !IsUUID(r.ProducerID) || !Decimal(r.Sequence) || !IsSHA256(r.CertificateSHA256) || !Decimal(r.ConfigRevision) || !IsSHA256(r.ConfigSHA256) || r.ObservedAt.IsZero() || r.ObservedAt.Year() < 1970 || r.ObservedAt.Year() > 9999 {
		return ErrInvalid
	}
	if r.Category == CategorySoftware {
		if r.FileIntegrity != nil {
			return ErrInvalid
		}
		return ValidateSoftware(r.Software)
	}
	if r.FileIntegrity == nil || r.Software.Manager != "" || r.Software.SourceID != "" || r.Software.SourceGeneration != "" || r.Software.State != "" || r.Software.Reason != "" || r.Software.Packages != nil {
		return ErrInvalid
	}
	return ValidateFileIntegrity(*r.FileIntegrity)
}
func Canonical(r Request) ([]byte, error) {
	if e := Validate(r); e != nil {
		return nil, e
	}
	r.ObservedAt = r.ObservedAt.UTC()
	if r.Category == CategorySoftware {
		r.Software.Packages = append([]Package{}, r.Software.Packages...)
		sort.Slice(r.Software.Packages, func(i, j int) bool {
			a, b := r.Software.Packages[i], r.Software.Packages[j]
			return strings.Join([]string{a.Manager, a.Name, a.Architecture}, "\n") < strings.Join([]string{b.Manager, b.Name, b.Architecture}, "\n")
		})
	} else {
		copy := CloneFileIntegrity(*r.FileIntegrity)
		r.FileIntegrity = &copy
	}
	raw, e := json.Marshal(r)
	if e != nil || len(raw) > MaxBytes {
		return nil, ErrInvalid
	}
	return raw, nil
}
func Matches(receipt Receipt, r Request, hash string) bool {
	return receipt.ProtocolVersion == ProtocolVersion && receipt.Format == r.Format && receipt.Category == r.Category && receipt.Stream == r.Stream && receipt.EventID == r.EventID && receipt.AgentID == r.AgentID && receipt.ProducerID == r.ProducerID && receipt.Sequence == r.Sequence && receipt.SHA256 == hash && IsSHA256(hash) && IsUUID(receipt.ReceiptID) && receipt.State == "accepted"
}
