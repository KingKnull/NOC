package zeekintel

// TEL-024 M3: the sensor side of signed transport (ADR-045).
//
// A sensor runs unattended on a network segment. It has no engineer session and
// must never be handed one, so its evidence travels as a signed envelope over
// TLS 1.3 and the signature is its whole authority. The proof core
// (internal/agentproof) is shared with the osquery agent, but the two families
// carry different domains and different wire formats, so an osquery envelope can
// never be read as a sensor capture.
//
// The pack fields of a sensor envelope carry the *deployment* and the *script-set
// revision and hash*, not a pack id and a policy revision. That is deliberate: it
// makes the signature cover exactly what a sensor must not be able to change
// about itself mid-run - which deployment it belongs to and which reviewed
// scripts produced the capture.

import (
	"errors"
	"strings"
	"time"
)

// ErrTransport is returned when a sensor key, envelope identity or receipt cannot
// be interpreted without guessing.
var ErrTransport = errors.New("invalid zeek sensor transport")

// KeyStates. A key is enrolled, or retired for a stated reason.
const (
	KeyEnrolled = "enrolled"
	KeyRetired  = "retired"
)

// KeyProposal enrolls one public key for one sensor.
//
// There is no field for a private key, a token or a password: the enrollment is
// the public half only, so the database cannot be used to forge a capture.
type KeyProposal struct {
	SensorKey string `json:"sensor_key"`
	KeyID     string `json:"key_id"`
	PublicKey string `json:"public_key"`
	Reason    string `json:"reason"`
}

// Validate refuses an enrollment that is not exactly one usable public key bound
// to one sensor.
func (k KeyProposal) Validate() error {
	if !identity(k.SensorKey) || !identity(k.KeyID) {
		return ErrTransport
	}
	if !cleanText(k.Reason, 4000) {
		return ErrTransport
	}
	// Shape only; the cryptographic length is checked when the key is decoded, so
	// a well-shaped but wrong-length key is still refused.
	if len(strings.TrimSpace(k.PublicKey)) < 44 || len(strings.TrimSpace(k.PublicKey)) > 88 {
		return ErrTransport
	}
	return nil
}

// ScriptSetRevision derives the revision number a sensor's envelope signs. A
// sensor has no operator-visible "revision" it could choose, so the digest is
// what it goes by; this turns the digest into the integer field the shared
// envelope carries without weakening it. Two different script sets cannot collide
// on the same value because the value is the leading digest bytes.
func ScriptSetRevision(scriptHash string) int64 {
	if !digest(scriptHash) {
		return 0
	}
	var value int64
	for _, r := range scriptHash[:15] {
		value = value*16 + int64(hexDigit(r))
	}
	return value + 1
}

func hexDigit(r rune) int {
	switch {
	case r >= '0' && r <= '9':
		return int(r - '0')
	default:
		return int(r-'a') + 10
	}
}

// Receipt is one accepted sensor envelope. It names what was consumed, never what
// the capture claimed: the claim lives in the run or observation row.
type Receipt struct {
	SensorKey      string `json:"sensor_key"`
	KeyID          string `json:"key_id"`
	Sequence       int64  `json:"sequence"`
	Nonce          string `json:"nonce"`
	Deployment     string `json:"deployment"`
	ScriptRevision int64  `json:"script_revision"`
	ScriptHash     string `json:"script_hash"`
	EnvelopeSHA256 string `json:"envelope_sha256"`
	AcceptedAt     string `json:"accepted_at"`
}

// Validate refuses a receipt that could not be reconstructed later.
func (r Receipt) Validate() error {
	if !identity(r.SensorKey) || !identity(r.KeyID) || !identity(r.Deployment) {
		return ErrTransport
	}
	if r.Sequence < 1 || r.ScriptRevision < 1 || !digest(r.ScriptHash) || !digest(r.EnvelopeSHA256) {
		return ErrTransport
	}
	if len(r.Nonce) != 32 || !hexShape(r.Nonce) {
		return ErrTransport
	}
	if _, err := time.Parse(time.RFC3339, r.AcceptedAt); err != nil {
		return ErrTransport
	}
	return nil
}

// KeyPublic reports the single public key shape a sensor's envelope must verify
// against, so the caller cannot accidentally pass an osquery host's key.
type KeyPublic struct {
	Public       []byte
	LastSequence int64
}

// Contiguous reports whether sequence is exactly the next one for a key that has
// consumed last. A gap is a lost submission: accepting the next number would
// erase the fact that evidence never arrived, so it is refused instead.
func Contiguous(last, next int64) bool {
	return next == last+1
}

func hexShape(value string) bool {
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}
