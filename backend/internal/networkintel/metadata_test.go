package networkintel

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func testProfile() Profile {
	return Profile{SensorID: "sensor", RunID: "run-one", EngineVersion: "9.0.1", PolicySHA256: strings.Repeat("a", 64), Mode: "offline", Assets: []string{"00000000-0000-0000-0000-000000000001"}, Paths: []string{"original localhost exercise"}, From: "2026-11-14T10:00:00Z", To: "2026-11-14T11:00:00Z", FreshnessSeconds: 180}
}
func encoded(v any) []byte { b, _ := json.Marshal(v); return b }
func connection(p Profile) Record {
	return Record{NativeSHA256: strings.Repeat("b", 64), SchemaVersion: 1, ProfileHash: Hash(p), Kind: "conn", ObservedAt: "2026-11-14T10:30:00Z", UID: "C-original", Src: "2001:db8::1", Dst: "2001:db8::2", SrcPort: "1234", DstPort: "443", Protocol: "tcp", Fields: map[string]string{"orig_bytes": "9007199254740993", "resp_bytes": "1", "orig_packets": "2", "resp_packets": "2", "duration_ms": "1000", "conn_state": "SF"}}
}
func TestMetadataRejectsAmbiguityFieldsClockAndCounter(t *testing.T) {
	p := testProfile()
	now, _ := time.Parse(time.RFC3339, "2026-11-14T11:00:00Z")
	r := connection(p)
	if _, err := ValidateProfile(encoded(p)); err != nil {
		t.Fatal(err)
	}
	if v, err := Parse(encoded(r), p, "zeek", now); err != nil || v.Fields["orig_bytes"] != "9007199254740993" {
		t.Fatal(v, err)
	}
	for _, change := range []func(*Record){func(r *Record) { r.Fields["orig_bytes"] = "18446744073709551616" }, func(r *Record) { r.Fields["payload"] = "secret" }, func(r *Record) { r.ProfileHash = strings.Repeat("b", 64) }, func(r *Record) { r.ObservedAt = "2026-11-14T09:59:59Z" }, func(r *Record) { r.Src = "host.test" }, func(r *Record) { r.UID = "" }} {
		r := connection(p)
		change(&r)
		if _, err := Parse(encoded(r), p, "zeek", now); err == nil {
			t.Fatal("malformed accepted", r)
		}
	}
	bad := strings.Replace(string(encoded(connection(p))), `"kind":"conn"`, `"kind":"conn","kind":"dns"`, 1)
	if _, err := Parse([]byte(bad), p, "zeek", now); err == nil {
		t.Fatal("duplicate schema key accepted")
	}
}
func TestJoinRequiresRunTupleUIDAndBoundedClock(t *testing.T) {
	p := testProfile()
	a := connection(p)
	b := a
	b.Kind = "tls"
	b.Fields = map[string]string{"version": "TLSv12"}
	b.ObservedAt = "2026-11-14T10:30:01Z"
	if !Joins(a, b, p) {
		t.Fatal("valid join lost")
	}
	for _, change := range []func(*Record){func(r *Record) { r.UID = "other" }, func(r *Record) { r.SrcPort = "5678" }, func(r *Record) { r.ProfileHash = strings.Repeat("b", 64) }, func(r *Record) { r.ObservedAt = "2026-11-14T10:30:03Z" }} {
		c := b
		change(&c)
		if Joins(a, c, p) {
			t.Fatal("false association")
		}
	}
	p.RunID = "run-two"
	if Joins(a, b, p) {
		t.Fatal("run namespace escaped")
	}
}
func TestBaselineExactNearestRankAndUnknownSampling(t *testing.T) {
	h := []string{}
	for i := 0; i < 20; i++ {
		h = append(h, "9007199254740993")
	}
	b := Compare(h, "9007199254740994", "unsampled")
	if b.State != "observed_comparison" || b.Median != "9007199254740993" || b.P95 != b.Median || !b.AboveP95 {
		t.Fatal(b)
	}
	if Compare(h, "9", "unknown").State != "sampling_unknown" || Compare(h[:19], "9", "unsampled").State != "insufficient_history" {
		t.Fatal("unknown evidence hidden")
	}
}
