package logintel

import (
	"testing"
	"time"
)

func TestFingerprintGroupsVariableSSHMessagesWithoutChangingOriginals(t *testing.T) {
	from := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	a := Event{EventID: "a", SourceType: "linux", Application: "sshd", Message: "Failed password for root from 192.0.2.1 port 2222 ssh2", Timestamp: from}
	b := a
	b.EventID = "b"
	b.Message = "Failed password for admin from 198.51.100.42 port 9000 ssh2"
	b.Timestamp = from.Add(time.Second)
	c := a
	c.EventID = "c"
	c.Message = "Accepted publickey for root from 192.0.2.1 port 2222 ssh2"
	patterns := GroupPatterns([]Event{a, b, a, c}, from, from.Add(time.Minute))
	if len(patterns) != 2 || patterns[0].Count != 1 || patterns[1].Count != 2 || patterns[0].RarityBits <= patterns[1].RarityBits {
		t.Fatalf("unexpected groups: %+v", patterns)
	}
	if patterns[1].Template != "Failed password for <*> from <*> port <*> ssh2" {
		t.Fatal(patterns[1].Template)
	}
	if a.Message != "Failed password for root from 192.0.2.1 port 2222 ssh2" {
		t.Fatal("original was changed")
	}
	if patterns[1].Timeline[0] != 2 || len(patterns[1].EventIDs) != 2 {
		t.Fatal("duplicate inflated pattern")
	}
	b.Application = "other"
	if len(GroupPatterns([]Event{a, b}, from, from.Add(time.Minute))) != 2 {
		t.Fatal("applications were merged")
	}
}

func TestFingerprintBoundsAndEmptyInput(t *testing.T) {
	if len(GroupPatterns(nil, time.Now(), time.Now())) != 0 {
		t.Fatal("empty input created patterns")
	}
	if got := Fingerprint("request 8e112188-b1e0-4120-a86e-bb350d013400 id 0xabcdef value 14.6"); got != "request <*> id <*> value <*>" {
		t.Fatal(got)
	}
}
