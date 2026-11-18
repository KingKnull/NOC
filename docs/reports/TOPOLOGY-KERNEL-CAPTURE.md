# Native socket receive/drop accounting

17 November 2026; NET-TOPOLOGY-004. Owner: explicitly delegated backend capture
engineer. Scope: `backend/internal/neighborcapture`. The principal owns the
existing native/actual-API runner, integration records and roadmap reconciliation;
the delivery engineer owns local spool summaries and CLI failed diagnostics.

Implementation: IMPLEMENTED for additive socket accounting. Verification: PASSED
for132 scoped component race events, vet, native race-test compilation and
linux/386,linux/arm64,windows/amd64,darwin/amd64 compilation. Four packet-socket
tests explicitly skip outside the owned namespace prerequisites. Qualification:
UNQUALIFIED for the estate. The principal's frozen native/API execution passed
the declared synthetic installed scope; estate/production qualification remains
unavailable. Blocker: NONE for this local increment.
[Component evidence](../../artifacts/verification/topology-kernel-capture-20261117/summary.json)
retains source identities, frozen source archive, command logs, tests and limits.

## Implemented contract

`Stats.Kernel *KernelStats` uses `json:"kernel,omitempty"`. Old originals decode
with nil and preserve their exact JSON encoding; nil means unknown. New native
captures finalize a present socket sample before closing their fresh AF_PACKET
socket. The existing exact normalized Batch and HTTP API bytes are unchanged.

Schema1 fields are state, counter_bits32, optional uint64 received/dropped,
window_started_at/window_ended_at, actual receive_buffer_bytes, and optional
fixed reason. Measured samples require both counters within uint32 and no reason.
Unsupported samples require absent counters and
`packet_statistics_unsupported`. Unavailable diagnostics require absent counters
and `packet_statistics_read_failed` or `packet_statistics_invalid_length`.
Unknown measurement is never represented by invented zero counters.

The installed [packet(7)](https://man7.org/linux/man-pages/man7/packet.7.html)
contract and [Linux packet implementation](https://github.com/torvalds/linux/blob/v6.12/net/packet/af_packet.c)
were inspected with the local kernel UAPI header. PACKET_STATISTICS provides two
native-endian uint32 words and resets the socket counters when read. Its received
value includes dropped packets. These are modulo32 observations widened to
uint64 for encoding; the wider type does not recover wrapped counts. No ordering
assertion such as dropped<=received or received>=processed frames is enforced.
No exhaustive network/protocol total, exact backlog or loss percentage is
inferred. The kernel's queued count and separately exchanged drop count also do
not establish a globally atomic physical-network observation.

The measurement window begins just before exact interface bind, so it includes
packets queued during socket setup before Result.StartedAt. It ends after the
single final getsockopt call, so received may include pending packets after
Result.EndedAt. Validation requires the sample to enclose the processing window,
with at most1s before/after and total duration bounded by configured duration+2s.
The actual SO_RCVBUF value is read from the kernel after the existing bounded
setting; Linux's effective doubled/minimum buffer semantics are preserved.

The native reader caches its one final accounting result. It never retries a
failed statistics read: reset can occur before a later copy failure, and retrying
would report a different window. The8-byte returned length is checked strictly.
A small internal architecture adapter uses GETSOCKOPT on ordinary Linux targets
and socketcall operation15 on386. No storage, schema, dependency or service is
added. The stdlib has no exported string/TpacketStats getter; an unrelated IPv4
multicast structure wrapper would conceal the packet ABI and returned length.

## Failure behavior

Unsupported accounting retains an explicit unknown sample and may continue real
capture. Other read/ABI failures retain unavailable diagnostics, join the capture
error and set accounting_error. Cancellation and receive errors still finalize
statistics and stay failed. Close errors set close_error; final interface
identity/state errors set interface_error. Result.Validate rejects unavailable
measurement and unsuccessful stops even if a caller ignores Capture's error.
The CLI consumer is responsible for safe stats-only failed output and performs
no publication of failed captures.

An optional internal accountant interface preserves fixture readers and legacy
records. It does not permit configuration to substitute a production reader.
Every successful newly opened Linux native socket emits an explicit measured or
unsupported sample; unavailable remains a failed diagnostic. Artifacts establish
their internal consistency, not independently authenticated host/kernel facts.

## Executed checks and native cases

Go1.26.10/linux-amd64, private canonical `/var/tmp` scratch:

- `go test -race -json ./internal/neighborcapture -count=1`:132 named pass events,
  four explicit packet-socket prerequisite skips, zero failures.
- `go vet ./internal/neighborcapture`: exit0.
- `go test -race -c ... ./internal/neighborcapture`: exit0.
- `go test -c ... ./internal/neighborcapture` for linux/386,linux/arm64,
  windows/amd64,darwin/amd64: all exit0. Compilation establishes no runtime
  platform qualification; native capture remains Linux only.

Unit tests cover native-endian even uint32 ABI words, maximum/modulo values,
returned-length refusal, no retry after failures, unsupported/error state
distinction, missing counters, fixed reasons, window/buffer/schema/width
tampering, legacy nil/exact Batch compatibility, JSON restart, unavailable
delivery denial, before-close finalization and joined read/accounting/close
errors. Existing close-failure tests now require failed Result validation.

All actual packet tests retain the existing kernel namespace-descriptor guard,
single-user UID mapping and exact synthetic veth/interface census before any
test transmission. New opt-in cases:

- `TestNativeKernelSocketSaturationResetAndReopen`:512 bounded synthetic frames
  fill a deliberately small real socket queue. Test-only intake is then quiesced
  before sampling. It checks observed drops, cached once-only sampling, a second
  reset window, preservation of unread queued bytes, and a distinct fresh socket.
- `TestNativeKernelSaturatedCaptureAndCancellationFinalize`: a gated test reader
  creates actual queue pressure before reading, verifies the final sample and
  selected TTL-zero original, then checks canceled/fresh public Capture windows.

The principal's frozen
[installed001](../../artifacts/verification/topology-kernel-integration-20261117/installed001/lab.json)
passed with five named native events/zero skips: the descriptor-negative guard,
two existing packet transport/protocol cases, and both new kernel cases. The
saturation log records received_mod32=512,dropped_mod32=509,SO_RCVBUF2304 for
the deliberately bounded synthetic input, followed by successful cached/reset/
queued/reopen checks. Canceled/fresh native Capture finalization passed. Actual
existing API memory and restricted PostgreSQL cases passed two events/zero skips,
including measured/legacy/unsupported retained originals and current admission.
Owned cleanup completed and runner exit0. These executed results qualify the
synthetic namespace/integration scope; the four fixture prerequisite skips remain
skips and are not relabeled. Owned source identities independently agree with
the frozen runner and current package. Estate qualification stays open.

## Limits and next action

Counters may wrap within the single finite receive window. They quantify one
socket sample, including dropped/queued traffic that may contain other protocols
or outgoing frames later filtered by the parser. Device/NIC/driver/offload
losses, packets never delivered to this socket, and remote-network loss remain
unmeasured. The parser's truncation, duplicate, collapsed-row and finite-budget
counters retain their separate meanings. Spool summaries must label sums as
observed uint32 modulo socket samples that may wrap, and disclose legacy and
unsupported unknown records separately.

Next executable action: the principal records this executed synthetic scope in
the integrated roadmap/handoff and selects the next approved dependency-ready
task. Commissioned device/network loss and capacity qualification remains
separate. No existing
physical-recovery lab rerun or production device operation is part of this work.
