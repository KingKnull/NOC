# ADR-037 supporting decision — signed topology governance recovery

Accepted for user-authorized development, 17 November 2026. Extends ADR-036 and
the ADR-034 physical original-row contract. This decision permits local software
and disposable migration development; it does not authorize production changes
or recovery release. Implementation and executed verification are independent.

## Authenticated contract and compatibility

Checkpoint payload schema2 adds required `topology_connectors`: the complete
connector-ID-sorted workspace census, including explicit empty profile arrays.
Each row contains `connector_id`, `site`, `state` and `profiles`; profiles contain
their full immutable definition, metadata, governance state/version and history.
Source state/site are comparison bindings, not permission to recreate or replace
other connector content. New captures use schema2. Retain Source/Envelope schema1
and its existing signing domain: the payload schema is authenticated and older
strict readers refuse unsupported payloads. The schema2 member is omitted from
schema1 serialization so historical canonical bytes/signatures remain unchanged.
Schema2 rejects absent/null census and malformed/duplicate/unsorted entries.

Retain existing limits: 50 profiles per connector, 1,000 per workspace, at most
three legal history entries per profile. Count connectors, profiles and history
against the 20,000-record and 16 MiB complete-checkpoint bounds. Validate canonical
definition hashes and exact proposed1 → approved2 → revoked3 or proposed1 →
revoked2 history, actor/time/reason linkage, and independent requester/approver.
Do not invent an independent revoker requirement. Referenced historical actors
must exist in the complete signed membership census with identity hashes.
Current inactive or restricted authors remain valid historical provenance;
historical signatures do not restore their current permissions.

Schema1 remains readable for historical evidence and topology-free recovery.
It cannot prove current governance of a profile-bearing restored target: planning,
application and review must refuse that scope. Complete backups require their
matching database release; additive checkpoint planning is not schema downgrade.

## Transaction and original-row boundaries

Add migration032 without editing retained031. Extend the existing evidence
transaction/importer under its exclusive installation gate and workspace locks,
exact signed access-receipt/checkpoint binding and trusted recovery-owner check.
The SQL trigger/importer must independently validate the checkpoint-bound vector;
a runtime caller or forged session setting cannot select a bypass. Keep normal
profile proposal/approval/revocation guards and current source/credential fences.

Every restored connector must occur in the signed complete census. Missing
connectors/observers, wrong workspace/source/site/state, mismatched actor identity,
omitted retained profiles, newer target versions, differing equal versions,
changed immutable definitions and non-prefix histories fail before a commit.
A missing or older profile can import only a fully valid signed profile on an
existing bound connector/observer with matching retained identities. Revoked
history never returns to proposed/approved. Do not create connectors, assets,
users, credentials, telemetry, links or graph generations from authority metadata.

For a changed connector, merge only `topology_profiles` and the documented
relational version increment/JSON version/update clock. Preserve all other raw
columns and JSON, including unknown fields. Publish no graph generation or UI
cursor during quarantine. Schema2 evidence receipts record
`topology_connectors_updated`, `topology_profiles_imported` and
`topology_history_entries_imported` in the same receipt/audit transaction as the
retention import. Schema1 receipt representation remains unchanged. Exact retries
return the committed receipt; later fresh review verifies current facts.
Any later retention/receipt failure rolls the whole evidence phase back.

Extend the physical original-row comparator with an exact authenticated connector
overlay and original-baseline import counts; preserve unrelated connector content
and every raw topology table. Logical current-content original preservation stays
strict: it already requires an authenticated current-content reference. Review
never trusts a count or receipt as proof that originals survived. All sessions,
credentials, workspaces, jobs and paging stay fenced; `release_supported=false`.

## Ownership and acceptance

Root owns this decision/plan, integration, physical original-row comparator and
complete original/recovery acceptance. Backend agent owns evidence schema/validation,
capture/target/planning/current verification and Go reconciliation/review consumers.
Database agent owns032, ledger/schema/grant compatibility and actual SQL failure,
concurrency and migration labs. Frontend agent checks contract compatibility and
the final restricted PostgreSQL/HTTPS/React browser integration. No runtime
checkpoint/recovery UI consumer exists, so this commissioning increment adds no UI.

Verify legacy canonical signatures; required schema2 census and bounds; real
signed capture; valid newer proposal/approval/revocation imports; exact retries;
newer/equal-conflicting/immutable/history/identity/source/observer/omission failures;
runtime/GUC and normal-state denials; whole-transaction rollback after a merge;
concurrent retries; migration replay and least privilege. Verify exact original
connector overlay and untouched raw topology rows in actual PostgreSQL, then the
applicable frozen physical CLI recovery matrix and current application checks.
Keep failed attempts, source/artifact hashes, skips and cleanup outcomes. Fixtures
do not qualify native devices, independent custody, host/media/key loss, HA,
capacity, production RPO/RTO or deployment readiness.

Rollback removes consumers while retaining schema032, all originals, signatures,
receipts and quarantine. There is no destructive downgrade or release operation.
Rejected alternatives: rewriting031, replacing whole connector JSON, generic
normal-state governance replay, unsigned latest-state claims, and a separate
recovery service/store or UI release control.
