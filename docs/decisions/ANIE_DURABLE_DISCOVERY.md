# ADR-062 — durable discovery run ownership and worker fences

Date: 2 December 2026. NET-ANIE-001 Phase2.
Status: accepted design for implementation; **implementation NOT_STARTED**.
Current schema47 and inline SNMP/address APIs remain operational source truth.
This decision neither applies a migration nor authorizes production activation.

## Evidence and problem

Existing discovery and SNMP plans/runs already hold immutable approved scope,
requester/approver/source identity, config hash, versions, leases and retained
results with forced workspace RLS and normal-installation fences. Their current
HTTP handlers do collection outside transactions, but run lifetime is tied to the
request and there is no durable due/claim/restart/cancel/progress worker protocol.
Existing event jobs require event receipts and must not be repurposed.

Existing assets, reviewed inventory and interface registries remain authoritative;
[stable identity contract](../architecture/NETWORK_TOPOLOGY_MODEL.md) explains
future binding/evidence extensions. A durable job cannot infer hardware identity
or multiply one LLDP observer across unbound targets. Keep ADR-059–061 execution,
read-only transport and scoped startup credential controls.

## Decision: extend the existing run domain

Reuse `discovery_runs` / `snmp_runs` and their owning plan/source contracts.
Do not add another queue service, database, graph or current device inventory.
Add explicit queued/running/cancel_requested/cancelled/interrupted outcomes,
retaining existing completed/truncated/authorization_changed/failed semantics.
A source state is not transport health or device presence.

Extend existing run-start requests with explicit background execution mode and
202 durable admission. Omitted mode preserves current inline clients until their
normal transition; the active console background workflow must request the mode
and say queued when admission alone succeeded. Existing idempotency identity
must continue to return the retained run without another poll or credential
acquisition, including lost replies. Do not accept background mode into the real
OpenAPI until its handler/worker/persistence behavior is implemented and tested.

An additive migration is required for proper run-state/claim constraints and
readiness; do not disguise queued work as a running legacy request or encode
cancellation merely as device failure. Inspect the then-current migration ledger
before choosing its version. Update exact schema/recovery compatibility, collision/
replay checks, constraints, runtime grants/readiness and actual restricted SQL tests
as one change. No schema version has been incremented by this design document.

## Claims, deadlines and current authority

Each background run freezes execution mode, original queued time, attempt limit,
plan/config/source/revision pins, requester and current workspace version. A claim
adds executor identity, monotonically increasing generation/attempt and absolute
lease/deadline. Run/version mutation is serialized by the existing short workspace
transaction and exact optimistic version. A bounded worker pool selects finite
fair due work; network polling never runs in an open PostgreSQL transaction.

Claim acquisition revalidates current human requester and independent approver,
workspace/site/audience, approved plan/expiry, connector/profile/observer and
credential grant/revision. Commit claim/start/access audit before acquiring its
working secret. Worker identity denotes the executor; it does not replace human
operation authority or manufacture membership. Before every datagram and before
progress/publication, check the **expected** owner/generation/plan/workspace pins.
A stale worker cannot finish, release, cancel or publish into its successor.

One wall budget begins at actual claim and cannot exceed approval/lease/caller
limits. Heartbeats/cancellation observation must not extend acquisition deadlines.
Keep per-request retry and all row/packet/response/rate/concurrency bounds. Large
scope/streaming enumeration and device/subnet limits remain separate acceptance;
small existing caps are not enterprise-scale qualification.

Reclaim only expired claims with current authority and finite attempts/backoff.
A crash or failed/ambiguous final commit may repeat uncommitted read-only requests.
Re-read retained state first: an already committed terminal run is never polled
or admitted again. Generation fencing prevents late duplicate publication. Expose
attempt/reclaim/uncertainty provenance; do not promise exactly-once device polling
or durable retention of a packet that crashed before its first successful write.
Originals already accepted by the existing admission transaction remain retained.

## Cancellation, progress and shutdown

Provide current-authority, reason/version/idempotency-protected cancellation in
the existing run namespace. Queued cancellation is terminal without acquisition.
A running cancellation records cancel_requested; a bounded worker monitor cancels
active UDP reads, then acknowledges cancelled under the same expected claim.
Cancellation racing final commit resolves to the actual retained terminal state,
never a fabricated rollback of already accepted observations.

Progress distinguishes validated total targets, terminal attempted targets,
acquired/retained/published rows, attempt/phase and last successful checkpoint.
Do not advertise 100% completion for truncated/failed/unsupported work. A crash can
leave a stale checkpoint, so expose its age and expired lease separately. Do not
publish incomplete observations as device disappearance or health.

On normal shutdown stop admission to local workers, cancel active network I/O,
clear working secrets and perform a bounded independent ownership-checked release
or final commit. Incomplete interrupted work stays durably eligible for a bounded
restart, or naturally reclaims after lease expiry if cleanup cannot commit.
Wait for owned workers before closing the database pool; no unbounded goroutines
or silent background tasks after shutdown.

## Recovery, retention and process integration

Retain installation-normal and current workspace checks on every transactional
boundary. Pin workspace version so suspend/quarantine/reactivation cannot revive
old execution even when a plan's wall expiry has not elapsed. The existing recovery
gateway drains domain transactions and increments active workspace versions;
worker resumes must independently reject stale pins. Do not add a general recovery
bypass, accept forged runtime GUCs or mutate immutable evidence to resume work.
A restored installation still requires its normal independent recovery procedure.

Share one domain runtime/private provider between the standalone `noc-worker`
and explicitly enabled embedded API worker; do not construct a second protocol
stack or require an HTTP/IdP server just to run jobs. Startup must use the dedicated
bounded SNMP provider, not generic `_FILE` copying. Report bounded worker heartbeat,
queued/claimed/expired/cancel/failure/uncertain status through existing platform/
SNMP conventions, with missing health distinct from zero/healthy. Use safe public
error categories and per-attempt audit; never secret values or private usernames.

Preserve retained run/plan caps and legal-hold/evidence semantics. Approved recurring
schedules cannot be activated until quota/retention/archive/recovery handling is
implemented; deleting prior evidence to enable polling is not acceptable. Scheduler
identity and every later execution require still-current finite plan/credential
approval. Historical inline records remain readable and must not be silently
reclaimed as new background work.

## Compatibility and verification

Migration/source rollback must preserve prior rows and new states. Older binaries
must fail readiness on the newer schema instead of interpreting queued work as
legacy mutable state. No destructive down migration or production execution.
Document supported backup, migration replay and recovery procedures before live
activation; verify in disposable PostgreSQL first.

Acceptance: durable admission/replay, no pre-commit packets, simultaneous workers,
crash/reclaim with increasing generation, stale progress/publication rejection,
queued/running/final-commit cancellation races, current requester/approver/site/
credential/source revocation, workspace suspend/reactivation/recovery fences,
budget/attempt/backoff limits, partial/timeout/unsupported results, dependency/
commit ambiguity, actual shutdown/restart, scope isolation and truthful UI status.
Source/unit fixtures alone do not qualify actual SQL or process behavior. The full
ANIE eight-phase objective remains open after this design and its first worker
increment; no existing release/estate qualification gate is closed here.
