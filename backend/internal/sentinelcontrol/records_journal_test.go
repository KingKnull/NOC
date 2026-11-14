package sentinelcontrol

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"noc.local/platform/internal/sentinelrecords"
)

func recordJournalRequest() sentinelrecords.Request {
	return sentinelrecords.Request{ProtocolVersion: 1, Format: sentinelrecords.Format, Category: sentinelrecords.CategorySoftware, Stream: sentinelrecords.Stream, EventID: journalTestEvent, AgentID: journalTestAgent, ProducerID: "40000000-0000-4000-8000-000000000001", Sequence: "9007199254740993", CertificateSHA256: strings.Repeat("a", 64), ConfigRevision: "9007199254740993", ConfigSHA256: strings.Repeat("b", 64), ObservedAt: time.Now().UTC(), Software: sentinelrecords.SoftwareSnapshot{Manager: "dpkg", SourceID: "dpkg-status", SourceGeneration: strings.Repeat("c", 64), State: "complete", Packages: []sentinelrecords.Package{{Manager: "dpkg", Name: "bash", Architecture: "amd64", Version: "5.2.21-2ubuntu4.1", Status: "installed"}}}}
}

func TestRecordJournalNamespaceSharedCapacityRestartAndExactTypedOriginal(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "journal")
	key := bytes.Repeat([]byte{7}, 32)
	j, err := NewJournal(dir, key, 8<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	request := recordJournalRequest()
	canonical, err := sentinelrecords.Canonical(request)
	if err != nil {
		t.Fatal(err)
	}
	typedKey, err := j.PutRecord(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, canonical)
	if err != nil {
		t.Fatal(err)
	}
	sample := []byte("explicit sample-journal test fixture")
	sampleKey, err := j.Put(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, sample)
	if err != nil || sampleKey == typedKey {
		t.Fatal("typed record namespace collided with sample", err)
	}
	if _, err = j.Put(context.Background(), journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", sample); !errors.Is(err, ErrCapacity) {
		t.Fatal("typed record bypassed shared journal capacity", err)
	}
	j, err = NewJournal(dir, key, 8<<20, 2)
	if err != nil {
		t.Fatal(err)
	}
	typed, err := j.GetRecord(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, sentinelrecords.Hash(canonical))
	if err != nil || !bytes.Equal(typed, canonical) {
		t.Fatal("typed restart changed original", err)
	}
	existing, err := j.Get(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, sentinelrecords.Hash(sample))
	if err != nil || !bytes.Equal(existing, sample) {
		t.Fatal("record extension changed existing sample bytes/key", err)
	}
	if _, err = j.GetRecord(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, sentinelrecords.Hash(sample)); err == nil {
		t.Fatal("sample hash read typed original")
	}
	if _, err = j.GetRecord(context.Background(), "10000000-0000-4000-8000-000000000002", journalTestAgent, journalTestEvent, sentinelrecords.Hash(canonical)); err == nil {
		t.Fatal("record original leaked across workspace scope")
	}
	changed := request
	changed.Software.Packages = append([]sentinelrecords.Package(nil), request.Software.Packages...)
	changed.Software.Packages[0].Version = "5.2.21-2ubuntu4.2"
	changedRaw, _ := sentinelrecords.Canonical(changed)
	if _, err = j.PutRecord(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, changedRaw); !errors.Is(err, ErrConflict) {
		t.Fatal("typed event identity reused with changed content", err)
	}
	encrypted, err := os.ReadFile(filepath.Join(dir, typedKey+".enc"))
	if err != nil || bytes.Contains(encrypted, []byte("bash")) || bytes.Contains(encrypted, []byte("software_inventory")) {
		t.Fatal("typed journal stored plaintext", err)
	}
}
func TestRecordJournalRejectsUncanonicalUnknownFieldsAndWrongIdentity(t *testing.T) {
	j, err := NewJournal(filepath.Join(t.TempDir(), "journal"), bytes.Repeat([]byte{8}, 32), 8<<20, 10)
	if err != nil {
		t.Fatal(err)
	}
	request := recordJournalRequest()
	canonical, _ := sentinelrecords.Canonical(request)
	for _, raw := range [][]byte{append([]byte(" \n"), canonical...), bytes.Replace(canonical, []byte(`"protocol_version":1`), []byte(`"protocol_version":1,"unknown":true`), 1), bytes.Replace(canonical, []byte(`"protocol_version":1`), []byte(`"protocol_version":1,"protocol_version":1`), 1)} {
		if _, err = j.PutRecord(context.Background(), journalTestWS, journalTestAgent, journalTestEvent, raw); err == nil {
			t.Fatal("noncanonical or ambiguous typed original accepted")
		}
	}
	if _, err = j.PutRecord(context.Background(), journalTestWS, journalTestAgent, "30000000-0000-4000-8000-000000000002", canonical); err == nil {
		t.Fatal("typed event scope mismatch accepted")
	}
	if _, err = j.PutRecord(context.Background(), journalTestWS, "20000000-0000-4000-8000-000000000002", journalTestEvent, canonical); err == nil {
		t.Fatal("typed agent scope mismatch accepted")
	}
}
