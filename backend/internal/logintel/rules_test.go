package logintel

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

var catalogueMessages = map[string]string{
	"LIN-AUTH-001": "Failed password for analyst from 198.51.100.10 port 1024 ssh2",
	"LIN-AUTH-002": "Failed password for analyst from 198.51.100.10 port 1024 ssh2",
	"LIN-AUTH-003": "Failed password for analyst from 198.51.100.10 port 1024 ssh2",
	"LIN-AUTH-004": "Accepted publickey for root from 198.51.100.10 port 1024 ssh2",
	"LIN-AUTH-005": "pam_unix(sudo:auth): authentication failure; user=analyst",
	"LIN-AUTH-006": "analyst is NOT in sudoers",
	"LIN-AUTH-007": "useradd[200]: new user: name=analyst, UID=1002, GID=1002",
	"LIN-AUTH-008": "usermod[100]: add analyst to group wheel",
	"LIN-AUTH-009": "audit: file write /home/analyst/.ssh/authorized_keys",
	"LIN-AUTH-010": "Failed password for analyst from 198.51.100.10 port 1024 ssh2",
	"LIN-AUTH-011": "Accepted publickey for root from 198.51.100.10 port 1024 ssh2",
	"LIN-INT-001":  "audit: file write /etc/shadow",
	"LIN-INT-002":  "Created symlink /etc/systemd/system/multi-user.target.wants/agent.service",
	"LIN-INT-003":  "type=KERN_MODULE op=load res=1 name=example",
	"LIN-INT-004":  "auditd[100]: exiting, audit service stopped",
	"LIN-INT-005":  "rsyslogd[100]: stopping service",
	"LIN-INT-006":  "crontab[100]: REPLACE analyst",
	"LIN-INT-007":  "audit: chmod path=/opt/example mode=4755",
	"LIN-OPS-001":  "example.service: Main process exited, code=exited, status=1/FAILURE",
	"LIN-OPS-002":  "application write: No space left on device",
	"LIN-OPS-003":  "EXT4-fs error (device vda1): corrupted journal",
	"LIN-OPS-004":  "Out of memory: Killed process 500 (example) total-vm:100000kB",
	"LIN-OPS-005":  "Kernel panic - not syncing: fatal exception",
	"LIN-OPS-006":  "eth0: Link is Down",
	"LIN-OPS-007":  "curl: could not resolve host example.invalid",
	"LIN-OPS-008":  "postgres connection refused to local database",
	"LIN-OPS-009":  "HTTP request completed with status 503",
	"NET-001":      "firewall configuration changed by administrator",
	"NET-002":      "firewall DROP IN=eth0 SRC=198.51.100.10 DST=192.0.2.1",
	"NET-003":      "openvpn: AUTH_FAILED authentication failed from 198.51.100.10",
	"NET-004":      "listener inventory: new TCP listener on 8080",
	"NET-005":      "DNS query returned SERVFAIL",
	"NET-006":      "connection event to 203.0.113.20 port 443",
}

func catalogueFixture(rule Rule, from time.Time) []Event {
	count := rule.Threshold
	if rule.Type == "sequence" {
		count = 6
	}
	result := []Event{}
	for i := 0; i < count; i++ {
		e := Event{SchemaVersion: 1, EventID: fmt.Sprintf("fixture-%06d", i), WorkspaceID: "workspace-one", Site: "site-one", SourceID: "collector-one", SourceName: "test collector", Hostname: "host-one", SourceIP: "198.51.100.10", DestinationIP: "203.0.113.20", Application: "sshd", UserName: "analyst", Service: "example.service", Message: catalogueMessages[rule.ID], Timestamp: from.Add(time.Duration(i+1) * time.Millisecond), ReceivedTimestamp: from.Add(time.Duration(i+1) * time.Millisecond), StructuredFields: map[string]any{"http_status": 503, "path": "/home/analyst/.ssh/authorized_keys", "approved_listener": false, "port": 8080, "network_direction": "outbound"}, IngestionMetadata: map[string]any{"timestamp_status": "valid"}}
		switch rule.ID {
		case "LIN-AUTH-003":
			if i == 5 {
				e.Message = "Accepted publickey for analyst from 198.51.100.10 port 1024 ssh2"
			}
		case "LIN-AUTH-009", "LIN-INT-001":
			e.EventAction = "file_write"
			if rule.ID == "LIN-INT-001" {
				e.StructuredFields["path"] = "/etc/shadow"
			}
		case "LIN-AUTH-010":
			e.UserName = fmt.Sprintf("user-%d", i)
		case "NET-004":
			e.EventAction = "listener_started"
		case "NET-006":
			e.EventAction = "connection_open"
		}
		result = append(result, e)
	}
	return result
}

func TestEveryCatalogueRuleHasPositiveAndNegativeFixtures(t *testing.T) {
	from := time.Date(2026, 11, 16, 20, 0, 0, 0, time.UTC)
	if len(Catalogue()) != 33 || len(catalogueMessages) != 33 {
		t.Fatal("initial catalogue must include all 33 requested rules")
	}
	seen := map[string]bool{}
	for _, prototype := range Catalogue() {
		t.Run(prototype.ID, func(t *testing.T) {
			rule := prototype
			rule.WorkspaceID = "workspace-one"
			if seen[rule.ID] {
				t.Fatal("duplicate catalogue ID")
			}
			seen[rule.ID] = true
			if rule.Status != "draft" || rule.Description == "" || len(rule.DataRequirements) == 0 || rule.FalsePositiveNotes == "" {
				t.Fatal("catalogue lacks lifecycle/data/false positive metadata")
			}
			if err := ValidateRule(rule); err != nil {
				t.Fatal(err)
			}
			events := catalogueFixture(rule, from)
			to := from.Add(time.Duration(rule.WindowSeconds) * time.Second)
			result, err := EvaluateDetailed(rule, events, from, to)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Detections) != 1 {
				t.Fatalf("expected one detection, got %+v", result)
			}
			d := result.Detections[0]
			if d.RuleID != rule.ID || d.RuleVersion != 1 || d.RuleSHA256 != RuleHash(rule) || len(d.SourceEventIDs) != len(events) || d.MatchCount < rule.Threshold || len(d.AffectedAssets) != 0 {
				t.Fatalf("incomplete detection: %+v", d)
			}
			if result.Coverage.State != "unverified" {
				t.Fatal("events alone must not claim known source coverage")
			}
			for i := range events {
				events[i].Message = "routine operation"
				events[i].EventAction = "routine"
				events[i].StructuredFields["path"] = "/tmp/ordinary"
				events[i].StructuredFields["http_status"] = 200
				events[i].StructuredFields["approved_listener"] = true
				events[i].StructuredFields["network_direction"] = "inbound"
			}
			negative, err := Evaluate(rule, events, from, to)
			if err != nil || len(negative) != 0 {
				t.Fatalf("negative fixture matched: %+v, %v", negative, err)
			}
		})
	}
}

func testRule() Rule {
	r, _ := CatalogueRule("LIN-AUTH-001")
	r.WorkspaceID = "workspace-one"
	r.Threshold = 2
	return r
}
func testWindow() (time.Time, time.Time) {
	from := time.Date(2026, 11, 16, 20, 0, 0, 0, time.UTC)
	return from, from.Add(300 * time.Second)
}

func TestRuleRetryDedupConflictAndScope(t *testing.T) {
	rule := testRule()
	from, to := testWindow()
	events := catalogueFixture(rule, from)
	duplicate := append(append([]Event{}, events...), events[0])
	detections, err := Evaluate(rule, duplicate, from, to)
	if err != nil || len(detections) != 1 || detections[0].MatchCount != 2 {
		t.Fatalf("retry changed count: %+v %v", detections, err)
	}
	conflict := events[0]
	conflict.Message = "altered bytes"
	duplicate[len(duplicate)-1] = conflict
	if _, err := Evaluate(rule, duplicate, from, to); err == nil {
		t.Fatal("immutable identity conflict accepted")
	}
	events[1].WorkspaceID = "another-workspace"
	detections, err = Evaluate(rule, events, from, to)
	if err != nil || len(detections) != 0 {
		t.Fatal("cross-workspace event affected threshold")
	}
	events[1].WorkspaceID = rule.WorkspaceID
	events[1].Site = "another-site"
	rule.Site = "site-one"
	detections, err = Evaluate(rule, events, from, to)
	if err != nil || len(detections) != 0 {
		t.Fatal("cross-site event affected threshold")
	}
}

func TestRuleEventOrderAndExactWindowBounds(t *testing.T) {
	rule := testRule()
	from, to := testWindow()
	events := catalogueFixture(rule, from)
	first, err := Evaluate(rule, events, from, to)
	if err != nil {
		t.Fatal(err)
	}
	events[0], events[1] = events[1], events[0]
	second, err := Evaluate(rule, events, from, to)
	if err != nil || !reflect.DeepEqual(first, second) {
		t.Fatal("arrival order changed deterministic evidence")
	}
	events[0].Timestamp = to
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 0 {
		t.Fatal("exclusive window end was counted")
	}
	events[0].Timestamp = from
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 1 {
		t.Fatal("inclusive window start excluded")
	}
}

func TestRuleLateSkewAndCoverageNeverClaimClean(t *testing.T) {
	rule := testRule()
	from, to := testWindow()
	events := catalogueFixture(rule, from)
	events[0].ReceivedTimestamp = to.Add(121 * time.Second)
	events[1].IngestionMetadata["timestamp_status"] = "skewed"
	result, err := EvaluateWithCoverage(rule, events, from, to, []string{})
	if err != nil || result.IgnoredLate != 1 || result.IgnoredSkewed != 1 || len(result.Detections) != 0 || result.Coverage.State != "insufficient_data" || len(result.Coverage.Missing) != 1 {
		t.Fatalf("bad coverage: %+v %v", result, err)
	}
	events = catalogueFixture(rule, from)
	events[0].Hostname = ""
	result, err = EvaluateWithCoverage(rule, events, from, to, rule.DataRequirements)
	if err != nil || result.Coverage.State != "insufficient_data" || result.Coverage.MissingFieldEvents != 1 {
		t.Fatalf("missing normalized field hidden: %+v %v", result, err)
	}
}

func TestRuleSequenceRejectsTimestampTiesAndWrongOrder(t *testing.T) {
	rule, _ := CatalogueRule("LIN-AUTH-003")
	rule.WorkspaceID = "workspace-one"
	from, _ := testWindow()
	to := from.Add(600 * time.Second)
	events := catalogueFixture(rule, from)
	events[5].Timestamp = events[4].Timestamp
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 0 {
		t.Fatal("timestamp tie was claimed as causal order")
	}
	events[5].Timestamp = from
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 0 {
		t.Fatal("success before failures matched")
	}
}

func TestRuleExceptionsAllowDenyAndAbsoluteSuppression(t *testing.T) {
	rule := testRule()
	from, to := testWindow()
	events := catalogueFixture(rule, from)
	for _, kind := range []string{"exception", "allow", "suppression"} {
		t.Run(kind, func(t *testing.T) {
			r := rule
			condition := Condition{Field: "source_ip", Operator: "eq", Value: "198.51.100.10"}
			switch kind {
			case "exception":
				r.Exceptions = []Condition{condition}
			case "allow":
				r.AllowList = []Condition{condition}
			case "suppression":
				r.Suppressions = []Suppression{{Name: "approved maintenance", StartsAt: from, EndsAt: to, Conditions: []Condition{condition}}}
			}
			result, err := EvaluateDetailed(r, events, from, to)
			if err != nil || len(result.Detections) != 0 || len(result.Suppressed) != 2 {
				t.Fatalf("suppression not retained: %+v %v", result, err)
			}
			if kind == "suppression" {
				r.Suppressions[0].EndsAt = from.Add(time.Nanosecond)
				result, err = EvaluateDetailed(r, events, from, to)
				if err != nil || len(result.Detections) != 1 {
					t.Fatal("expired maintenance suppressed events")
				}
			}
		})
	}
	rule.DenyList = []Condition{{Field: "source_ip", Operator: "eq", Value: "192.0.2.1"}}
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 0 {
		t.Fatal("deny list restriction ignored")
	}
}

func TestRuleDistinctCountAndNumericAggregations(t *testing.T) {
	rule := testRule()
	rule.Conditions = nil
	rule.DistinctField = "user_name"
	from, to := testWindow()
	events := catalogueFixture(rule, from)
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 0 {
		t.Fatal("same user counted as two distinct users")
	}
	events[1].UserName = "other"
	if detections, err := Evaluate(rule, events, from, to); err != nil || len(detections) != 1 {
		t.Fatal("distinct threshold failed")
	}
	rule.DistinctField = ""
	rule.Type = "aggregation"
	rule.AggregateField = "structured_fields.bytes"
	rule.Comparison = "gte"
	rule.NumericThreshold = 30
	events[0].StructuredFields["bytes"] = 10
	events[1].StructuredFields["bytes"] = 20
	for _, sample := range []struct {
		function  string
		threshold float64
		want      bool
	}{{"sum", 30, true}, {"avg", 16, false}, {"min", 10, true}, {"max", 20, true}, {"distinct", 3, false}} {
		t.Run(sample.function, func(t *testing.T) {
			r := rule
			r.Aggregation = sample.function
			r.NumericThreshold = sample.threshold
			result, err := Evaluate(r, events, from, to)
			if err != nil || (len(result) > 0) != sample.want {
				t.Fatalf("aggregate=%s: %+v %v", sample.function, result, err)
			}
		})
	}
	rule.Aggregation = "sum"
	events[0].StructuredFields["bytes"] = "NaN"
	result, err := EvaluateDetailed(rule, events, from, to)
	if err != nil || result.Coverage.State != "insufficient_data" || len(result.Detections) != 0 {
		t.Fatal("invalid aggregate appeared clean")
	}
}

func TestRuleScheduleTimezoneOvernightAndDST(t *testing.T) {
	schedule := &RuleSchedule{Timezone: "Europe/Berlin", Weekdays: []int{0}, StartMinute: 60, EndMinute: 240}
	location, err := time.LoadLocation(schedule.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	// Both repeated 02:30 instants on the DST fall-back Sunday are in the local interval.
	for _, utc := range []string{"2026-10-25T00:30:00Z", "2026-10-25T01:30:00Z"} {
		at, _ := time.Parse(time.RFC3339, utc)
		if !scheduleMatches(at, schedule, location) {
			t.Fatal("DST occurrence misclassified")
		}
	}
	schedule.Weekdays = []int{1}
	schedule.StartMinute = 1320
	schedule.EndMinute = 120
	at, _ := time.Parse(time.RFC3339, "2026-11-16T23:30:00Z")
	if !scheduleMatches(at, schedule, location) {
		t.Fatal("overnight shift failed")
	}
	schedule.Outside = true
	if scheduleMatches(at, schedule, location) {
		t.Fatal("outside schedule inversion failed")
	}
}

func TestRuleValidationRegexAbuseAndBudgets(t *testing.T) {
	rule := testRule()
	rule.Conditions = []Condition{{Field: "message", Operator: "regex", Value: `(a+)\1`}}
	if ValidateRule(rule) == nil {
		t.Fatal("backreference accepted")
	}
	rule = testRule()
	rule.Conditions = []Condition{{Field: "message", Operator: "regex", Value: strings.Repeat("a", 2049)}}
	if ValidateRule(rule) == nil {
		t.Fatal("oversized regex accepted")
	}
	rule = testRule()
	rule.Conditions = []Condition{{Field: "message", Operator: "regex", Value: `(a+)+$`}}
	if err := ValidateRule(rule); err != nil {
		t.Fatal("RE2-safe nested repetition should compile", err)
	}
	from, to := testWindow()
	events := catalogueFixture(rule, from)
	events[0].Message = strings.Repeat("a", 262145)
	if _, err := Evaluate(rule, events, from, to); !errors.Is(err, ErrRuleBudget) {
		t.Fatal("oversized event bypassed budget", err)
	}
	if _, err := Evaluate(rule, nil, from, to.Add(time.Second)); !errors.Is(err, ErrRuleBudget) {
		t.Fatal("oversized time window accepted", err)
	}
	rule.WorkspaceID = ""
	if _, err := Evaluate(rule, nil, from, to); err == nil {
		t.Fatal("unscoped evaluation accepted")
	}
}

func TestRuleHashAndLifecycleAreStable(t *testing.T) {
	rule := testRule()
	hash := RuleHash(rule)
	bytes, err := json.Marshal(rule)
	if err != nil {
		t.Fatal(err)
	}
	var restored Rule
	if err = json.Unmarshal(bytes, &restored); err != nil {
		t.Fatal(err)
	}
	if hash != RuleHash(restored) {
		t.Fatal("round trip altered immutable rule hash")
	}
	restored.Version++
	if hash == RuleHash(restored) {
		t.Fatal("version omitted from rule identity")
	}
	for _, pair := range [][2]string{{"draft", "testing"}, {"testing", "enabled"}, {"enabled", "disabled"}, {"disabled", "archived"}} {
		if !ValidRuleTransition(pair[0], pair[1]) {
			t.Fatal("legal lifecycle transition rejected", pair)
		}
	}
	for _, pair := range [][2]string{{"draft", "enabled"}, {"enabled", "archived"}, {"archived", "enabled"}} {
		if ValidRuleTransition(pair[0], pair[1]) {
			t.Fatal("unsafe lifecycle transition accepted", pair)
		}
	}
}

func TestCatalogueJSONNormalizationToDetection(t *testing.T) {
	from, _ := testWindow()
	for _, prototype := range Catalogue() {
		t.Run(prototype.ID, func(t *testing.T) {
			rule := prototype
			rule.WorkspaceID = "workspace-one"
			to := from.Add(time.Duration(rule.WindowSeconds) * time.Second)
			events := []Event{}
			for _, fixture := range catalogueFixture(rule, from) {
				message := fixture.Message
				if rule.ID == "LIN-AUTH-010" {
					message = strings.ReplaceAll(message, "analyst", fixture.UserName)
				}
				fields := map[string]any{"message": message, "timestamp": fixture.Timestamp.Format(time.RFC3339Nano), "hostname": fixture.Hostname, "source_ip": fixture.SourceIP, "destination_ip": fixture.DestinationIP, "application": fixture.Application, "service": fixture.Service, "user_name": fixture.UserName, "event.action": fixture.EventAction, "workspace_id": "attacker-selected-workspace"}
				for key, value := range fixture.StructuredFields {
					fields[key] = value
				}
				raw, err := json.Marshal(fields)
				if err != nil {
					t.Fatal(err)
				}
				event, err := Normalize(raw, NormalizeOptions{EventID: fixture.EventID, WorkspaceID: rule.WorkspaceID, Site: fixture.Site, SourceID: fixture.SourceID, ReceivedAt: fixture.Timestamp})
				if err != nil {
					t.Fatal(err)
				}
				if event.WorkspaceID != rule.WorkspaceID || event.RawBase64 == "" || event.RawSHA256 == "" {
					t.Fatal("normalization lost raw bytes or trusted scope")
				}
				events = append(events, event)
			}
			detections, err := Evaluate(rule, events, from, to)
			if err != nil || len(detections) != 1 {
				t.Fatalf("normalized catalogue fixture failed: %+v %v", detections, err)
			}
		})
	}
}

func TestNativeAuditReadObservationDoesNotClaimFileModification(t *testing.T) {
	rule, _ := CatalogueRule("LIN-AUTH-009")
	rule.WorkspaceID = "workspace-one"
	from, to := testWindow()
	for _, sample := range []struct {
		message string
		want    bool
	}{{`type=PATH msg=audit(1794859200.000:123): name="/home/analyst/.ssh/authorized_keys" key="authorized_keys"`, false}, {`type=SYSCALL msg=audit(1794859200.000:123): name="/home/analyst/.ssh/authorized_keys" key="authorized_keys" op=write success=yes`, true}} {
		raw := []byte("<86>1 " + from.Add(time.Second).Format(time.RFC3339) + " host-one auditd 100 - - " + sample.message)
		event, err := Normalize(raw, NormalizeOptions{EventID: "audit-fixture", WorkspaceID: rule.WorkspaceID, Site: "site-one", SourceID: "collector-one", ReceivedAt: from.Add(time.Second)})
		if err != nil {
			t.Fatal(err)
		}
		detections, err := Evaluate(rule, []Event{event}, from, to)
		if err != nil || (len(detections) > 0) != sample.want {
			t.Fatalf("audit modification inference wrong: event=%+v detections=%+v err=%v", event, detections, err)
		}
	}
}

func TestCooldownBoundaryAndRuleScope(t *testing.T) {
	from, _ := testWindow()
	previous := Detection{WorkspaceID: "one", Site: "site", RuleID: "rule", GroupKey: "group", Timestamp: from}
	current := previous
	current.Timestamp = from.Add(299 * time.Second)
	if !CooldownActive(previous, current, 300) {
		t.Fatal("cooldown did not suppress repeated group")
	}
	current.Timestamp = from.Add(300 * time.Second)
	if CooldownActive(previous, current, 300) {
		t.Fatal("exclusive cooldown end suppressed new detection")
	}
	current.Timestamp = from.Add(time.Second)
	current.WorkspaceID = "another"
	if CooldownActive(previous, current, 300) {
		t.Fatal("cooldown leaked workspace")
	}
}
