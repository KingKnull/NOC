# ADR-045: osquery and Zeek telemetry scope (TEL-023, TEL-024)

- Status: Accepted 17 November 2026. Scope definition and prerequisites only; no
  collector, adapter, enrollment or correlation is implemented by this decision.
- Scope: NOC only. No vendor estate, device, sensor, endpoint or production
  operation is claimed.

## Problem

The register had no row for host-level endpoint telemetry (osquery) and no row
for network session metadata (Zeek), although the product already accepts
`zeek`/`suricata` log sources, validates network profiles and serves bounded
metadata projection and network findings. A single pinned offline Zeek 9.0.1
pilot exists ([LOCAL_SEC503_PILOT](../LOCAL_SEC503_PILOT.md),
[SEC503 improvements](../SEC503_PRODUCT_IMPROVEMENTS.md) section 5). Without
explicit rows, this work could be built ad hoc, or the existing pilot could be
mistaken for a qualified integration.

Both technologies are evidence producers, not truth. Their records are
observations of one vantage point at one time, and both fail silently: an
osquery host that stops reporting, or a Zeek sensor that misses traffic at a
TAP/SPAN boundary, produces absence that is not evidence of absence.

## Decision

1. **Two separate rows.** osquery is host endpoint inventory/posture telemetry
   (TEL-023, missing, no implementation anywhere). Zeek is network session
   metadata (TEL-024, partial: the offline pilot and `zeek` source acceptance
   exist; live sensor enrollment and lifecycle do not).
2. **Evidence producers, never truth.** Neither integration may set asset
   availability, close an incident, declare a service recovered, or assert
   absence. Their records carry source, sensor/host identity, script or query
   revision, and verbatim clocks.
3. **Reviewed, immutable definitions.** osquery scheduled queries and Zeek
   script sets are declared artifacts with immutable revisions and digests. A
   result is only interpretable against the definition that produced it; no
   arbitrary SQL or script push from the console.
4. **Explicit loss and staleness.** Every integration states what it cannot
   see: per-result freshness and collection-loss state for osquery, and
   visibility limits plus per-sensor loss/lag for Zeek. Missing data is
   reported as missing, never as a clean result.
5. **Schema and namespace drift are first-class.** osquery columns change with
   platform and version; Zeek UIDs are unique per analysis run and change on
   replay. Joins are namespaced by deployment/sensor/run, and a bare UID is
   never used as a global deduplication key.
6. **Periodic, incremental observations.** For sessions still in progress,
   records are periodic and mark incremental versus cumulative values so
   retries and replay cannot multiply totals; no waiting for the final
   connection log.
7. **Bounded correlation with visible evidence only.** Candidate findings
   (unusually large outbound transfers, excessive unique peers, unexpected
   resolver path) are evaluated against asset role and known backup,
   replication, management and scanner activity. "No prior DNS resolution" is
   weak evidence: caching, literal IPs, encrypted DNS and partial visibility
   are legitimate explanations.
8. **Scope and authority.** Both integrate through the existing source,
   profile and site authority contracts, stay workspace-isolated, and require
   approved enrollment. No automatic adoption of discovered hosts or sensors.

## Non-goals

- Bulk packet/session retention in the ATLAS database; bulk evidence stays in
  a separately qualified local store.
- Cross-device root-cause or coverage claims from either producer.
- Any AI-assisted triage; the product remains AI-free (ADR-011).
- Treating Suricata/IDS match semantics as availability state (separate
  prerequisite recorded in the SEC503 improvements document).

## Consequences

- The roadmap now names both integrations with acceptance criteria and
  prerequisites instead of leaving them implicit in pilot documentation.
- TEL-024 stays partial until live enrollment, script-set governance, run
  namespacing, incremental periodic observations and loss/lag accounting all
  exist with evidence; the existing offline pilot continues to support only
  what it measured.
- osquery work starts from zero and must prove freshness/absence semantics
  before any posture claim is made.

## Implementation record

### TEL-023 M1 — governed osquery evidence contract (17 November 2026)

The evidence layer of this decision is IMPLEMENTED; collection from a real host is not.

- Schema 38 adds three append-only registries: `osquery_packs` (immutable
  reviewed revisions), `osquery_hosts` (exact enrollments, unique `host_key`),
  `osquery_runs` (host submissions bound to a revision and definition hash).
  SQL fences reject definition edits, host identity edits, revival of
  superseded packs or revoked hosts, deletion of any of the three, and any
  change or deletion of a retained run.
- Nine governed routes under `/api/v1/workspaces/{ws}/osquery`: pack list,
  create and get, withdrawal by supersede, host list, enroll and get,
  revocation, reconciled posture, and run list, retain and get.
- Four evidence states are kept distinct — `value` (schema-clean rows, the only
  `answered` observation), `missing` (ran, matched nothing), `error` (failed)
  and `absent` (declared by the revision, not reported) — and each answer
  carries its own freshness, expiry, row count, truncation flag and column
  drift (`missing:<column>` / `undeclared:<column>`).
- A host that never reported is `never_reported`; a future source clock is never
  fresh. Neither is a health or posture verdict.
- Verification: package 6/6 (validation, four-state reconciliation, revision
  round-trip and drift), platform workflow 1/1, migration chain applies live
  through 38 on PostgreSQL 17.11, nine fence behaviours confirmed against real
  PostgreSQL, contract regenerated (255 schemas / 220 paths, no unresolved
  refs), full regression unchanged apart from the three known environmental
  sentinel/fixture failures.

Still open for TEL-023: the agent and its TLS/CA enrollment transport,
scheduled execution, agent transport,
scheduled execution and installed evidence with real hosts.

### TEL-023 M2 — differential/removal semantics and host-state projection (17 November 2026)

A snapshot never says what disappeared. Differential and projection are
IMPLEMENTED; collection from a real host is not.

- A query may declare a `key`, which must be one of its own declared columns; a
  pack binding any other column as a key is refused. Results carry `key` and
  `key_ready`.
- Two snapshots are compared only when **both** are comparable: state `value`,
  no column drift, not truncated, and a declared key present with no duplicate
  or empty key values. Anything else yields `unknown` with one explicit reason —
  `no_comparable_earlier_snapshot`, `incomparable_state`, `column_drift`,
  `truncated_snapshot`, `no_declared_key` or `duplicate_key` — and **zero**
  additions or removals. Silence is never converted into a removal.
- A differential states `added`, `removed`, `changed` (column before/after) and
  `unchanged` between two clocks, and carries its own limitation: a removal is
  stated at the later clock, when the key stopped appearing; when it actually
  disappeared is unknown. It is never an event, never an absence proof, never a
  health verdict and never grounds to close an incident.
- `GET /api/v1/workspaces/{ws}/osquery/hosts/{id}/state` projects one host for
  an exact pack revision and a bounded freshness budget (60–86400 s, default
  3600). History is ordered by the verbatim source `finished_at`, never by
  arrival, so a late-delivered older run cannot overwrite a newer one; the
  newest observation wins even when it is an error, and there is no fallback to
  an older clean answer. Cancellation, drift, truncation and absence are all
  reported as themselves.
- Each query keeps its own clock, expiry, freshness, staleness, row count and
  drift. Absent queries stay absent, listed, never dropped. A host that never
  reported has every declared question absent and no observation clock — it is
  unknown posture, not a clean host.
- Verification: osquery package 12/12, platform osquery workflow 2/2 over three
  real runs, contract regenerated (269 schemas / 228 paths / 261 operations, no
  unresolved refs), full regression unchanged apart from four known
  environmental failures that fail identically on the base commit.

### TEL-023 M3 — signed agent transport (17 November 2026)

An enrolled host can now prove a submission is its own. IMPLEMENTED is the
transport and its governance; the agent binary and scheduled execution are not.

- **Signature scope.** The Ed25519 signature covers the host, key id, pack id,
  pack revision, pack hash, sequence, nonce, `issued_at`, `expires_at` and the
  payload digest — every field the server acts on. A payload-only signature
  would let a captured capture be re-targeted at a different host or revision.
- **Message encoding.** The signing input is length-prefixed and NUL-separated,
  not JSON, because JSON has many encodings for one value and a signature over
  an ambiguous encoding is a signature over nothing in particular.
- **Replay.** Sequence must be exactly the next one and the nonce must be
  unused installation-wide. A gap is **refused**, not skipped: if 3 arrives
  after 1, then 2 was lost and accepting 3 would erase the collection gap. This
  is enforced in the endpoint as well as in `agentproof.Accept`, because `Verify`
  alone only demands `sequence > last`.
- **Time.** `expires_at` is a hard bound and a future-dated envelope is refused;
  a clock the server has not reached cannot bound anything.
- **Key governance.** Only the public half is stored, with its fingerprint. One
  public key authorizes exactly one host and one key id, across every state, so a
  retired key cannot be re-enrolled for a second host. Retirement is terminal and
  a retired key refuses in-flight submissions on arrival. Rotating means enrolling
  a new key id, which starts its own sequence at 1. A key never creates a host,
  and a revoked host cannot submit through a key that outlived it.
- **Authority split.** The operator route still exists and answers "may this
  person record a run for this host". The agent routes answer "are these exact
  bytes really from this host, in this order, exactly once" and are usable only
  by the holder of the private key.
- **Schema 41** adds `osquery_agent_keys` and `osquery_agent_receipts`. Keys are
  immutable in identity and public bytes, undeletable, and one key id cannot be
  rebound to different bytes. Receipts are append-only with unique
  `(host, key, sequence)` and unique `(workspace, nonce)`, so replay protection
  is a database guarantee and not a per-process memory. A receipt names the exact
  envelope digest and the run it produced.
- **Routes.** `POST /osquery/agent/keys`,
  `POST /osquery/agent/keys/{id}/retire`, `GET`/`POST
  /osquery/agent/submissions`.
- **Defect found and fixed while testing:** the endpoint initially checked only
  `sequence > last`, so sequence 3 was accepted after 1 and the gap vanished.
  Contiguity is now enforced before the run is stored.
- Verification: `agentproof` 6/6 (tamper per field, forgery, retargeting,
  replay, gap, expiry, future clock, retirement, encoding ambiguity), platform
  agent workflow 1/1 covering enrol/reuse/ghost/retired/rotated/revoked and a
  real gap, migration chain applied live through 41 on PostgreSQL 17.11, eleven
  fence behaviours confirmed against real PostgreSQL, contract regenerated
  (282 schemas / 233 paths / 268 operations, no unresolved refs).

Nothing here encrypts anything: a signature proves authorship, not secrecy, so
transport confidentiality is still TLS and this layer adds no confidentiality
claim of its own.

#### The agent and the authenticated route (17 November 2026)

`cmd/noc-osquery-agent` runs the declared revision on the host, and the
submission route now authenticates the *agent* rather than an operator:

- **Authority split.** The route previously demanded an engineer session and a
  CSRF token. No headless agent has either, and giving an agent an operator
  credential would be far worse than the problem it solves. The route now
  resolves its own authority: TLS 1.3 or newer at the edge, then the envelope's
  own signature, key and sequence. It is the same shape the Sentinel agent
  already uses, and plain HTTP is refused before any proof is evaluated.
- **The agent is deliberately dumb.** It runs the statements it was told to run
  and reports exactly what happened. It never decides what is fresh, true or
  absent.
- **Three failure modes are kept distinct**, because each looks like another if
  handled lazily: an unrunnable `osqueryi` reports `error` for every declared
  query (never `missing`, which would claim the host was examined and had
  nothing); a query that matched no rows reports `missing`; and a capture that
  cannot be signed or delivered exits non-zero and writes nothing, so a
  supervisor sees it instead of it becoming an unexplained collection gap.
- **Every declared query appears in every capture.** A query the agent did not
  run is reported as `error` with a reason, never omitted — omission would make
  the server report it `absent`, which claims the host did not report rather
  than that the query failed.
- **The agent validates against the platform's own revision validator**, not a
  looser local copy, so it cannot be configured to run a shape the server would
  refuse. Its configuration and private key files must not be group- or
  world-readable, and a short or non-base64 key is refused rather than padded.
- **A failed submission stops the agent.** It does not skip a sequence: a
  skipped sequence is exactly the gap the server refuses, so stopping is the
  honest alternative to fabricating order.
- Verification: agent 7/7 (config refusal cases, missing-binary-is-an-error,
  real execution with three distinct states, interval honouring, sealed
  submission with a visible refusal, CLI edges), `osquery` package 18/18
  including `Due`/`Capture`, platform osquery 4/4, and an end-to-end test that
  drives a real capture through a real TLS 1.3 listener with **no session and no
  CSRF token**, then reads back the projected host state and a replay refusal.

Still open for TEL-023: a release/packaging path for the agent binary, and
installed evidence from a real host running real osqueryi.

### TEL-024 M1 — sensor governance and run receipts (17 November 2026)

IMPLEMENTED as the governance and accounting layer; live capture is not.

- Schema 39 adds `zeek_sensors` (deliberate enrollments carrying an immutable
  reviewed script set — name, version and digest only — plus declared
  visibility paths) and `zeek_runs` (immutable per-analysis-run receipts).
  SQL fences reject script-set or identity edits, revival of a retired sensor,
  any change or deletion of a receipt, and deletion of either table's rows.
- Eight routes under `/api/v1/workspaces/{ws}/zeek`: sensor list, enroll and
  get, retirement, coverage, run list, retain and get, and session keys.
- Loss is measured or unknown, never assumed. A measured receipt stores exact
  counters, integer per-mille loss and capture lag; an `unknown` receipt stores
  no counters at all and the run state is `unknown_loss` — never `complete`.
  Coverage reports measured versus unknown runs, worst measured loss and lag,
  the exact visible window, engine versions, script hashes and staleness
  against a bounded freshness budget.
- A receipt must match its sensor's deployment, engine version and script-set
  hash and may only name declared paths, so a sensor cannot silently run a
  different script set or widen its own visibility. One run key per sensor
  keeps a replayed capture's UIDs out of the original analysis.
- Sessions are named only through `GET /zeek/session-keys`, which requires
  deployment, sensor, run and UID together; a bare UID is refused. The key
  reports whether that run has a retained receipt, so a key is never evidence
  that a session existed.
- Verification: package 6/6 (validation, set hashing, unmeasured-number
  refusal, exact integer loss, replay-safe keys, coverage folding), platform
  workflow 1/1, migration chain applied live through 39 on PostgreSQL 17.11
  after two real index defects were found and fixed, eleven fence behaviours
  confirmed against real PostgreSQL, contract regenerated (266 schemas / 227
  paths, 260 unique operations, no unresolved refs).

### TEL-024 M2 — periodic incremental in-progress observations (17 November 2026)

A long capture publishes while its window is still open. That creates exactly
two ways to be dishonest, and both are refused in code.

- **Re-publishing an open session is not a new session.** Counters inside one
  observation are cumulative for the session since it was first seen, so a
  re-sighting folds as a delta and the session is counted once. A decreasing
  counter, a repeated `first`, a `terminal` with no prior sighting, and a
  closed session that reappears are *continuity breaks*: named per key,
  excluded from the fold, never summed across.
- **Absence is not closure.** A session missing from a later observation is
  `unreported` (a collection gap); only a `terminal` sighting inside the
  observed window ends a session. The projection reports unreported sessions
  and unreported sightings separately.
- Observations are ordered by a sensor-assigned epoch, never by a wall clock,
  which replays and buffered flushes reorder. A duplicate, gapped, out-of-order
  or post-final epoch is refused at write time: the whole stream is folded
  before an epoch is retained, and schema 40 fences repeat the rule at the
  database.
- Schema 40 adds `zeek_observations` (append-only `live`/`final` epochs,
  unique per sensor and run, immutable, undeletable) and three routes:
  `GET`/`POST /zeek/runs/{id}/observations` and
  `GET /zeek/runs/{id}/projection`. An epoch must match its receipt's sensor
  key, run key and exact capture window, and the sensor must still be enrolled
  — retirement is terminal for the whole evidence stream, not just new
  receipts.
- A truncated observation is retained but excluded from every fold, because it
  cannot prove which sessions it omitted. An `in_progress` run reports no
  observed window end; a run with no observation is `unobserved` with a null
  session count, never an idle window with zero sessions.
- Defect found and fixed by probing this migration against PostgreSQL 17.11: a
  `STORED` generated column is still NULL inside a `BEFORE INSERT` trigger, so
  a fence reading `NEW.epoch` compared against NULL and silently allowed a
  final epoch to precede an existing one. The fence now reads
  `NEW.data->>'epoch'` and carries a comment saying why.
- Verification: package 11/11 (five new fold/projection tests), platform
  workflow 2/2 over a three-epoch open window with a cumulative re-sighting,
  an omission and a final close, migration chain applied live through 40 on
  PostgreSQL 17.11, eight fence behaviours confirmed against real PostgreSQL,
  contract regenerated (277 schemas / 230 paths, 262 unique operations, no
  unresolved refs).

#### Signed sensor transport (TEL-024 M3, 17 November 2026)

A sensor runs unattended on a network segment. It has no engineer session and
must never be handed one, so its captures arrive exactly the way the osquery
agent's do, with one addition and two refusals:

- **Domains, not formats.** The proof core now carries a signed `Domain` field
  and a per-domain wire format. An osquery envelope and a Zeek envelope are two
  different statements even when the same host holds both keys, so `Verify` and
  `PeekEnvelope` take the domain and refuse the other one. An unknown domain is
  a refusal rather than a default, so a future evidence family cannot inherit
  the osquery format by accident.
- **The signed "pack" fields carry the deployment and the script-set revision
  and hash**, not a policy pack. That is deliberate: it is exactly what a sensor
  must not be able to change about itself mid-run. The revision number is
  derived from the script digest, so a sensor cannot assert a revision it was
  never enrolled with.
- **One transaction, one capture.** A run and its opening observation are
  retained together. A receipt for a run whose sessions were never stored would
  be evidence of nothing, and a later epoch arriving inside the same envelope
  would claim history the platform never received, so it is refused.
- **Sequence and nonce governance is unchanged**: strictly contiguous per key,
  a gap refused rather than skipped, one nonce workspace-wide, retirement
  terminal, revocation not outlived by a key, and every proof failure returned
  as the same error so the route is not an oracle for enrolled identities.
- **The operator routes are unchanged and still require a session.** A sensor
  gains no engineer authority by holding a key; the signed route can only
  submit evidence, never enroll, retire or read.

Verification: `agentproof` 8/8 (including cross-domain refusal), `zeekintel`
13/13 (including transport validation), a full end-to-end capture over real TLS
1.3 with no session and no CSRF token (replay, gap, cross-domain and plain-HTTP
refusals all confirmed), migration chain through 42 on PostgreSQL 17.11, and the
contract regenerated to 287 schemas / 236 paths / 273 operations with no
unresolved references.

#### Cross-sensor correlation (TEL-024 M4, 17 November 2026)

Two sensors seeing the same connection is a *sighting*, not a duplication and not
proof of anything. Correlation exists to say precisely how many independent
sensors observed one flow, and to stay silent about everything else:

- **A UID is not a flow.** Zeek assigns a UID per analysis run, so the same
  connection carries different UIDs on different sensors and reuses them on a
  replay. Flows are grouped by five-tuple; sightings are named by their
  namespaced keys, and a bare UID never identifies a flow.
- **Overlap is not confirmation.** A sensor that dropped packets may miss a flow
  another sensor saw, and a sensor that saw nothing is not evidence of absence.
  Coverage is the list of who actually contributed; the unobserved part of a
  window stays unobserved.
- **A one-sensor sighting is one sighting.** It is reported as such, not promoted
  to "correlated" and not suppressed. An empty window is an empty answer, never
  coverage of zero traffic.
- **Disagreement is surfaced, not resolved.** If one sensor saw a flow close and
  another's run ended while it was open, the flow is `conflicted` and the open
  count is reported. The platform does not pick a winner.
- **Known-incomplete evidence is excluded.** A truncated observation is dropped
  from correlation because it would understate how many sensors saw a flow, and
  every exclusion is named with a reason rather than silently dropped.
- **Cross-deployment matches are flagged.** Two segments are not guaranteed to
  share a clock or a vantage point, so an answer spanning deployments says so.

Routes: `GET /zeek/correlation` over retained evidence only, optionally narrowed
by deployment and an overlapping capture window. A half-specified or backwards
window is refused rather than guessed. Schema 42 is unchanged: correlation reads
retained observations and stores nothing new, so it cannot become a second source
of truth.

Verification: `zeekintel` 16/16 (five correlation cases: sensors-not-UIDs,
unresolved disagreement, solo sightings kept visible, exclusion rather than
guessing, cross-deployment coverage), platform correlation 2/2 including two real
sensors' retained evidence and a truncated observation contributing nothing, and
the contract at 289 schemas / 237 paths / 274 operations with no unresolved refs.

#### The sensor agent (TEL-024 M5, 17 November 2026)

`cmd/noc-zeek-sensor` reads the connection records a Zeek deployment **already
wrote**. It does not run Zeek, decode packets or interpret anything: the reviewed
script set produced the records, and the platform decides what they mean. That
split is the point — an agent able to run Zeek could change what the script set
produced, and an agent able to sniff could see more than its enrollment declared.
The systemd unit therefore runs it unprivileged with an empty capability set and
only the log directory readable.

The capture rules mirror the osquery agent's, because the same three mistakes are
available:

- **Only in-window records are evidence.** A session from another hour would
  silently widen what the sensor claims to have seen, so it is excluded by name.
- **A repeated UID inside one window is one session.** Counters are cumulative and
  the later record wins; a counter that goes backwards is a continuity break and is
  excluded rather than summed.
- **Unavailable is not zero.** Zeek writes `-` when a counter is unavailable. That
  is a refusal, not a zero, because zero would understate the flow.
- **Every exclusion is counted by reason and the observation is marked
  `truncated`.** The platform then excludes a truncated observation from
  correlation, because a known-incomplete session list would understate how many
  sensors saw a flow.
- **Loss is `unknown`, always.** The sensor reads files; it did not see the
  interface, so it cannot measure drops. Reporting zero would be a measurement it
  never made.
- **A missing log is an error, never an empty capture.** An empty observation would
  read as an hour of no traffic.

Verified: `zeekintel` 21/21 (five new capture cases), the sensor binary 5/5
(configuration refusals, real log lines with three exclusion categories, a missing
log as an error, a sensor-domain envelope that the osquery verifier refuses, and a
payload whose run reports unknown loss), and `make sensor SENSOR_VERSION=0.1.0`
producing a stamped binary that generates a `0600` key and refuses to replace it.

#### Installed evidence and the self-test (17 November 2026)

Both agent binaries now expose `selftest`, which exercises the whole *local* path
— configuration, key, capture, envelope sealing and verification against the key's
own public half — and emits one digest-sealed record.

The scope of that record is bounded on purpose, because "installed evidence" is the
one thing a repository cannot produce for itself:

- The record's `proves` and `does_not_prove` text is **fixed, not
  operator-supplied**. A record that let the operator describe its own scope could
  be made to claim anything.
- The digest covers every field, so editing one check's result invalidates the
  record. `agentproof.VerifyEvidenceDigest` re-computes it.
- A record never says a host is enrolled, a submission was accepted, or a capture
  was complete. Those facts exist only server-side.
- `selftest` submits nothing. A self-test that submitted would turn a diagnostic
  into an evidence claim.

`docs/INSTALLED_EVIDENCE.md` is the runbook that produces the real thing: the
`selftest` record **paired with** the server's own answers (accepted sequence with
no gap, projected state or run projection, correlation), filed with the exact scope
they support and never wider.

Still open for TEL-023 and TEL-024: installed evidence from a real host and a real
sensor deployment. That is the only thing standing between both tasks and
`qualified`.
