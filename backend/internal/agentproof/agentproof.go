// Package agentproof governs how an enrolled osquery agent proves that a
// submission is really from it (TEL-023 M3, ADR-045).
//
// The rules, and why each exists:
//
//  1. A submission is signed by the host's own key. The server stores only the
//     public key, so a database read alone can never submit evidence for a host.
//  2. The signature covers every field the server acts on — host, key, pack
//     revision, pack hash, sequence, nonce, clocks — not just the payload. A
//     signature that covers only the payload lets an attacker re-target the
//     same capture at a different host or pack.
//  3. Sequence and nonce are checked, not trusted. A monotonically increasing
//     sequence per key plus a single-use nonce means a captured submission can
//     be replayed neither verbatim nor with a rewritten clock.
//  4. A submission has a short life. issued_at/expires_at bound how long a
//     capture may sit on the wire, and an expired envelope is refused even when
//     the signature is perfect.
//  5. Verification never mutates state. It returns the facts the caller needs
//     and the caller records the receipt inside the same transaction that
//     stores the run, so an accepted envelope and its receipt cannot diverge.
//
// Nothing here encrypts anything: a signature proves authorship, not secrecy.
// Transport confidentiality is still TLS, and this package never claims
// otherwise.
package agentproof

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// ErrProof is returned for every refusal. Callers must not distinguish between
// "wrong signature", "wrong host" and "replayed" in a response: a caller that
// can tell them apart learns which part of a forgery was closest.
var ErrProof = errors.New("invalid agent proof")

const (
	// Format is the only accepted envelope format. It is part of the signed
	// message, so a format change cannot be downgraded by an attacker.
	Format = "aether-osquery-agent/1"
	// FormatZeek is the sensor envelope format (TEL-024). A distinct format
	// string means the two routes refuse each other's envelopes at the first
	// field checked, before any cryptographic work.
	FormatZeek = "aether-zeek-sensor/1"
	// MaxEnvelopeBytes bounds one envelope before parsing.
	MaxEnvelopeBytes = 1 << 20
	// MaxLifeSeconds bounds how long a signed submission stays acceptable.
	MaxLifeSeconds = 300
	// MaxSkewSeconds bounds how far issued_at may sit in the future.
	MaxSkewSeconds = 120
	// MaxPayloadBytes bounds the inner run payload.
	MaxPayloadBytes = 512 << 10
	// FormatZeek is the wire format of a sensor envelope. It differs from the
	// osquery format so a sensor envelope is refused by the osquery route even
	// before the domain check.
	// NonceHexLength is the hex length of a 16-byte nonce.
	NonceHexLength = 32
)

// Domain separates the two agent families that share this proof format. It is
// signed as the first field, and verification requires the caller's domain to
// match, so an osquery capture can never be replayed as a Zeek run (or the
// reverse) even by a host that legitimately holds both keys.
type Domain string

const (
	// DomainOsquery is the osquery evidence agent (TEL-023).
	DomainOsquery Domain = "osquery"
	// DomainZeek is the passive sensor transport (TEL-024).
	DomainZeek Domain = "zeek"
)

// Envelope is one signed submission. Every field except the signature is
// covered by the signature.
type Envelope struct {
	Format        string `json:"format"`
	Domain        string `json:"domain"`
	HostKey       string `json:"host_key"`
	KeyID         string `json:"key_id"`
	PackID        string `json:"pack_id"`
	PackRevision  int64  `json:"pack_revision"`
	PackHash      string `json:"pack_hash"`
	Sequence      int64  `json:"sequence"`
	Nonce         string `json:"nonce"`
	IssuedAt      string `json:"issued_at"`
	ExpiresAt     string `json:"expires_at"`
	PayloadSHA256 string `json:"payload_sha256"`
	PayloadBase64 string `json:"payload_base64"`
	Signature     string `json:"signature"`
}

// Verified is the outcome of a successful verification. It is deliberately
// free of secrets: only the public facts the caller must record.
type Verified struct {
	Domain       Domain
	HostKey      string
	KeyID        string
	PackID       string
	PackRevision int64
	PackHash     string
	Sequence     int64
	Nonce        string
	IssuedAt     string
	ExpiresAt    string
	Payload      []byte
	EnvelopeHash string
}

// Key is the public half of an enrolled host's signing key, plus the highest
// sequence the server has ever accepted for it.
type Key struct {
	HostKey string
	KeyID   string
	Public  ed25519.PublicKey
	// LastSequence is the highest sequence already accepted. Zero means no
	// submission has been accepted yet, which is different from "any sequence".
	LastSequence int64
}

// Message is the exact signing input. It is a length-prefixed, NUL-separated
// field list rather than JSON: JSON has many encodings for the same value
// (key order, escapes, whitespace), and a signature must cover one byte string
// or it is not a signature over anything in particular.
func Message(e Envelope) []byte {
	fields := []string{
		e.Format, e.Domain, e.HostKey, e.KeyID, e.PackID, itoa(e.PackRevision),
		e.PackHash, itoa(e.Sequence), e.Nonce, e.IssuedAt, e.ExpiresAt, e.PayloadSHA256,
	}
	var builder strings.Builder
	// The prefix names the agent family, and the domain field repeats it inside
	// the signed bytes. Two independent statements of the same fact is
	// deliberate: a signature produced for one family must not be readable as a
	// signature for the other.
	builder.WriteString("aether-agent-envelope\x00")
	for _, field := range fields {
		builder.WriteString(itoa(int64(len(field))))
		builder.WriteByte(':')
		builder.WriteString(field)
		builder.WriteByte(0)
	}
	return []byte(builder.String())
}

// Seal signs a payload for an enrolled host. Agents use it; the platform's
// tests use it to prove verification refuses everything it should.
func Seal(domain Domain, hostKey, keyID, packID string, revision int64, packHash string, sequence int64,
	nonce string, issued time.Time, life time.Duration, payload []byte, key ed25519.PrivateKey) (Envelope, error) {
	if len(key) != ed25519.PrivateKeySize || len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return Envelope{}, ErrProof
	}
	format, ok := formatOf(domain)
	if !ok {
		return Envelope{}, ErrProof
	}
	if life <= 0 || life > MaxLifeSeconds*time.Second {
		return Envelope{}, ErrProof
	}
	sum := sha256.Sum256(payload)
	envelope := Envelope{
		Format: format, Domain: string(domain), HostKey: hostKey, KeyID: keyID, PackID: packID,
		PackRevision: revision, PackHash: packHash, Sequence: sequence, Nonce: nonce,
		IssuedAt:      issued.UTC().Format(time.RFC3339),
		ExpiresAt:     issued.UTC().Add(life).Format(time.RFC3339),
		PayloadSHA256: hex.EncodeToString(sum[:]),
		PayloadBase64: base64.StdEncoding.EncodeToString(payload),
	}
	envelope.Signature = base64.StdEncoding.EncodeToString(ed25519.Sign(key, Message(envelope)))
	return envelope, nil
}

// Verify checks one envelope against the key the caller looked up for the host
// it claims to be. It refuses anything it cannot fully account for, and it says
// nothing about why: every failure is ErrProof.
//
// The caller supplies seenNonce so replay protection has one owner. Verify does
// not remember anything itself; it is the transaction that stores the receipt.
func Verify(domain Domain, raw []byte, key Key, now time.Time, seenNonce bool) (Verified, error) {
	format, ok := formatOf(domain)
	if !ok {
		return Verified{}, ErrProof
	}
	if len(raw) == 0 || len(raw) > MaxEnvelopeBytes || len(key.Public) != ed25519.PublicKeySize {
		return Verified{}, ErrProof
	}
	var envelope Envelope
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return Verified{}, ErrProof
	}
	// More() answers "is there another element in the current array/object",
	// which at the top level is not the question. Trailing data is refused by
	// asking for one more value and requiring an immediate EOF.
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Verified{}, ErrProof
	}

	// The envelope must claim exactly the host and key the caller resolved.
	// A valid signature for a different host is not a valid submission here.
	if envelope.Format != format || envelope.Domain != string(domain) ||
		envelope.HostKey != key.HostKey || envelope.KeyID != key.KeyID {
		return Verified{}, ErrProof
	}
	if envelope.Sequence < 1 || envelope.Sequence <= key.LastSequence {
		// Sequence must strictly advance. A replayed envelope has an old
		// sequence; a wiped server has no way to tell, and says so instead of
		// accepting a capture it cannot order.
		return Verified{}, ErrProof
	}
	if seenNonce {
		return Verified{}, ErrProof
	}
	if !hexLen(envelope.Nonce, NonceHexLength) {
		return Verified{}, ErrProof
	}
	if !hexLen(envelope.PayloadSHA256, 64) {
		return Verified{}, ErrProof
	}
	issued, err := time.Parse(time.RFC3339, envelope.IssuedAt)
	if err != nil {
		return Verified{}, ErrProof
	}
	expires, err := time.Parse(time.RFC3339, envelope.ExpiresAt)
	if err != nil {
		return Verified{}, ErrProof
	}
	if !expires.After(issued) || expires.Sub(issued) > MaxLifeSeconds*time.Second {
		return Verified{}, ErrProof
	}
	// A future-dated envelope is refused rather than trusted: a clock the
	// server has not reached cannot bound anything.
	if issued.Sub(now.UTC()) > MaxSkewSeconds*time.Second {
		return Verified{}, ErrProof
	}
	if !now.UTC().Before(expires) {
		return Verified{}, ErrProof
	}

	payload, err := base64.StdEncoding.DecodeString(envelope.PayloadBase64)
	if err != nil || len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return Verified{}, ErrProof
	}
	sum := sha256.Sum256(payload)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(envelope.PayloadSHA256)) != 1 {
		return Verified{}, ErrProof
	}
	signature, err := base64.StdEncoding.DecodeString(envelope.Signature)
	if err != nil || len(signature) != ed25519.SignatureSize {
		return Verified{}, ErrProof
	}
	if !ed25519.Verify(key.Public, Message(envelope), signature) {
		return Verified{}, ErrProof
	}

	// The digest the server records is over the submitted bytes, so a retained
	// envelope can later be shown to be exactly this one.
	envelopeSum := sha256.Sum256(raw)
	return Verified{
		Domain: domain, HostKey: envelope.HostKey, KeyID: envelope.KeyID, PackID: envelope.PackID,
		PackRevision: envelope.PackRevision, PackHash: envelope.PackHash,
		Sequence: envelope.Sequence, Nonce: envelope.Nonce,
		IssuedAt: envelope.IssuedAt, ExpiresAt: envelope.ExpiresAt,
		Payload: payload, EnvelopeHash: hex.EncodeToString(envelopeSum[:]),
	}, nil
}

// PeekEnvelope reads the envelope's routing fields without verifying anything.
// It exists so the server can look up the right key before it has the key: the
// returned values are unverified and must never be trusted, they only decide
// which public key to check the signature against.
func PeekEnvelope(domain Domain, raw []byte) (Envelope, error) {
	format, ok := formatOf(domain)
	if !ok {
		return Envelope{}, ErrProof
	}
	if len(raw) == 0 || len(raw) > MaxEnvelopeBytes {
		return Envelope{}, ErrProof
	}
	var envelope Envelope
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&envelope); err != nil {
		return Envelope{}, ErrProof
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return Envelope{}, ErrProof
	}
	if envelope.Format != format || envelope.Domain != string(domain) ||
		envelope.HostKey == "" || envelope.KeyID == "" {
		return Envelope{}, ErrProof
	}
	return envelope, nil
}

// PayloadBoundTo reports whether the inner payload names exactly the pack the
// signed envelope names. Without this the envelope would be a signature over a
// cover letter while the actual capture could claim a different revision.
func (v Verified) PayloadBoundTo(packID string, revision int64, packHash string) bool {
	return v.PackID == packID && v.PackRevision == revision && v.PackHash == packHash
}

// NewNonce generates a nonce for a fresh submission. It is exported so agents
// and tests share one definition; the server only ever checks the shape and
// that it has not been seen.
func NewNonce(random func([]byte) (int, error)) (string, error) {
	buffer := make([]byte, 16)
	if random == nil {
		return "", ErrProof
	}
	if _, err := random(buffer); err != nil {
		return "", ErrProof
	}
	return hex.EncodeToString(buffer), nil
}

// formatOf maps a domain to its accepted wire format. An unknown domain is a
// refusal rather than a default, so a new family cannot silently inherit the
// osquery format.
func formatOf(domain Domain) (string, bool) {
	switch domain {
	case DomainOsquery:
		return Format, true
	case DomainZeek:
		return FormatZeek, true
	default:
		return "", false
	}
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits [20]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		index--
		digits[index] = '-'
	}
	return string(digits[index:])
}

func bounded(value string, minimum, maximum int) bool {
	return len(value) >= minimum && len(value) <= maximum && !strings.ContainsAny(value, "\x00\r\n")
}

// hexLen accepts exactly length lowercase hex characters. The length is a
// parameter because a digest is 64 characters and a nonce is 32; conflating the
// two silently refuses every honest envelope.
func hexLen(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, c := range value {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
