# Socket accounting and topology navigation integration

17 November 2026; NET-TOPOLOGY-004, AETHER-PRINCIPAL-001 coordinating the
user-authorized backend, database/delivery and frontend agents.
[ADR-039](../decisions/TOPOLOGY_KERNEL_ACCOUNTING.md) and
[plan](../plans/TOPOLOGY-KERNEL-ACCOUNTING.md) define compatibility and acceptance.

Implementation: IMPLEMENTED for the bounded kernel/delivery/navigation slice.
Verification: PASSED for the declared actual kernel/API/database, durable delivery,
current combined project and frontend scopes below.
Qualification: UNQUALIFIED for estates, fleet, production and independent acceptance.
Local blocker: NONE. No full roadmap requirement or release gate is closed.

## Implemented behavior

Finite native capture reads actual unsigned32 `PACKET_STATISTICS` once before
closing its owned socket. It retains state, counter width, window and actual
socket buffer independently of application counters. Received includes dropped;
both counters can wrap. Queued packets need not be processed within the capture
window. Unknown/unsupported states omit measurements, and unavailable/read/
cancellation/close/interface failures remain errors and invalid deliverables.

Private durable status streams validated retained originals into measured and
unknown record counts and uint64 observed sample sums. Pending and acknowledged
originals count; failed unretained captures do not. CLI failures expose bounded
statistics without frames, paths, credentials or arbitrary errors and cannot
enqueue or advertise API success. Legacy original bytes, wire schema1, receipts,
normalized API, PostgreSQL schema032 and authority/quotas remain intact. Older
strict readers need a compatible current tool to read new originals on rollback.

Frontend adds fresh reauthorized Previous paging, bounded SVG zoom/fit/reset,
roving edge keyboard focus and list focus while retaining readable evidence.
Retired or expired generations must not be restored by delayed authority reads.
[Frontend report](TOPOLOGY-NAVIGATION.md) retains exact verification and identities.

## Executed evidence

| Scope | Actual result |
| --- | --- |
| Root frozen component integration |187 race pass events/four named default native prerequisite skips. Those four run in the owned native phase below. |
| Real AF_PACKET in independent user/network namespace |Five native tests/zero skips pass. Synthetic512 frames record received_mod32=512, dropped_mod32=509 and SO_RCVBUF2304. Reset, retained queued bytes, cached one-read accounting, fresh socket, bounded saturation and canceled-capture finalization are exercised. |
| Actual API and restricted PostgreSQL17.12/schema032 |Two race tests/zero skips pass. Explicit synthetic measured, legacy-unknown and unsupported originals survive durable restart/exact retries; lost/malformed replies, credential rotation and current profile revocation are enforced. Normalized batch/graph semantics remain unchanged. These metadata fixtures do not assert actual device capture. |
| Independent root evidence |608 current/source-archive identities and14 artifact hashes match; named execution, command exits, source freeze and cleanup pass with no deltas. |
| Capture scoped checks |132 component race events/four native prerequisite skips, vet and four compilation targets pass. [Capture report](TOPOLOGY-KERNEL-CAPTURE.md). Actual namespace checks above separately execute the skipped tests. |
| Durable delivery and CLI |165 race repetitions/zero skips, vet/build/help,578 source identities/eight artifact hashes independently pass. [Delivery report](TOPOLOGY-KERNEL-DELIVERY.md). |
| Current project command |`make verify` exits0 with258 frontend units/zero skips, typecheck/build, full Go vet/default tests, Python445 checks/134 explicit prerequisites and all binaries. Declared inputs had zero source deltas during the run. Existing bundle-size warning remains visible. |
| Frontend frozen fixtures |Final attempt004 passes21 scoped units, type/build and27 browser cases/zero failures/skips/flaky results. Independent855 source/44 build/24 artifact identities match, with no source deltas at verification. Previous paging including current-authority/expiry races is fixture-tested. [Navigation report](TOPOLOGY-NAVIGATION.md). |
| Actual current PostgreSQL/HTTPS/React controls |Installed001 normal/race each pass one actual PG17.12/schema032/HTTPS test, eight browser phases/22 actual API reads, no failed API/page/blocked/axe events. Zoom/fit/reset, canvas shortcuts, roving/list focus and mobile fit pass. Independent1464 source/44 build/33 artifacts match and owned cleanup passes. Actual fixture has three edges; Previous paging is not certified by that small installed dataset. |

Finished root native/API/database command (exec5977, exit0; do not poll or rerun
without a new justified change/failure):

```bash
python3 scripts/run-neighbor-capture-lab.py --run --go /home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go --evidence artifacts/verification/topology-kernel-integration-20261117/installed001
python3 artifacts/verification/topology-kernel-integration-20261117/verify-kernel-evidence.py
```

[Frozen commands/source/cleanup](../../artifacts/verification/topology-kernel-integration-20261117/installed001/lab.json),
[independent result](../../artifacts/verification/topology-kernel-integration-20261117/installed001-independent.json)
and source archive retain exact scope. The runner now enumerates native tests and
requires every registered top-level case to pass without skips; two Python
acceptance tests cover omitted, duplicate, nested-only, skipped and failed results.
Private lab credentials and spools are not published. Owned packet namespaces and
PostgreSQL were closed; no production operation or device write occurred.

Root memory001 passes its earlier current API fixture scope; final frozen
installed001 supersedes it and includes the later close/interface failure fences.
Previous native/recovery evidence remains historical; no completed physical lab
was rerun for this schema-neutral increment.

Frontend attempts001/003 retain failed selectors/delayed-response assertions and
owned cleanup. Attempt003 passed26/27 but its new recheck-status selector also
matched the graph zoom output's implicit status role. The final named selector
and stronger delayed-response assertions pass all27 without weakening product
ARIA, authorization or error behavior. The expiry-republication defect found
during implementation is fixed by retiring retained graph scope and rejecting
delayed expired authority responses.

Subsequent NET-TOPOLOGY-005 history development is outside these frozen inputs.
The identities above establish their executed source scope; later changes require
their own verification and do not rewrite this evidence into whole-platform proof.

Root combined command (finished exec54456, exit0):

```bash
make verify
```

[Exact toolchain environment, inputs and result](../../artifacts/verification/topology-kernel-integration-20261117/make-verify001.json)
and [output](../../artifacts/verification/topology-kernel-integration-20261117/make-verify001.log)
retain the default Go scope. Optional live Go prerequisites are not enumerated by
its ordinary output; no installed qualification is inferred. Later documentation/
catalogue/tracker-reporting updates and final browser-only selector changes have
their own verification and do not require repeating unchanged application checks.

Read-only catalogue generation `python3 scripts/generate-feature-register.py --check`
still exits1: `artifacts/verification/telemetry-capacity-021.json` is absent. The
existing seven-artifact blocker remains unchanged; validators are not weakened.

## Limits and next work

Measured synthetic socket drops do not establish total network loss, kernel
capacity, vendor/device support, fleet health or production qualification.
UInt32 samples may wrap and include unrelated traffic; sums cannot become a
lossless capture SLA. Local spool backup/retention/holds and host-loss qualification
remain open. Independent operator, screen-reader, penetration/security, HA,
capacity, RPO/RTO and complete roadmap acceptance remain unqualified.

MASTER-EVIDENCE-001 still blocks full catalogue generation on seven unavailable
historical originals; no replacement evidence is fabricated. NET-004/NET-008
remain partial. Next local dependency: approved read-only SNMP/MIB acquisition
using existing identity, target/credential and source-profile governance, followed
by actual permitted estate qualification and remaining topology dependencies.
