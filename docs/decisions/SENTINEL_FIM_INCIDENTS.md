# Explicit FIM comparison to incident — ADR-022

Accepted for implementation,15 November2026. Extend the existing incident creation,
transactional mutation cache/audit/change ledger and scoped native originals. Add
no store, queue, automatic notification, file acquisition or baseline change.

A current engineer/lead/admin explicitly opens an ordinary incident from a complete
nonempty stable-parent comparison against an independently reviewed FIM baseline.
Require exact selected snapshot version and basis UUID, operator summary, priority,
reason and an idempotency key. New creation rejects a changed comparison basis.
Before every creation/retry, validate current workspace/site/asset/native source,
approved same-policy capture and both protected original records. The retained
baseline reviewer and both configuration actors must remain eligible.

The incident stores a bounded server-generated `sentinel_fim_reference` containing
only agent/asset/site, snapshot/basis IDs and hashes, policy hash, original observation
times, reviewed baseline identity, changed-path count and operator review metadata.
No paths, before/after entries or file contents are copied into generic incident
snapshots. Exact source detail remains behind existing FIM authorization. This is
an investigation reference to retained originals, not evidence acquisition or an
attributed root cause. The incident follows existing ownership, response, routing
and closure workflows; this action does not create an alert or page anybody.

Reuse the existing incident JSON contract, as existing log incident provenance does,
without widening generic incident-create fields. Protected snapshot/original evidence
remains immutable; incident provenance is application-managed and does not gain a new
SQL immutability constraint. No migration or schema-version change is required.

Incident, provenance, audit, UI change and actor/path/body-scoped idempotency reference
commit in one existing Store transaction. Matching retries fetch the current incident
under current authorization, revalidate frozen original/basis and create no second
incident, even if a subsequent legitimate baseline review changes the current pointer.
Changed key payloads conflict; disabled/revoked/current-scope-invalid source retries
are denied. An additional actor/snapshot/basis-scoped cache prevents duplicates if
browser refresh loses the original key: identical bodies reconcile, changed bodies
conflict. A different current operator can deliberately open a separate investigation.

The existing FIM panel adds summary/priority/reason controls and an honest create/retry
state. Keep the exact key/body for an uncertain reply; navigation invalidates the
pending response. The result links to the existing incident console. Inspect source
reference in incident detail; never imply that an open incident proves a malicious
change, actor identity or recovery. Verify real native/mTLS/PostgreSQL integration,
transaction failure rollback, retries after baseline changes, permission/source/basis
negatives and browser ambiguity/stale replies. Automatic reviewed detection rules,
native security facts and forensic acquisition retain separate unfinished scopes.
