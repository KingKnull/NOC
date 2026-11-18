# Retained kernel accounting and failed-capture diagnostics

17 November 2026. Owner: explicitly delegated delivery/database engineer under
[ADR-039](../decisions/TOPOLOGY_KERNEL_ACCOUNTING.md) and
[NET-TOPOLOGY-004](../plans/TOPOLOGY-KERNEL-ACCOUNTING.md). Scope:
`backend/internal/neighbordelivery` and `backend/cmd/noc-neighbor-capture`, their
meaningful regressions and isolated delivery evidence. Capture/socket, existing
API/PostgreSQL and frontend qualification have separate owners.

Implementation: IMPLEMENTED for the bounded local summary and CLI increment.
Verification: PASSED for the frozen component scope below. Qualification:
UNQUALIFIED for native devices, actual socket accounting, installed platform,
fleet and production. Blocker: NONE for this implementation. No migration,
database, HTTP contract, receipt format, dependency or production change.

## Real retained status

`noc-neighbor-capture status` derives additive `kernel_accounting` from every
fully validated original in the protected spool, including pending and
acknowledged records. Existing status field names and semantics remain intact.
The summary contains:

| Field | Scope and meaning |
| --- | --- |
| `scope` | `retained_local_captures`; excludes failed unretained attempts and other spools/hosts |
| `counter_semantics` | `observed_uint32_modulo_socket_samples_may_wrap` |
| `measured_records` | Valid retained originals with explicit measured accounting |
| `unsupported_records` | Retained explicit unsupported facility; no counter values inferred |
| `legacy_unknown_records` | Retained originals with absent/nil legacy accounting; no zero-loss inference |
| `unavailable_records` | Explicit category; current validation rejects unavailable failed captures as originals, so valid spools report zero |
| `measured_socket_received` / `measured_socket_dropped` | uint64 sums of measured observed uint32 socket samples only |

The kernel received/drop samples have independent modulo wrap. Numerical drop
may exceed numerical receive; no ordering, backlog equality or total-loss rate
is inferred. Widening aggregation avoids arithmetic truncation across retained
records; it cannot reconstruct a per-sample wrap or count all network/protocol
traffic. At most500 validated records each carry counters bounded to uint32,
so these uint64 additions cannot overflow. Zero sums with no measured records
remain qualified by their explicit measured/unknown record counts.

The existing streaming scan validates one full record/receipt at a time and
retains only the requested pending prefix, at most100. Status/open/enqueue/ACK
retain no full pending list. A private validated-original helper returns the
already decoded, verified capture to derive scalar accounting without another
full original decode. Complete filename, identity, inode, hash, capture, receipt,
census and quota checks still run, including later archived records beyond a
requested pending limit. Summaries are reconstructed on each scan; no mutable
counter sidecar, accumulated rescan totals or new persistence authority exists.

## Original compatibility and explicit failure

Legacy-shaped schema1 originals retain absent accounting and validate without
adding a field. New originals retain `stats.kernel` under the capture owner's
bounded schema1 contract. Original capture bytes, exact normalized schema1 wire
bytes, IDs, hashes and separate202 receipt archives are unchanged by status,
restart or acknowledgment. Accounting stays in the protected local original;
it is not added to the normalized HTTP batch or receipt.

Failed unavailable accounting is a diagnostic and cannot pass `Result.Validate`,
`Enqueue` or spool restart. The additive summary does not convert such failure
into a measured or retained capture. A finalized capture/read/cancellation/
accounting error can emit only bounded capture statistics with fixed reasons:
`state:failed`, `scope:failed_capture`, `api_confirmed:false` and
`originals_retained:false`. The scope refers to that failed attempt; existing
spool originals remain intact. The command returns failure, releases resources
and stops a finite run without enqueue or later delivery. Pre-open failures with
no finalized statistics preserve their empty stdout behavior. Raw frames,
profile/options, paths, credentials and arbitrary external errors are excluded
from the failed-capture object; normal main error output remains fixed/redacted.

Older strict readers reject new originals containing `stats.kernel`. Rollback
must preserve the whole spool and use a compatible reader to inspect/drain new
records; stripping fields or rewriting original/hash/receipt bytes is forbidden.
This component test scope does not qualify a historical-binary downgrade or
host/storage/key-loss recovery.

## Executed verification

Go1.26.10/linux-amd64, ordinary user, private scratch under `/var/tmp`; fixture
accounting values with actual loopback verified HTTPS delivery, not AF_PACKET
accounting. The fresh runner freezes source before tests and retains its archive,
manifest, built binary, command logs and toolchain identity:

```bash
python3 artifacts/verification/topology-kernel-delivery-20261117/run-delivery-lab.py --run --evidence artifacts/verification/topology-kernel-delivery-20261117/final001
python3 artifacts/verification/topology-kernel-delivery-20261117/verify-delivery-evidence.py artifacts/verification/topology-kernel-delivery-20261117/final001 --require-current
```

[final001 result](../../artifacts/verification/topology-kernel-delivery-20261117/final001/lab.json)
and [independent verification](../../artifacts/verification/topology-kernel-delivery-20261117/final001/independent-verification.json):

| Check | Actual outcome |
| --- | --- |
| `go test -race ./internal/neighbordelivery ./cmd/noc-neighbor-capture -count=3 -json -timeout=2m` | PASSED:165 named pass events, zero failures/skips, both packages completed |
| Scoped `go vet` | Exit0 |
| CLI build and actual configuration-free `--help` | Exit0 |
| Source archive/current-source identities | 578 exact identities, complete archive, zero current deltas at verification |
| Independent command/test/artifact checks | Eight artifact hashes/sizes, required kernel/legacy/failure tests and exact three repetitions verified |
| Owned frozen-source cleanup | Complete, no timeout or cleanup error |

New regressions cover mixed legacy/measured/unsupported originals through lost
HTTPS receipt, process reopen, exact retry and ACK. Original files and separate
receipt bytes remain identical; acknowledged records still contribute correct
state counts. Deliberately independent receive5/drop9 samples are accepted and
summed without a false ordering rule. A configured25-record retained budget
accumulates25 maximum uint32 samples as uint64, remains stable across repeated
scans and a one-record pending limit, then refuses record26 at the actual quota.

Six semantic tamper scenarios test unavailable-original, missing measured
counter, uint32 overflow, unsupported-with-counters, untrusted reason and changed
window. They recompute the original digest to establish rejection by actual
capture validation, then confirm enqueue/status/pending/restart fail and preserve
bad evidence. CLI tests inspect real private retained status without network or
credentials, preserve legacy uncertainty, expose bounded measured/unsupported/
unavailable/legacy failed diagnostics, stop failed capture/run attempts and
prove no original or success notification is published. Existing TLS, credential,
quota, retained-original, complete-archive and CLI regressions remain included.

The [initial scoped log](../../artifacts/verification/topology-kernel-delivery-20261117/scoped-initial.log)
retains55 passing events/zero skips. The later frozen run additionally includes
exact receipt restart and failed finite-run assertions; that earlier source is
not relabeled as the final frozen boundary. No failed delivery-scoped attempt
or skipped check is hidden. Separate native/API failed attempts remain the
principal's integration evidence.

## Remaining qualification and next action

The capture owner's actual kernel ABI/window/buffer/reset/saturation/cancellation
checks and the principal's isolated native socket, restricted PostgreSQL/API and
browser runs remain independently scoped evidence. This report establishes
summary arithmetic, original validation, safe command behavior and real loopback
HTTPS retry only. It does not qualify physical network loss, device estates,
central fleet telemetry, delivery SLA, production capacity, independent operator/
screen-reader acceptance or spool host-loss restoration.

Next executable action: the principal reconciles final001 with the reserved
current native/API/PostgreSQL/frontend source and results, then updates the
existing integrated task/tracker/handoff. No completed physical recovery lab
needs rerunning for this schema-neutral increment.
