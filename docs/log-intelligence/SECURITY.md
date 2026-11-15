# Log Intelligence security and evidence guarantees

Logs are untrusted input. Source content cannot select a workspace, source registration, storage origin, filesystem path, incident authority or signing key. The application uses existing session/OIDC authentication, workspace/site authorization, CSRF protection and audit infrastructure; it does not introduce a separate identity system. See the platform threat model and `LOG_INGESTION_CONTRACT.md` for the normative acceptance boundary.

## Storage encryption and paths

`LogsFromEnv` reads the existing recovery storage-key format through `recovery.ReadStorageKey` and derives a separate `noc/log-journal/v1` key. The key file is configured by `NOC_LOGS_STORAGE_KEY_FILE`; private storage is configured by `NOC_LOGS_SPOOL_DIR`. AES-256-GCM encrypts each complete event with a fresh random nonce and binds workspace/event identity as authenticated associated data. Quota and evidence envelopes use separate authenticated contexts. This reuses the platform's storage-key infrastructure rather than adding another key-management service. Recovery requires independently protected access to the same provisioned key; logs cannot recover a lost key.

The journal retains exact original bytes as base64 within its encrypted event envelope, plus the raw-byte SHA-256 and original parser/normalization provenance. Ordinary search projections exclude the exact original byte field. Redacted interpretation and exact protected original are distinct tiers. A content hash is checked against decoded original bytes on reads and retries; a caller-supplied checksum is not accepted as proof of those bytes.

The spool directory must be absolute, private and free of symlink components. Every path component is opened relative to a real directory descriptor with `O_NOFOLLOW`; file opens use `O_NONBLOCK` and reject nonregular files, avoiding FIFO-based blocking. Workspace/event paths use validated UUIDs. Files are `0600`; directories are `0700`. Fresh directory creation synchronizes its parent entry, and publication synchronizes the complete file, final containing directory and temporary-name removal. An interprocess `flock` serializes publication, quota reservations, evidence acquisition and deletion. Lock contention checks cancellation every 10 ms.

Protected JSON decoding rejects duplicate keys, unknown typed fields and trailing values and uses `json.Number` for structured values. Large unsigned integers remain exact through journal and evidence round trips. File and structure limits apply before returning decoded content. Special files, wrong keys, changed ciphertext, scope rebinding, missing originals and malformed protected state fail visibly; they never become duplicate-success shortcuts.

## Quotas and interrupted writes

Global byte/event limits and optional per-workspace byte/event limits are enforced under the same process-shared lock. Evidence has separate event/byte limits while sharing the installation's total protected-storage byte ceiling. The default library workspace ceiling equals the global ceiling; deployments that require fair allocation must explicitly configure the narrower workspace limits. Runtime capacity controls must remain visible to operators and senders.

Encrypted quota counters reserve capacity durably before file publication. A crash may conservatively overcount capacity; it cannot admit writes using an uncommitted in-memory counter. New handles validate quota authentication and reconcile the filesystem once during bounded startup. `Reconcile` explicitly validates and rebuilds counters under the same lock. The journal does not walk all stored events on every write. Disk-available checks retain the configured reserve plus metadata/block overhead before copying an event or evidence bundle.

Synchronized temporaries whose filenames contain an authenticated event/acquisition UUID are reconciled to an identical final file after restart. Conflicting or corrupt files are preserved and stop recovery. Legacy `.publish-*` files lacking a recoverable authenticated identity remain retained, consume quota and appear in `unconfirmed_files`. They are not silently removed or treated as accepted logs. Admission slot counts include conservative reservations and opaque legacy files; use committed PostgreSQL receipts for accepted-event dashboards.

## Evidence and offline trust

Evidence acquisition produces a separate AES-GCM protected file in `.evidence/<workspace>/<acquisition>.evidence`. Original bytes, normalized snapshot bytes and acquisition provenance are frozen together. Ordinary journal deletion never enters this namespace. Acquisition freezes an explicitly bounded event-ID selection under the same journal lock as deletion; a missing input aborts publication.

The `noc/log-evidence/v1` manifest uses an RFC 8785 string/boolean metadata schema. All quantities are canonical decimal strings, avoiding IEEE-754 rounding. Keys are sorted by UTF-16 order; string escaping follows JCS rules. Unsupported numeric manifest values and invalid source UTF-8 metadata are rejected. Normalized event bytes are separately hashed and encoded as base64, so arbitrary exact structured integers are preserved rather than rounded by manifest canonicalization.

Every event has a consecutive ordinal, source/site/time/parser identity, original and interpretation byte lengths/hashes, previous-entry digest and entry digest. The ordered inventory has a separate domain-separated SHA-256 root. Verification recomputes every original/snapshot hash, length, scope, order, chain, count and census digest. Missing, duplicate, reordered, truncated or substituted entries fail. The manifest includes an initial acquisition custody record; later transfers/downloads/releases need retained application custody/audit records and do not rewrite the original snapshot.

`VerifyEvidence` requires the independently expected manifest SHA-256. `VerifyEvidenceWithCensus` additionally checks independently expected event IDs. Without that external census it reports content/order/original integrity only, with `input_census_verified=false`. An artifact's self-reported count cannot establish that every qualifying source event was selected. Explicit-ID acquisitions use `selected_ids_only`; a caller-provided frozen census can declare `complete_frozen_census`, but independently validating that census against receipt/index completeness remains a separate application/operational gate.

Offline signing uses Ed25519 and the existing `internal/evidence` key readers/hash conventions. The signing context binds purpose, format, installation/workspace/acquisition identity, manifest/inventory digest, key fingerprint and signing time. Private signing keys stay outside the API/worker. `VerifySignedEvidence` requires both an independently provisioned public key and an externally expected canonical signed-artifact digest; a bundled or self-nominated key is never trusted automatically. Keep historical public keys and trusted rotation/revocation policy outside the artifact. The library verifies the supplied key/digest; a complete organizational revocation/cutoff trust-store policy is not implied.

## Scope of the guarantee

These controls detect content alteration against trusted encrypted envelopes or independently retained digest/signing references. They do not prove source truthfulness, malicious intent, honest initial selection, unimplemented source telemetry coverage or WORM immutability. Host/database administrators and a fully compromised runtime with the decryption key remain trusted infrastructure boundaries. Protected local files do not survive host/volume loss without a separately qualified backup/replication policy.

Current API authorization, download auditing, in-flight revocation, holds, scoped SQL/RLS, secure export behavior and restore release must be checked through their actual platform paths. A filesystem library call receiving a forged `Scope` is not a replacement for current application authorization. Production claims require the installed isolation, source, storage, restart/outage and independent-custody acceptance evidence.

## Originating-session continuity

Slow log search, patterns, analytics, original/evidence reads, incident context,
rule health and backend-health responses reauthenticate the originating session
cookie after external work and retain current membership/site/audience checks.
A second valid session for the same user does not revive a logged-out or expired
request. Durable export downloads recheck that original session before each
chunk alongside the existing export owner, job, fingerprint and current scope.
Already-authorized bytes cannot be recalled; revocation stops remaining chunks
and leaves an incomplete declared body. The response check and socket write
are not an atomic authentication guarantee.

The [15 November recheck](../reports/NON-SENTINEL-ROADMAP-RECHECK.md) retains
logout/expiry/replacement-session failure reproductions and passing scoped race
regressions. Those fixture checks do not qualify installed OIDC/PostgreSQL
revocation or production operation. No new identity system or API format applies.
