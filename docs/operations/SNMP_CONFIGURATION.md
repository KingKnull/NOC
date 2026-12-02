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

Configure only one variable. Profiles are immutable within a server process and
loaded at startup. Editing a file does not hot-reload or rotate an active client.
The generic executable `LoadSecretEnv` helper deliberately leaves SNMP files to
this dedicated provider; it must not copy their contents into the direct SNMP
environment variable. See the [startup correction](../reports/ANIE_SNMP_BOOTSTRAP.md).
Do not commit provisioned configuration or credentials to source control.

The envelope is at most64KiB, including whitespace, with at most16 named profiles.
Standard JSON indentation, CRLF and a trailing newline are accepted. Invalid
UTF-8, recursive duplicate keys (including escaped duplicates), extra documents,
unknown/case-aliased fields and wrong types fail startup with a fixed safe error.
Reference and revision names match `[a-z0-9][a-z0-9-]{0,31}`. Revisions are public
identifiers; never put a password or other secret into a reference/revision.

Illustrative schema only; replace the example identity and values through your
approved deployment procedure. The documentation address is not a live target:

```json
{
  "edge-read": {
    "kind": "v3-authPriv",
    "user_name": "EXAMPLE_ONLY_USER",
    "auth_passphrase": "EXAMPLE_ONLY_AUTH_PASSWORD",
    "priv_passphrase": "EXAMPLE_ONLY_PRIV_PASSWORD",
    "revision": "r20261202-01",
    "grants": [
      {
        "workspace_id": "00000000-0000-4000-8000-000000000000",
        "site": "Example approved site",
        "targets": ["192.0.2.10:161"]
      }
    ]
  }
}
```

The v3 username is nonempty and at most64 bytes. Passphrases are8–64 bytes;
embedded NUL/CR/LF are rejected inside values. A v2c profile replaces the three
v3 fields with `community`, preserving the same8–64-byte secret bound. The
supported algorithm profile remains SHA-1/AES-128 authPriv.

Each profile has1–16 grants, each binding an exact workspace UUID, site and1–64
canonical literal IP:port targets. Bracket IPv6 endpoints, for example
`[2001:db8::10]:161`. No wildcard, CIDR, hostname, implicit port, multicast,
unspecified/mapped address or limited broadcast grant is accepted. Duplicate
workspace/site grants and targets fail startup. Grant limits supplement plan
approval; possession of a grant does not authorize arbitrary collection.

Legacy entries lacking both `revision` and `grants` load **disabled**. They cannot
be listed or used until the deployment owner explicitly provisions grants and a
revision. Partial grant metadata fails startup. The current-authority
`GET /snmp/credentials` returns only names/kinds/revisions with a grant for a
currently readable site in the requested workspace. It never returns secret
values, private usernames, other workspace/site references or target grants.

### Private file requirements

Linux file provisioning requires an absolute, clean path. Every component is
opened through a pinned directory descriptor without following symlinks. Keep
the immediate parent private (normally0700), and the single-link regular file
private (normally0600 or0400), owned by the service account or root and actually
readable by the service. Root/service-owned ancestors must not be group/world
writable, except root-owned sticky ancestors such as `/tmp`; the immediate
parent must still be private. Executable/special file bits, hardlinks, symlinks,
FIFOs/devices and public/group permissions are refused. Ordinary projected
secret-volume symlinks are therefore not directly supported; provision an owned
private regular file through the deployment's approved mechanism.

The loader checks size before allocation, reads at most64KiB+1, then rechecks
identity, permissions, ownership, links, size and modification/change timestamps
on the same descriptor. It does not expose paths, parser diagnostics or file
contents in errors. These checks do not defend against a malicious trusted
service owner, root or kernel. Unsupported platforms refuse file provisioning;
protected environment provisioning remains available. Do not relax permissions
to make a failed private-file check pass.

### Revision pins, access audit and rotation

New proposals require `config.credential_revision` equal to the currently
provisioned public revision. That field joins the immutable configuration hash.
Existing records without the pin remain readable/revocable with their original
hash, but cannot be newly approved or executed. Profile kind/revision and every
target's exact workspace/site grant are checked at proposal, approval, start,
before every datagram and again before publication.

A new run commits `snmp.credential.accessed` with actor/workspace, plan/run,
reference/revision/kind and target provenance before acquiring its working secret
and sending packets. Audit/persistence failure prevents collection. Replaying a
retained run with the same idempotency key performs no additional acquisition,
access audit or polling. Neither audit nor plan contains secret values.

Rotation is an operator-owned restart procedure, not a hot-reload API:

1. Prepare the replacement private provisioning with new material and a **new,
   never-reused revision**, or a new reference. Preserve the separately managed
   secret backup/recovery procedure; never export material through the API.
2. Through the approved deployment procedure, stop/drain every process holding
   the old profiles and start the replacement provisioning. Old processes keep
   old startup grants until stopped; rolling multi-replica revocation is not
   qualified. No active operating process was restarted during development.
3. Existing plans pinned to the prior revision fail new approval/execution.
   Propose a new exact plan with the new revision and obtain independent
   approval. Preserve/revoke old plans and inspect retained ambiguous runs.
4. Confirm the new access audit and controlled permitted collection. A rollback
   must not reactivate revoked grants or downgrade to a binary without these
   controls; perform the normal security/recovery review first.

Removing a grant/reference disables subsequent starts after the replacement
process loads it. The application cannot detect an administrator changing secret
material while reusing its revision, or prevent host-level rollback. Revision
uniqueness is an explicit deployment contract. A persistent rotation journal,
online reload and rolling-replica revocation remain future durable-execution work.
No unkeyed secret digest is published as a purported safe fingerprint.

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
2. An engineer/lead/admin proposes `POST /snmp/plans` with a reason, site,
   `Idempotency-Key`, `schema_version=1`, explicit selected `tables`, literal
   targets, credential reference/revision, connector/profile hash and finite budgets.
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
