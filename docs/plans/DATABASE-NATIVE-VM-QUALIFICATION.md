# Authenticated native-client VM projection — 2 December 2026

Continue the open Phase4 native-client projection branch after the
[VM/VL response correction](../reports/DATABASE_TELEMETRY_RELIABILITY.md).
Use the existing real native-library TLS client, encrypted original, SQL receipt,
projection worker and optional actual VM branch. The sample is a deterministic
fixture, not a standalone daemon's measured host data or production qualification.

1. Create newly owned authenticated loopback PostgreSQL17/current047 and cached
   VM1.154.0 stores. Preserve authentication and prove unauthorized query denial.
2. Run the existing opt-in native-client case unchanged. Retain failure/source
   evidence for the missing BasicAuth on its separate instant-query request.
   Do not repeat earlier completed VM-response, VL or backend stages.
3. Correct only the verified fixture authentication/status handling and its
   misleading historical schema log label. Do not change application protocol,
   scope, projection fencing, exact originals, queues, retries or store security.
4. Run the newly authenticated optional branch against another owned lab. Require
   actual projection offset/indexed receipt, queried numeric value and preserved
   exact original; preserve the distinction between float64 projection and the
   original integer. Verify existing SQL/orphan/retry/revocation assertions too.
5. Bind source identities, describe test-only differences from the prior full
   suite, verify cleanup and update existing task/status/evidence. Keep actual
   standalone producer delivery, wider outages/backpressure/freshness, lifecycle,
   coordinated047 recovery and capacity open. No operating service or migration.

Current [result](../reports/DATABASE_NATIVE_VM.md): bounded fixture repair
`IMPLEMENTED`; one actual race case `PASSED` after preserving the expected
authenticated-query baseline failure. Basic authentication stays enabled;
unauthenticated query401/authenticated query200. Actual native-library TLS client,
exact original/SQL receipt and VM projection assertions pass, with no optional
NOT_RUN marker. Both owned labs stop/remove cleanly, child DB/role census0/0.
Only this opt-in fixture differs from prior751 inputs; all product inputs match.
Earlier successful stages were not repeated. Full mandate remains
`IN_PROGRESS`/`PARTIAL`/`UNQUALIFIED`; standalone-daemon measurement and the wider
reliability/lifecycle/recovery/capacity gates remain open.

Next controlled scope: execute the existing standalone CPU/native restart case
once against current047 and a newly owned authenticated VM. It collects actual
kernel aggregate/core counters, retains a503 backlog, kills only its own daemon
at an explicitly settled publication boundary, restarts/replays, loses a committed
reply and verifies exact originals/receipt identity plus actual VM percentages.
Reuse the preserved producer binary only after its hash and the **current actual
Go dependency graph** match the59 attested build inputs. No unchanged producer
build or earlier completed test stage is needed. Keep VM-process outage, arbitrary
crash positions, capacity and coordinated recovery qualification separate.

The first standalone run fails before its crash assertion because the old fixture
classifies the current authenticated bootstrap completion marker as unknown.
Preserve that failure. Match the current queue contract without allowing damaged
or unknown files: authenticate the marker with the production verifier while the
owned writer is stopped; additionally corrupt only an inspection copy and require
the real outbox opener to refuse it without mutating any retained bytes. Restore
that deliberate copy corruption, retaining original queue files byte-for-byte,
then run the remaining unchanged crash/replay/VM assertions. Product code stays
unchanged; no security relaxation, deletion of unknown files or producer rebuild.

Standalone result: one current race case passes with actual kernel33 aggregate/
core VM series, three retained originals plus three fresh receipts, ingress503,
settled-publication SIGKILL/restart, two lost-reply attempts, exact provenance and
both authenticated-marker/corrupt-copy refusal assertions. New owned lab removed,
DB/role census0/0; initial failed fixture run remains. Product inputs unchanged.

Continue the same source snapshot with the existing combined native log/certificate
renewal scenario against new owned PostgreSQL/VL/VM stores. Verify two log originals,
real masked/scoped VL search, two daemon crashes, lost log receipts and lost
renew/activate replies, generation2 reconciliation and unchanged queue/key/producer
provenance. The renewal metric is a deliberately seeded historical fixture; keep
it distinct from the standalone CPU measurements. No prior passed stage or
producer build needs repeating. Retain actual failures and scope all recovery
claims to the executed crash positions and lab stores.

Current [standalone/store result](../reports/DATABASE_NATIVE_STORES.md): CPU and
combined renewal each pass one actual race case with zero skips/failures on the
same751-input snapshot. Real CPU33 series/three original and three fresh receipts;
real file-log VL2 originals, lost receipt, two daemon crashes and generation2
renewal with two lost command replies and actual historical VM visibility.
Initial CPU fixture failure and all prior failed evidence remain. Both successful
labs clean with0/0 child DB/role census and no remaining process group. Product
code/migrations and actual59 producer dependencies unchanged; no producer rebuild
or previously completed successful stage repeated. Full mandate remains active/
PARTIAL/UNQUALIFIED; wider failure/freshness/backpressure, lifecycle/IO/deployment,
coordinated047 recovery and enterprise capacity remain open.
