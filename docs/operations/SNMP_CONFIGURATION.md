# SNMP configuration and evidence

Current development implementation: 2 December 2026, NET-ANIE-001 Phase2.
[Transport decision](../decisions/ANIE_SNMP_TRANSPORT.md),
[executed results](../reports/ANIE_SNMP_TRANSPORT.md) and
[complete ANIE plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md).
The discovery foundation and full engine remain unfinished; this guide describes
the existing approved manual SNMP workflow and its current limits.

## Responsibilities and supported protocols

The backend uses one private pinned gosnmp1.47.0 runtime behind its bounded
read-only Get/Walk client. The product exposes GET/GETNEXT/GETBULK only; it does
not expose SET, traps, informs, routing sessions or device configuration writes.
TCP reconnect and unconnected UDP are not enabled. Targets must be literal
unicast IP addresses with explicit ports, including bracketed IPv6 where used.

SNMPv3 **authPriv** is preferred. The currently provisionable v3 profile is
SHA-1/HMAC-SHA1-96 with AES-128-CFB. SNMPv2c is available only through an explicitly
configured `v2c` profile. Additional algorithms, context names and device/OID
profiles are not enabled merely because the dependency supports them; they need
explicit product configuration and executed compatibility/security verification.

Telegraf remains responsible for numeric network telemetry and VictoriaMetrics
for its time series. This SNMP path acquires bounded LLDP/ARP/FDB evidence. It is
not a second metrics collector or complete system/interface/routing discovery.

## Credential provisioning

Provision secret material outside the repository in either:

- `NOC_SNMP_CREDENTIALS_FILE`, pointing to a deployment-owned private file; or
- `NOC_SNMP_CREDENTIALS`, containing the protected JSON envelope directly.

Configure only one of these variables. The service loads profiles at startup;
editing a file does not hot-reload credentials or rotate an active client.
The deployment owner must provide private directory/file permissions, normally
0700/0600, and keep the file readable only by the required service account.
Do not commit provisioned configuration or credentials to source control.

The existing loader accepts at most16 named profiles in a64KiB envelope.
Reference names match `[a-z0-9][a-z0-9-]{0,31}`. The current loader requires compact
single-line JSON without a trailing newline; this is an implementation limitation,
not a JSON format requirement. Bounded safe file loading, duplicate-key handling,
explicit workspace/site/target grants and governed rotation are continuing
foundation work. The current loader does not establish all filesystem trust
properties simply by successfully reading a file.

Illustrative schema only; these are deliberately non-operational example values:

```json
{"edge-read":{"kind":"v3-authPriv","user_name":"EXAMPLE_ONLY_USER","auth_passphrase":"EXAMPLE_ONLY_AUTH_PASSWORD","priv_passphrase":"EXAMPLE_ONLY_PRIV_PASSWORD"}}
```

The v3 username is nonempty and at most64 characters. Passphrases are8–64
characters; embedded NUL/CR/LF are rejected. A v2c entry uses only `kind` and
`community`, with the same8–64-character secret bound. Unknown entry fields or
unsupported credential kinds fail startup rather than silently changing protocol.

Profiles are currently installation-wide. Workspace/site/target-specific secret
grants, credential revision fencing and governed rotation remain incomplete.
The `/snmp/credentials` read returns names/kinds only, never secret values, but
it is not a workspace-scoped secret-provider implementation. Manual plan approval
and a successful poll do not close that remaining credential-isolation work.

The API accepts **credential references**, never community strings or passphrases.
Runtime config/credential JSON serialization excludes secret fields; library
logging is disabled and errors do not export library packet/credential dumps.
Client close clears owned writable key buffers and credential references. Go
immutable strings/runtime copies cannot be guaranteed overwritten; do not
describe this as complete memory erasure.

## Existing manual workflow

All paths below are beneath `/api/v1/workspaces/{ws}` and use existing current
workspace/site membership, RBAC and CSRF controls. Reads and mutations must use
the currently authorized workspace; UI visibility is not authorization.

1. Create or choose the existing connector/observer asset and independently
   approved topology profile. Read `/topology/profiles` for its current exact
   connector/profile hash binding. The current workflow requires this existing
   observer; it does not bootstrap new device identity automatically.
2. An engineer/admin proposes `POST /snmp/plans` with a reason, site,
   `Idempotency-Key`, `schema_version=1`, explicit selected `tables`, literal
   targets, credential reference, connector/profile hash and finite budgets.
   Supported families are `lldp`, `arp`, `fdb`.
3. A different current lead/admin approves that exact plan with
   `POST /snmp/plans/{id}/approve`, an independent reason and exact `If-Match`.
   Validity is1–1440 minutes. Changed scope requires a new plan; revocation is
   terminal for the existing plan.
4. A currently authorized engineer starts `POST /snmp/plans/{id}/runs` with a
   reason, exact version and `Idempotency-Key`. The existing implementation runs
   a bounded synchronous collection in the request. Reusing the same key/body
   returns retained state without another collection.
5. Inspect `/snmp/runs/{id}`, `/snmp/runs/{id}/endpoints`,
   `/snmp/endpoint-candidates`, `/snmp/endpoint-groups` and governed topology
   originals/history as appropriate. Inventory adoption remains an explicit
   reviewed operation; a discovered binding is not automatically an asset.

New LLDP proposals/runs require **one target per approved observer**. Multi-target
LLDP scopes without per-target observer bindings return400
`snmp_observer_binding_required` before creating a run or opening an agent.
Historical plans/results remain readable. Endpoint-only ARP/FDB plans retain
up to four targets and their separately namespaced evidence. The one-observer
guard does not constitute the final multi-device identity implementation.

## Enforced execution bounds

| Setting | Current workflow bound |
| --- | --- |
| `targets` |1–4 literal IP:port values; LLDP requires exactly1 |
| `tables` |1–3 unique values from `lldp`, `arp`, `fdb` |
| `timeout_ms` |100–5000 per network request, also bounded by remaining total time |
| `retries` |0–1 explicit transport retries; internal discovery/report sends separately capped |
| `budget_seconds` |1–60 for the complete collection across agents/families/walks/authority checks/retries |
| `max_rows` |1–100 retained contract-valid rows across the collection |
| `max_response_bytes` |512–65535 outer datagram budget plus strict inner BER/value bounds |
| Plans/runs |50 retained plans/workspace;100 retained runs/plan |

One active bounded SNMP run is admitted per workspace. Current requester,
approver, site, plan/config/profile/source and lease authority are checked before
each datagram, including v3 discovery and retries, and again before publication.
Failed/unavailable authority stops further acquisition. Cancellation interrupts
active reads; retries cannot extend approval, lease or the collection deadline.
Network I/O occurs outside the short PostgreSQL publication/authority transactions.

Already-sent packets cannot be recalled. Revocation racing a completed check
can leave that bounded in-flight request; its reply cannot authorize publication
after the final authority check fails. An ambiguous final persistence outcome
requires retained-state inspection, not a fabricated successful completion.

Recurring schedules, durable discovery worker claims/restart/progress/cancel APIs
and governed retention/reclamation remain unfinished. These retained-record caps
must not be bypassed by deleting evidence or describing the manual request path
as a continuously operating scheduler.

## Evidence interpretation and verification

The client binds responses to the emitted version/message/request and configured
community or v3 authPriv/user/engine/context. Only an outstanding nonce-bound
engine-discovery report may precede v3 authentication. Normal responses cannot
downgrade protocol/privacy or use request-ID zero as a wildcard. Time-window
resynchronization is authenticated and bounded. Non-progressing walks, wrong Get
OIDs, write-shaped responses and oversized datagrams fail rather than creating
observations. Counter64 values remain exact decimal integers; unsupported values
remain explicit exception states, not zero.

Transport success is not proof of device health, hardware identity, cable
presence, a complete network census or a definitive path. Missing/partial/stale
observations cannot establish removal. ARP/FDB endpoint evidence preserves source
ambiguity; raw bridge ports and IF-MIB interface identities still need the full
stable mapping work described by the ANIE plan. Telegraf-to-interface metric
binding and topology health/utilization integration remain open.

The [transport report](../reports/ANIE_SNMP_TRANSPORT.md) records exact executed
commands, adverse baselines, controlled loopback/scripted-agent results and
limitations. These are not vendor-device or production qualification. Follow
the [existing approved discovery guide](../NETWORK_DISCOVERY.md) for address
probe semantics and the [full plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md) for
remaining foundation, topology, routing, telemetry, active Svelte and acceptance.
