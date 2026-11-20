package agentproof

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s", raw)
}

// A signature is a statement about one family of evidence. These tests exist
// because a host can legitimately hold both an osquery key and a sensor key, and
// nothing about holding both should let one envelope be read as the other.

func domainKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return public, private
}

func domainNonce(t *testing.T) string {
	t.Helper()
	nonce, err := NewNonce(rand.Read)
	if err != nil {
		t.Fatal(err)
	}
	return nonce
}

func TestEnvelopeDomainsCannotBeConfused(t *testing.T) {
	public, private := domainKey(t)
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	key := Key{HostKey: "sensor-1", KeyID: "key-1", Public: public}

	// A Zeek envelope signed by the very same key, for the very same host.
	zeek, err := Seal(DomainZeek, "sensor-1", "key-1", "30000000-0000-4000-8000-000000000001", 1,
		"hash", 1, domainNonce(t), now, 120*time.Second, []byte(`{"run":"a"}`), private)
	if err != nil {
		t.Fatal(err)
	}
	raw := []byte(mustJSON(t, zeek))

	// The osquery verifier must refuse it: the format and the domain field both
	// disagree, and both are signed.
	if _, err := Verify(DomainOsquery, raw, key, now, false); err != ErrProof {
		t.Fatalf("a zeek envelope must not verify as osquery: %v", err)
	}
	// The zeek verifier accepts it, which is what makes the refusal meaningful.
	if _, err := Verify(DomainZeek, raw, key, now, false); err != nil {
		t.Fatal(err)
	}
	// Peeking is the pre-verification routing step and must refuse too, or the
	// server would look up a key for evidence that can never be accepted.
	if _, err := PeekEnvelope(DomainOsquery, raw); err != ErrProof {
		t.Fatal("peeking a zeek envelope as osquery must be refused")
	}
	if peeked, err := PeekEnvelope(DomainZeek, raw); err != nil || peeked.HostKey != "sensor-1" {
		t.Fatalf("a zeek peek must resolve its own host: %v %v", peeked, err)
	}

	// An unknown domain is a refusal, never a default: a new evidence family
	// must not inherit the osquery format by accident.
	if _, err := Seal(Domain("network"), "sensor-1", "key-1", "p", 1, "hash", 1, domainNonce(t),
		now, 120*time.Second, []byte("x"), private); err != ErrProof {
		t.Fatal("an unknown domain must not seal")
	}
	if _, err := Verify(Domain("network"), raw, key, now, false); err != ErrProof {
		t.Fatal("an unknown domain must not verify")
	}
	if _, err := PeekEnvelope(Domain(""), raw); err != ErrProof {
		t.Fatal("an empty domain must not peek")
	}
}

func TestZeekEnvelopeCoversItsOwnRevision(t *testing.T) {
	public, private := domainKey(t)
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	key := Key{HostKey: "sensor-1", KeyID: "key-1", Public: public}
	envelope, err := Seal(DomainZeek, "sensor-1", "key-1", "deployment-a", 4, "scripthash", 1,
		domainNonce(t), now, 120*time.Second, []byte(`{"epoch":1}`), private)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := Verify(DomainZeek, []byte(mustJSON(t, envelope)), key, now, false)
	if err != nil {
		t.Fatal(err)
	}
	// The signed pack fields carry the sensor's deployment and script revision
	// for a Zeek envelope, and the verified record reports its own domain so the
	// caller cannot mix the two families in a receipt.
	if verified.Domain != DomainZeek {
		t.Fatalf("domain must survive verification: %q", verified.Domain)
	}
	if !verified.PayloadBoundTo("deployment-a", 4, "scripthash") {
		t.Fatal("the envelope must bind the deployment and script revision it signed")
	}
	if verified.PayloadBoundTo("deployment-b", 4, "scripthash") ||
		verified.PayloadBoundTo("deployment-a", 5, "scripthash") {
		t.Fatal("a different deployment or revision must not match")
	}
}
