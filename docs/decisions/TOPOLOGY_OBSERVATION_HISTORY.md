# Retained topology observation history

ADR-040; 17 November 2026. Accepted for development in the authorized roadmap.
NET-TOPOLOGY-005 implements a bounded NET-007/NET-008 source-observation slice.
NET-007's full topology/physical-history acceptance remains open.

Existing schema031/032 retains immutable graph generations, publication revisions
and exact selected link-version IDs. Generations do not retain past inventory
names, identity resolution, reconciled relations or physical edge-validity
intervals. Reusing the live signed cursor would also reject past revisions and
expired snapshots. Introduce separate read-only observation-history APIs using
these existing records; never claim reconstruction of an old rendered graph.

Current workspace/session/RBAC/site authorization applies to every read. Reuse
historical profile/batch visibility, which preserves permitted retained evidence
after source/profile/credential revocation without granting live acquisition or
ingestion. Gate every listed or directly selected generation on its publication
origin through same-workspace `ui_changes(kind=topology, cursor=revision)`. Its
triggering batch/profile and recorded site must be currently history-visible.
A cohort containing an unchanged permitted row does not authorize timestamps or
IDs of a hidden site's publication. Filter origins before pagination and never
expose global totals, rejected-origin counts or scanned foreign continuations.

Use dedicated signed history cursors bound to actor/workspace/query, current
history-authority hash, immutable selected pair and fixed authorized upper revision.
Expire ten minutes after the new read, independently of stored historical time.
Recheck current principal and history authority on every page. New ingestion
does not change an immutable pair; current visibility/governance changes retire
its cursor. UUID snapshot IDs are distinct from live signed generation tokens.

Compare exact retained observations by `(profile_id, source_row_id)`, after
validating each bounded unique cohort and applying one current visibility context
to both. Distinguish `added`, `no_longer_selected`, `observation_changed` and
`evidence_refreshed`; include exact batch/ordinal/link/profile/time provenance.
Unchanged counts, if returned, cover only authorized compared rows. Compare typed
immutable fields; any current usability metadata is explicitly current. An
absent selected key, TTL zero, expiry, incomplete batch or new provenance cannot
prove a removed physical link, device failure or absent neighbor. Existing latest
cohorts do not prune source rows on passive silence. Revision establishes retained
publication order; `as_of` is a recorded transaction stamp, not exact commit or
network chronology, and can tie or regress during concurrent lock acquisition.

Reuse forced RLS, workspace transactions/current principal locks, generation
indexes and resource limits: at most1000 profile bindings/links per cohort,
bounded byte intake and at most10000 retained generations. Origin-gated keyset
queries return only authorized continuations. Arbitrary `ui_changes.resource_id`
text must not be cast to UUID; compare safe strings or typed trusted IDs. Corrupt,
duplicate or missing retained references fail explicitly. Read operations must
not publish generations, mutate originals/audit history or consume admission quota.

Frontend lazily reads history from a separate expandable observation view. Real
snapshot choices, server comparison, bounded paging and exact original inspection
use current API authorization, response/expiry/scope fences and existing React
design. Live graph and historical observations retain separate meaning.

No schema, store, broker, identity, dependency, deletion/retention migration,
credential/device operation or response automation is introduced. Existing exact
recovery covers the unchanged tables. Rollback preserves records and withdraws
the additive API/UI version; previous live topology behavior remains compatible.
No completed physical-recovery lab needs repetition without a schema change.

This existing-module gap follows the completed kernel slice while approved remote
SNMP/MIB transport/target/credential work remains in the executable queue. It uses
available retained data without external device credentials. It does not close
the incomplete native/physical prerequisites or defer them as completed.

Acceptance requires actual memory/restricted PostgreSQL parity and origin/site/
workspace/session negatives, disabled/revoked historical evidence, tamper/invalid
cursor and cohort denials, stable key material-versus-provenance changes, timestamp
ties, bounded keysets/query plans, unchanged raw rows/quotas and actual browser
data/error/keyboard/mobile flows. Synthetic fixtures and local passes do not
qualify full historical physical topology, estate or production operation.
