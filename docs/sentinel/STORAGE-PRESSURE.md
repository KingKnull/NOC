# Native queue storage pressure and restart

The [source-bound report](../reports/SENTINEL-NATIVE-STORAGE-PRESSURE.md) verifies
the metric, log and typed software queues against real kernel byte and inode
ENOSPC in an isolated tmpfs. This is component/process evidence; the complete
enrolled Linux release remains unqualified.

The native atomic writer now removes only its own exclusively created staging
file when write/fsync/close fails before any link/rename attempt, then syncs the
directory and returns the original and cleanup errors. The calling metric/typed
instance still fails closed. It never removes an admitted original, prior
checkpoint, unknown historical staging or a publication with an ambiguous
outcome. Existing log publication/checkpoint behavior is reused.

When byte headroom or the configured event/byte limit is insufficient, admission
rejects the new observation. Admitted backlog is retained. Inode exhaustion can
fail creation despite available blocks. The tmpfs lab verifies failed typed/log
ACK checkpoints retain the pending original; metric checkpoint failure exercises
the actual protected writer directly. After restoring headroom and restarting,
the same pending data, key, producer and checkpoint reopen, and a local matching
receipt permits drain without resetting sequence. These lab receipts are
synthetic; central durable acceptance is qualified separately.

Do not interpret rejected observation counts as a persisted loss ledger. Metrics
may need recollection; log sources may retain unread data only until their own
rotation/retention removes it. Long outage fairness, durable centrally reported
loss, host/key loss and filesystem/media durability remain release work.

For an integrity failure, stop the writer and preserve its identity, queue key,
state, marker/checkpoints, admitted originals and all unknown files with their
ownership/modes. Restore storage headroom without deleting queue data. An
ordinary restart can recover this known failure only if startup integrity checks
succeed. Unknown staging or corruption needs review and reconciliation; no
automatic salvage or deletion is authorized by this runbook. A SIGKILL before
cleanup can still leave unknown staging and must fail closed.

The reproducible lab requires Linux, Docker with the locally available
`python:3.11-slim` image and the Go toolchain documented in the root README:

```bash
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-pressure-new-kernel --go /path/to/go \
  --disposable-tmpfs
python3 scripts/run-sentinel-storage-pressure.py \
  --name sentinel-pressure-new-native --go /path/to/go --mode native
```

Run from the repository root. Names must be unique; existing evidence is never
overwritten. The runner snapshots sources and itself, retains manifests/archives
and command logs, and requires all six kernel cases with clean exit0 and zero
skips. It runs UID65534 without network/capabilities and with a read-only root
filesystem; test writes are confined to a private32MiB/512-inode tmpfs.
The test refuses other storage mounts.
Each writer is SIGKILLed and reaped after the failure barrier, then a distinct
process checks restart and local receipt semantics. No host filesystem or
production service is filled, and no database migration is involved.

EDQUOT, ext4/xfs journal faults, fsync/close failure injection, crash during
publication, power/host loss, an enrolled daemon/control-plane outage, large or
fleet backlog and sustained resource benchmarks are outside this lab.

## Enrolled metric pressure and actual store replay

The [enrolled follow-up](../reports/SENTINEL-ENROLLED-STORAGE-PRESSURE.md)
separately tests an actual native process in retained private tmpfs against
approved enrollment/configuration, real mTLS sockets, non-owner PostgreSQL and
dedicated VictoriaMetrics. Both byte and inode cases retain spare event/queue
byte capacity, so the kernel resource causes the admission failure. A settled
checkpoint barrier briefly SIGSTOPs only the test-owned writer while the helper
fills its tmpfs, then SIGCONT resumes normal admission checks.

Byte pressure keeps the writer running with retained backlog and reports
`capacity` through an authenticated heartbeat; inode write failure stops it with
exit1. The byte case then SIGKILLs/reaps its writer. Restoring only the helper's
pressure files and restarting inside the same tmpfs replays exact old
event/producer/hash/time, survives a deliberately lost committed reply, receives
actual durable acknowledgments and continues fresh collection. Independent
actual-store projection/query is checked after endpoint delivery. Receipt
acceptance remains distinct from metric projection.

Run only against the guarded disposable acceptance lab and locally available
Docker image. These commands create/remove test-owned databases/roles,
containers and store processes; they preserve the shared lab cluster:

```bash
python3 scripts/run-sentinel-storage-pressure.py \
  --mode installed --name sentinel-pressure-new-installed --go /path/to/go \
  --disposable-lab --disposable-tmpfs \
  --admin-url 'postgres://noc_build_admin@127.0.0.1:55489/noc_acceptance_lab?sslmode=disable&connect_timeout=5' \
  --password-file /path/to/private/lab-password \
  --vm-binary /path/to/victoria-metrics-prod
python3 -m unittest discover -s tests/integration \
  -p test_sentinel_pressure_evidence.py -v
```

Installed containers use host networking solely to reach the pinned loopback
fixture. Identity/configuration and small inspection copies use a test-owned
bind directory; pressure affects only the private tmpfs queue. Docker's archive
API omits that tmpfs, so the stopped container copies its queue through the bind
directory. Synthetic matching ACKs inspect only that disposable copy; live queue
deletion requires actual server receipts. No raw key/ciphertext is emitted as
test output.

The runner reconstructs complete Go output lines per test, bounds evidence
lines, rejects malformed/truncated/duplicate evidence, excludes skips and
requires both scenarios plus clean test/runner exit0. The report retains failed
harness attempts. The workload is three queued samples per final case and a
short outage, with bounded observed retries; it does not establish long/fleet
fairness, a durable rejected/loss ledger, installed log/typed pressure or
standalone API/proxy/production qualification.
