# Upstream and fork compatibility strategy

2 December2026. Public source-content identity is verified below; standalone
Git ancestry and release/signature provenance remain open. See
[audit](FORK_AUDIT.md) and the complete [baseline](SOURCE_BASELINE.json).

Retain `module github.com/influxdata/telegraf` and its imports in this first
additive phase. The repository/distribution identity can be
`aether-atlas/aether-agent` while preserving upstream Go API identity, avoiding
thousands of permanent import patches and accidental duplicate plugin registries.
Do not advertise a resolvable `github.com/aether-atlas/aether-agent` Go module
until a deliberate major import migration and external-plugin migration tests
exist. Keep LICENSE/copyright notices and identify the fork as independent of
InfluxData. Ship both original CLI capabilities and the additive Aether CLI.

A complete verified-HTTPS comparison identifies the imported code with public
upstream commit `a88640e356fc1e35a10f63eb30f4a3a108a113b8`: all6,554 upstream
files match, plus three pre-existing local README additions. No upstream files
were replaced. [Exact comparison](evidence/upstream-comparison-20261202.json)
retains the archive hash and difference lists. This is a pinned unreleased
snapshot, not a signed/tagged release or proof of local Git ancestry.

The NOC parent remote is not the fork remote. Do not silently change it or
initialize a nested `.git` that hides source from the parent worktree. Prepare a
separate reviewed repository/branch with authenticated upstream ancestry, import
the local snapshot as an explicitly attributed delta, and add a dedicated
`upstream=https://github.com/influxdata/telegraf.git` remote there. Preserve the
present snapshot and hashes while establishing that lineage. No remote push is
required to do local development or evidence capture.

Use verified tagged upstream releases as sync points; the observed v1.40.3
peeled commit is `41b45388831dbb43018ebf7e475d97b355398c03`. The local1.41.0
marker does not identify a tagged release. Fetch tags into the standalone fork,
verify tag/commit signatures or independently reviewed source hashes, record
dependency/license changes and run the compatibility gates before adopting a
new baseline. Never label a changing branch or parent NOC HEAD as an upstream
release. Keep Aether additions in separate commits and upstream generally useful
plugin fixes separately with regression tests and synchronization notes.

## Modification register

| Original package/path | Original behavior | Aether modification | Reason | Coverage | Sync impact |
| --- | --- | --- | --- | --- | --- |
| All imported files | Hash-pinned local import matching6,554 pinned upstream files plus3 pre-existing READMEs | None | Preserve source and mature engine | Full file-hash comparison; public archive comparison | No original-file delta; Git/release ancestry remains open |
| `cmd/aether-agent`, `internal/aether` | Absent upstream | Additive native command/runtime adapter/private state/lease/local health | Native product entrypoint around existing runtime | 21 top-level component/custom-CLI tests (34 pass events), race, scoped vet and real compiled process checks; see verification | New files only; resolve runtime API changes on sync |
| Native input/output timing statistics | Public `selfstat.Stat` timing reads consume/reset native averaging windows | Aether-only forwarding observer caches the last duration on native Incr/Set; no upstream source edit | Health snapshots must preserve existing `inputs.internal` statistics | Regression reproduced gather30 versus20 and write300 versus200, then passes with the observer normally/under race | Public statistic fields/interface remain an adapter assumption to verify on sync |
| `Makefile.aether`, `scripts/aether`, `docs/aether` | Absent upstream | Explicit developer build, source inventory and Aether-specific records | Avoid parent Git metadata and retain source/scope/evidence | Actual custom/default Linux binary builds, baseline and documentation checks | Additive only; original build/config/docs untouched |

Every future original-file modification adds a row naming exact source,
behavior, rationale, tests and sync impact; do not regenerate the baseline to
hide differences. A hash check proves absence of changes, not compatibility.

## Gates for each supported release

Run actual original CLI/config/plugin tests, runtime lifecycle, all supported
input/output/processor/aggregator groups and custom-builder registration;
version matrix includes Windows build/service and representative Linux install.
Validate original config behaviors, secret stores, processor order and reload,
metric/WAL formats, rollback and fixture equivalence. Retain full `go test ./...`,
`go vet ./...`, short/race/lint/integration outcomes including failures/skips.
Dependencies must be mirrored with sums, licenses/SBOM and compiler for offline
builds. Signing/verifiable artifacts and a controlled installed outage/replay
exercise are release gates. Existing1.40.3 pilot evidence cannot be promoted to
this snapshot or an arbitrary all-plugin binary.
