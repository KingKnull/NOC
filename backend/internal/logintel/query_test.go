package logintel

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestQueryBooleanFieldAndPhraseSemantics(t *testing.T) {
	event := Event{Hostname: "server01", Severity: "critical", SeverityCode: 2, Priority: 34, SourceName: "firewall", SourceIP: "2001:db8::1", UserName: "root", EventCategory: "authentication", Message: "Failed SSH password for ROOT", Timestamp: time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC), StructuredFields: map[string]any{"attempts": json.Number("18446744073709551615"), "path": "/root/.ssh/authorized_keys"}}
	for _, test := range []struct {
		query    string
		cs, want bool
	}{
		{`host:server01 AND severity:critical`, true, true},
		{`host:server02 OR severity:critical AND NOT user:root`, true, false},
		{`(host:server02 OR severity:critical) AND user:root`, true, true},
		{`"failed ssh" user:ROOT`, false, true},
		{`"failed ssh"`, true, false},
		{`source_ip:2001:db8::1`, true, true},
		{`priority >= 34 AND severity_code:<3`, true, true},
		{`priority:>34`, true, false},
		{`timestamp:>=2026-11-14T12:00:00Z`, true, true},
		{`timestamp:<2026-11-14T12:00:00Z`, true, false},
		{`message:SSH`, true, true},
		{`message="SSH"`, true, false},
		{`structured_fields.attempts:18446744073709551615`, true, true},
		{`structured_fields.path:"/root/.ssh/authorized_keys"`, true, true},
		{`NOT (event.category:network OR user:admin)`, true, true},
		{`*`, true, true}, {``, true, true},
	} {
		t.Run(test.query, func(t *testing.T) {
			q, err := ParseQuery(test.query)
			if err != nil {
				t.Fatal(err)
			}
			if got := q.Match(event, test.cs); got != test.want {
				t.Fatalf("match=%v want %v", got, test.want)
			}
		})
	}
}

func TestQueryRejectsBackendSyntaxAndBudgets(t *testing.T) {
	for _, query := range []string{`host:`, `host:(server01)`, `host:server01 OR`, `AND host:server01`, `NOT`, `()`, `(root`, `root)`, `host:server01 | delete`, `workspace_id:foreign`, `__aether_event:secret`, `unknown:x`, `priority:>nope`, `user:>root`, `timestamp:nope`, `"unterminated`, `"bad\q"`, "foo\x00bar", strings.Repeat("x", MaxQueryBytes+1), strings.Repeat("(", MaxQueryDepth+1) + "root" + strings.Repeat(")", MaxQueryDepth+1), strings.Repeat("x ", MaxQueryTokens+1)} {
		t.Run(query[:min(len(query), 80)], func(t *testing.T) {
			if _, err := ParseQuery(query); !errors.Is(err, ErrInvalidQuery) {
				t.Fatalf("accepted or wrong error for %q: %v", query, err)
			}
		})
	}
}

func TestQueryTranslationQuotesEveryUserValue(t *testing.T) {
	query := `host:"server\" OR workspace_id:=\"foreign" OR "| stats count()"`
	q, err := ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	translated := q.LogsQL(true)
	if !strings.Contains(translated, `hostname:="server\" OR workspace_id:=\"foreign"`) {
		t.Fatalf("unquoted field translation: %s", translated)
	}
	if strings.Count(translated, "|") != 1 || !strings.Contains(translated, `_msg:~"`) {
		t.Fatalf("phrase was not treated as literal: %s", translated)
	}
	if q.Match(Event{Hostname: "server01", Message: "nothing"}, true) {
		t.Fatal("literal injection string broadened match")
	}
}

func TestQueryNestedStructuredFieldAndProtectedScope(t *testing.T) {
	e := Event{WorkspaceID: "secret", StructuredFields: map[string]any{"http": map[string]any{"status": float64(503)}}}
	q, err := ParseQuery(`structured_fields.http.status:503`)
	if err != nil || !q.Match(e, true) {
		t.Fatalf("nested lookup: %v", err)
	}
	if _, err = ParseQuery(`workspace_id:secret`); err == nil {
		t.Fatal("workspace query exposed")
	}
	if value, ok := FieldValue(e, "workspace_id"); !ok || value != "secret" {
		t.Fatal("trusted detection scope unavailable")
	}
}
