package sentinel

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
	"noc.local/platform/internal/logcollector"
)

// Logs are explicit managed scopes. Storage and trust stay endpoint-owned.
type LogsConfig struct {
	Enabled          bool                        `yaml:"enabled" json:"enabled"`
	PollMilliseconds int                         `yaml:"poll_milliseconds" json:"poll_milliseconds"`
	Files            []logcollector.FileInput    `yaml:"files" json:"files"`
	Journals         []logcollector.JournalInput `yaml:"journals" json:"journals"`
}

func DefaultLogsConfig() LogsConfig {
	return LogsConfig{PollMilliseconds: 1000, Files: []logcollector.FileInput{}, Journals: []logcollector.JournalInput{}}
}
func (l LogsConfig) Validate() error {
	if l.PollMilliseconds < 100 || l.PollMilliseconds > 60000 || len(l.Files)+len(l.Journals) > 32 || l.Enabled && len(l.Files)+len(l.Journals) == 0 {
		return errors.New("sentinel_logs_scope_or_schedule_invalid")
	}
	ids := map[string]bool{}
	check := func(id string) error {
		if !utf8.ValidString(id) || id == "" || len(id) > 128 || strings.IndexFunc(id, unicode.IsControl) != -1 || ids[id] {
			return errors.New("sentinel_logs_input_identity_invalid")
		}
		ids[id] = true
		return nil
	}
	for _, f := range l.Files {
		if err := check(f.ID); err != nil {
			return err
		}
		if !safeAbsolute(f.Path) {
			return errors.New("sentinel_logs_file_path_invalid")
		}
		r, err := logcollector.NewFileReader(nil, f)
		if err != nil {
			return err
		}
		r.Close()
	}
	for _, j := range l.Journals {
		if err := check(j.ID); err != nil {
			return err
		}
		if j.JournalctlPath != "/usr/bin/journalctl" || (len(j.Units)+len(j.UserUnits) == 0) != j.AllUnits {
			return errors.New("sentinel_logs_journal_scope_invalid")
		}
		if _, err := logcollector.NewJournalReader(nil, j); err != nil {
			return err
		}
	}
	return nil
}
func validateLogsYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return errors.New("sentinel_logs_mapping_required")
	}
	for i := 0; i < len(n.Content); i += 2 {
		key, v := n.Content[i].Value, n.Content[i+1]
		switch key {
		case "enabled":
			if v.Kind != yaml.ScalarNode || v.Tag != "!!bool" || v.Value != "true" && v.Value != "false" {
				return errors.New("sentinel_logs_boolean_invalid")
			}
		case "poll_milliseconds":
			if err := logIntegerYAML(v); err != nil {
				return err
			}
		case "files", "journals":
			if v.Kind != yaml.SequenceNode {
				return errors.New("sentinel_logs_inputs_sequence_required")
			}
			for _, input := range v.Content {
				if input.Kind != yaml.MappingNode {
					return errors.New("sentinel_logs_input_mapping_required")
				}
				for k := 0; k < len(input.Content); k += 2 {
					field, value := input.Content[k].Value, input.Content[k+1]
					switch field {
					case "max_lines", "assembly_timeout_seconds", "initial_offset":
						if err := logIntegerYAML(value); err != nil {
							return err
						}
					case "units", "user_units":
						if value.Kind != yaml.SequenceNode {
							return errors.New("sentinel_logs_units_invalid")
						}
						for _, u := range value.Content {
							if u.Kind != yaml.ScalarNode || u.Tag != "!!str" {
								return errors.New("sentinel_logs_unit_type_invalid")
							}
						}
					case "all_units":
						if value.Kind != yaml.ScalarNode || value.Tag != "!!bool" || value.Value != "true" && value.Value != "false" {
							return errors.New("sentinel_logs_boolean_invalid")
						}
					default:
						if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
							return errors.New("sentinel_logs_input_string_invalid")
						}
					}
				}
			}
		}
	}
	return nil
}
func logIntegerYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.Tag != "!!int" || !allDigits(n.Value) || len(n.Value) > 1 && n.Value[0] == '0' {
		return errors.New("sentinel_logs_integer_invalid")
	}
	return nil
}
func nativeLogConfig(cfg Config, q *QueueConfig, identity *Identity, hash string) (logcollector.Config, error) {
	if q == nil {
		return logcollector.Config{}, errors.New("sentinel_log_queue_required")
	}
	if cfg.Logs == nil || !cfg.Logs.Enabled {
		return logcollector.Config{}, errors.New("sentinel_logs_disabled")
	}
	return logcollector.Config{SourceID: identity.Enrollment.SourceID, Directory: q.Directory, MaxBytes: q.MaxBytes, MaxEvents: q.MaxEvents, ReserveBytes: uint64(q.ReserveBytes), PollMilliseconds: cfg.Logs.PollMilliseconds, Files: cfg.Logs.Files, Journals: cfg.Logs.Journals, CaptureCertificates: identity.History(), Sentinel: &logcollector.SentinelProvenance{AgentID: identity.Enrollment.AgentID, CertificateSHA256: identity.CertificateSHA256, ConfigRevision: strconv.FormatUint(cfg.Revision, 10), ConfigSHA256: hash}}, nil
}

type logReply struct {
	Items []struct {
		Index       int    `json:"index"`
		State       string `json:"state"`
		ReceiptID   string `json:"receipt_id"`
		EventID     string `json:"event_id,omitempty"`
		Code        string `json:"code,omitempty"`
		Retryable   bool   `json:"retryable,omitempty"`
		Duplicate   bool   `json:"duplicate,omitempty"`
		ParseStatus string `json:"parse_status,omitempty"`
	} `json:"items"`
	Accepted   int    `json:"accepted"`
	Rejected   int    `json:"rejected"`
	Acceptance string `json:"acceptance"`
}

func (c *Client) SendLogs(ctx context.Context, events []logcollector.Event) ([]string, error) {
	if len(events) < 1 || len(events) > 8 {
		return nil, errors.New("sentinel_log_batch_invalid")
	}
	wire := []map[string]any{}
	seenEvents := map[string]bool{}
	for _, e := range events {
		if !IsUUID(e.EventID) || seenEvents[e.EventID] || e.SourceID != c.identity.Enrollment.SourceID || e.Sentinel == nil || e.Sentinel.Validate() != nil || e.Sentinel.AgentID != c.identity.Enrollment.AgentID || !c.identity.AcceptsCapture(e.Sentinel.CertificateSHA256) {
			return nil, errors.New("sentinel_log_identity_invalid")
		}
		seenEvents[e.EventID] = true
		wire = append(wire, map[string]any{"event_id": e.EventID, "raw_base64": e.RawBase64, "collector_metadata": map[string]any{"input_id": e.InputID, "input_generation": e.Generation, "observed_timestamp": e.ObservedAt, "incomplete": e.Incomplete, "incomplete_reason": e.Reason, "collection_mode": e.Mode, "start_offset": e.StartOffset, "end_offset": e.EndOffset, "journal_cursor": e.Checkpoint.Cursor, "journal_boot_id": e.Checkpoint.BootID, "sentinel": e.Sentinel}})
	}
	raw, err := json.Marshal(map[string]any{"source_id": c.identity.Enrollment.SourceID, "events": wire})
	if err != nil || len(raw) > 1<<20 {
		return nil, errors.New("sentinel_log_batch_budget")
	}
	var response logReply
	if err = c.telemetryRequest(ctx, c.agentPath()+"/logs", raw, &response, 64<<10); err != nil {
		return nil, err
	}
	if len(response.Items) != len(events) || response.Accepted+response.Rejected != len(events) {
		return nil, errors.New("sentinel_log_receipt_incomplete")
	}
	seen := map[int]bool{}
	accepted := []string{}
	for _, item := range response.Items {
		if item.Index < 0 || item.Index >= len(events) || seen[item.Index] {
			return nil, errors.New("sentinel_log_receipt_index_invalid")
		}
		seen[item.Index] = true
		if item.State == "accepted" || item.State == "indexed" {
			expected := logcollector.ReceiptID(c.config.WorkspaceID, c.identity.Enrollment.SourceID, events[item.Index].EventID)
			if item.ReceiptID != expected || item.EventID != expected {
				return nil, errors.New("sentinel_log_receipt_identity_invalid")
			}
			accepted = append(accepted, events[item.Index].EventID)
		} else if item.State != "rejected" && item.State != "unconfirmed" {
			return nil, errors.New("sentinel_log_receipt_state_invalid")
		}
	}
	if len(accepted) != response.Accepted {
		return nil, errors.New("sentinel_log_receipt_count_invalid")
	}
	return accepted, nil
}
func (c *Client) DeliverLogs(ctx context.Context, store *logcollector.Store) (int, error) {
	events, err := store.PendingFair(8)
	if err != nil || len(events) == 0 {
		return 0, err
	}
	accepted, err := c.SendLogs(ctx, events)
	if err != nil {
		return 0, err
	}
	for i, id := range accepted {
		if err = store.Acknowledge(id); err != nil {
			return i, err
		}
	}
	return len(accepted), nil
}

// Bounded status reports carry codes, never filesystem error text or log data.
type LogHealth struct {
	ObservedAt   time.Time                `json:"observed_at"`
	State        string                   `json:"state"`
	Queue        QueueStats               `json:"queue"`
	Captured     uint64                   `json:"captured"`
	Acknowledged uint64                   `json:"acknowledged"`
	InputStates  map[string]string        `json:"input_states"`
	InputStatus  *LogInputStatus          `json:"input_status,omitempty"`
	Accounting   *logcollector.Accounting `json:"accounting,omitempty"`
}

func (h LogHealth) Validate() error {
	if !utcTime(h.ObservedAt) || len(h.InputStates) > 32 || h.Queue.Events < 0 || h.Queue.Bytes < 0 || h.Queue.MaxBytes < 8<<20 || h.Queue.MaxBytes > 16<<30 || h.Queue.MaxEvents < 1 || h.Queue.MaxEvents > 100000 || h.Queue.Events > h.Queue.MaxEvents || h.Queue.Bytes > h.Queue.MaxBytes {
		return errors.New("sentinel_log_health_invalid")
	}
	switch h.State {
	case "starting", "idle", "unconfirmed", "receipt_confirmed", "disabled":
	default:
		return errors.New("sentinel_log_health_state_invalid")
	}
	if h.Queue.State != "ready" && h.Queue.State != "capacity" && h.Queue.State != "integrity_failure" && h.Queue.State != "closed" {
		return errors.New("sentinel_log_health_queue_invalid")
	}
	if h.Accounting != nil && h.Accounting.Validate() != nil {
		return errors.New("sentinel_log_accounting_invalid")
	}
	for id, state := range h.InputStates {
		if id == "" || len(id) > 128 || strings.IndexFunc(id, unicode.IsControl) != -1 || !utf8.ValidString(id) || state != "available" && state != "input_unavailable" {
			return errors.New("sentinel_log_health_input_invalid")
		}
	}
	if h.InputStatus != nil {
		if h.InputStatus.Format != 1 || h.InputStatus.Inputs == nil || len(h.InputStatus.Inputs) != len(h.InputStates) {
			return errors.New("sentinel_log_input_status_invalid")
		}
		for id, observation := range h.InputStatus.Inputs {
			state, exists := h.InputStates[id]
			expected := "input_unavailable"
			if observation.State == "available" {
				expected = "available"
			}
			if !exists || state != expected || observation.Validate() != nil || observation.ObservedAt != nil && observation.ObservedAt.After(h.ObservedAt) {
				return errors.New("sentinel_log_input_status_invalid")
			}
			for _, code := range observation.Issues {
				if code == "admission_backpressure" && h.Queue.State == "ready" {
					return errors.New("sentinel_log_input_status_invalid")
				}
			}
		}
	}
	return nil
}

type LogInputStatus struct {
	Format int                                      `json:"format"`
	Inputs map[string]logcollector.InputObservation `json:"inputs"`
}

func (s *LogInputStatus) Clone() *LogInputStatus {
	if s == nil {
		return nil
	}
	copy := &LogInputStatus{Format: s.Format, Inputs: map[string]logcollector.InputObservation{}}
	for id, observation := range s.Inputs {
		copy.Inputs[id] = observation.Clone()
	}
	return copy
}

// LogHealthFromStatus contains observation facts, not inferred source access.
// No error text/paths are copied. Older collector statuses remain ambiguous.
func LogHealthFromStatus(status logcollector.Status, cfg LogsConfig) LogHealth {
	at, _ := time.Parse(time.RFC3339Nano, status.At)
	h := LogHealth{ObservedAt: at, State: status.DeliveryState, Queue: QueueStats{Events: status.Buffer.QueuedEvents, Bytes: status.Buffer.QueuedBytes, MaxEvents: status.Buffer.MaxEvents, MaxBytes: status.Buffer.MaxBytes, State: status.Buffer.State}, Captured: status.CapturedThisProcess, Acknowledged: status.AcknowledgedThisProcess, InputStates: map[string]string{}, Accounting: status.Buffer.Accounting}
	if h.State == "unknown" {
		h.State = "starting"
	}
	if h.Queue.State == "" {
		h.Queue.State = "ready"
	}
	if h.Queue.State == "ready" && (h.Queue.Events >= h.Queue.MaxEvents || h.Queue.Bytes >= h.Queue.MaxBytes) {
		h.Queue.State = "capacity"
	}
	if status.InputObservations != nil {
		h.InputStatus = &LogInputStatus{Format: 1, Inputs: map[string]logcollector.InputObservation{}}
	}
	input := func(id string) {
		observation, exists := status.InputObservations[id]
		if h.InputStatus != nil {
			if !exists {
				observation = logcollector.InputObservation{State: "pending"}
			}
			h.InputStatus.Inputs[id] = observation.Clone()
			h.InputStates[id] = "input_unavailable"
			if observation.State == "available" {
				h.InputStates[id] = "available"
			}
			for _, code := range observation.Issues {
				if code == "admission_backpressure" && h.Queue.State == "ready" {
					h.Queue.State = "capacity"
				}
			}
			return
		}
		h.InputStates[id] = "available"
		if status.InputErrors[id] != "" {
			h.InputStates[id] = "input_unavailable"
			if status.InputErrors[id] == logcollector.ErrCapacity.Error() && h.Queue.State == "ready" {
				h.Queue.State = "capacity"
			}
		}
	}
	for _, f := range cfg.Files {
		input(f.ID)
	}
	for _, j := range cfg.Journals {
		input(j.ID)
	}
	return h
}

// Reusing an input ID for a different source would mix old checkpoints with a
// new authorized scope. Use a new ID for a changed path/journal selector/mode.
func ValidateLogScopeEvolution(previous, next Config) error {
	scopes := func(cfg Config) map[string]string {
		result := map[string]string{}
		if cfg.Logs == nil {
			return result
		}
		for _, f := range cfg.Logs.Files {
			raw, _ := json.Marshal(struct {
				Kind, Path, Mode, SHA256 string
				Offset                   int64
			}{"file", f.Path, f.Mode, f.InitialSHA256, f.InitialOffset})
			result[f.ID] = string(raw)
		}
		for _, j := range cfg.Logs.Journals {
			units := append([]string(nil), j.Units...)
			sort.Strings(units)
			userUnits := append([]string(nil), j.UserUnits...)
			sort.Strings(userUnits)
			raw, _ := json.Marshal(struct {
				Kind, Since, Mode string
				Units             []string
				AllUnits          bool
				UserUnits         []string `json:",omitempty"`
			}{"journald", j.Since, j.Mode, units, j.AllUnits, userUnits})
			result[j.ID] = string(raw)
		}
		return result
	}
	old := scopes(previous)
	for id, scope := range scopes(next) {
		if prior, ok := old[id]; ok && prior != scope {
			return errors.New("sentinel_log_input_scope_requires_new_id")
		}
	}
	return nil
}
