package agentproof

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func testKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return public, private
}

type fixture struct {
	public  ed25519.PublicKey
	private ed25519.PrivateKey
	key     Key
	now     time.Time
	payload []byte
	packID  string
	hash    string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	public, private := testKey(t)
	now := time.Date(2026, 11, 17, 10, 0, 0, 0, time.UTC)
	packID := "20000000-0000-4000-8000-000000000001"
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	return fixture{public: public, private: private, now: now,
		key:     Key{HostKey: "host-1", KeyID: "key-1", Public: public},
		payload: []byte(`{"host_key":"host-1","results":[]}`),
		packID:  packID, hash: hash}
}

func (f fixture) seal(t *testing.T, sequence int64, nonce string) Envelope {
	t.Helper()
	envelope, err := Seal(DomainOsquery, "host-1", "key-1", f.packID, 1, f.hash, sequence, nonce,
		f.now, 60*time.Second, f.payload, f.private)
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}

func (f fixture) raw(t *testing.T, envelope Envelope) []byte {
	t.Helper()
	raw, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func nonce(t *testing.T, fill byte) string {
	t.Helper()
	buffer := make([]byte, 16)
	for index := range buffer {
		buffer[index] = fill
	}
	return hex.EncodeToString(buffer)
}

func TestSealedEnvelopeVerifiesAndBindsEveryField(t *testing.T) {
	f := newFixture(t)
	envelope := f.seal(t, 1, nonce(t, 1))
	verified, err := Verify(DomainOsquery, f.raw(t, envelope), f.key, f.now, false)
	if err != nil {
		t.Fatal(err)
	}
	if verified.HostKey != "host-1" || verified.Sequence != 1 || string(verified.Payload) != string(f.payload) {
		t.Fatalf("verified facts: %+v", verified)
	}
	if !verified.PayloadBoundTo(f.packID, 1, f.hash) {
		t.Fatal("the envelope must bind the pack it claims")
	}
	if verified.PayloadBoundTo(f.packID, 2, f.hash) {
		t.Fatal("a different revision is not the same binding")
	}
	if len(verified.EnvelopeHash) != 64 {
		t.Fatal("the accepted bytes must be digests, so the receipt can name them")
	}
	// Every acted-on field is inside the signature. Rewriting any of them while
	// keeping the signature must fail.
	for name, mutate := range map[string]func(*Envelope){
		"host":         func(e *Envelope) { e.HostKey = "host-2" },
		"key":          func(e *Envelope) { e.KeyID = "key-2" },
		"pack":         func(e *Envelope) { e.PackID = "30000000-0000-4000-8000-000000000001" },
		"revision":     func(e *Envelope) { e.PackRevision = 2 },
		"hash":         func(e *Envelope) { e.PackHash = strings.Repeat("b", 64) },
		"sequence":     func(e *Envelope) { e.Sequence = 2 },
		"nonce":        func(e *Envelope) { e.Nonce = nonce(t, 9) },
		"issued":       func(e *Envelope) { e.IssuedAt = f.now.Add(-time.Minute).Format(time.RFC3339) },
		"expires":      func(e *Envelope) { e.ExpiresAt = f.now.Add(240 * time.Second).Format(time.RFC3339) },
		"payload_hash": func(e *Envelope) { e.PayloadSHA256 = strings.Repeat("c", 64) },
		"format":       func(e *Envelope) { e.Format = "aether-osquery-agent/2" },
	} {
		tampered := envelope
		mutate(&tampered)
		if _, err := Verify(DomainOsquery, f.raw(t, tampered), f.key, f.now, false); err != ErrProof {
			t.Fatalf("rewriting %s must be refused, got %v", name, err)
		}
	}
	// Replacing the payload while keeping the old digest must fail too.
	replaced := envelope
	replaced.PayloadBase64 = base64.StdEncoding.EncodeToString([]byte(`{"host_key":"host-1","results":[1]}`))
	if _, err := Verify(DomainOsquery, f.raw(t, replaced), f.key, f.now, false); err != ErrProof {
		t.Fatal("a swapped payload must be refused")
	}
}

func TestVerifyRefusesForgeriesReplaysAndStaleEnvelopes(t *testing.T) {
	f := newFixture(t)
	envelope := f.seal(t, 1, nonce(t, 1))

	// A different host's key cannot sign for this host, and a valid signature
	// for another host is not a submission here.
	otherPublic, otherPrivate := testKey(t)
	foreign, err := Seal(DomainOsquery, "host-1", "key-1", f.packID, 1, f.hash, 1, nonce(t, 2),
		f.now, 60*time.Second, f.payload, otherPrivate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(DomainOsquery, f.raw(t, foreign), f.key, f.now, false); err != ErrProof {
		t.Fatal("a signature from an unenrolled key must be refused")
	}
	// The same signature presented under a different claimed host fails because
	// the host is inside the signed message.
	retargeted := foreign
	retargeted.HostKey = "host-2"
	if _, err := Verify(DomainOsquery, f.raw(t, retargeted), Key{HostKey: "host-2", KeyID: "key-1", Public: otherPublic}, f.now, false); err != ErrProof {
		t.Fatal("retargeting a captured envelope at another host must be refused")
	}

	// Sequence must strictly advance.
	if _, err := Verify(DomainOsquery, f.raw(t, envelope), Key{HostKey: "host-1", KeyID: "key-1", Public: f.public, LastSequence: 1}, f.now, false); err != ErrProof {
		t.Fatal("a sequence at or below the last accepted must be refused")
	}
	// A consumed nonce is a replay even with a fresh sequence.
	if _, err := Verify(DomainOsquery, f.raw(t, envelope), f.key, f.now, true); err != ErrProof {
		t.Fatal("a consumed nonce must be refused")
	}
	// Expiry is a hard bound, not a hint.
	expired := f.seal(t, 1, nonce(t, 3))
	if _, err := Verify(DomainOsquery, f.raw(t, expired), f.key, f.now.Add(61*time.Second), false); err != ErrProof {
		t.Fatal("an expired envelope must be refused even when correctly signed")
	}
	// A future-dated envelope is not trusted because the server cannot bound it.
	future := f.seal(t, 1, nonce(t, 4))
	if _, err := Verify(DomainOsquery, f.raw(t, future), f.key, f.now.Add(-10*time.Minute), false); err != ErrProof {
		t.Fatal("an envelope issued in the server's future must be refused")
	}
	// Lifetime cannot be stretched past the declared maximum. Seal refuses to
	// build such an envelope at all, and Verify independently refuses one that
	// was built elsewhere: neither side trusts the other to have checked.
	if _, err := Seal(DomainOsquery, "host-1", "key-1", f.packID, 1, f.hash, 1, nonce(t, 5),
		f.now, 24*time.Hour, f.payload, f.private); err != ErrProof {
		t.Fatal("Seal must refuse an over-long lifetime")
	}
	stretched := envelope
	stretched.ExpiresAt = f.now.Add(24 * time.Hour).Format(time.RFC3339)
	if _, err := Verify(DomainOsquery, f.raw(t, stretched), f.key, f.now, false); err != ErrProof {
		t.Fatal("an over-long lifetime must be refused even with a valid signature")
	}
	// Structural junk is a refusal, never a panic.
	for _, raw := range [][]byte{nil, []byte(""), []byte("{"), []byte("[]"),
		[]byte(`{"format":"aether-osquery-agent/1"}`), []byte(`{"unknown":1}`)} {
		if _, err := Verify(DomainOsquery, raw, f.key, f.now, false); err != ErrProof {
			t.Fatalf("structural junk must be refused, got %v for %q", err, raw)
		}
	}
	// A malformed enrolled key cannot authorize anything.
	if _, err := Verify(DomainOsquery, f.raw(t, envelope), Key{HostKey: "host-1", KeyID: "key-1"}, f.now, false); err != ErrProof {
		t.Fatal("a missing enrolled key must be refused")
	}
}

func TestEnrollmentFingerprintAndRetirementAreNotForgeable(t *testing.T) {
	public, _ := testKey(t)
	enrollment, err := Enroll("host-1", "key-1", public, "Enrolled host signing key")
	if err != nil {
		t.Fatal(err)
	}
	if len(enrollment.Fingerprint) != 64 || enrollment.State != StateEnrolled {
		t.Fatalf("enrollment shape: %+v", enrollment)
	}
	if _, ok := enrollment.PublicKeyBytes(); !ok {
		t.Fatal("a well-formed enrollment must decode")
	}
	// A tampered stored key no longer matches its fingerprint and must not
	// authorize anything, even if the bytes happen to be a valid key.
	other, _ := testKey(t)
	tampered := enrollment
	tampered.PublicKey = base64.StdEncoding.EncodeToString(other)
	if _, ok := tampered.PublicKeyBytes(); ok {
		t.Fatal("a stored key that does not match its fingerprint must be refused")
	}
	// Retirement is terminal and recorded with a reason.
	retired, err := enrollment.Retire("Host rebuilt; key rotated")
	if err != nil {
		t.Fatal(err)
	}
	if retired.State != StateRetired {
		t.Fatal("retirement must be recorded")
	}
	again, err := retired.Retire("anything")
	if err != nil || again.State != StateRetired || again.Reason != retired.Reason {
		t.Fatal("retiring a retired key must not rewrite the original reason")
	}
	// Bad proposals fail closed.
	if _, err := Enroll("", "key-1", public, "x"); err != ErrProof {
		t.Fatal("a key needs a host")
	}
	if _, err := Enroll("host-1", "key-1", public[:16], "x"); err != ErrProof {
		t.Fatal("a short key is not a key")
	}
	if _, err := Enroll("host-1", "key-1", public, ""); err != ErrProof {
		t.Fatal("an enrollment must state why")
	}
}

func TestAcceptRefusesGapsDuplicatesAndMixedKeys(t *testing.T) {
	f := newFixture(t)
	var accepted Accepted
	for sequence := int64(1); sequence <= 3; sequence++ {
		verified, err := Verify(DomainOsquery, f.raw(t, f.seal(t, sequence, nonce(t, byte(sequence)))), f.key, f.now, false)
		if err != nil {
			t.Fatal(err)
		}
		if err := accepted.Accept(verified, f.now); err != nil {
			t.Fatalf("sequence %d: %v", sequence, err)
		}
	}
	if accepted.NextSequence() != 4 || len(accepted.Gaps()) != 0 {
		t.Fatalf("a contiguous stream has no gaps: %+v", accepted)
	}
	if accepted.Receipts[0].EnvelopeHash == "" || accepted.Receipts[0].AcceptedAt == "" {
		t.Fatal("a receipt must name the accepted bytes and when")
	}
	// Replayed nonce.
	replay, err := Verify(DomainOsquery, f.raw(t, f.seal(t, 4, nonce(t, 1))), Key{HostKey: "host-1", KeyID: "key-1", Public: f.public, LastSequence: 3}, f.now, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := accepted.Accept(replay, f.now); err != ErrProof {
		t.Fatal("a reused nonce must be refused")
	}
	// Gap: sequence 6 after 3 would hide 4 and 5.
	gap, err := Verify(DomainOsquery, f.raw(t, f.seal(t, 6, nonce(t, 6))), Key{HostKey: "host-1", KeyID: "key-1", Public: f.public, LastSequence: 3}, f.now, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := accepted.Accept(gap, f.now); err != ErrProof {
		t.Fatal("a gap must be refused, not inferred away")
	}
	// Mixed keys in one stream.
	foreign := Verified{HostKey: "host-2", KeyID: "key-1", Sequence: 4, Nonce: nonce(t, 7)}
	if err := accepted.Accept(foreign, f.now); err != ErrProof {
		t.Fatal("one stream belongs to one host and key")
	}
	// Gaps() reports what it would have hidden if Accept had been permissive.
	permissive := Accepted{HostKey: "host-1", KeyID: "key-1", Receipts: []Receipt{
		{Sequence: 1}, {Sequence: 3},
	}}
	if gaps := permissive.Gaps(); len(gaps) != 1 || gaps[0] != 2 {
		t.Fatalf("a missing sequence must be reported as a gap: %v", gaps)
	}
}

func TestNewNonceIsBoundedHex(t *testing.T) {
	nonceValue, err := NewNonce(rand.Read)
	if err != nil || len(nonceValue) != 32 {
		t.Fatal("nonce shape", nonceValue, err)
	}
	if _, err := NewNonce(nil); err != ErrProof {
		t.Fatal("a nonce needs a real entropy source")
	}
	// The nonce is signed, so a well-formed but reused nonce is a replay, which
	// Verify refuses when the caller has seen it.
	f := newFixture(t)
	envelope := f.seal(t, 1, nonceValue)
	if _, err := Verify(DomainOsquery, f.raw(t, envelope), f.key, f.now, false); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(DomainOsquery, f.raw(t, envelope), f.key, f.now, true); err != ErrProof {
		t.Fatal("a seen nonce must be refused")
	}
	// A short or non-hex nonce is refused outright.
	short, _ := Seal(DomainOsquery, "host-1", "key-1", f.packID, 1, f.hash, 1, "abc", f.now, 60*time.Second, f.payload, f.private)
	if _, err := Verify(DomainOsquery, f.raw(t, short), f.key, f.now, false); err != ErrProof {
		t.Fatal("a short nonce must be refused")
	}
}

func TestMessageIsUnambiguous(t *testing.T) {
	// Length-prefixed fields mean field contents can never be shifted across
	// field boundaries to produce the same signed bytes.
	left := Envelope{Format: Format, HostKey: "a", KeyID: "bc"}
	right := Envelope{Format: Format, HostKey: "ab", KeyID: "c"}
	if string(Message(left)) == string(Message(right)) {
		t.Fatal("field boundaries must be unambiguous")
	}
	sum := sha256.Sum256(Message(left))
	if len(hex.EncodeToString(sum[:])) != 64 {
		t.Fatal("message digest shape")
	}
}
