# PROJECT: AETHER ATLAS NOC AGENT
## Master Engineering Specification — Telegraf-Based Fork

You are acting as a Principal Go Systems Engineer, Infrastructure Observability Architect, Network Monitoring Engineer, and Open-Source Fork Maintainer.

Your assignment is to fork the official InfluxData Telegraf repository and evolve it into **Aether Atlas NOC Agent**, the native infrastructure and network monitoring agent for the Aether Atlas on-premise NOC platform.

Official upstream:
https://github.com/influxdata/telegraf

The fork must retain Telegraf's mature collection engine, plugin architecture, input plugins, processors, aggregators, output plugins, buffering mechanisms, and supported integrations wherever practical.

You are NOT rebuilding Telegraf from scratch.

You are NOT simply renaming the binary.

You are engineering a maintainable, production-grade Aether-specific infrastructure monitoring agent built on top of Telegraf.

---

# 1. PRIMARY OBJECTIVES

Transform Telegraf into a unified NOC monitoring agent capable of:

1. Infrastructure monitoring.
2. Network device monitoring.
3. Automatic infrastructure discovery.
4. Network topology discovery.
5. Network performance monitoring.
6. Server and operating system monitoring.
7. VMware and virtualization monitoring.
8. Container monitoring.
9. Service availability monitoring.
10. Centralized agent management.
11. Reliable offline telemetry collection.
12. Native Aether Atlas platform integration.

The final agent must operate in:

- Air-gapped environments.
- Offline environments.
- Restricted enterprise networks.
- On-premise data centers.
- Distributed network infrastructure.
- Multi-site enterprise environments.

Cloud connectivity must never be mandatory.

---

# 2. NON-NEGOTIABLE ENGINEERING RULES

Before modifying anything:

- Inspect the complete repository.
- Identify the upstream Telegraf version.
- Understand its internal architecture.
- Map all existing packages.
- Identify existing functionality before creating new functionality.
- Identify reusable plugins.
- Examine existing tests and build processes.
- Inspect dependency versions.
- Understand configuration loading and runtime lifecycle.
- Identify existing buffering and retry mechanisms.

NEVER:

- Delete existing Telegraf functionality without justification.
- Replace mature upstream plugins with unnecessary custom implementations.
- Rewrite the collection engine.
- Introduce duplicate telemetry collectors.
- Break existing plugin compatibility without an explicit migration plan.
- Hardcode Aether backend URLs, tokens, credentials, or tenant IDs.
- Introduce mandatory cloud services.
- Introduce unnecessary dependencies.
- Claim a feature is implemented without tests.
- Modify upstream behavior without documenting the reason.
- Make destructive changes to the repository before understanding it.

Maintain a clear distinction between:
1. Upstream Telegraf functionality.
2. Aether-specific extensions.
3. Modified upstream functionality.

---

# 3. PROJECT IDENTITY

Product name:

Aether Atlas NOC Agent

Suggested binary:

aether-agent

Suggested configuration:

aether-agent.conf

Suggested service:

aether-agent.service

Suggested project package namespace:

github.com/aether-atlas/aether-agent

Use the actual fork module path consistently after inspecting the repository and determining the required Go module migration strategy.

Preserve upstream license and copyright notices.

Maintain a documented upstream synchronization strategy.

Do not falsely represent the fork as an official InfluxData product.

---

# 4. ARCHITECTURE

Implement a modular architecture using Telegraf as the infrastructure telemetry runtime.

The Aether-specific functionality should be organized around the existing Telegraf architecture rather than forcing a complete replacement.

Target logical architecture:

AETHER ATLAS NOC AGENT
│
├── Agent Supervisor
│   ├── Process lifecycle
│   ├── Runtime health
│   ├── Watchdog
│   └── Graceful shutdown
│
├── Telegraf Runtime
│   ├── Input plugins
│   ├── Processor plugins
│   ├── Aggregator plugins
│   └── Output plugins
│
├── Discovery Engine
│   ├── Host discovery
│   ├── SNMP discovery
│   ├── Service discovery
│   ├── VMware discovery
│   └── Container discovery
│
├── Network Intelligence
│   ├── LLDP
│   ├── CDP
│   ├── Interface discovery
│   ├── Neighbor discovery
│   ├── Network path monitoring
│   └── Topology correlation
│
├── Performance Monitoring
│   ├── ICMP
│   ├── TCP
│   ├── DNS
│   ├── HTTP/HTTPS
│   ├── Latency
│   ├── Jitter
│   └── Packet loss
│
├── Aether Management
│   ├── Agent identity
│   ├── Enrollment
│   ├── Configuration management
│   ├── Policy management
│   ├── Agent health reporting
│   └── Upgrade management
│
├── Telemetry Transport
│   ├── Authentication
│   ├── Compression
│   ├── Retry
│   ├── Persistent buffering
│   └── Delivery acknowledgement
│
└── Aether Atlas Platform Integration

This is a logical architecture. Map it to the actual existing Telegraf package structure before deciding where code belongs.

---

# 5. TELEGRAF UPSTREAM PRESERVATION

Treat upstream Telegraf as the primary collection engine.

Preserve and leverage:

- Input plugins.
- Processor plugins.
- Aggregator plugins.
- Output plugins.
- Service inputs.
- SNMP inputs.
- System monitoring.
- Windows monitoring.
- Linux monitoring.
- VMware integrations.
- Docker integrations.
- Database integrations.
- Network monitoring integrations.
- Existing metric types.
- Internal buffering.
- Configuration management.
- Secret store capabilities.
- Existing plugin testing infrastructure.

Create an upstream compatibility document.

For every upstream modification, record:

- Original package.
- Original behavior.
- Aether modification.
- Reason for modification.
- Test coverage.
- Upstream synchronization impact.

Avoid maintaining a large permanent divergence from upstream.

---

# 6. AETHER AGENT SUPERVISOR

Build an Aether-specific supervisor responsible for agent lifecycle.

Required capabilities:

- Initialize Aether configuration.
- Initialize agent identity.
- Start Telegraf runtime.
- Monitor runtime health.
- Monitor collector failures.
- Handle graceful shutdown.
- Restart failed components where safe.
- Expose local health status.
- Report agent version.
- Report operating system information.
- Report collection status.
- Report last successful telemetry transmission.

The supervisor must not create a second competing runtime for Telegraf.

Use Go context cancellation and well-defined lifecycle interfaces.

Avoid uncontrolled goroutines.

Implement bounded concurrency and deterministic shutdown.

---

# 7. AGENT IDENTITY AND ENROLLMENT

Implement an Aether-native identity subsystem.

Required capabilities:

- Unique agent ID.
- Device identity.
- Site association.
- Tenant association.
- Enrollment workflow.
- Certificate-based authentication.
- Mutual TLS support.
- Certificate rotation.
- Certificate expiration monitoring.
- Revocation handling.
- Secure local credential storage.

Enrollment must be configurable for disconnected environments.

Support an administrator-controlled offline enrollment process where appropriate.

Do not embed enrollment secrets in binaries.

Never log credentials or private keys.

Document the trust lifecycle.

---

# 8. NETWORK DISCOVERY ENGINE

This is a major differentiating feature.

Implement a discovery engine that can discover and inventory network infrastructure.

Required discovery methods:

- SNMP v2c.
- SNMP v3.
- ICMP discovery.
- Configurable IP ranges.
- LLDP neighbor information.
- CDP neighbor information.
- ARP table information.
- MAC address table information.
- Interface inventory.
- VLAN inventory.
- Router information.
- Switch information.
- Firewall inventory where accessible.
- Network device operating system and vendor information where discoverable.

Support configurable discovery scopes.

Implement:

- Discovery scheduling.
- Concurrency limits.
- Timeouts.
- Rate limits.
- Retry policies.
- Duplicate detection.
- Discovery provenance.
- Last-seen timestamps.

Discovery must be passive or explicitly authorized.

Never perform uncontrolled network scanning.

Do not assume that an IP address represents a unique device.

Use multiple identity signals where available.

---

# 9. NETWORK TOPOLOGY ENGINE

Develop an Aether-specific topology collection and correlation subsystem.

The goal is to generate reliable infrastructure relationships.

Required capabilities:

- LLDP neighbor correlation.
- CDP neighbor correlation.
- Interface-to-interface relationships.
- Switch-to-switch relationships.
- Switch-to-router relationships.
- Host-to-switch relationships where evidence exists.
- VLAN relationships.
- Physical and logical topology.
- Topology change detection.
- Stale relationship detection.
- Duplicate device reconciliation.
- Confidence scoring for inferred relationships.
- Topology provenance.

Every topology relationship must record:

- Source device.
- Source interface.
- Destination device.
- Destination interface, when known.
- Discovery source.
- Observation timestamp.
- Confidence.
- Last verified timestamp.

Never invent physical relationships from IP subnet membership alone.

Distinguish discovered relationships from inferred relationships.

The topology engine must export normalized data to the Aether Atlas platform.

---

# 10. INFRASTRUCTURE MONITORING

Use existing Telegraf collectors wherever possible.

Ensure support for:

## Linux
- CPU.
- Memory.
- Swap.
- Disk.
- Filesystems.
- Disk I/O.
- Network interfaces.
- Load average.
- Processes.
- System uptime.
- Kernel information.
- Service status where supported.

## Windows
- CPU.
- Memory.
- Disk.
- Filesystem.
- Network interfaces.
- Windows services.
- Windows performance counters.
- System uptime.
- Event log collection where configured.

## VMware
- ESXi.
- vCenter.
- Virtual machines.
- Datastores.
- Hosts.
- Resource utilization.
- Virtual infrastructure inventory.

## Containers
- Docker.
- Container health.
- Container resource utilization.
- Container lifecycle.
- Container inventory.

## Storage
- Capacity.
- Utilization.
- Disk health where supported.
- I/O performance.
- Storage availability.

Do not implement collectors that already exist and work upstream.

---

# 11. NETWORK PERFORMANCE MONITORING

Build an Aether-specific performance monitoring layer using reusable components and existing plugins.

Required probes:

- ICMP.
- TCP.
- HTTP.
- HTTPS.
- DNS.
- TLS certificate expiration.
- Configurable service endpoints.
- Network path diagnostics.
- Traceroute where supported.

Metrics:

- Round-trip time.
- Packet loss.
- Jitter where measurable.
- Connection establishment time.
- DNS resolution time.
- HTTP response time.
- HTTP status code.
- TLS expiration.
- Service availability.
- Probe success rate.

Support configurable probe intervals and destinations.

Do not confuse TCP connection latency with full application response time.

Record measurement method and timestamp.

---

# 12. NETFLOW AND NETWORK TRAFFIC

Leverage existing Telegraf plugins and add integrations only where necessary.

Support:

- NetFlow v5/v9.
- IPFIX.
- sFlow.
- Interface bandwidth.
- Inbound traffic.
- Outbound traffic.
- Traffic volume.
- Protocol distribution.
- Source/destination metadata where available.

Preserve high-cardinality controls.

Do not create unbounded metric labels from source IPs, destination IPs, or arbitrary metadata.

Use an appropriate flow/event ingestion model when raw flow records are required.

---

# 13. TELEMETRY NORMALIZATION

Implement an Aether telemetry contract.

Every exported telemetry record must have a consistent identity and provenance model.

Where applicable, include:

- tenant_id.
- site_id.
- agent_id.
- device_id.
- hostname.
- source.
- measurement.
- timestamp.
- collection_interval.
- schema_version.
- operating_system.
- device_vendor.
- device_model.
- interface_id.
- collection_status.

Separate:

1. Infrastructure metrics.
2. Device inventory.
3. Topology relationships.
4. Service health observations.
5. Network performance observations.
6. Agent health events.

Do not force topology relationships or high-volume flow records into inappropriate metric representations.

Create versioned schemas.

Document compatibility and migration behavior.

---

# 14. AETHER TELEMETRY TRANSPORT

Integrate with the existing Aether Atlas backend.

First inspect the actual backend architecture and determine:

- Existing telemetry ingestion endpoints.
- Authentication mechanism.
- Tenant identification.
- VictoriaMetrics ingestion.
- VictoriaLogs ingestion.
- PostgreSQL metadata APIs.
- ClickHouse analytics ingestion.
- Existing event schemas.
- Existing agent communication protocols.

Do not invent endpoint URLs.

Do not introduce a second telemetry protocol if a suitable one already exists.

Required transport capabilities:

- Authenticated communication.
- TLS.
- Compression.
- Persistent retry.
- Backpressure.
- Delivery acknowledgement.
- Duplicate-safe delivery where required.
- Bounded memory use.
- Offline operation.
- Reconnection.
- Configurable batching.

VictoriaMetrics should receive metrics.

VictoriaLogs should receive appropriate logs.

PostgreSQL should manage relational inventory and configuration metadata where appropriate.

ClickHouse should handle analytical workloads where appropriate.

Do not send every telemetry record to every database.

---

# 15. OFFLINE-FIRST OPERATION

The agent must be suitable for disconnected networks.

Requirements:

- Persistent local buffering.
- Restart recovery.
- Disk quota management.
- Queue prioritization.
- Retry with exponential backoff and jitter.
- Backpressure.
- Configurable retention.
- Telemetry replay after reconnection.
- Graceful degradation.
- No mandatory DNS or cloud dependency for local collection.
- No loss of queued telemetry during normal process restarts.

Reuse Telegraf's existing buffering mechanisms when suitable.

Implement additional persistence only where the Aether delivery guarantees require it.

Document the limitations of the delivery guarantee.

Never claim exactly-once delivery without implementing and proving it.

---

# 16. CENTRALIZED AGENT MANAGEMENT

Integrate the agent with Aether Atlas management services.

Required capabilities:

- Agent registration.
- Agent inventory.
- Agent heartbeat.
- Agent status.
- Agent version.
- Agent configuration.
- Collection profile.
- Site assignment.
- Device assignment.
- Remote configuration updates.
- Configuration validation.
- Configuration rollback.
- Upgrade orchestration.
- Collector health.
- Agent diagnostics.

Configuration changes must be versioned and auditable.

Validate configuration before applying it.

A failed configuration must not permanently disable a healthy running agent.

Support staged rollout and rollback.

---

# 17. SECURITY AND RELIABILITY

Implement:

- Signed binaries.
- Signed update verification.
- Secure configuration storage.
- Secret redaction.
- Least privilege.
- Secure local IPC.
- Authenticated management commands.
- Bounded resource usage.
- Configurable resource limits.
- Crash recovery.
- Structured logging.
- Health reporting.

Do not run all collectors with root privileges.

Use separate privileged helpers or narrowly scoped capabilities when required.

Do not expose unauthenticated remote administration endpoints.

---

# 18. OBSERVABILITY OF THE AGENT ITSELF

Aether must be able to monitor its own agents.

Expose:

- Agent CPU consumption.
- Agent memory consumption.
- Agent disk usage.
- Collector execution status.
- Collection errors.
- Collection duration.
- Queue depth.
- Queue disk usage.
- Export failures.
- Export latency.
- Last successful export.
- Discovery execution status.
- Discovery duration.
- Runtime uptime.
- Agent version.

Ensure self-monitoring does not recursively create excessive telemetry.

---

# 19. CONFIGURATION AND CLI

Design an Aether-native CLI while preserving useful upstream command capabilities.

Suggested commands:

aether-agent version
aether-agent run
aether-agent status
aether-agent validate
aether-agent enroll
aether-agent discover
aether-agent diagnostics
aether-agent config test
aether-agent collectors list

The actual command structure must follow the existing repository conventions.

Provide:

- Linux systemd service.
- Debian packaging.
- Windows service packaging.
- Example configuration.
- Configuration reference.
- Offline installation documentation.
- Upgrade documentation.

Do not remove useful Telegraf CLI functionality without a migration plan.

---

# 20. TESTING REQUIREMENTS

Every new subsystem requires tests.

Required testing:

## Unit tests
- Identity.
- Configuration.
- Discovery.
- Topology correlation.
- Telemetry normalization.
- Transport.
- Queue management.
- Agent lifecycle.

## Integration tests
- Telegraf runtime.
- SNMP discovery.
- LLDP parsing.
- Network probes.
- Backend communication.
- Configuration updates.
- Offline recovery.

## Reliability tests
- Backend unavailable.
- Network disconnect.
- Agent restart.
- Full disk.
- Invalid configuration.
- Expired certificate.
- Collector failure.
- Large telemetry volume.
- Reconnection after prolonged outage.

## Compatibility tests
- Existing Telegraf plugins.
- Existing configuration behavior.
- Upstream synchronization.

Use deterministic tests and mock network devices where appropriate.

Never run intrusive discovery against production networks as part of automated tests.

---

# 21. DEVELOPMENT WORKFLOW

Work in stages.

STAGE 1 — REPOSITORY AUDIT

Inspect the complete repository.

Produce:

docs/aether/FORK_AUDIT.md

Include:

- Existing architecture.
- Existing plugin capabilities.
- Existing buffering.
- Existing configuration system.
- Existing runtime.
- Reusable packages.
- Missing Aether functionality.
- Potential conflicts.
- Proposed extension points.

Do not begin a massive rewrite before this audit.

STAGE 2 — ARCHITECTURE DESIGN

Produce:

docs/aether/ARCHITECTURE.md

docs/aether/UPSTREAM_STRATEGY.md

docs/aether/TELEMETRY_CONTRACT.md

docs/aether/NETWORK_DISCOVERY.md

docs/aether/TOPOLOGY_ENGINE.md

docs/aether/AGENT_MANAGEMENT.md

STAGE 3 — IMPLEMENT FOUNDATION

Implement:

- Aether agent entry point.
- Agent supervisor.
- Telegraf runtime integration.
- Aether configuration.
- Agent health.
- Agent identity foundations.

Preserve upstream functionality.

STAGE 4 — TELEMETRY INTEGRATION

Implement:

- Backend transport.
- Telemetry mapping.
- Persistent delivery where necessary.
- Backend authentication.
- Offline operation.

STAGE 5 — NETWORK INTELLIGENCE

Implement:

- SNMP discovery.
- LLDP/CDP collection.
- Device inventory.
- Topology correlation.
- Network performance probes.

STAGE 6 — CENTRAL MANAGEMENT

Implement:

- Enrollment.
- Heartbeat.
- Configuration management.
- Agent inventory.
- Upgrade management.

STAGE 7 — PRODUCTION HARDENING

Implement:

- Reliability tests.
- Resource limits.
- Security review.
- Packaging.
- Documentation.
- Upgrade and rollback validation.

---

# 22. CODING STANDARDS

- Go idiomatic conventions.
- Clear package boundaries.
- Small interfaces.
- Context-aware operations.
- Structured logging.
- Explicit error handling.
- Bounded concurrency.
- Avoid unnecessary abstractions.
- Avoid global mutable state.
- No placeholder implementations presented as finished.
- No silent error swallowing.
- No unnecessary dependency duplication.
- Maintain upstream code quality.

Run relevant checks:

go test ./...

go vet ./...

Run repository-supported linting and integration tests.

Do not claim the complete repository passes if only selected packages were tested.

---

# 23. DEFINITION OF DONE

Aether Atlas NOC Agent is not complete merely because it compiles.

The initial production candidate must demonstrate:

1. Existing Telegraf collectors operate correctly.
2. Aether agent starts and stops reliably.
3. Agent identity is persistent.
4. Backend communication is authenticated.
5. Infrastructure metrics reach the correct backend.
6. Agent health is visible in Aether Atlas.
7. SNMP device discovery works.
8. LLDP topology relationships can be collected and correlated.
9. Network performance probes work.
10. Offline buffering and recovery work.
11. Configuration changes are validated and reversible.
12. Debian installation and systemd operation work.
13. Windows packaging has a tested implementation.
14. No unintended regression in supported Telegraf plugins.

Mark each feature as:

[ ] Not started
[s] In progress
[v] Implemented and tested
[x] Blocked

Never mark a feature [v] based solely on code being written.

---

# 24. FINAL INSTRUCTION

Start by auditing the upstream repository and the existing Aether Atlas NOC backend.

If the existing Aether NOC repository is available in the workspace, inspect it before designing the integration.

Identify existing implementations and reuse them.

Do not duplicate existing:

- Agent management.
- Authentication.
- Telemetry ingestion.
- Device inventory.
- Configuration management.
- Database schemas.
- Network discovery.
- Topology services.

The Aether NOC platform is the authority for inventory, relationships, policies, and monitoring state.

The Aether agent is responsible for reliable collection, local discovery, execution of approved collection policies, and secure telemetry delivery.

Your objective is to produce a maintainable, upstream-compatible, production-oriented NOC monitoring agent — not an unnecessarily rewritten version of Telegraf.

Begin with STAGE 1.

Do not stop at writing an architectural proposal. After presenting the audit, continue implementing the stages in order, subject to the repository's actual constraints and verified test results.

Report every changed file, every test executed, every test result, every unresolved issue, and every deviation from the upstream architecture.