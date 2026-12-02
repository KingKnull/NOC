# ADR-061 — scoped SNMP credential grants and restart rotation

Date: 2 December 2026. NET-ANIE-001 Phase2. Accepted for controlled development;
no operating credential changes or production activation authorized by this ADR.

## Problem and ownership

ADR-060 supplies one bounded transport but its installation-wide credential map
is not tenant authorization. Any workspace reader can list profile names, and
an engineer can refer to a profile without a workspace/site/target grant. The
loader reads unbounded bytes before checking size, follows filesystem links and
accepts duplicate JSON keys while rejecting ordinary JSON line breaks.

Keep deployment-owned startup provisioning; do not add a vault, database or
credential mutation API. Secrets remain outside PostgreSQL, plans, public JSON,
audit and logs. Existing workspace/site/user/approver/connector/recovery/lease
checks remain independent requirements. Host administrators and the service
account that can replace provisioning remain trusted operators.

## Decision

Each usable profile must have a non-secret `revision` and 1–16 explicit `grants`.
Each grant binds one exact workspace UUID, one exact site and 1–64 canonical
literal unicast IP:port endpoints. No wildcard, DNS, CIDR or implicit default
port authorizes credentials. Reject duplicate workspace/site grants and targets.
Credential grants limit secret use; independent plan approval still limits work.
Return names/kinds/revisions only when a currently authorized membership can
read at least one granted site in that workspace; do not reveal other grants.

Add optional `credential_revision` to the existing schema1 plan configuration.
New proposals must supply the currently provisioned revision; include it in the
immutable config hash. Existing revision-less records remain readable/revocable
and preserve their original hash, but cannot be newly approved or executed.
Legacy profiles lacking both grants/revision load with no effective grant.
Partially supplied or malformed grant metadata fails startup.

Validate profile kind/revision and every target at proposal, approval, run start,
before every datagram and publication. Acquire a working secret only after
current authority and stage an explicit `snmp.credential.accessed` audit in the
same transaction as the new run. Do not collect before that transaction commits;
audit/persistence failure therefore prevents acquisition from becoming network
work. Audit references/kind/revision/plan/run/targets, never values or usernames.
Idempotent replay performs no additional acquisition or credential-access audit.

Rotation is a deployment-owned restart procedure: provision new material with
a new, never-reused revision (or new reference), restart all poller processes,
then propose/independently approve a new plan. Old pins cannot execute with the
new revision; removing a grant/reference disables subsequent starts. Never
mutate retained original plans or revive revoked approval. The application does
not hot reload. It cannot detect an administrator replacing material while
reusing a revision, nor prevent host rollback; revision uniqueness is an explicit
operator contract. Do not publish an unkeyed hash of low-entropy secret material
as a fingerprint. Persistent rotation journals and rolling multi-replica
revocation remain open with durable execution, not silently claimed here.

Use the existing duplicate-safe, depth-bounded evidence JSON decoder before
exact map-key/type validation; permit standard JSON whitespace/trailing newline
but reject invalid UTF-8, duplicate/escaped-duplicate keys, extra documents,
unknown/case-aliased fields and envelopes over64KiB (including all whitespace).
Preserve16-profile and8–64-byte secret bounds; reject NUL/CR/LF inside values.

On Linux, open an absolute clean path one directory descriptor at a time using
no-follow flags. Require root/service-owned ancestors without group/world writes
(except root-owned sticky ancestors), a private root/service-owned immediate
parent, and a root/service-owned, single-link regular file without group/other
permissions or executable/special bits. Open nonblocking to refuse FIFOs/devices
without waiting, check metadata before reading, read at most64KiB+1, then recheck
file identity/mode/owner/link count/size/timestamps. This protects ordinary
filesystem provisioning, not a malicious trusted owner/kernel. Unsupported
platforms refuse file provisioning; protected environment provisioning remains.
No path, file contents or raw parser/OS errors appear in startup errors.

## Compatibility, recovery and acceptance

The existing JSONB config/hash immutability fence already covers the new optional
field; no table/migration/schema-version change or secret storage is needed.
API changes are additive metadata with a stricter new-execution requirement.
The active console has no SNMP creation form; update the actual OpenAPI generator
and operator guide. Keep all existing read/revoke/history/recovery evidence.
Ordinary source rollback must not be used to bypass newly configured grants;
older binaries do not enforce them. A release rollback requires security review.

Verify parser/size/whitespace/duplicate/type boundaries, private files/symlinks/
FIFOs/permissions/ownership, current workspace/site listing and target denial,
revision mismatch at approval/start, per-datagram/publication fences, access audit
and replay without duplication. Preserve existing independent UDP and workflow
regressions. Controlled fixtures are not installed SQL, real devices or production
qualification. Stable asset/interface identity and durable jobs remain next.

## Executable bootstrap integration follow-up

The [executed startup correction](../reports/ANIE_SNMP_BOOTSTRAP.md) found that the
generic `LoadSecretEnv` path still pre-read SNMP files, created a second source
and applied its older8KiB limit before the dedicated provider. That list now
excludes SNMP; all acquiring consumers must use the dedicated owner unchanged.
Real bootstrap/provider regressions and private-file SQL/HTTPS restart evidence
supersede the earlier direct-provider-only startup scope. This does not add a
second loader, change the grant contract or qualify an operating binary/estate.
