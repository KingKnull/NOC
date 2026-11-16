# Sentinel standalone ingestion profile — 16 November 2026

Continue SEN-DRAIN-035 under the active finish-Sentinel goal, as one agent.
Run the unchanged production-build `cmd/noc-api` executable on private loopback
ports with Dev=false, HTTPS discovery against a labelled disposable identity
provider fixture, native direct TLS and restricted non-owner PostgreSQL17.
Operator sessions remain independently seeded SQL test identities; this does
not qualify an installed identity provider or external TLS proxy.

Reuse the complete 23-input synthetic workload, 10,000-event queue, 64KiB/s
transport, 180 actual arrival ticks, real receiver rejection, committed lost
replies and SIGKILL/reopen. A lab TLS relay holds the disposable endpoint key
and forwards only the same presented certificate to the actual native listener.
The actual API authenticates every native request; forwarded identity headers
are never authority. Preserve original/receipt/current-authority/checkpoint
boundaries and source bytes. Do not change the operating endpoint.

Measure request durations, sampled native/API CPU and RSS, PostgreSQL normalized
query counters/timing and WAL I/O timing in a dedicated cluster. Keep complete
integrity/tenant checks and distinguish ingestion from independent indexing.
The real API runs its existing bounded log worker; the test must wait for it,
not invoke an embedded index worker as standalone evidence. Retain stopped SQL,
protected originals, keys, sources and failed runs. No migration, dependency,
production deployment or relaxed security/durability is authorized by this lab.

Acceptance: actual non-race native/API executables, no skipped declared cases,
all 15,640 byte-exact originals/receipts/index identities (680/input), current
native authority, foreign workspace/site denial, non-owner/no-bypass runtime,
owned cleanup and frozen source/binary/result identities. Compare measured
request timing with the separately labelled race-enabled baseline; host workload
and worker differences preclude attributing every timing difference to race.
Stage attribution requires evidence beyond end-to-end latency or query totals.
Implement an optimization only after its cause and correctness are established.
Full Sentinel remains IN_PROGRESS/PARTIAL/UNQUALIFIED.

## Executed outcome

Standalone001 PASSED the full finite native/API/SQL/VL case with zero skips,
all15,640 originals/receipts/current authority/index IDs and clean builds/vet/
cleanup. Capture/drain429.732s; case1042.81s. Its unchanged production runtime
sources are retained; concurrent recovery test drift was preserved. The
separate direct-denial scope FAILED missing-workspace500; the filesystem-only
trace FAILED zero calls after ingestion had ended. Neither failure is promoted.
See [report](../reports/SENTINEL-STANDALONE-INGEST.md). Goal active; next:
SEN-AUTH-036 exact cursor constraint error/SQL/API denial correction, then
bounded indexing scheduling and publication attribution during active ingestion.
