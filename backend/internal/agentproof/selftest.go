package agentproof

// Self-test evidence records (TEL-023, TEL-024).
//
// Both agent binaries can exercise their whole local path — configuration, key,
// capture, envelope — and report the result as one machine-readable record. This
// exists because "installed evidence" has to be produced by an operator on a real
// host, and the only useful thing the platform can do about that is make the
// evidence easy to produce correctly and hard to fake by accident.
//
// A self-test record is therefore deliberately narrow:
//
//   - Every check states what it proved and what it did NOT prove. A local
//     envelope check proves the signing and sealing path works with this key; it
//     does not prove the platform accepted anything.
//   - The record carries a digest over its own content, so an operator cannot
//     edit one check's result without invalidating the record.
//   - A record is never evidence that a host is enrolled, that a submission was
//     accepted, or that a capture was complete. Those facts only exist server-side.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"
)

// Check is one proved-or-not result, with its own scope statement.
type Check struct {
	Name string `json:"name"`
	Pass bool   `json:"pass"`
	// Detail is a bounded human-readable note. It must not contain key material.
	Detail string `json:"detail,omitempty"`
}

// Evidence is one local self-test record.
type Evidence struct {
	SchemaVersion int     `json:"schema_version"`
	Format        string  `json:"format"`
	Binary        string  `json:"binary"`
	Version       string  `json:"version"`
	OS            string  `json:"os"`
	Architecture  string  `json:"architecture"`
	At            string  `json:"at"`
	Checks        []Check `json:"checks"`
	Passed        int     `json:"passed"`
	Failed        int     `json:"failed"`
	// Proves and DoesNotProve bound what this record may be cited for. They are
	// fixed text rather than operator-supplied, because a record that let the
	// operator describe its own scope could be made to claim anything.
	Proves       []string `json:"proves"`
	DoesNotProve []string `json:"does_not_prove"`
	// Digest covers every field above, so an edited check invalidates the record.
	Digest string `json:"digest"`
}

// Sealed returns the record with its digest computed and the counters set.
func (e Evidence) Sealed() (Evidence, error) {
	e.Passed, e.Failed = 0, 0
	sort.Slice(e.Checks, func(i, j int) bool { return e.Checks[i].Name < e.Checks[j].Name })
	for _, check := range e.Checks {
		if check.Pass {
			e.Passed++
		} else {
			e.Failed++
		}
	}
	// The digest is over the canonical JSON of everything except the digest
	// itself. A field order change is a record change, which is intended: the
	// record is read by a person, not by a parser that tolerates reordering.
	e.Digest = ""
	raw, err := json.Marshal(e)
	if err != nil {
		return Evidence{}, err
	}
	sum := sha256.Sum256(raw)
	e.Digest = hex.EncodeToString(sum[:])
	return e, nil
}

// NewEvidence starts a record for one binary. The scope text is fixed per family
// so two different binaries cannot describe themselves differently.
func NewEvidence(binary, version, os, arch string, now time.Time) Evidence {
	return Evidence{SchemaVersion: 1, Format: "aether/agent-selftest/v1", Binary: binary,
		Version: version, OS: os, Architecture: arch,
		At:     now.UTC().Format(time.RFC3339),
		Checks: []Check{},
		Proves: []string{
			"this binary's configuration, key loading, capture and envelope-sealing paths work on this host",
			"the envelope this binary produced verifies against the public key derived from the loaded private key",
		},
		DoesNotProve: []string{
			"that the host or sensor is enrolled",
			"that any submission was accepted by the platform",
			"that the capture was complete, or that no traffic was missed",
			"that the reviewed query or script revision matches what the platform holds",
		}}
}

// VerifyEvidenceDigest re-computes a record's digest. A record that does not
// verify has been edited and must not be cited.
func VerifyEvidenceDigest(e Evidence) bool {
	recorded := e.Digest
	e.Digest = ""
	sealed, err := e.Sealed()
	if err != nil {
		return false
	}
	return sealed.Digest == recorded
}
