# Operational stream authority and transport hardening

17 November 2026. Owner: backend engineering agent, coordinated by the principal
engineer. Scope: the existing workspace operational SSE endpoint and its HTTP
status/flush wrapper. This is a security/reliability correction within SEC-001,
SEC-005 and acceptance requirement AC-04; it does not create a new endpoint,
database schema, credential or broker.

## Acceptance and failure risks

The originating session and active workspace membership must be checked after a
change query and before each subsequent change is disclosed. Site restrictions
must use that current membership, including narrowing during a returned batch.
Logout, expiry, user disablement, membership removal, workspace pause and recovery
quarantine must stop the stream. Already transmitted bytes cannot be revoked;
the check and socket write are not an atomic distributed authorization operation.

Database/authority operations and socket writes must have bounded deadlines.
Failed/short writes and failed flushes must stop processing, including failures
through the real middleware wrapper. Do not hold a database transaction or an
identity mutex across network writes. Preserve existing SSE ready/change/resync,
workspace cursor and shared catalogue semantics.

Controlled component regressions will reproduce revocation during retrieval and
between batch emissions, exercise site/shared/foreign boundaries, originating
session changes, cursor recovery, cancellation and wrapped transport failures.
A local HTTP transport check will verify a stalled client is released by the
production write deadline. These checks cannot qualify independent identity,
installed tenant/RLS behavior or production resource capacity. Revert only the
scoped endpoint/wrapper changes to roll back; no migration or data rollback is
required. Preserve prior unrelated source modifications.

## Execution record

Implementation: IMPLEMENTED. Verification: PASSED for the declared component and
local transport scope. Qualification: UNQUALIFIED. Blocker: NONE for this bounded
correction; independent installed identity/RLS/proxy/HTTP2 and capacity acceptance
remain unexecuted. Next action: principal-engineer integration checks, then
commission those external acceptance scopes without treating this fix as full
SEC-001/SEC-005 completion.

The original source disclosed returned changes in 17 controlled failure cases:
session logout/expiry, disabled or replaced user, removed membership, workspace
pause, mid-batch revocation/site narrowing/cancellation, and continued transmission
after transport failures. Recovery quarantine before retrieval already denied
access correctly. The retained [baseline log](../../artifacts/verification/operational-stream-20261117/baseline.log)
records the failed reproduction rather than a passing implementation claim.

[server.go](../../backend/internal/platform/server.go) now bounds initial
authentication and each authority/query phase to ten seconds, binds the originating
principal, and reloads active membership after retrieval and before each frame.
The returned site's visibility uses that current membership. Ready, change,
resync and heartbeat frames each have a ten-second transport deadline, checked
write length/error and checked flush. Failed pre-ready authorization has a real
error status. Stream termination clears the writer deadline for connection reuse.
No database transaction or identity lock remains held across a network write.
[metrics.go](../../backend/internal/platform/metrics.go) retains `http.Flusher`
compatibility while exposing `FlushError` to the actual response controller.
Structured stop observations omit tokens, frame contents, resource IDs and
database error text.

[operational_stream_test.go](../../backend/internal/platform/operational_stream_test.go)
verifies retrieval and successive-emission revocation, current-site and shared
catalogue filtering, invalid/foreign/overflow/out-of-range cursors, resync,
originating-user replacement, pre-ready error status, wrapped write/short-write/
flush/deadline failures, unsupported bounded transport and cancellation. The
local real Go HTTP/1 writer check reads ready and then stops reading over
`net.Pipe`; the blocked subsequent flush releases the handler after the production
ten-second deadline (non-race run 10.115 seconds).

| Executed check | Actual result | Evidence scope |
| --- | --- | --- |
| Initial component regressions | 29 Go pass events, zero failures/skips, exit 0 | Before the final three pre-ready/transport test additions |
| Standalone real HTTP stalled client | One pass, zero failures/skips, exit 0 | Actual Go HTTP/1 writer and `net.Pipe`, before final pre-ready correction |
| Stream + metrics + log-tail/session + foreign-cursor races | 65 Go pass events, zero failures/skips, 81.107 s, exit 0 | Prior to the final stable correlation/error-status correction |
| Final current-source stream races | 32 Go pass events, zero failures/skips, 43.232 s, exit 0 | Exact scoped files pinned before and rechecked after execution |
| Final `go vet ./internal/platform` | Exit 0, empty diagnostic log | Current package compilation/static checks |
| Scoped `git diff --check` | Exit 0 | Modified source/report whitespace |

Counts include parent tests and subtests. Earlier successful runs do not certify
the final source additions; the final race run does. Exact outputs, timestamps,
scoped source identities, artifact hashes and limits are in the
[aggregate](../../artifacts/verification/operational-stream-20261117/summary.json)
and [final source capture](../../artifacts/verification/operational-stream-20261117/sources002.json).
Run the following from `backend/` using the documented Go 1.26.10 executable:

```bash
TMPDIR=/var/tmp GOTMPDIR="$PWD/../.cache/roadmap-recovery-tmp" GOCACHE="$PWD/../.cache/go-build" /home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go test -race ./internal/platform -run '^TestOperationalStream' -count=1 -timeout=120s -json
TMPDIR=/var/tmp GOTMPDIR="$PWD/../.cache/roadmap-recovery-tmp" GOCACHE="$PWD/../.cache/go-build" /home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go vet ./internal/platform
```

Authentication/storage in these controlled tests uses the existing memory
fixture. The local HTTP check does not qualify installed PostgreSQL/RLS, identity,
TLS, reverse proxies or HTTP/2. Per-change current-authority query overhead and
sustained concurrent-client capacity remain unmeasured. Already sent bytes stay
outside revocation, and a fresh authorization check and subsequent socket write
remain separate operations. No migration, API schema, credential, dependency,
production deployment or recovery change was made for this correction.
