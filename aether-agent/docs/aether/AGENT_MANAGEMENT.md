# Managed-agent authority and lifecycle

Stage2, 2 December2026. Design reuses central services; no new PKI or agent table.

The NOC already supplies Sentinel enrollment/approval, TLS1.3/mTLS, agent/producer
binding, heartbeat, certificate expiry/renewal/recovery/revocation, transport
approval, managed configuration/ack and diagnostics. See
`backend/internal/platform/sentinel_{runtime,native,transport,renewal}.go` and
`backend/internal/sentinel`, `sentinelcontrol`, `sentinelrecords`. The existing
operator prefix is `/api/v1/workspaces/{ws}/sentinel`; native prefix is
`/api/v1/sentinel/{ws}`. The server rechecks active native source, asset, site,
agent and exact certificate/current credential; a Telegraf connector is **not**
authorized to borrow those routes or IDs.

Adapt native management to a typed collection-runtime capability after a
reviewed contract/ADR, retaining existing Sentinel behavior and tests. Backend
must stay authoritative for site/device/workspace association and independent
approval. Shared public protocol/trust code may be extracted; never copy an
issuer/private CA key to the agent or fork the backend's identity tables.

A local persistent **producer UUID** is an installation identifier only. It
does not assert enrollment, device identity or policy approval. A managed
installation binds it once to the backend-issued agent/connector identity and
approved certificate. Offline enrollment imports an administrator-approved,
signed, audience/binding/expiry-limited bundle; do not let a self-generated UUID
or locally supplied workspace turn into central authorization. Protect trust and
private material with private atomic storage and tested platform ACLs; fail on
unsafe permissions, corruption or unverified rollback.

## Configuration

Reuse current approved immutable configuration revisions and audit/lease fences.
For the native Telegraf runtime adapter, stage exact bytes privately, verify
signature/hash/bindings/current version, parse with discard buffers and validate
plugin privilege/resource/egress policy before applying. Keep last-known-good
bytes and state, stage canaries, bound activation time and report exact outcomes.
Failure preserves/rolls back a healthy runtime; neither parse success nor a
heartbeat proves delivery. ACK must bind revision/content and actual runtime
application; uncertain outcomes remain uncertain across restart. Re-evaluate
secret references/certificates separately from config bytes.

## Upgrade and rollback

Existing management source does not establish a complete Telegraf-fork upgrade
orchestrator. Implement signed manifests with platform/architecture/version,
artifact hash, allowed signer, expiry, anti-rollback policy and compatibility of
config/WAL/plugin-state/trust. Verify before stopping current runtime. Stage
rollouts, health/delivery checks and rollback without deleting originals; retain
auditable intended/applied/recovered/ambiguous states. Never execute arbitrary
payload commands. Keep signing keys external, support offline artifact trust and
state exact Windows/Linux install evidence. Production activation remains a
separately authorized operation.

## Required acceptance

Enrollment/restart binding, expired/revoked certs, rotation overlap/recovery,
foreign-site/source denial, config replay/version conflict, failed activation
and rollback, staged rollout, server outage, current-policy change during
replay, signed-update rejection and failed upgrade recovery. Agent health must
show real collector errors/duration, CPU/memory/disk, queue/error/latency and
export/central acceptance clocks separately. Diagnostics omit credentials and
arbitrary config bodies; management IPC must be private/authenticated.
