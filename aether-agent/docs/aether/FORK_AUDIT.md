# Aether Atlas NOC Agent — imported-source and backend audit

Date: 2 December 2026. Stage 1 source audit; not release qualification.

## Evidence and provenance

Both supplied master-specification attachments were read in full. The agent is a
source directory inside the NOC Git worktree, not a standalone Git checkout.
`git rev-parse --show-toplevel` resolves to the parent NOC directory; `origin` is
`https://github.com/KingKnull/NOC.git`. The inspected parent HEAD is
`ee5e0c2c5fa25078df38faa1cf6651da5f398f91`. The agent subtree was wholly
untracked at audit start; extensive unrelated parent edits are preserved.
Neither the parent commit nor its remote authenticates the imported source.

`build_version.txt` declares **1.41.0**, `CHANGELOG.md` begins **Unreleased**,
and `go.mod` declares `github.com/influxdata/telegraf`, Go **1.27.0**.
These are local declarations, not a verified upstream release identity.
The read-only command `git ls-remote --tags https://github.com/influxdata/telegraf.git
'refs/tags/v1.40.3*' 'refs/tags/v1.41.0*'` returned annotated tag object
`a3a98e4f76076c4c930de80140ef5e2ce446cfb9` and peeled commit
`41b45388831dbb43018ebf7e475d97b355398c03` for v1.40.3 and no v1.41.0 tag.
It does not prove this snapshot matches that or any other upstream commit.

**Subsequent complete comparison, same session:** a verified HTTPS download of
public upstream master commit `a88640e356fc1e35a10f63eb30f4a3a108a113b8`
matched all **6,554** archive files byte for byte. There are no different or
missing upstream files. The imported directory additionally contains three
pre-existing README files: `cmd/telegraf/README.md`, `config/README.md` and
`docs/developers/README.md`; these were inspected and preserved. The
[comparison evidence](evidence/upstream-comparison-20261202.json) retains the
archive URL, SHA-256 `edafe5ba3bf6678ca74babb081edad40c21ac5d5c6e8e0d3a6e20355f0c933d0`
and complete difference lists. This identifies source content against a pinned
public commit; it does not establish a tagged release, signature verification,
local Git ancestry, release qualification or a published fork. The initial
baseline's capture-time provenance warning remains historical evidence.

Do not label the imported tree an authenticated 1.41.0 release or overwrite it
with an upstream archive to make that claim.

[SOURCE_BASELINE.json](SOURCE_BASELINE.json) records every original file's bytes
and SHA-256 before Aether product changes. [PACKAGE_MAP.md](PACKAGE_MAP.md) maps
all Go source directories, declared package names and test counts;
[DEPENDENCY_INVENTORY.json](DEPENDENCY_INVENTORY.json) records every required
module/version and indirect flag. Run
`python3 scripts/aether/source_inventory.py` to detect later original-source
changes, missing files and unclassified additions. Hashes establish identity,
not correctness or trustworthy origin. The map is structural inspection of the
complete tree; lifecycle/configuration/buffer/transport and relevant backend
code were inspected in detail. This is not a line-by-line security review of
every plugin or third-party dependency.

## Existing architecture and package ownership

| Path | Existing behavior and preservation rule |
| --- | --- |
| Root interfaces (`input.go`, `output.go`, `metric.go`, `plugin.go`, etc.) | Telegraf plugin/metric/accumulator contracts; preserve imports and semantics |
| `agent/` | `agent.NewAgent(config).Run(context)` initializes and connects plugins, starts inputs/processors/aggregators/outputs, drains and stops them under cancellation; this remains the sole metric runtime |
| `cmd/telegraf/` | Mature CLI, config loading/reload, service support, secret protection, signal handling, test/once, plugin and migration commands; keep available |
| `config/`, `migrations/` | TOML/environment/secret-store loading, filters, deterministic plugin IDs, deprecations and config migrations; reuse loader, never introduce a competing Telegraf parser |
| `models/` | Running-plugin wrappers, metrics/filtering, transactional memory/disk buffers and internal statistics |
| `metric/`, `filter/`, `selfstat/`, `logger/` | Metric types/serialization, filtering, self-observation and logging; reuse |
| `persister/` | Stateful-plugin snapshots on graceful termination; not a general telemetry outbox |
| `plugins/` | Inputs, outputs, processors, aggregators, parsers, serializers, secrets and common helpers; preserve all originals and build tags |
| `internal/` | Shared HTTP/TLS, clock, retries, compression, platform utilities; distinguish additions under `internal/aether/` |
| `testutil/`, `tools/`, `scripts/` | Existing fixture/container/test/build/custom-builder/packaging helpers; retain |
| `assets/`, `etc/`, `.circleci/`, `.github/` | Existing identity, examples, release assets and CI; do not falsely rebrand upstream artifacts as Aether releases |

The initial inventory has 6,557 files, 2,316 Go files, 692 Go test files and
581 directories containing Go. Plugin-directory counts are 249 inputs,
69 outputs, 36 processors and 10 aggregators; these include registration/example
directories and are not runtime-supported-plugin counts. Registries and platform
build tags determine the actual binary. The manifest is authoritative if an
explicit future snapshot capture records different counts.

## Reusable collection and probes

Linux/host: `cpu`, `mem`, `swap`, `disk`, `diskio`, `net`, `netstat`, `system`,
`kernel`, `processes`, `procstat`, `systemd_units`. Windows: `win_perf_counters`,
`win_services`, `win_eventlog`, `win_wmi`. Virtualization: `vsphere`, `libvirt`,
`proxmox`; containers: `docker`, `kubernetes`, `kube_inventory`. Storage and
hardware: `smart`, `smartctl`, `ipmi_sensor`, `redfish`, vendor/storage plugins.
Network: `snmp`, `snmp_trap`, `ping`, `net_response`, `http_response`,
`dns_query`, `x509_cert`, `gnmi`, `netflow`. These are source capabilities,
not a commissioned device/model/OS support matrix. No replacement collector is
justified. Raw flow records and topology evidence require distinct existing NOC
protocols; metric labels must stay bounded.

## Configuration and lifecycle details

`config.NewConfig()` defaults gather/flush to 10 seconds. `LoadAll` loads files,
sorts processors and links secret stores. Loading outputs normally opens their
buffers. **Validation must use `Config.TestMode=true`**, which substitutes the
discard buffer while still parsing output settings. Do not invoke collection as
a supposedly side-effect-free syntax check. Plugin `Init`/`Connect` may execute
code or access a network; a parsing result is not operational validation.
Reject missing input/output and nonpositive intervals before starting.

`cmd/telegraf` adds environment policy, logging/secret handling, service behavior
and reload orchestration above the runtime. A new command must deliberately
account for those responsibilities; calling `Run` alone does not inherit them.
The unreleased tree also changes processor-after-aggregator defaults (changelog
PR19959), making a version bump a behavioral compatibility change.

## Buffering, retries and failure boundaries

`models.NewBuffer` selects memory or `disk_write_through`; config accepts `disk`
as an alias. Memory defaults are 1,000 metrics/batch and 10,000 buffered metrics
per output; overflow and shutdown can lose samples. `DiskBuffer` uses the existing
WAL with configurable sync; it is experimental. It is not bounded by the memory
metric limit, has no agent-specific priority/retention/disk quota, and corrupt
WAL startup fails. Never follow the error's delete-WAL suggestion automatically.
`persister` state is separate. `RunningOutput` accepts/removes successful batches,
keeps retryable failures and supports partial acceptance/rejection. Flush jitter
is not exponential transport backoff; output-specific error policy matters.

The parent already implements capacity inspection, managed host fencing,
signed repair/release authority and storage-pressure stop/resume around reviewed
Telegraf1.40.3. Its actual byte-exhaustion exercise reports dropped metrics and
corrupt WAL (`../ATLAS_SENTINEL_FILESYSTEM_FAILURE.md`). Those results prohibit a
blanket lossless/offline guarantee and do not qualify this snapshot. Reuse that
guard instead of introducing another unbounded spool or competing supervisor.

## Existing Aether backend (authority, not proposed endpoints)

| Concern | Inspected source / actual contract |
| --- | --- |
| Metrics | `backend/internal/platform/collectors.go`, `actions.go`, `server.go`: POST `/api/v1/ingest/{connector}/telegraf`, Bearer connector credential, approved definition/asset/site/current credential and capacity fences; Telegraf JSON batch with nanosecond timestamps |
| Store placement | Metrics go to configured VictoriaMetrics, relational approval/receipts/operational state to PostgreSQL. No ClickHouse requirement is justified by current source. Logs use the existing independent VictoriaLogs/original-journal path |
| Numeric normalization | Backend injects workspace/connector/asset/site/definition provenance; allowlisted tags/templates, bounded body/2,000-sample admission and numeric conversion. Do not introduce `tenant_id` or `agent_id` tags and expect authorization |
| Acknowledgement | VictoriaMetrics write precedes a separate revalidated domain transaction; store acceptance and operational evidence are not atomic. Timeout/retry may repeat writes; no exactly-once claim |
| Collector management | Approved immutable revisions, independent review, GET connector config/telemetry and credential rotation already exist. Config export is an operator-authorized/audited API, not a connector-token management API |
| Native identity/config | `sentinel_runtime.go`, `sentinel_native.go`, `sentinel_transport.go`, `sentinel_renewal*.go`, `backend/internal/sentinel*`: TLS1.3/mTLS enrollment, heartbeat, configuration/ack, certificate rotation/revocation and retained transport state |
| Identity restriction | Sentinel routes are bound to active `native_sentinel` connectors, agent IDs, producer IDs, certificates and current scope. A Telegraf connector token cannot call them. Reuse needs a reviewed adapter/contract change; do not impersonate Sentinel or create another PKI |
| Discovery/SNMP | `platform/discovery.go`, `snmp*.go`, `internal/discovery`, `internal/snmp`: finite approved plans, read-only v2c/v3 acquisition, time/row/response budgets and provenance |
| Topology | `internal/topology`, `platform/topology_*.go`, native capture tooling: reported LLDP/CDP evidence, profiles/independent approval, graph/history and POST `/api/v1/ingest/{connector}/neighbors` with current credentials, strict schema and exact replay receipts |
| Inventory | `platform/inventory.go`, reconciliation workflow and reviewed entity mapping. The generic inventory route is restricted by connector kind; route presence is not authorization for this agent |

The backend's own `internal` packages cannot simply be imported from the Telegraf
module. Extraction must preserve both consumers and tests under a justified ADR;
copying the implementations would create permanent divergence. Older prose
claiming discovery/topology do not exist is superseded by current source above.

## Missing Aether functionality and risks at audit start

1. Independently maintained fork Git ancestry/remote and release/signature provenance (public source-content identity is now verified as above).
2. Native Aether entrypoint/supervisor/config/health/producer-identity integration.
3. Qualified exact metric mapping/transport behavior with the existing backend.
4. Disk quotas/retention/priorities, offline replay/ambiguity and failure evidence.
5. Agent execution of existing approved discovery/topology/inventory contracts.
6. Managed identity/enrollment/config/rollback/upgrade adapter reusing central
   services; no new inventory authority or PKI.
7. Signed artifact/update trust, least-privilege Debian/systemd and tested Windows
   packaging, installed/fleet/failure/compatibility evidence.

Existing NOC migrations, live service configuration, security policies, running
collectors and production data are outside automatic deployment scope. Existing
logs qualification does not qualify this metric agent. The parent Makefile and
agent Makefile use Git-derived identities and tracked Go file lists; nested
untracked source would incorrectly inherit NOC metadata or omit files in checks.
Use explicit Aether source identity and file-scoped checks until fork lineage is
established. Preserve the Telegraf module path initially to avoid rewriting every
plugin/internal import; document the fork distribution identity separately.

## Extension points and implementation order

Use additive `cmd/aether-agent/` and `internal/aether/`, retaining the original
`cmd/telegraf` and all registries. One runtime per process. Start with persistent
local **producer** identity (not a server-issued agent identity), side-effect-safe
parse validation and truthful local lifecycle/collector/queue health. Use the
existing HTTP/JSON output for the first commissioned metric path; evaluate its
redirect/credential/error/ack policy before claiming secure managed transport.
Reuse central discovery/topology/identity services through explicitly reviewed
adapters. [Architecture](ARCHITECTURE.md), [upstream strategy](UPSTREAM_STRATEGY.md),
[telemetry](TELEMETRY_CONTRACT.md), [discovery](NETWORK_DISCOVERY.md),
[topology](TOPOLOGY_ENGINE.md), [management](AGENT_MANAGEMENT.md) and the
[execution plan](../../../docs/plans/AETHER-AGENT-FORK.md) retain the full scope.

## Verification

Source inspection/inventory and read-only upstream tag lookup ran. This audit
does not imply all package tests passed. `GOTOOLCHAIN=local go test` failed before
compilation because the base Go is1.25.0 and the module requires1.27.0; automatic
toolchain selection reports1.27.0 and a separate selected-package baseline is
recorded in [verification](VERIFICATION.md). Preserve exact commands/results,
including skipped/blocked checks. Release gates remain open until demonstrated.


## Implementation follow-through

Stage2 documents and ADR-054 are written. Additive Linux foundation code now
supplies the native command, exact-byte parse validation, one Telegraf runtime,
persistent producer UUID, kernel lease, private local health and actual
configured-plugin counters. Four-package component/custom-CLI tests and race
checks pass (34 test/subtest events,21 top-level tests); native compiled CLI
process/restart/duplicate/TERM checks pass. [Verification](VERIFICATION.md)
records commands, source identities, early failures and narrower evidence
boundaries. Original-source checks still show all6,557 imported files unchanged.
Earlier full-registry/core baseline attempts timed out during dependency
materialization; a later selected full-registration core/CLI run passed648
test/subtest events with18 declared disk-capacity skips. The whole-module suite
remains unfinished, so all-plugin compatibility is not verified. The full seven-stage goal remains
active, with secure backend/offline delivery and management/device/packaging
work still open. This audit did not stop at an architecture proposal.
