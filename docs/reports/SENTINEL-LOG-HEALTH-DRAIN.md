# Sentinel per-input health and finite durable drain

15–16 November2026. SEN-HEALTH-033 observations and declared finite lab:
Implementation **IMPLEMENTED**; Verification **PASSED** for the scopes below;
Qualification **PILOT_VALIDATED** only for the controlled native/mTLS/non-owner
PostgreSQL/current-schema/VictoriaLogs combination; Blocker **NONE** for safe
development. Full Sentinel/Linux/platform and continuous/fleet drain remain
**IN_PROGRESS / PARTIAL / UNQUALIFIED**.

The old daemon collapsed queue admission and input errors into `input_unavailable`
and could call configured inputs available before a completed poll. Collector
observations now distinguish pending, completed available and attention, with UTC
poll clocks and bounded canonical issue sets. Known simultaneous failures survive;
an unknown joined failure remains `collection_unconfirmed`. Error strings, paths
and log contents are not copied to health. Durable originals, checkpoints,
accounting, current authority and acknowledgement rules retain their contracts.

Optional authenticated heartbeat negotiation carries format1 after a validated
advertisement. Initial contact and recontact after a network failure use the
legacy body. Strict old clients receive unchanged responses without the optional
query. A downgraded strict receiver can reject one detailed heartbeat; its outcome
stays unconfirmed and the next contact returns to legacy. No native identity/queue
migration, PostgreSQL migration, dependency, remote command or production
operation is introduced. Receiver-first rollout is preferred.

The receiver bounds negotiated bodies to32KiB (legacy16KiB), validates exact
approved input keys, legacy summary relation, canonical issues and clocks, and
refuses stale reports or same-clock pending erasure in the existing transaction.
Newer runtime reports may return to pending after restart. The console shows poll
clocks and individual reasons, and discloses absent legacy detail. Receipt arrival,
poll completion and historical source-gap lower bounds stay distinct.

See [ADR-033](../ARCHITECTURE_DECISIONS.md#adr-033--negotiated-per-input-log-observations),
[plan](../plans/SENTINEL-LOG-HEALTH-DRAIN.md), [runbook](../sentinel/README.md#per-input-log-observations),
[aggregate](../../artifacts/verification/sentinel-health-20261115/summary.json) and
[final installed report](../../artifacts/verification/sentinel-health-installed-004.json).

## Executed evidence

Final frozen installed004 ran one required race-enabled test with zero skips or
failures. It used two actual native children, a dedicated mTLS API handler, a
private PostgreSQL17 cluster with a current-schema non-owner runtime role, and an
actual VictoriaLogs executable. The API was embedded in the test process; a
separate API process restart is not certified here.

All384 unique labelled non-UTF8 records in three finite128-record files were
selected; a128-event queue and100ms polling created admission pressure during a
controlled delivery outage. Temporarily removing only a test-owned source name
retained its bytes/inode. A committed receipt reply was deliberately ambiguous;
128 queued originals survived SIGKILL and reopen. After source-name restoration
and restart, each input delivered128 receipts, all original bytes/input provenance
matched, retained event identities matched receipts, and all384 records were
visible in actual VictoriaLogs with foreign workspace/site denials. Historical
source-gap uncertainty remained after all three inputs reported completed polls.

Seven real non-owner SQL receiver negatives passed without changing the agent
record/contact/authority: missing/foreign input, unknown diagnostic, stale report,
same-clock pending erasure, wrong producer and wrong applied scope. The first five
returned400; the last two returned401. These are independent of frontend visibility.

Eight receipts already existed before restart. All384 records were acknowledged;
376 new receipts committed over12.470794666 seconds (30.1504443 new receipts/s),
while the restart captured256 remaining source records and the queue reached zero.
This finite measurement includes restart and replay. It is not a continuous-source
service rate or a production capacity threshold. Terminal per-input counts do not
prove sustained scheduling fairness.

The two sampled native processes peaked at18,920/18,984KiB RSS. CPU deltas were
1.08s over110.800922s and0.55s over30.333351s at100 kernel ticks/s. Sampling includes
outage and idle periods, excludes descendants and may miss peaks. Raw472 samples
remain in the installed report; these values do not qualify long/fleet resources.

Component verification:686 native/logcollector/CLI race pass events, two named
skips (actual-host software comparison and native storage-pressure prerequisites)
and13 explicit Installed/Kernel exclusions;139 broader Sentinel API race pass
events with zero skips, followed by10 updated health API pass events. Final frozen
health API regressions repeat that exact10-event scope. Scoped Go vet, Python
runner syntax,221 frontend tests/zero skips, frontend types/build and two rendered
legacy/detailed mobile/accessibility browser fixtures pass. Optional browser video
was disabled because ffmpeg was absent; screenshots and failure traces remain.
[Detailed mobile](../../artifacts/verification/sentinel-health-20261115/browser-inputs-detailed.png)
and [legacy mobile](../../artifacts/verification/sentinel-health-20261115/browser-inputs-legacy.png)
show the actual rendered observation component.

Owned generated health/heartbeat schemas and operation match their current
OpenAPI generator. The broader API contract suite retains22 passes and one
unrelated missing `/api/v1/workspaces/{ws}/dashboard-widgets` route error. This
known dashboard contract gap is not relabelled or repaired inside Sentinel work.

## Source, failures and cleanup

HEAD2e8ef8c plus517 frozen inputs are retained with exact hashes and a source
archive in the final installed report. Every backend input still matches the
frozen source. Only the decision/plan documentation changed after that snapshot;
they receive no inherited executed qualification. Go1.26.10, PostgreSQL17/current
schema030, Node24.16.0, Chrome157 and actual VictoriaLogs binary identities are
retained or linked by the aggregate. Frontend source/test/build identities are
captured separately. No source/queue/key from the operating endpoint was changed.

Earlier failures are preserved: installed001 used an incorrect int/int64 receipt
counter; native002 used an unclean scratch path containing `backend/..`, violating
existing canonical path checks; vet001 saw the compile error; installed002 passed
original/drain checks but tried one oversized index-worker batch and observed
missing index visibility; browser001 lacked the optional ffmpeg recorder. The
corrected runner submits every record through the existing bounded worker batches.
Installed003 passed its complete earlier scope before the final same-clock/SQL
negative extension; installed004 is the final scope. No security, fsync or evidence
requirement was relaxed to obtain a pass.

Native/VictoriaLogs children were reaped, owned test databases/roles were removed,
and the four private PostgreSQL clusters were stopped. The final cluster has no
postmaster PID; its password file was removed after stop. Private stopped cluster
roots, build/source archives and logs remain. Test-owned runtime originals and
credentials were cleaned by the test lifecycle after verification; there is no
production cleanup or destructive data operation.

Next executable action: measure the complete continuous selected log workload,
ACK/capture/backlog and per-input progress using a full10000-event durable queue in
a disposable actual-store lab. Preserve the operating revision5 endpoint; this
finite fixture does not drain or update it. Commissioned estate/account/publisher,
long/fleet fairness/resources, broad collector families, Windows/macOS and
coordinated actual native original/key/SQL/VM/VL recovery gates remain open.
