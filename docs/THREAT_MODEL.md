# Threat model and assurance

Status: proposed v0.2 · 3 November 2026

## Assets and trust boundaries

Protect device credentials and privileged management paths, local identities/session material, workspace-scoped operational records, deployment/signing/recovery keys, telemetry/evidence and safe control of changes. The NOC can reach sensitive infrastructure, so an application compromise has operational impact even when it is locally hosted.

Trust boundaries include operator browser → HTTPS/API; identity/directory → session/membership; collector/NMS → event ingestion; API/workers → database/vault; worker → paging/storage/management targets; administrator → nodes/installer; and release media → artifact verification. Local infrastructure ownership is explicit.

The host root, database superuser and vault/key administrators remain highly trusted. RLS and object prefixes reduce application-path mistakes but do not make these administrators unable to access data. Separate identities, network controls, protected audit copies and approved dedicated profiles address that trust.

## Abuse-case register

| ID | Abuse/failure | Required control | Verification |
| --- | --- | --- | --- |
| T-01 | User guesses another workspace's resource/export/cursor | Membership/scopes/audiences, composite references, RLS and authorized objects/streams | AC-01–AC-04, AC-14 |
| T-02 | SQL injection or compromised runtime changes RLS context | Parameterized SQL, bounded query surfaces, least privilege, runtime/host hardening and incident containment | AC-02, AC-31; review residual full-runtime compromise |
| T-03 | Connector forges ownership/workspace or floods intake | Credential binding, immutable mappings, validation, byte/event/backlog limits and fair scheduling | AC-05, AC-15, AC-18 |
| T-04 | Configured URL reaches metadata, vault or unapproved management target | Approved destination/protocol/network allowlist, redirect/DNS-resolution controls and egress firewall | AC-31 |
| T-05 | Forged/replayed login, gateway callback or stale session | Trusted issuer/PKCE/state/nonce, session/CSRF controls, machine signatures/nonces and revocation | AC-04, AC-13, AC-31 |
| T-06 | Engineer approves own maintenance/support privilege | Separate requester/recipient/approver, exact scope/expiry and immutable approval audit | AC-03, AC-26, AC-27 |
| T-07 | Markdown/upload/export delivers script or formula injection | Sanitized rendering, type/size/depth bounds, quarantine/scan, authorized downloads and safe CSV | AC-16, AC-17, AC-31 |
| T-08 | Stale worker repeats changes after lease takeover | Conditional generation/expiry fencing, stable side-effect IDs and ambiguous-result repair | AC-08, AC-25 |
| T-09 | Tampered/offline release compromises the NOC | Independently trusted manifest signature, digest/compatibility verification, controlled keys/SBOM and staged upgrade | AC-21, AC-30, AC-35 |
| T-10 | Logs/support bundle leak credentials or restricted evidence | Structured redaction, bounded scope, explicit local export and no automatic transmission | AC-17, AC-31, AC-35 |
| T-11 | Backup/evidence alteration or shared restore revives revoked access | Checksums/protected manifests, separated archive powers/keys, hold/deletion ledger and isolated restoration | AC-19, AC-36 |
| T-12 | Privileged diagnostics becomes arbitrary network execution | Local bastion/gateway, target/action allowlists, ephemeral vault access, approval, session logging and stop controls | AC-43 |

Destination validation must address redirects and DNS rebinding; a string-prefix hostname check is insufficient. Internal RFC1918 destinations are legitimate only when explicitly approved for that connector. Metadata/loopback/vault/admin destinations are not general diagnostic targets.

## Identity and privileged access

Use local OIDC/MFA and verified issuer/subject. Explicitly approve AD/LDAP group-to-role mappings; default unmatched identities receive no operational scope. Mutation and support-grant permissions cannot be expanded by request fields.

Production OIDC configuration requires credential-free HTTPS issuer,
authorization, token and JWKS URLs without fragments; issuer queries are
forbidden. Discovery and server-side redirects retain the same HTTPS policy,
trusted CA verification and bounded request time. Development may explicitly use
HTTP. Account enrollment matches both issuer and subject, never username alone.

Application sessions currently last eight hours. Each request rechecks local
user activity and current workspace role/site membership; expiry and persisted
logout end the session. Logout must report a database failure before clearing
the cookie. Disabling an IdP account blocks new authentication but does not
automatically revoke an existing application session. Directory federation,
provider MFA policy and back-channel revocation require separate commissioning
and qualification; do not claim their acceptance from local permission checks.

Emergency accounts use local approved custody, narrow scopes, monitored invocation and retrospective review. Recovery through the administrative host does not create an unprotected network backdoor. Privileged sessions in v1 have named actor, exact target/purpose, deadline, approval where required and recorded/audited activity according to policy.

## Signing and supply chain

Build from pinned dependencies; produce an SBOM and notices; scan source/dependencies/images in a controlled build environment. Sign the release manifest and verify all included artifact hashes on-site before installation. Record builder/source identity and reproducibility/provenance evidence. Offline operators can verify trust without reaching a remote service.

Key rotation and revoked-compromised keys need a tested recovery trust path. Approved upgrade compatibility is part of the manifest. Signature validity does not establish that a release is functionally safe; staging, migrations and acceptance tests remain required.

## Evidence integrity and data handling

Audit critical actions in the same transaction as state changes, then protect copies outside ordinary application write/delete permissions. Evidence has checksum, source/time, actor/policy context and protected manifest. Corrective records append. A signed manifest authenticates the signer/key context; it does not prove the original observation was truthful.

Local records retain operational/restricted audience. Legal holds and deletion/revocation survive retention and recovery. Evidence retrieval and telemetry queries enforce the same authorization at source and presentation. Export/support diagnostics run locally with bounded fields, size and redaction. The product is strictly AI-free under [ADR-011](ARCHITECTURE_DECISIONS.md#adr-011--ai-free-product-and-principal-engineering-guidance); former optional AI retrieval scope is retired.

## Release security gate

Review the supported host/network profile, threat controls, negative authorization suite, source/credential redaction, artifact trust, offline installation and restore. Keep abuse fixtures and evidence associated with requirements. No unresolved isolation, unbounded privileged-execution, credential exposure or critical integrity defect passes production acceptance.

## Telemetry admission boundary (schema 021)

Threats include byte/sample bursts, normalized-label explosions, repeated failed/replayed external writes, inconsistent replica policies, malformed/partially restored quota metadata and cross-site usage disclosure. [Durable admission](TELEMETRY_ADMISSION.md) reserves both scopes/series under the existing workspace lock before store I/O, preserves no-refund attempt accounting and rejects impossible costs distinctly. Exact complete bounded policy files reject duplicates/aliases/omissions. Corrupt/mismatched/missing required retained buckets and invalid series metadata fail closed; no reset/bypass authority exists. Read-only projections never extend lifetime or debit credits and hide workspace usage for site-scoped members.

Trusted deployment administrators still choose limits and database administrators can corrupt data; a canonical policy hash does not authenticate source truth. Budget exhaustion preserves original batches and does not authorize discarding or spool repair. Native WAL disk enforcement, storage retention/holds, rejection flood/denial-of-service and lock/query resource budgets remain separate work. Real pgx/RLS/multi-replica concurrency, pressure/recovery, replica configuration distribution and operator/browser qualification are still open. Standalone query/grant/constraint tests do not satisfy those gates.


## Monitoring-loop qualification evidence

A successful exit or ordered stage names can falsely promote readiness if stage details are empty, stale, disconnected or altered. The v2 [monitoring-loop runner](../scripts/qualify-monitoring-loop.py) binds a fresh run/source identity, checks connected approval/occurrence/recipient/recovery facts, validates exact accepted ingress bytes and independently derives replay debits from retained quota clocks. Missing, malformed, nonfinite, duplicate or over-depth JSON fails closed. Source and selected Go/Telegraf executable hashes must remain available and identical before/after execution. Bounded pipes and a process-group deadline limit evidence-output exhaustion; raw stderr is not retained.

These controls protect the controlled component evidence contract, not the integrity of a compromised host. Before/after hashes cannot detect a modification restored between observations; the runner, operating clock and installed services remain trusted. Evidence is unsigned, image/service provenance needs independent review, and controlled gateway/SQL identities cannot establish external delivery or human acceptance. [Source/fixture verification](../artifacts/verification/monitoring-loop-evidence-021.json) leaves live pgx/RLS, supported-estate G1 and release approval open. Existing authorization, workspace and recovery controls are preserved.


## Managed collector storage-stop control

The existing inspector/alarms did not stop a managed writer when storage became unsafe. Explicit disk-policy enrollment now pins the collector/configuration/lock identities and requires verified resume headroom. The supervisor publishes a durable stop intent before PIDFD signalling on pressure or unavailable/unsafe inspection; guard state blocks subsequent managed launch. Parent-death SIGKILL contains the guarded main process after supervisor failure. Privileged/file-capability executables and threaded embedded launchers are refused for this optional path.

Local storage resume requires the current event, exclusive managed lease, fresh higher headroom and unchanged existing repair/release authority. It starts no collector, alters no spool and releases no repair fence. Original event files remain; missing/corrupt/incomplete metadata fails closed. These records and the local service identity are trusted administrative state, not independent signed custody or a human identity approval. Current/immediate predecessor checks do not authenticate complete history or restoration.

Periodic observation is not an atomic quota or disk reservation. Allocation/scan/coordination/shutdown races, unpersisted observations, unrelated writers and a full control filesystem can still cause loss or unavailable evidence. Retained running/stop intents do not prove global quiescence, queue emptiness or service recovery. Hard filesystem quotas, measured reserve/loss/drain, systemd/service-user/descendant containment, policy reconciliation and restore qualification remain open. [Runbook](COLLECTOR_STORAGE_GUARD.md), [bounded process/native evidence](../artifacts/verification/collector-storage-guard-021.json).


## Offline workload declarations

Misleading capacity inputs or a zero CLI exit can falsely promote a release. The [telemetry workload model](TELEMETRY_WORKLOAD_MODEL.md) labels every result unqualified, preserves false readiness/G1/quota flags, separates declarations from measurements, and reports necessary constraints only. Exact rational arithmetic avoids rounded boundary decisions; retry and shared-filesystem costs are explicit, and non-draining recovery is null. Model/actual MemoryStore interoperability checks establish bounded calculations, not pgx/replica or infrastructure performance.

The offline branch precedes deployment secret loading and performs no operational authorization, network/database access or collector execution. Existing live commands retain their secret checks. Bounded exact input parsing, final-component symlink/FIFO refusal, before/after descriptor metadata, exact original-input identity and the existing private exclusive output writer reduce malformed-input and evidence-replacement risk. Parent directories/host/declarations remain trusted; unsigned hashes do not establish observation truth, full tamper resistance, review or permission to change runtime controls. Input labels may expose local workload metadata; use a private export directory and no credentials. Existing workspace/evidence/repair/recovery boundaries remain unchanged. [Verification](../artifacts/verification/telemetry-workload-021.json) leaves measured capacity, quotas, G1/G4 and release approval open.
