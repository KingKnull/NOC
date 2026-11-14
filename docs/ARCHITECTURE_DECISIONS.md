# Architecture decisions

Status: proposed v0.2 · 3 November 2026

These are implementation decisions for the on-premises product direction. They remain proposed until verified on representative infrastructure. Record approved changes and reasons here; a new library or tool must not silently change the system's contract.

## ADR-001 — locally owned installation

**Decision:** deliver an installable Linux application suite with bundled local UI assets, identity, secrets and operational integrations. Core daily work and installation/update are internet-independent. The organization operates and owns its installation.

**Consequence:** installers, host support, local certificates/time/DNS, recovery keys, artifact verification and offline repair are product capabilities. Optional gateways can have carrier or external dependencies which must be explicit.

**Reconsider when:** an approved deployment profile requires a managed external dependency. That profile needs a separate failure/privacy/support contract; it does not silently replace the local profile.

## ADR-002 — Go modular monolith with process separation

**Decision:** API, workers and administration CLI share a Go domain codebase. Use explicit module boundaries and separate process lifecycles.

**Consequence:** simpler packaging and transaction semantics; API/worker scaling can differ. Keep integration calls and long jobs outside open database transactions.

**Reconsider when:** measured independent scaling, release ownership or network isolation requires a module to become a service. Publish its contract and failure semantics first.

## ADR-003 — PostgreSQL as initial durability boundary

**Decision:** receipts, state transitions, jobs/outbox, audit and UI changes commit transactionally in PostgreSQL. Current telemetry admission reservations also use PostgreSQL. Any future Redis role must remain disposable shared state; no Redis integration is implemented in this tree. Domain changes and side effects are linked through durable intents.

**Consequence:** database queue/index/retention load is part of capacity testing. Leases need generation fencing; event uniqueness and partitioning need explicit design.

**Reconsider when:** queue contention, regional ingestion or burst requirements fail the qualified envelope after tuning. A broker migration preserves identity, transactional outbox and replay proof.

## ADR-004 — workspace isolation with explicit infrastructure trust

**Decision:** enforce membership/scopes/audiences in domain/API operations and workspace RLS/composite relationships in the database. Ordinary worker/stream/export paths use the same boundary. Platform administration and operational access are separate.

**Consequence:** every new resource has authorization tests. RLS context is not a defense against arbitrary SQL execution or compromised root/database administrators; parameterized queries, least privilege and host controls remain necessary.

**Reconsider when:** a management domain needs physical/database isolation or independently governed keys. Use a dedicated local profile with a fenced transfer and support boundary.

## ADR-005 — authenticate locally and keep credentials server-side

**Decision:** local OIDC authorization code with PKCE, state/nonce, trusted issuer and server-managed sessions. Optional AD/LDAP authenticates/federates through approved mappings. Secrets live in the local vault.

**Consequence:** local IdP/vault availability and recovery matter. Cookie/CSRF security and revocation tests are required; browser local storage holds no auth secrets.

**Reconsider when:** an organization's established on-premises identity/vault can satisfy equivalent contracts. Existing infrastructure is preferred to overlapping products.

## ADR-006 — monitoring tools own collection

**Decision:** use Telegraf for hosts, VMware, SNMP firewalls/devices and probes, with NOC-owned independent enrollment/config approval and centrally generated templates. Keep numeric samples in local VictoriaMetrics; PostgreSQL owns approval, receipt and alarm state. Add OpenTelemetry only when application traces are needed. The application owns operational context and workflows, while Telegraf supplies qualified protocol plugins. Topology and NetBox follow source-of-truth rules. See [the implemented collection contract](TELEGRAF_COLLECTION.md).

**Consequence:** source/protocol versions and problem/recovery mappings are qualified. Proxy sample buffering is not assumed to guarantee webhook delivery; loss/gap detection and reconciliation are separate.

**Reconsider when:** existing local LibreNMS or other NMS satisfies the device/incident contracts better. Use the same canonical adapter qualification tests.

## ADR-007 — evidence-based health and correlation

**Decision:** last observation, present freshness, technical fault, service impact and incident priority are distinct. Exact occurrence grouping precedes topology recommendations; every recommendation exposes evidence and confidence/uncertainty.

**Consequence:** unknown/stale states are normal visible outcomes. Service reporting cannot count missing intervals as healthy or double-count overlapping component faults.

**Reconsider when:** verified service probes/topology improve impact inference. Version the policy and validate against known failures before activation.

## ADR-008 — policy versions and absolute time bounds

**Decision:** approved policy versions are immutable. Routing stores its applied version; preview has no side effects. Maintenance scope and start/end are checked at decision/delivery time. Escalation retains original acknowledgement deadlines.

**Consequence:** policy changes need explicit activation and treatment of existing work. A failed scheduler cannot extend maintenance forever. Preview coverage/limitations are reported.

**Reconsider when:** urgent response requires an emergency policy path. Preserve named authority, reason, bounds and retrospective review.

## ADR-009 — scoped durable invalidation streams

**Decision:** SSE publishes scoped resource/version invalidations with durable committed cursors and resync. Server authorization precedes every detail fetch.

**Consequence:** allocate cursors consistently with commit order; coalesce UI updates; recheck membership. Native wake-up notifications are not the replay ledger.

**Reconsider when:** qualified bidirectional operator collaboration requires a different transport. Maintain ordering, authorization and disconnect behavior.

## ADR-010 — supported offline releases

**Decision:** distribute signed bundles with image/CLI digests, SBOM/notices, schema/host/component compatibility and installation/rollback instructions. Upgrade the application suite independently from the approved base-OS patch process.

**Consequence:** trust keys, offline mirrors/media, preflight disk/version checks, backups and schema-compatible rollback are tested. No mutable `latest` image or download-at-startup dependency.

**Reconsider when:** the organization has an equivalent signed internal repository and release system. Verify the same evidence and rollback contract through that system.
