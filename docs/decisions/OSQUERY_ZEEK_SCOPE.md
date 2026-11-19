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
scheduled execution, differential/removal semantics, host-state projection and
installed evidence with real hosts.
