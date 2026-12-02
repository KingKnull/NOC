# VictoriaMetrics write-response ambiguity — 2 December 2026

Continue Phase 4 of the database mandate. Preserve the existing store, tenant
labels, admission accounting, source/lease/authority fences and retry ownership.
Do not change operating services, credentials, queues or checkpoints.

Source inspection found that `VictoriaMetrics.Write` discards the error from
its bounded response drain. A 2xx header followed by a short declared body or
body-read timeout can therefore return success. Telegraf ingress subsequently
commits source freshness; native projection can advance its offset. VictoriaLogs
already checks its corresponding drain error. This finding concerns ambiguous
transport completion, not proof that VictoriaMetrics lost an acknowledged write.

1. Preserve a failing HTTP reproduction and source identities before correction.
   Exercise the actual adapter and Telegraf ingress; distinguish simulated HTTP
   faults from actual VictoriaMetrics persistence.
2. Check response-read errors and enforce the existing 4096-byte response budget
   with one overflow byte. Keep safe errors, existing 2xx compatibility, the
   ten-second client deadline and caller cancellation. Add no adapter retry.
3. Verify short responses, cancellation, deadline expiry, oversized bodies,
   exact-boundary success, non-2xx and redirect/credential safety. Prove failed
   ingress leaves operational evidence unchanged, retains admission cost and
   permits an explicitly retried unchanged batch after recovery.
4. Use only newly owned disposable PostgreSQL/VictoriaMetrics stores for actual
   persistence and failure/recovery evidence, identifying cached binary versions.
   A completed HTTP response is still distinct from queryability/durable recovery.
5. Run focused race and appropriate backend regressions; record actual commands,
   failures/skips, cleanup and unchanged source identities. Update existing task,
   operations and evidence records. Keep VM/VL outage/backpressure/freshness,
   lifecycle, coordinated schema047 recovery and capacity gates open.

No migration, new dependency, retention operation or architecture change is
required. The complete six-phase mandate remains in progress and unqualified.

Current [result and evidence](../reports/DATABASE_TELEMETRY_RELIABILITY.md):
correction `IMPLEMENTED`, declared verification `PASSED`, broader mandate
`PARTIAL`/`UNQUALIFIED`.131 focused race passes/four explicit opt-in skips,
one actual SQL/VM case and one actual VL case pass; full backend vet/tests/build
exit0,3151 test/subtest passes/128 explicit skips. Baseline, fixture error and
post-test wrapper-parser failure remain. Independent reconstruction verifies the
already passed actual VM case; it was not rerun. All owned stores stopped/removed.
No operating service or migration change. Continue the remaining Phase4 and
lifecycle/recovery/capacity work; this does not complete the six-phase mandate.
