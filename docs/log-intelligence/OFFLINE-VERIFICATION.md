# Offline log evidence verification

14 November 2026. The `noc-log-evidence-verify` command verifies the current
`noc/log-evidence/v1` preserved bundle without a running API, database, log store,
signing service or network connection. It reuses the log evidence integrity and
Ed25519 verification implementation; it does not trust an embedded key or a
bundle's own assertion that its event selection is complete.

The default mode requires a canonical signed artifact, independently expected
artifact digest, separately provisioned public key and signing trust policy, and
an independent frozen acquisition census. Its success means the artifact covers
that independently expected frozen input set. It does not establish the truth of
the original source, the completeness of all telemetry, or current incident
state. Those claims remain false or outside this command's scope.

## Build and run

Use the repository Go toolchain from the repository root:

```sh
cd backend
go build -buildvcs=false -trimpath -o ../bin/noc-log-evidence-verify ./cmd/noc-log-evidence-verify
cd ..
bin/noc-log-evidence-verify \
  --input /controlled/acquisition.signed.json \
  --expected-sha256 EXPECTED_CANONICAL_SIGNED_ARTIFACT_SHA256 \
  --public-key /controlled/trust/log-signing-public.pem \
  --trust-policy /controlled/trust/log-signing-policy.json \
  --census /controlled/trust/acquisition-census.json
```

Obtain the expected digest, public key, current trust baseline and census through
independently controlled custody. Copying them out of the artifact being checked
does not establish trust. Signing private keys are never an input to this
verifier. The command opens only the explicitly selected local files and writes
one JSON result to standard output; it does not change the artifact or publish
verification decisions to an external system.

The signed artifact must contain the exact canonical bytes produced by
`logintel.SignedEvidenceBytes` after independently controlled
`logintel.SealEvidence`. The expected digest is SHA-256 over those exact bytes.
Trailing newlines, pretty-printing and alternate JSON serialization are rejected
in signed mode. Originals remain byte-exact base64 objects inside the protected
bundle; the verifier's output never includes their content.

## Independent trust policy

Public-key files contain either an Ed25519 PKIX `PUBLIC KEY` PEM block, with no
additional blocks, or standard padded base64 encoding of the 32-byte Ed25519
public key. The key fingerprint below is SHA-256 of those 32 raw public-key
bytes, rather than the PEM text or its DER wrapper.

The separate policy is one strict UTF-8 JSON object:

```json
{
  "format": "noc/log-evidence-trust/v1",
  "reference": "approved-key-review-001",
  "key_sha256": "LOWERCASE_SHA256_OF_RAW_PUBLIC_KEY",
  "installation_id": "commissioned-installation",
  "workspace_id": "10000000-0000-4000-8000-000000000001",
  "not_before": "2026-11-01T00:00:00Z",
  "not_after": "2027-11-01T00:00:00Z",
  "baseline_as_of": "2026-11-14T00:00:00Z",
  "baseline_until": "2026-11-15T00:00:00Z"
}
```

Values above illustrate the format; the named custodian must supply the actual
current policy. The key fingerprint, installation and workspace must match the
signed artifact. The signing instant must fall within the half-open
`[not_before,not_after)` key-validity interval. The independent revocation
baseline must already be effective and remain unexpired at verification time:
`baseline_as_of <= now < baseline_until`.

An optional nonempty `revoked_at` rejects the key conservatively for every
artifact. A claimed signing time cannot defeat a revocation decision. This
version does not implement a historical revoked-key exception based on a
signer's self-reported clock. If policy requires that exception, a separately
qualified trusted timestamp/custody protocol is necessary before allowing it.

Key rotation retains old public keys and their independently maintained scoped
policies. A historic signature may be checked using its old key and signing
validity window only with a fresh, unexpired current revocation baseline. The
verifier never downloads keys or refreshes an expired baseline itself.

## Independent acquisition census

The separate census is one strict object identifying the expected acquisition,
manifest and immutable event set:

```json
{
  "format": "noc/log-evidence-census/v1",
  "reference": "frozen-input-review-001",
  "installation_id": "commissioned-installation",
  "workspace_id": "10000000-0000-4000-8000-000000000001",
  "acquisition_id": "40000000-0000-4000-8000-000000000001",
  "manifest_sha256": "INDEPENDENTLY_EXPECTED_MANIFEST_SHA256",
  "event_ids": [
    "20000000-0000-4000-8000-000000000001",
    "20000000-0000-4000-8000-000000000002"
  ]
}
```

IDs must be distinct canonical lowercase UUIDs, between one and 100 events for
the current bounded bundle format. The verifier checks the exact identity set
against its recomputed inventory census; input-list ordering does not override
the bundle's required chronological order. Installation, workspace, acquisition
and expected manifest digest must match exactly. Reusing another acquisition's
census or a previous manifest baseline fails verification.

The trusted custodian freezes the expected input independently of the artifact
signer. A signer can otherwise produce a valid signature over a self-consistent
subset. The command detects that subset only because the independent census
requires the omitted IDs. Neither a bundled self-reported count nor a signature
alone proves that every qualifying source event was acquired. Completeness of
the query or receipt checkpoint that produced this independent census still
needs its own acquisition/reconciliation evidence.

## Explicit unsigned consistency mode

Unsigned local preservation has a useful narrower verification contract:

```sh
bin/noc-log-evidence-verify \
  --integrity-only \
  --input /controlled/acquisition.bundle.json \
  --expected-sha256 EXPECTED_MANIFEST_SHA256
```

In this mode the expected digest is the independent **manifest** digest. The
command checks originals, normalized snapshots, identity/provenance references,
counts, chronological order, consecutive ordinals, inventory root and custody
chain. An optional `--census` adds the independent selection-set check.

Unsigned success is `unsigned_selected_integrity_verified` and always has
`complete_frozen_input=false` and `signature_verified=false`, even when an
independent census matches. `--public-key` and `--trust-policy` are rejected in
unsigned mode so their presence cannot imply that a signature was checked.
Default signed mode rejects a `selected_ids_only` preservation as complete even
if a signature and a matching list of IDs are present.

## Results and failure behavior

| Exit | Meaning |
| --- | --- |
| `0` | The explicitly selected verification mode passed; inspect the mode and claims in its JSON result |
| `1` | Unsafe/unavailable input, invalid/tampered/incomplete artifact, failed signature/trust/census, expired baseline, or output failure |
| `2` | Missing or unsupported arguments; default mode never falls back to unsigned consistency |

Signed success is `signed_frozen_input_verified` with
`complete_frozen_input=true`. The nested result separately reports content,
ordering, originals, census and signature checks. `source_truth_verified` is
always false. The result names the independent trust/census references and
verification time, allowing its incorporation into a separately controlled
custody decision. The command's output is an unsigned verification report; it is
not automatically a new custody ledger entry or a trusted timestamp.

On failure the command returns a fixed bounded failure code and no original
payload, backend error or private-key material. It fails on missing, replaced,
duplicated, reordered or truncated events, mismatched original/snapshot hashes,
wrong scope, changed manifests, stale baselines and untrusted signatures. A valid
signature over a reduced selection fails against the independent full census.

Inputs are bounded to 16 MiB per artifact and 16 KiB per trust-policy/census file;
public keys are bounded to 4 KiB. Every pathname component is opened without
following symlinks. Inputs must be regular files; FIFOs, device files,
directories and oversized files fail promptly. JSON rejects unknown fields,
duplicate keys at every depth, trailing values and invalid UTF-8, and enforces
24-level and 300,000-node structure bounds. The signed canonical-byte check adds
an independent representation/digest boundary.

## Verification coverage

```sh
cd backend
go test -race ./cmd/noc-log-evidence-verify -count=1
go vet ./cmd/noc-log-evidence-verify
```

The tests generate actual protected journal acquisitions and Ed25519 envelopes,
then execute the verifier against signed/unsigned fixtures, PEM/base64 keys,
missing external trust, stale/revoked/wrong-scope keys, changed records,
reordering/truncation, mismatched independent census, a validly signed reduced
selection, unsafe files, and a built executable's exit/JSON behavior. This is
offline component/CLI evidence. It does not qualify an installed acquisition
workflow, external custody service, operational legal holds or complete log-store
restore.
