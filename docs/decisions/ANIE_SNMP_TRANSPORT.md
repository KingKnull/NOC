# ANIE bounded gosnmp transport

ADR-060; 2 December 2026. Accepted for controlled NET-ANIE-001 Phase2
implementation. Supersedes ADR-041's custom runtime transport choice while
preserving its read-only product API, source evidence, bounds and ADR-059 fences.

The current client implements BER, USM, engine discovery, encryption and UDP.
Source review found a v3 request can accept a v2c response and that engine reports
and authenticated replies are not completely bound to the outstanding message,
configured user/engine/context and privacy level. These must be reproduced and
closed before expanding device/interface acquisition. This is development work,
not an installed vulnerability/estate qualification claim.

Select **github.com/gosnmp/gosnmp v1.47.0**, already pinned by the separate
Telegraf-based aether-agent module. The official pinned source and release review
are recorded with hashes. The repository is maintained and the release contains
v3 security corrections; do not use an older transitive version. The actual
LICENSE contains BSD-style two-condition terms and a three-condition Go-derived
section. Retain the complete notice in backend distribution materials. This is
an engineering dependency decision, not a general legal assurance.

Use one private GoSNMP instance per approved target behind the existing
`internal/snmp.Client` Get/Walk boundary. Only GET/GETNEXT/GETBULK are reachable;
do not expose a raw library client, arbitrary PDU selection, SET, traps, informs,
TCP reconnect, unconnected UDP, proxying or hostname resolution. Legacy codec
helpers may remain for independent fixtures and strict envelope checks, but the
old custom runtime USM/transport must not remain as a fallback polling engine.

The library is not the authorization or evidence boundary. Add a connected-UDP
adapter that preserves one approved target, caller/collection cancellation,
timeouts, finite retries, response size plus truncation detection and the
per-datagram authority callback. Disable library transport retries and retain
the existing explicit outer retry budget; cap internal discovery/report sends.
Suppress library logging and sanitize errors rather than exporting library
packet dumps, credential strings or panic diagnostics.

Validate emitted requests against the adapter's read-only requested operation
and allowlisted OIDs. Bind responses to the emitted version/message/request,
community or v3 authPriv level, user, engine and context. An unauthenticated
report is allowed only for the outstanding bounded v3 engine-discovery request,
with a valid5–32-byte engine identity and expected standard report shape. Normal
responses cannot downgrade security or use request-ID zero as a wildcard.
Authenticated time-window reports may trigger the library's bounded resync;
unknown-engine changes require fresh discovery rather than silent identity merge.
Reject write PDUs, out-of-order/non-progressing walks, wrong Get OIDs and oversized
datagrams before publishing observations. Preserve Counter64 as exact uint64
values in the existing string observation representation.

Keep SHA-1/AES-128 compatibility for existing explicitly provisioned authPriv
profiles in this increment. Further algorithm/context/profile options and
workspace/site/target credential policy must be explicit, validated and tested;
the library's wider feature set is not automatically product functionality.
Clearing Go string references and writable key buffers is best effort, not a
guarantee that immutable strings or runtime copies were overwritten.

No database/API schema, inventory authority, datastore, service or production
operation changes here. No real device scan is authorized by this ADR. Existing
plans/results remain readable; existing single-observer and endpoint-only runs
must pass their declared regressions. Ordinary source rollback needs no migration
but must not re-enable reproduced unsafe response acceptance in an installation.

Acceptance: retain pre-change failures for real loopback response downgrade,
message/user/engine/context/privacy mismatches and malformed discovery; test
strict Get/walk/Counter64 and datagram bounds, successful independent v2/v3
agents, retries/cancellation/current-authority, write refusal, no secret-bearing
errors, API inventory/topology compatibility, race checks, vet/build and actual
module/license pins. Qualification remains limited to executed scopes. Credential
isolation/rotation, durable jobs/schedules, device/interface identity and the
complete eight-phase ANIE implementation remain active.


Executed implementation and retained failures/results are in the
[transport report](../reports/ANIE_SNMP_TRANSPORT.md). Current operating limits
and unfinished credential-provider work are in the
[SNMP configuration guide](../operations/SNMP_CONFIGURATION.md). Full Phase2
and ANIE remain open; this decision does not authorize production activation.
