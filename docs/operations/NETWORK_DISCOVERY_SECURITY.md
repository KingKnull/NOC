# Network discovery security and credential boundaries

Current implemented foundation: 2 December 2026, NET-ANIE-001.
[Discovery guide](../NETWORK_DISCOVERY.md), [SNMP provisioning and rotation](SNMP_CONFIGURATION.md),
[execution decision](../decisions/NETWORK_DISCOVERY_EXECUTION_FENCES.md),
[transport](../decisions/ANIE_SNMP_TRANSPORT.md) and
[credential grants](../decisions/ANIE_SNMP_CREDENTIAL_GRANTS.md).
This document describes current controls and explicit remaining limits, not a
production qualification or authorization to scan an operating network.

## Authority and attribution

Use the existing authenticated workspace API, current membership/site/audience
checks and RBAC. Engineers propose finite immutable scopes; a different current
lead/admin approves the exact plan for a finite validity. Changes require a new
plan and independent review. Use reasons, CSRF, exact versions and idempotency
keys as required by each existing endpoint. Revocation is terminal. Credential
possession and frontend visibility do not replace these backend controls.

SNMP credentials require an additional startup-provisioned exact workspace/site/
literal-target grant and matching revision. List only currently visible granted
reference metadata. Check credential, requester, approver, plan, source/profile,
installation/workspace and run/lease authority before datagrams and publication.
No authority transaction includes network polling. Fail closed if current
authority or its database is unavailable. Commit the access audit and run before
acquiring working credentials; persistence failure means no collection.

An already-sent datagram cannot be recalled. A bounded request can race a later
revocation after its check; final publication still requires current authority.
Startup profile changes require stopping/draining all old holders; this is not
instantaneous cross-process revocation. Preserve ambiguous persistence outcomes
and inspect retained state rather than assuming a request had no effect.

## Network, protocol and data bounds

- Literal IP endpoints and exact approved scopes only; no DNS expansion,
  intrusive vulnerability testing, exploitation or equipment configuration.
- The SNMP runtime exposes only Get/Walk over connected UDP, with strict
  GET/GETNEXT/GETBULK/OID checks. SET, traps, informs and routing sessions are
  not product operations. Prefer provisioned v3 authPriv; v2c is explicit.
- One wall deadline spans the whole collection, all agents/families/walks,
  authority checks and retries. Context cancellation interrupts reads. Request,
  retry, row, datagram and retained plan/run limits stay independently finite.
- Bind version, message/request IDs, user/engine/context/security and returned
  OIDs to the emitted operation. Only nonce-bound standard engine discovery
  reports precede authentication. Reject downgrade, write-shaped, malformed,
  oversized, non-progressing or incorrectly bound replies.
- Treat all device strings/identifiers and protocol evidence as untrusted.
  Preserve exact counter precision and unsupported/missing states. Never use
  arbitrary names, IP equality or MAC equality as authorization or sole hardware
  identity; ARP relationships do not prove physical cables.

The [SNMP guide](SNMP_CONFIGURATION.md#enforced-execution-bounds) gives actual
numeric bounds. Current caps and synchronous manual execution are not enterprise
capacity or durable scheduling evidence. One target per governed observer is
currently required for LLDP; endpoint-only multi-agent evidence remains separate.

## Secret custody, files and diagnostics

Provision outside source control using a protected environment or bounded private
Linux regular file. Require private ownership/permissions and reject linked,
unsafe, ambiguous, oversized or duplicate-key JSON. See the exact file rules and
restart-rotation procedure in [SNMP configuration](SNMP_CONFIGURATION.md).
Never place values into API payloads, configuration exports, database rows,
frontend state, audit, logs or error messages. Reference/revision labels are
public metadata and must not themselves contain secrets.

Runtime JSON excludes secret fields and username; debug formatting is redacted,
library logging is discarded and public errors are fixed categories. Clear owned
writable keys and working references after use, including cleanup on early
returns. Go immutable strings and runtime copies cannot be guaranteed erased.
A malicious host administrator, service account or kernel is outside these
filesystem/process controls. Back up credential provisioning only through the
deployment's independently protected secret recovery process.

## Open gates

The full ANIE engine remains IN_PROGRESS/PARTIAL/UNQUALIFIED. Durable jobs,
schedules/cancellation/restart/progress, rate/concurrency and large-range
qualification, persistent device/interface identities, broader protocol facts,
Telegraf mapping, canonical topology/history/events and active Svelte workflows
remain in the [full plan](../plans/NETWORK-INTELLIGENCE-ENGINE.md). Credential
rotation currently has an explicit restart/new-revision/fresh-approval contract;
a persistent rotation journal and rolling multi-replica revocation remain open.
Controlled component/SQL/loopback evidence never qualifies a real vendor device,
IdP, operating estate or production. Live scans/deployments/credential changes
require their separately approved targets and procedure.
