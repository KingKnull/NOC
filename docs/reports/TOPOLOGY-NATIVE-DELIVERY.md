# Durable native neighbor delivery and CLI

17 November 2026. Owner: explicitly delegated delivery/database engineer under
[ADR-038](../decisions/TOPOLOGY_NATIVE_CAPTURE.md) and
[NET-TOPOLOGY-003 / NET-004](../plans/TOPOLOGY-NATIVE-CAPTURE.md).

Implementation: IMPLEMENTED for `backend/internal/neighbordelivery` and
`backend/cmd/noc-neighbor-capture`. Verification: PASSED for the frozen delivery,
protected configuration and CLI scope below. Qualification: UNQUALIFIED for native
interfaces, real devices, installed PostgreSQL admission and production; the
principal owns those separate integration results. Blocker: NONE for this bounded
implementation. No database migration, endpoint, broker, product dependency or
production operation is introduced by this delivery increment.

## Implemented behavior

The CLI provides `capture`, `drain`, finite `run` and actual `status`; `--help`
requires neither configuration nor network. Capture reports queued observations
with `api_confirmed:false`. Only a durably retained exact receipt increments the
delivery confirmation count. Errors produce nonzero exit and fixed local error
codes; untrusted frames, paths, credential values and server bodies are excluded
from error output. Signal cancellation closes resources; finite cycles and
per-capture/per-delivery bounds prevent an unbounded invocation.

Strict protected schema1 configuration binds one actual workspace, profile ID,
governance version2, immutable profile definition/hash, explicit observer and local
interface/chassis/port, exact HTTPS origin, private credential/trust files and
resource budgets. The hash uses `json.Marshal(topology.Object(profile))`, matching
the existing API contract. A local profile is an intended authority assertion;
current approval, bearer identity and permitted site/audience remain server-side
admission decisions on every attempt. No configuration creates or approves assets.

The exclusive private spool pins its identity and persistent lock to held inodes.
Every operation rechecks current directory/lock identity and the 64-byte identity
digest. Missing identity cannot bootstrap an existing retained namespace. Unknown
files, orphan receipts, altered records, unsafe ownership/permissions, symlink or
hardlink indirection, lock contention and replaced directory/lock inodes fail
closed and preserve evidence. Existing protected-path, private-read and anonymous
publication helpers are reused; their shared maximum is unchanged.

Before send, anonymous exclusive publication retains the full selected capture
JSON and exact normalized batch bytes, hashes and local options in an immutable
`.record`. File and directory synchronization precede successful enqueue. Retrying
uses the same batch ID and exact retained wire bytes, including after the receiver
commits but its reply is lost. Capture validation reparses original frames and
checks the normalized observations; all passive batches remain `complete:false`.
Unselected incoming frames are not claimed as retained or acknowledged originals.

HTTPS requires TLS1.3 and certificate/hostname verification with system trust or
a protected configured CA. Redirects and environment proxy forwarding are disabled;
timeouts and response/header limits bound each attempt. The protected bearer file
is reread for each send, permitting ordinary credential replacement without
reencoding retained batches. A transport result or generic successful HTTP status
cannot acknowledge data. The exact JSON202 receipt must contain only the five
non-null fields binding batch ID, profile hash, payload SHA256, accepted observation
count and permitted receipt clock. Duplicate/missing/extra/null fields and invalid
numeric/time values fail. Numeric rejected HTTP status remains available in
`last_http_status`; untrusted response text is never emitted.

Acknowledgment anonymously publishes a separate immutable `.receipt` containing
the exact receiver bytes and their hash. Originals remain intact across ACK and
restart. Capacity includes retained acknowledged originals, receipts, identity
and lock; each unconfirmed record reserves maximum receipt space before enqueue.
There is no automatic deletion, implicit archival or indefinite-buffer guarantee.

Whole-namespace scans validate one record and its matching receipt at a time,
keeping only the requested pending prefix, up to100 records. Status/open/enqueue/
acknowledge retain no full pending list. Sorting remains by batch ID; every later
pending and acknowledged original still undergoes integrity and census checks.
Full500-record memory/CPU throughput is not a measured capacity qualification.

## Executed evidence

The ordinary-user Linux/amd64 component runner freezes backend/schema/tooling source
before tests and retains its source archive, manifests, built binary and logs:

```bash
python3 artifacts/verification/topology-native-delivery-20261117/run-delivery-lab.py --run --evidence artifacts/verification/topology-native-delivery-20261117/final002
python3 artifacts/verification/topology-native-delivery-20261117/verify-delivery-evidence.py artifacts/verification/topology-native-delivery-20261117/final002 --require-current
```

Executed [final002](../../artifacts/verification/topology-native-delivery-20261117/final002/lab.json)
and its [independent verification](../../artifacts/verification/topology-native-delivery-20261117/final002/independent-verification.json)
record:

| Check | Actual outcome |
| --- | --- |
| Go1.26.10 `go test -race ./internal/neighbordelivery ./cmd/noc-neighbor-capture -count=3 -json -timeout=2m` | PASSED:120 named pass events, zero failures/skips; both packages completed |
| Scoped `go vet` | Exit0 |
| Production-mode CLI build and actual configuration-free `--help` | Exit0; retained binary and usage bytes |
| Independent archived/current source verification | 572 identities, exact complete source archive, zero current deltas at verification |
| Independent result/artifact verification | Eight recorded artifact hashes/sizes, exact command scope and three test repetitions verified |
| Owned frozen-source cleanup | Complete, no timeout or cleanup error |

Tests exercise actual loopback HTTPS lost-reply/restart/exact retry and retained
archive,13 malformed/unauthorized receipt modes, zero-observation acceptance,
TLS trust, blocked redirects, deadlines, credential protection/header injection,
private strict config, quotas including ACKed originals, lock/identity replacement,
concurrent exact enqueue and unknown files. A greater-than500KiB original exercises
the supported1MiB record boundary and exact bytes after restart. Limited pending
checks retain sorting and exact whole-namespace counts/bytes, then reject a later
pending original, later acknowledged receipt or orphan receipt without returning
usable records or deleting damaged evidence. CLI tests use real HTTPS while
injecting finite fixture capture; they do not qualify AF_PACKET acquisition.

The earlier [final001](../../artifacts/verification/topology-native-delivery-20261117/final001/lab.json)
retains108 passing race events/zero skips and independently valid historical
artifacts. Its current-source differences are explicitly recorded in its
[independent result](../../artifacts/verification/topology-native-delivery-20261117/final001/independent-verification.json):
streaming spool/test changes, the runner/verifier inclusion and the separately
owned native namespace guard test. Earlier nonfrozen initial/observer logs retain
their passing component scopes; they are not treated as current frozen acceptance.
The principal retains separate failed API fixture prerequisites/oversized-helper
attempts and the first namespace-guard failure. Later passing results do not erase
those failures. No shared read bound, authorization or namespace control was
weakened to obtain a pass.

## Recovery and remaining work

The [operator runbook](../TOPOLOGY_NATIVE_CAPTURE.md) documents protected
configuration, explicit interface authority, finite commands, failure diagnosis,
capacity, stopped whole-spool backup and rollback that preserves originals. Restore
must preserve complete private namespace/configuration/trust custody and recheck
current server authority. Hashes, API receipts and component restart checks do not
qualify host/storage/key loss, independently latest custody or production recovery.

Native socket execution, full actual API/least-privilege PostgreSQL/console flow
and current revocation enforcement are separately coordinated evidence. Real
vendor advertisements, network loss accounting, supported estate/fleet operation,
Windows/macOS capture, signed distribution/upgrades, managed retention/legal hold,
spool host-loss restoration and measured resource/capacity envelopes remain open.
The tool retains selected passive observations and makes no exactly-once,
lossless-network, complete-discovery or production-readiness claim.

Next executable action: the principal reconciles the current frozen native
namespace/API/PostgreSQL and actual browser evidence with this final002 source
boundary, records source differences explicitly and updates the existing integrated
task/tracker/handoff. No completed physical recovery lab needs rerunning for this
increment.
