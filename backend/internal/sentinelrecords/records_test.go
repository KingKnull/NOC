package sentinelrecords

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func recordFixture() Request {
	id := "10000000-0000-4000-8000-000000000001"
	return Request{ProtocolVersion: 1, Format: Format, Category: CategorySoftware, Stream: Stream, EventID: id, AgentID: id, ProducerID: id, Sequence: "9007199254740993", CertificateSHA256: strings.Repeat("a", 64), ConfigRevision: "9007199254740993", ConfigSHA256: strings.Repeat("b", 64), ObservedAt: time.Now().UTC(), Software: SoftwareSnapshot{Manager: "dpkg", SourceID: "dpkg-status", SourceGeneration: strings.Repeat("c", 64), State: "complete", Packages: []Package{{"dpkg", "openssl", "amd64", "3:3.0.1-1~deb12", "installed"}, {"dpkg", "openssl", "arm64", "3:3.0.1-1~deb12", "installed"}}}}
}

func TestTypedOriginalCanonicalIdentityExactVersionsAndNoInputMutation(t *testing.T) {
	r := recordFixture()
	r.Software.Packages[0], r.Software.Packages[1] = r.Software.Packages[1], r.Software.Packages[0]
	raw, err := Canonical(r)
	if err != nil {
		t.Fatal(err)
	}
	if r.Software.Packages[0].Architecture != "arm64" || !bytes.Contains(raw, []byte(`"sequence":"9007199254740993"`)) || !bytes.Contains(raw, []byte(`3:3.0.1-1~deb12`)) {
		t.Fatal("canonicalization mutated input or changed exact identifiers")
	}
	r.Software.Packages[0], r.Software.Packages[1] = r.Software.Packages[1], r.Software.Packages[0]
	reordered, e := Canonical(r)
	if e != nil || !bytes.Equal(raw, reordered) {
		t.Fatal("ordering changed canonical original")
	}
	if PackageKey(r.Software.Packages[0]) == PackageKey(r.Software.Packages[1]) {
		t.Fatal("multiarch identity collision")
	}
	if PackageKey(r.Software.Packages[0]) == Hash([]byte(r.Software.Packages[0].Name)) {
		t.Fatal("component domain missing")
	}
}

func TestTypedCoverageAndProvenanceFailClosed(t *testing.T) {
	for name, change := range map[string]func(*Request){
		"numeric namespace": func(r *Request) { r.Stream = "samples" }, "generic event": func(r *Request) { r.Category = "security_event" }, "unknown format": func(r *Request) { r.Format = "aether/sentinel-sample/v1" }, "duplicate multiarch": func(r *Request) { r.Software.Packages[1] = r.Software.Packages[0] }, "unknown completeness": func(r *Request) { r.Software.State = "unknown" }, "unavailable with data": func(r *Request) { r.Software.State = "unavailable"; r.Software.Reason = "source_unavailable" }, "missing complete generation": func(r *Request) { r.Software.SourceGeneration = "" }, "missing package list": func(r *Request) { r.Software.Packages = nil }, "noncanonical sequence": func(r *Request) { r.Sequence = "01" }, "overflow sequence": func(r *Request) { r.Sequence = "18446744073709551616" }, "package script": func(r *Request) { r.Software.Packages[0].Name = "a;rm -rf" }, "version newline": func(r *Request) { r.Software.Packages[0].Version = "1\nsecret" }, "unsupported manager": func(r *Request) { r.Software.Manager = "rpm" },
	} {
		t.Run(name, func(t *testing.T) {
			r := recordFixture()
			change(&r)
			if _, err := Canonical(r); err == nil {
				t.Fatal("invalid scope/provenance accepted")
			}
		})
	}
	r := recordFixture()
	r.Software.State = "partial"
	r.Software.Reason = "source_changed"
	r.Software.SourceGeneration = ""
	if _, err := Canonical(r); err != nil {
		t.Fatal("truthful partial observations rejected", err)
	}
}

func TestTypedMatchingReceiptRequiresAllDurableIdentityFields(t *testing.T) {
	r := recordFixture()
	raw, _ := Canonical(r)
	hash := Hash(raw)
	receipt := Receipt{ProtocolVersion: 1, Format: r.Format, Category: r.Category, Stream: r.Stream, EventID: r.EventID, AgentID: r.AgentID, ProducerID: r.ProducerID, Sequence: r.Sequence, SHA256: hash, ReceiptID: r.EventID, State: "accepted"}
	if !Matches(receipt, r, hash) {
		t.Fatal("exact receipt rejected")
	}
	for _, change := range []func(*Receipt){func(v *Receipt) { v.Stream = "samples" }, func(v *Receipt) { v.Sequence = "1" }, func(v *Receipt) { v.SHA256 = strings.Repeat("0", 64) }, func(v *Receipt) { v.State = "indexed" }, func(v *Receipt) { v.ReceiptID = "" }, func(v *Receipt) { v.AgentID = "20000000-0000-4000-8000-000000000002" }} {
		changed := receipt
		change(&changed)
		if Matches(changed, r, hash) {
			t.Fatal("unmatched receipt authorizes deletion")
		}
	}
}

// This frozen pre-FIM wire projection preserves previously accepted software
// originals byte for byte; field order and absence of the FIM field matter.
func TestTypedSoftwareLegacyCanonicalBytes(t *testing.T) {
	r := recordFixture()
	r.ObservedAt = time.Date(2026, 11, 15, 0, 0, 0, 123, time.UTC)
	canonical, err := Canonical(r)
	if err != nil {
		t.Fatal(err)
	}
	type legacy struct {
		ProtocolVersion   int              `json:"protocol_version"`
		Format            string           `json:"format"`
		Category          string           `json:"category"`
		Stream            string           `json:"stream"`
		EventID           string           `json:"event_id"`
		AgentID           string           `json:"agent_id"`
		ProducerID        string           `json:"producer_id"`
		Sequence          string           `json:"sequence"`
		CertificateSHA256 string           `json:"certificate_sha256"`
		ConfigRevision    string           `json:"config_revision"`
		ConfigSHA256      string           `json:"config_sha256"`
		ObservedAt        time.Time        `json:"observed_at"`
		Software          SoftwareSnapshot `json:"software"`
	}
	var normalized Request
	if err = json.Unmarshal(canonical, &normalized); err != nil {
		t.Fatal(err)
	}
	prior, err := json.Marshal(legacy{normalized.ProtocolVersion, normalized.Format, normalized.Category, normalized.Stream, normalized.EventID, normalized.AgentID, normalized.ProducerID, normalized.Sequence, normalized.CertificateSHA256, normalized.ConfigRevision, normalized.ConfigSHA256, normalized.ObservedAt, normalized.Software})
	if err != nil || !bytes.Equal(prior, canonical) {
		t.Fatal("legacy software canonical bytes changed", err)
	}
}
