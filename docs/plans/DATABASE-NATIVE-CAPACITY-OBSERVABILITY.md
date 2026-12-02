# Native retained-capacity observation — 2 December2026

Continue DB-AUD-006/007 and the full database mandate after the qualified
[flow storage/error correction](../reports/DATABASE_FLOW_STORAGE.md).
No new store, schema, journal layout, admission cache, deletion or operating
service change. Preserve existing original encryption/publication, shared kernel
lock, complete quota scans, count/byte/reserve checks and exact-retry behavior.

1. Capture source-bound1/1000/10000-file complete metadata scan observations in
   private authenticated encrypted-file fixtures. This is a footprint/timing
   baseline, not native protocol, durability or enterprise capacity evidence.
2. Retain a fixed-size process-local observation after existing complete scans
   and confirmed publication. Never consult it for quota/admission decisions.
   Track conservative pending paths and invalidate the observation after failed
   scans/ambiguous publication. Preserve configured limits and last good time.
3. Export only cheap copied observations through the existing bearer-protected
   metrics path: configured/valid, configured limits, observed encrypted file
   bytes/count/pending paths and actual observation timestamp/age. No filesystem
   scan, new lock wait on the journal, SQL query, background scanner or timestamp
   refresh in this observation-rendering path. Existing other metrics retain
   their separately documented bounded probes.
4. Make semantics explicit: this handle's historical metadata observation, not
   shared-instance live truth, content verification, receipt count, freshness,
   filesystem availability, retention compliance or permission to admit/delete.
   Other handles can change storage without refreshing this process's sample.
   Invalid samples omit usage values; stale samples keep their real timestamp.
5. Verify real originals/typed namespace/retry/quota/reopen invariants; failed
   scan and actual child-only file-size write failure; race-safe snapshot copies,
   concurrent handles/readers, no journal-lock dependency on reads, protected
   metrics authentication/redaction/unknown/unconfigured semantics and unchanged
   actual native/SQL behavior. Keep failed evidence and source boundaries.
6. Run relevant race/SQL/native checks and full backend vet/tests/build. Update
   existing metrics/operations/task/evidence records. Continue reviewed native/
   flow lifecycle, direct-operation budgets, VM/VL and coordinated047 recovery/
   capacity. Do not label this observability increment full audit completion.

Current [result and evidence](../reports/DATABASE_NATIVE_CAPACITY.md):
implementation **IMPLEMENTED**, scoped verification **PASSED**, qualification
**UNQUALIFIED** beyond the declared component/native-SQL-HTTPS scopes. Baseline,
15 functional race cases, current scan/copy case, three actual native/SQL/HTTPS
cases and full backend vet/tests/build pass;3140 full-suite pass events/127
explicit skips. Metadata copies allocate no heap in the measured getter; cache
never controls quota or changes durable layout. All749 source inputs agree.
No operating/migration/retention operation. Blocker **NONE**; full lifecycle,
VM/VL, coordinated047 recovery/capacity and the complete mandate remain active.
