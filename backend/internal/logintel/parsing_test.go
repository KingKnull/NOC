package logintel

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func logParseOptions() NormalizeOptions {
	return NormalizeOptions{EventID: "event-one", WorkspaceID: "workspace-authenticated", Site: "tripoli", SourceID: "source-authenticated", SourceName: "Linux01", SourceType: "linux", PeerIP: "192.0.2.10", ReceivedAt: time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)}
}

func TestNormalizeAPTHistoryKeepsHistoricalClockAndExactOriginal(t *testing.T) {
	options := logParseOptions()
	options.ReceivedAt = time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	options.Location = time.FixedZone("host", 2*60*60)
	for _, header := range []string{"Start-Date: 2026-06-01  02:00:00", "Log started on: 2026-06-01  02:00:00"} {
		raw := []byte(header + "\nCommandline: apt install example\nEnd-Date: 2026-06-01  02:01:00\n")
		event, err := Normalize(raw, options)
		if err != nil || event.Timestamp != time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) || event.IngestionMetadata["timestamp_status"] != "parsed" || event.IngestionMetadata["late_arrival"] != true {
			t.Fatal("historic apt clock lost", err, event.Timestamp, event.IngestionMetadata)
		}
		original, _ := base64.StdEncoding.DecodeString(event.RawBase64)
		if !bytes.Equal(original, raw) {
			t.Fatal("apt original changed")
		}
	}
}

func TestNormalizeRFC3164YearAndSSH(t *testing.T) {
	raw := []byte("<38>Dec 31 23:59:59 server01 sshd[234]: Failed password for invalid user admin from 198.51.100.4 port 33534 ssh2")
	e, err := Normalize(raw, logParseOptions())
	if err != nil {
		t.Fatal(err)
	}
	if e.Timestamp.Year() != 2025 || e.Hostname != "server01" || e.ProcessID != "234" || e.Facility != 4 || e.Severity != "info" || e.UserName != "admin" || e.SourceIP != "198.51.100.4" || e.EventAction != "ssh_login" || e.EventOutcome != "failure" {
		t.Fatalf("incorrect normalized event: %+v", e)
	}
	if e.TransportPeerIP != "192.0.2.10" || e.IngestionMetadata["timestamp_status"] != "inferred" {
		t.Fatalf("missing source/timestamp provenance: %+v", e)
	}
	decoded, err := base64.StdEncoding.DecodeString(e.RawBase64)
	if err != nil || !bytes.Equal(decoded, raw) {
		t.Fatal("original bytes changed")
	}
}

func TestNormalizeRFC5424StructuredDataAndTimezone(t *testing.T) {
	raw := []byte(`<165>1 2026-01-01T02:00:00+02:00 firewall app 234 ID47 [example@32473 key="a\]b\"c\\d"][second x="1"] firewall denied`)
	e, err := Normalize(raw, logParseOptions())
	if err != nil {
		t.Fatal(err)
	}
	if e.ParseStatus != "parsed" || e.Timestamp.Hour() != 0 || e.Facility != 20 || e.Severity != "notice" || e.EventCode != "ID47" || e.Message != "firewall denied" {
		t.Fatalf("bad RFC5424 parse: %+v", e)
	}
	f := e.StructuredFields["syslog_structured_data"].(map[string]any)["example@32473"].(map[string]any)
	if f["key"] != "a]b\"c\\d" {
		t.Fatalf("bad structured escape: %#v", f)
	}
}

func TestNormalizeJournaldScopeAndJSONTypes(t *testing.T) {
	raw := []byte(`{"MESSAGE":"Accepted publickey for root from 198.51.100.4 port 22 ssh2","__REALTIME_TIMESTAMP":"1767225600000000","_HOSTNAME":"linux01","SYSLOG_IDENTIFIER":"sshd","PRIORITY":"5","workspace_id":"forged","source_id":"forged","count":9007199254740993,"nested":{"source":"kept"}}`)
	e, err := Normalize(raw, logParseOptions())
	if err != nil {
		t.Fatal(err)
	}
	if e.WorkspaceID != "workspace-authenticated" || e.SourceID != "source-authenticated" || e.SourceIP != "198.51.100.4" || e.ParserName != "journald+linux-ssh" || e.EventOutcome != "success" || e.UserName != "root" || e.Severity != "notice" {
		t.Fatalf("bad journald parse: %+v", e)
	}
	if value := e.StructuredFields["count"]; value == nil || value.(interface{ String() string }).String() != "9007199254740993" {
		t.Fatalf("integer lost precision: %#v", value)
	}
}

func TestNormalizeFallbacksAndOriginalPreservation(t *testing.T) {
	inputs := [][]byte{[]byte(`{"a":1,"a":2}`), []byte(`{"message":"broken"`), []byte(`[{"message":"batch is not one event"}]`), []byte("<192>Jan  1 00:00:00 host invalid priority"), []byte(`<34>1 invalid-date host app - - [id x="broken] text`), {0xff, 0xfe, '\n', '<', 's', 'c', 'r', 'i', 'p', 't', '>'}}
	for _, raw := range inputs {
		t.Run(string(raw), func(t *testing.T) {
			e, err := Normalize(raw, logParseOptions())
			if err != nil {
				t.Fatal(err)
			}
			if e.Message == "" || e.RawSHA256 == "" || e.ParserVersion == "" {
				t.Fatal("unknown event disappeared")
			}
			decoded, _ := base64.StdEncoding.DecodeString(e.RawBase64)
			if !bytes.Equal(decoded, raw) {
				t.Fatal("fallback lost original bytes")
			}
			if raw[0] == '{' && e.ParseStatus != "failed" {
				t.Fatalf("malformed JSON accepted: %+v", e)
			}
		})
	}
	if _, err := Normalize(bytes.Repeat([]byte{'x'}, MaxEventBytes+1), logParseOptions()); err == nil {
		t.Fatal("oversized event accepted")
	}
	opts := logParseOptions()
	opts.WorkspaceID = ""
	if _, err := Normalize([]byte("text"), opts); err == nil {
		t.Fatal("missing source authority accepted")
	}
}

func TestNormalizeClockSkewAndIdenticalSeparateEvents(t *testing.T) {
	raw := []byte(`{"timestamp":"2026-01-02T00:00:00Z","message":"same event text"}`)
	opts := logParseOptions()
	one, err := Normalize(raw, opts)
	if err != nil {
		t.Fatal(err)
	}
	opts.EventID = "second-occurrence"
	two, err := Normalize(raw, opts)
	if err != nil {
		t.Fatal(err)
	}
	if one.EventID == two.EventID || one.RawSHA256 != two.RawSHA256 || one.IngestionMetadata["timestamp_status"] != "future_skew" {
		t.Fatal("identity/hash/skew semantics failed")
	}
	e, err := Normalize([]byte(`{"timestamp":"not a timestamp","message":"kept"}`), opts)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Timestamp.Equal(opts.ReceivedAt) || e.IngestionMetadata["original_timestamp"] != "not a timestamp" || e.IngestionMetadata["timestamp_status"] != "invalid" {
		t.Fatal("invalid timestamp lost")
	}
}

func TestRedactionPreservesProtectedOriginal(t *testing.T) {
	raw := []byte(`{"message":"password=secret","nested":{"token":"secret"},"user":"secret"}`)
	opts := logParseOptions()
	opts.Redactions = []RedactionRule{{Name: "credential", Pattern: "secret", Replacement: "[REDACTED]"}}
	e, err := Normalize(raw, opts)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(e.Message, "secret") || strings.Contains(e.RawMessage, "secret") || strings.Contains(e.UserName, "secret") || e.StructuredFields["nested"].(map[string]any)["token"] != "[REDACTED]" {
		t.Fatalf("redaction leaked searchable value: %+v", e)
	}
	decoded, _ := base64.StdEncoding.DecodeString(e.RawBase64)
	if !bytes.Equal(decoded, raw) {
		t.Fatal("redaction destroyed original evidence")
	}
	opts.Redactions[0].Pattern = "(?=evil)"
	if _, err := Normalize(raw, opts); err == nil {
		t.Fatal("unsupported regex accepted")
	}
	opts.Redactions[0].Pattern = strings.Repeat("a", 1025)
	if _, err := Normalize(raw, opts); err == nil {
		t.Fatal("unbounded regex accepted")
	}
}

func TestLinuxAndNetworkParserFixtures(t *testing.T) {
	fixtures := []struct{ raw, category, action, outcome, user, src, dst string }{
		{"<38>Jan  1 00:00:00 host sudo: alice : user NOT in sudoers ; COMMAND=/bin/sh", "authentication", "sudo_unauthorized", "failure", "alice", "", ""},
		{"<38>Jan  1 00:00:00 host sudo: alice : 3 incorrect password attempts", "authentication", "sudo", "failure", "alice", "", ""},
		{"<38>Jan  1 00:00:00 host useradd[2]: new user: name=bob, UID=1001", "iam", "user_create", "success", "bob", "", ""},
		{"<38>Jan  1 00:00:00 host audit: type=PATH msg=audit(1767225600.1:33): name=\"/home/alice/.ssh/authorized_keys\" key=\"authorized_keys\"", "file", "path_observation", "unknown", "", "", ""},
		{"<38>Jan  1 00:00:00 host audit: type=PATH msg=audit(1767225600.1:34): name=\"/home/alice/.ssh/authorized_keys\" key=\"authorized_keys\" operation=write res=success", "file", "authorized_keys_change", "success", "", "", ""},
		{"<3>Jan  1 00:00:00 host kernel: [UFW BLOCK] SRC=198.51.100.9 DST=192.0.2.3", "network", "firewall_deny", "failure", "", "198.51.100.9", "192.0.2.3"},
		{"<3>Jan  1 00:00:00 host kernel: Out of memory: Killed process 42", "system", "memory_pressure", "failure", "", "", ""},
		{"<3>Jan  1 00:00:00 host systemd: nginx.service: Main process exited, code=dumped", "system", "service_crash", "failure", "", "", ""},
		{"<38>Jan  1 00:00:00 host fortigate: devname=FGT logid=123 action=deny srcip=198.51.100.2 dstip=192.0.2.5", "network", "firewall_deny", "failure", "", "198.51.100.2", "192.0.2.5"},
		{`{"message":"request failed","http":{"response":{"status_code":"503"}}}`, "web", "http_error", "failure", "", "", ""},
	}
	for _, f := range fixtures {
		t.Run(f.action+f.user, func(t *testing.T) {
			e, err := Normalize([]byte(f.raw), logParseOptions())
			if err != nil {
				t.Fatal(err)
			}
			if e.EventCategory != f.category || e.EventAction != f.action || e.EventOutcome != f.outcome {
				t.Fatalf("classification mismatch: %+v", e)
			}
			if f.user != "" && e.UserName != f.user {
				t.Fatalf("bad user %q", e.UserName)
			}
			if f.src != "" && e.SourceIP != f.src || f.dst != "" && e.DestinationIP != f.dst {
				t.Fatal("incorrect network source/destination")
			}
		})
	}
}
