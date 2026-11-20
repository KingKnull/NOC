package agentproof

// Enrollment and sequence governance for osquery agent transport (TEL-023 M3).
//
// Two things are easy to get wrong and both are refused here:
//
//  1. A key that is retired must not keep working because a submission was
//     already in flight. Retirement is terminal for the key, and a receipt for
//     a rotated key does not resurrect it.
//  2. A sequence must be consumed exactly once, in order. Recording "highest
//     sequence" alone loses the fact that sequence 7 never arrived, which is a
//     collection gap the operator must see rather than a smaller number.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"sort"
	"time"
)

// Enrollment states. A key is enrolled, or retired for a stated reason.
const (
	StateEnrolled = "enrolled"
	StateRetired  = "retired"
)

// Enrollment binds one host key to one Ed25519 public key.
type Enrollment struct {
	HostKey     string `json:"host_key"`
	KeyID       string `json:"key_id"`
	PublicKey   string `json:"public_key"`
	Fingerprint string `json:"fingerprint"`
	State       string `json:"state"`
	Reason      string `json:"reason"`
}

// Fingerprint is the stable identity of a public key: its SHA-256 over the raw
// key bytes. Two enrollments with the same fingerprint are the same key.
func Fingerprint(public ed25519.PublicKey) string {
	sum := sha256.Sum256(public)
	return hex.EncodeToString(sum[:])
}

// PublicKey decodes the enrolled key. A malformed stored key is a refusal, not
// a panic and not a silent zero key.
func (e Enrollment) PublicKeyBytes() (ed25519.PublicKey, bool) {
	raw, err := base64.StdEncoding.DecodeString(e.PublicKey)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, false
	}
	if Fingerprint(ed25519.PublicKey(raw)) != e.Fingerprint {
		// The stored fingerprint must match the stored key, or the record has
		// been tampered with and cannot be trusted to authorize anything.
		return nil, false
	}
	return ed25519.PublicKey(raw), true
}

// Enroll validates one enrollment proposal before it can be stored.
func Enroll(hostKey, keyID string, public ed25519.PublicKey, reason string) (Enrollment, error) {
	if !identity(hostKey) || !identity(keyID) || len(public) != ed25519.PublicKeySize {
		return Enrollment{}, ErrProof
	}
	if !bounded(reason, 1, 4000) {
		return Enrollment{}, ErrProof
	}
	return Enrollment{HostKey: hostKey, KeyID: keyID,
		PublicKey:   base64.StdEncoding.EncodeToString(public),
		Fingerprint: Fingerprint(public), State: StateEnrolled, Reason: reason}, nil
}

// Retire ends a key's authority. It is idempotent in the sense that retiring an
// already retired key is a no-op, but it is never reversible.
func (e Enrollment) Retire(reason string) (Enrollment, error) {
	if e.State == StateRetired {
		return e, nil
	}
	if e.State != StateEnrolled || !bounded(reason, 1, 4000) {
		return Enrollment{}, ErrProof
	}
	e.State, e.Reason = StateRetired, reason
	return e, nil
}

// Receipt is what the server records for one accepted envelope. It is the only
// proof that a given sequence was consumed by a given submission.
type Receipt struct {
	HostKey      string `json:"host_key"`
	KeyID        string `json:"key_id"`
	Sequence     int64  `json:"sequence"`
	Nonce        string `json:"nonce"`
	EnvelopeHash string `json:"envelope_hash"`
	PackID       string `json:"pack_id"`
	PackRevision int64  `json:"pack_revision"`
	PackHash     string `json:"pack_hash"`
	IssuedAt     string `json:"issued_at"`
	AcceptedAt   string `json:"accepted_at"`
}

// Accepted is the ordered history of one key's accepted submissions.
type Accepted struct {
	HostKey  string
	KeyID    string
	Receipts []Receipt
	Nonces   map[string]bool
}

// Accept records a verified submission, refusing a gap, a duplicate sequence
// and any nonce already consumed.
//
// A gap is refused rather than inferred: if sequence 5 arrives after 3, then 4
// was either lost or replayed elsewhere, and silently accepting 5 would make
// the missing submission look like it never needed to exist.
func (a *Accepted) Accept(v Verified, now time.Time) error {
	if v.HostKey == "" || v.KeyID == "" || v.Sequence < 1 {
		return ErrProof
	}
	if a.HostKey != "" && (a.HostKey != v.HostKey || a.KeyID != v.KeyID) {
		return ErrProof
	}
	if a.Nonces == nil {
		a.Nonces = map[string]bool{}
	}
	if a.Nonces[v.Nonce] {
		return ErrProof
	}
	expected := int64(len(a.Receipts)) + 1
	if v.Sequence != expected {
		// Strictly contiguous, starting at 1. Anything else is a gap or a
		// replay, and both are refusals.
		return ErrProof
	}
	a.HostKey, a.KeyID = v.HostKey, v.KeyID
	a.Nonces[v.Nonce] = true
	a.Receipts = append(a.Receipts, Receipt{
		HostKey: v.HostKey, KeyID: v.KeyID, Sequence: v.Sequence, Nonce: v.Nonce,
		EnvelopeHash: v.EnvelopeHash, PackID: v.PackID, PackRevision: v.PackRevision,
		PackHash: v.PackHash, IssuedAt: v.IssuedAt,
		AcceptedAt: now.UTC().Format(time.RFC3339),
	})
	return nil
}

// NextSequence is the only sequence a new submission may use.
func (a Accepted) NextSequence() int64 { return int64(len(a.Receipts)) + 1 }

// Gaps lists sequences between 1 and the highest accepted that never arrived.
// It is always empty for a healthy stream: Accept refuses to create a gap.
func (a Accepted) Gaps() []int64 {
	out := []int64{}
	seen := map[int64]bool{}
	for _, receipt := range a.Receipts {
		seen[receipt.Sequence] = true
	}
	for sequence := int64(1); sequence <= int64(len(a.Receipts)); sequence++ {
		if !seen[sequence] {
			out = append(out, sequence)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func identity(value string) bool {
	return len(value) > 0 && len(value) <= 255 && !containsAnySpace(value)
}

func containsAnySpace(value string) bool {
	for _, c := range value {
		if c == ' ' || c == '\t' || c == '\x00' || c == '\r' || c == '\n' {
			return true
		}
	}
	return false
}
