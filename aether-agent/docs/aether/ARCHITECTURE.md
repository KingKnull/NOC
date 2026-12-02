# Aether agent architecture

Stage 2 design, 2 December2026. Status: accepted engineering direction;
implementation/verification tracked separately in [verification](VERIFICATION.md)
and the [parent task registry](../../../task.md). No production qualification.

## Boundaries

One additive `cmd/aether-agent` uses `config` and `agent.NewAgent().Run(ctx)`;
Telegraf remains the sole collector/processor/aggregator/output engine. Original
`cmd/telegraf`, plugins, interfaces, module imports, licenses and service tooling
remain intact. `internal/aether` owns only orchestration and Aether adapters.
An OS/service manager owns process restart; do not restart collectors blindly
after corruption, credential failure or storage-pressure fences.

NOC owns workspaces (the actual isolation identity), sites, devices, policy,
inventory reconciliation, relationship correlation and operational health.
An agent owns its local producer identity, approved collection execution,
observations, bounded durable retry and explicit local uncertainty. It cannot
authorize itself or turn an IP address into a device identity.

## Foundation

Use native Telegraf TOML initially; no parallel plugin-config schema. Require an
explicit local config file and state directory. Validate with TestMode so parsing
cannot open, create or replay live disk buffers. Real startup reparses the same
file under the runtime's normal semantics after validation; configuration race,
permissions and approved byte identity require a subsequent pinned-config
publication boundary before remote configuration is supported.

Persistent UUID producer identity is an installation identity only. Central
agent/workspace/site/device bindings and certificates are a later management
authority, not guessed local values. State storage must reject unsafe paths,
symlinks and permissive files; concurrent creation must not replace identity.
On platforms without a verified private-storage implementation, fail clearly.

The supervisor owns one runtime instance and explicit starting/running/stopped/
failed state with timestamps; running describes lifecycle, never delivery or
collection success. Expose measured input errors/durations and output queue/
error counters separately. Last successful export stays unknown unless a real
transport acknowledgement supplies a timestamp. Do not infer readiness from
an existing status file, an allocated goroutine or a merely connected socket.
Use context cancellation and wait for Telegraf shutdown; honor plugin-specific
timeouts and state any shutdown bound that cannot be guaranteed.

## Subsequent stages

Metrics: existing authenticated JSON ingress to VictoriaMetrics with backend
label injection. Inventory, neighbors, flows and logs use distinct existing
contracts. For offline metrics, reuse Telegraf WAL and existing host/disk guard;
qualify retention/quota/backpressure, overload and ambiguous replay. A separate
outbox is allowed only for nonmetric contracts that need stable payload IDs and
exact acknowledgement, not as a replacement for the metric engine.

Discovery/topology: reuse existing approved NOC plans, parsers and correlators;
extract a narrow shared library if module/internal boundaries require it. Agent
emits observations, central service resolves relationships and publishes graph.

Management: adapt existing native trust/control services before adding routes.
Keep distinct agent/producer/connector IDs and current credential/config lease
fences. Signed, audited, staged config and updates require validation/rollback,
immutable originals and recovery; no remote shell. Signing keys stay outside
binaries and repository. Upgrade authority does not erase WAL or old trust.

Deployment: additive packaging with reviewed nonroot account, private state and
explicit per-collector privilege. VMware is a collection target, not an OS to
which an arbitrary agent service can be installed. Existing Telegraf Windows
service support is reusable; compilation is not Windows installation testing.

## Security and failure acceptance

No new auth, stores, broker or cloud dependency. Fail closed on missing authority,
changed approved bytes, disk corruption, expired/revoked identities and unsafe
storage. Logs redact secrets and config contents; diagnostics must be bounded.
Transport disables redirects/proxy forwarding unless explicitly approved,
verifies local CA trust and never downgrades TLS after authentication failure.
Test cancellation, startup errors, concurrent runs, invalid config, permissions,
restart identity, input failures, queue recovery, backend denial/timeouts and
partial external-store acceptance separately. Do not use component tests to
assert installed, fleet, all-plugin or production success.
