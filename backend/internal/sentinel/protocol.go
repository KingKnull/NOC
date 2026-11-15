package sentinel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	ProtocolVersion       = 1
	MaxSampleBytes        = 4 << 20
	MaxSampleMeasurements = 4096
	AgentURIPrefix        = "urn:aether:sentinel:agent:"
	WorkspaceURIPrefix    = "urn:aether:sentinel:workspace:"
)

func AgentURI(id string) string     { return AgentURIPrefix + id }
func WorkspaceURI(id string) string { return WorkspaceURIPrefix + id }

type EnrollmentRequest struct {
	ProtocolVersion int    `json:"protocol_version"`
	CSRPEM          string `json:"csr_pem"`
	Hostname        string `json:"hostname"`
}
type EnrollmentResponse struct {
	AgentID        string    `json:"agent_id"`
	WorkspaceID    string    `json:"workspace_id"`
	SiteID         string    `json:"site_id"`
	AssetID        string    `json:"asset_id"`
	SourceID       string    `json:"source_id"`
	CertificatePEM string    `json:"certificate_pem"`
	IssuingCAPEM   string    `json:"issuing_ca_pem"`
	ExpiresAt      time.Time `json:"expires_at"`
	ConfigRevision string    `json:"config_revision"`
	ConfigSHA256   string    `json:"config_sha256"`
}

type RenewalRequest struct {
	ProtocolVersion int    `json:"protocol_version"`
	RequestID       string `json:"request_id"`
	PreviousSHA256  string `json:"previous_sha256"`
	CSRPEM          string `json:"csr_pem"`
}
type RenewalResponse struct {
	RequestID           string             `json:"request_id"`
	PreviousSHA256      string             `json:"previous_sha256"`
	Generation          string             `json:"generation"`
	State               string             `json:"state"`
	CaptureCertificates []string           `json:"capture_certificates"`
	Identity            EnrollmentResponse `json:"identity"`
}
type RenewalActivation struct {
	ProtocolVersion int    `json:"protocol_version"`
	RequestID       string `json:"request_id"`
	PreviousSHA256  string `json:"previous_sha256"`
	KeyProof        string `json:"key_proof,omitempty"`
}
type RenewalActivationResponse struct {
	RequestID         string `json:"request_id"`
	AgentID           string `json:"agent_id"`
	Generation        string `json:"generation"`
	CertificateSHA256 string `json:"certificate_sha256"`
	State             string `json:"state"`
}

type SampleRequest struct {
	EventID string `json:"event_id"`
	Sample  Sample `json:"sample"`
}
type SampleReceipt struct {
	EventID    string    `json:"event_id"`
	SHA256     string    `json:"sha256"`
	State      string    `json:"state"`
	ReceiptID  string    `json:"receipt_id"`
	ReceivedAt time.Time `json:"received_at"`
}

type HeartbeatRequest struct {
	ProtocolVersion       int             `json:"protocol_version"`
	ProducerID            string          `json:"producer_id"`
	BootID                string          `json:"boot_id,omitempty"`
	ObservedAt            time.Time       `json:"observed_at"`
	AppliedConfigRevision string          `json:"applied_config_revision"`
	AppliedConfigSHA256   string          `json:"applied_config_sha256"`
	Queue                 QueueStats      `json:"queue"`
	RecordsQueue          *QueueStats     `json:"records_queue,omitempty"`
	Logs                  *LogHealth      `json:"logs,omitempty"`
	Renewal               *RenewalHealth  `json:"renewal,omitempty"`
	Software              *SoftwareHealth `json:"software,omitempty"`
	FileIntegrity         *FIMHealth      `json:"file_integrity,omitempty"`
}
type QueueStats struct {
	Events                  int                      `json:"events"`
	Bytes                   int64                    `json:"bytes"`
	MaxEvents               int                      `json:"max_events"`
	MaxBytes                int64                    `json:"max_bytes"`
	State                   string                   `json:"state"`
	CapacityAccounting      *CapacityAccounting      `json:"capacity_accounting,omitempty"`
	TypedCapacityAccounting *TypedCapacityAccounting `json:"typed_capacity_accounting,omitempty"`
}
type HeartbeatResponse struct {
	AgentID               string    `json:"agent_id"`
	State                 string    `json:"state"`
	ReceivedAt            time.Time `json:"received_at"`
	DesiredConfigRevision string    `json:"desired_config_revision"`
	DesiredConfigSHA256   string    `json:"desired_config_sha256"`
	LogInputStatusFormat  int       `json:"log_input_status_format,omitempty"`
}
type ConfigurationResponse struct {
	AgentID           string                 `json:"agent_id"`
	Revision          string                 `json:"revision"`
	SHA256            string                 `json:"sha256"`
	ConfigurationYAML string                 `json:"configuration_yaml"`
	Approval          *ConfigurationApproval `json:"approval,omitempty"`
}
type ConfigurationAck struct {
	Revision string `json:"revision"`
	SHA256   string `json:"sha256"`
	State    string `json:"state"`
}

var identifierPattern = regexp.MustCompile(`^[a-z][a-z0-9_.]{0,127}$`)
var unitPattern = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
var gaugePattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)

func IsUUID(value string) bool { return uuid.MatchString(value) }
func IsSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			if r < 'a' || r > 'f' {
				return false
			}
		}
	}
	return true
}
func positiveInteger(value string) bool {
	n, err := strconv.ParseUint(value, 10, 64)
	return err == nil && n > 0 && strconv.FormatUint(n, 10) == value
}
func utcTime(value time.Time) bool { _, offset := value.Zone(); return !value.IsZero() && offset == 0 }

// CanonicalSampleBytes is the single hash/dedup contract for client and server.
// It hashes the full request, including stable event identity and provenance.
func CanonicalSampleBytes(request SampleRequest) ([]byte, error) {
	if err := ValidateSampleRequest(request); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(request)
	if err != nil || len(raw) > MaxSampleBytes {
		return nil, errors.New("sentinel_sample_byte_limit")
	}
	return raw, nil
}
func PayloadSHA256(raw []byte) string { hash := sha256.Sum256(raw); return hex.EncodeToString(hash[:]) }
func SamplePayloadSHA256(request SampleRequest) (string, error) {
	raw, err := CanonicalSampleBytes(request)
	if err != nil {
		return "", err
	}
	return PayloadSHA256(raw), nil
}

func ValidateSampleRequest(request SampleRequest) error {
	s := request.Sample
	if !IsUUID(request.EventID) || s.Format != SampleFormat || s.IdentityState != "enrolled" || !IsUUID(s.AgentID) || !IsUUID(s.ProducerID) || !IsSHA256(s.CertificateSHA256) || !positiveInteger(s.Sequence) || !positiveInteger(s.ConfigRevision) || !IsSHA256(s.ConfigSHA256) || !identifierPattern.MatchString(s.Collector) || !utcTime(s.ObservedAt) || s.BootID != "" && !IsUUID(s.BootID) {
		return errors.New("sentinel_sample_provenance_invalid")
	}
	if len(s.Measurements) > MaxSampleMeasurements || len(s.Capabilities) < 1 || len(s.Capabilities) > 32 {
		return errors.New("sentinel_sample_count_limit")
	}
	capabilities := map[string]string{}
	for _, c := range s.Capabilities {
		if !identifierPattern.MatchString(c.Source) || len(c.Code) > 128 || c.Code != "" && !identifierPattern.MatchString(c.Code) || capabilities[c.Source] != "" {
			return errors.New("sentinel_capability_invalid")
		}
		switch c.State {
		case "available", "partial", "unavailable", "disabled":
		default:
			return errors.New("sentinel_capability_state_invalid")
		}
		capabilities[c.Source] = c.State
	}
	seen := map[string]bool{}
	for _, m := range s.Measurements {
		if !identifierPattern.MatchString(m.Name) || !unitPattern.MatchString(m.Unit) || !identifierPattern.MatchString(m.Source) || capabilities[m.Source] != "available" && capabilities[m.Source] != "partial" || len(m.Value) > 64 || !gaugePattern.MatchString(m.Value) || len(m.Labels) > 8 {
			return errors.New("sentinel_measurement_invalid")
		}
		for key, value := range m.Labels {
			if !identifierPattern.MatchString(key) || len(value) > 4096 || !utf8.ValidString(value) || strings.ContainsAny(value, "\x00\r\n") {
				return errors.New("sentinel_measurement_label_invalid")
			}
			switch key {
			case "tenant", "tenant_id", "workspace", "workspace_id", "site", "site_id", "asset", "asset_id", "source_id", "agent_id":
				return errors.New("sentinel_authority_label_forbidden")
			}
		}
		switch m.Kind {
		case "gauge":
			if m.CounterState != "" || m.Delta != "" || m.IntervalNanoseconds != "" {
				return errors.New("sentinel_gauge_counter_fields_invalid")
			}
		case "counter":
			value, err := strconv.ParseUint(m.Value, 10, 64)
			if err != nil || strconv.FormatUint(value, 10) != m.Value {
				return errors.New("sentinel_counter_value_invalid")
			}
			switch m.CounterState {
			case "continuous":
				delta, err := strconv.ParseUint(m.Delta, 10, 64)
				if err != nil || delta > value || strconv.FormatUint(delta, 10) != m.Delta || !positiveInteger(m.IntervalNanoseconds) {
					return errors.New("sentinel_counter_delta_invalid")
				}
			case "baseline", "reset", "clock_unordered", "boot_unknown":
				if m.Delta != "" || m.IntervalNanoseconds != "" {
					return errors.New("sentinel_counter_baseline_invalid")
				}
			default:
				return errors.New("sentinel_counter_state_invalid")
			}
			if s.BootID == "" && m.CounterState != "boot_unknown" || s.BootID != "" && m.CounterState == "boot_unknown" {
				return errors.New("sentinel_counter_boot_invalid")
			}
		default:
			return errors.New("sentinel_measurement_kind_invalid")
		}
		key := seriesKey(m)
		if seen[key] {
			return errors.New("sentinel_measurement_duplicate")
		}
		seen[key] = true
	}
	return ValidateCPUUtilization(s, 0)
}

// DecodeStrictJSON bounds structure and rejects duplicate/unknown fields. A
// parseable HTTP 2xx response by itself is never sufficient acknowledgment.
func DecodeStrictJSON(raw []byte, out any, maxBytes int) error {
	if len(raw) < 1 || len(raw) > maxBytes || !utf8.Valid(raw) {
		return errors.New("sentinel_json_byte_limit")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	nodes := 0
	var visit func(int, reflect.Type) error
	visit = func(depth int, typ reflect.Type) error {
		for typ != nil && typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		nodes++
		if depth > 24 || nodes > 200000 {
			return errors.New("sentinel_json_structure_limit")
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		if delimiter, ok := token.(json.Delim); ok {
			switch delimiter {
			case '{':
				keys := map[string]bool{}
				fields := strictJSONFields(typ)
				for d.More() {
					key, err := d.Token()
					name, ok := key.(string)
					if err != nil || !ok || keys[name] || len(keys) >= 128 {
						return errors.New("sentinel_json_duplicate_key")
					}
					keys[name] = true
					var child reflect.Type
					if fields != nil {
						var exists bool
						child, exists = fields[name]
						if !exists {
							return errors.New("sentinel_json_unknown_field")
						}
					} else if typ != nil && typ.Kind() == reflect.Map {
						child = typ.Elem()
					}
					if err := visit(depth+1, child); err != nil {
						return err
					}
				}
			case '[':
				var child reflect.Type
				if typ != nil && (typ.Kind() == reflect.Array || typ.Kind() == reflect.Slice) {
					child = typ.Elem()
				}
				for d.More() {
					if err := visit(depth+1, child); err != nil {
						return err
					}
				}
			default:
				return errors.New("sentinel_json_delimiter_invalid")
			}
			if _, err := d.Token(); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(0, reflect.TypeOf(out)); err != nil {
		return fmt.Errorf("sentinel_json_invalid: %w", err)
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("sentinel_json_trailing_content")
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return errors.New("sentinel_json_field_invalid")
	}
	return nil
}

func strictJSONFields(typ reflect.Type) map[string]reflect.Type {
	if typ == nil || typ.Kind() != reflect.Struct {
		return nil
	}
	fields := map[string]reflect.Type{}
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if !f.IsExported() {
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if f.Anonymous && name == "" {
			for key, child := range strictJSONFields(f.Type) {
				fields[key] = child
			}
			continue
		}
		if name == "" {
			name = f.Name
		}
		fields[name] = f.Type
	}
	return fields
}
