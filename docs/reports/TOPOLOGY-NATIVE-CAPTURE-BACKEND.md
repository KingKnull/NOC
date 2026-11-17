# Native neighbor capture backend

17 November 2026. Owner: explicitly delegated backend capture engineer under
[ADR-038](../decisions/TOPOLOGY_NATIVE_CAPTURE.md) and
[NET-TOPOLOGY-003](../plans/TOPOLOGY-NATIVE-CAPTURE.md). This report covers
`backend/internal/neighborcapture`; delivery, CLI, API/database admission,
frontend and installed qualification have separate owners and evidence.

Implementation: IMPLEMENTED for the bounded package. Verification: PASSED for
102 current component race pass events, scoped vet, four original cross-compilation targets and
five seconds of parser fuzzing. Two native tests explicitly skip outside their
owned namespace prerequisites. Qualification: UNQUALIFIED. Blocker: NONE for
local implementation; native socket execution is delegated to the principal's
isolated runner, and actual approved devices/estate acceptance remain unavailable.

## Behavior and boundaries

The Linux entry point opens AF_PACKET with protocol zero, then binds precisely
one validated enabled non-loopback Ethernet interface. It joins only enabled
LLDP/CDP multicast memberships, bounds its receive buffer, and rechecks name,
interface index, hardware address and enabled state on completion. Production
capture sends no packets, launches no shell and enables no promiscuous mode.
Outgoing packets, wrong-interface metadata and local-source-MAC packets are
discarded. Context/socket/close/interface-change errors remain failures.

Ethernet decoding bounds frames to 9,216 bytes and at most two VLAN tags, rejects
reserved VLAN IDs and malformed required TLVs, and supports explicit typed LLDP
identifiers plus CDP Device ID/Port ID. Unsupported identity forms are counted
instead of inferred. CDP checks its exact LLC/SNAP header, declared payload
length, version, unique required IDs, bounded TLVs and Cisco checksum, including
independently frozen even/odd/high-bit vectors. The shared topology validators
enforce identifier size, UTF-8 and control-character restrictions. TTL zero is
retained as a withdrawal; coverage always remains `complete:false`.

The approved definition hash uses `json.Marshal(topology.Object(profile))`,
matching the existing API's recursively sorted object representation. Protected
bindings provide the local chassis/port. Packets never infer the observer asset
or local identity from names, interface indexes or source addresses.

`RowID(observerID, observation)` yields a 110-byte
`<observerUUID>:neighbor:<SHA256>` for a validated observer UUID. Its digest binds
the canonical exact protocol/local-chassis/local-port/remote-chassis/remote-port
tuple, independent of TTL, age, optional TLVs, padding and source MAC. Generic
`Parse` supplies the unscoped typed digest; actual Capture and restart validation
scope it to the explicitly governed profile observer. Distinct observer assets
with identical or ambiguous typed aliases retain distinct rows. The raw frame
SHA remains independent byte provenance.

Within one finite capture, an existing exact typed row is replaced by its latest
accepted bytes and actual local receipt, including exact repeats and TTL-zero
withdrawals. `duplicates` counts exact repeated raw hashes; `collapsed_rows`
counts changed raw frames on an existing row. Other counters disclose ignored,
malformed, unsupported, outgoing and truncated input. Their bounded categories
reconcile to total frames read. Nonselected input frames are not acknowledged or
retained as originals. Batch time is capture end; age conservatively rounds up
the measured local monotonic delay from selected receipt to end. UTC clocks and
nanosecond hold delays preserve this mapping after JSON restart with at most
1ms difference.

Capture has finite duration/frame/copied-byte/observation limits: at most
300 seconds,10,000 frames,16MiB copied intake and100 selected typed rows. Restart
validation reparses every retained frame and binds raw hash/source MAC, current
configured observer/local identities, exact ordered normalized rows, TTL/age,
clocks, enabled protocols and bounded counters/stop reasons. Hashes establish
artifact consistency, not independently authenticated device identity or current
server approval.

## Executed verification

Retained [current guard evidence](../../artifacts/verification/topology-native-capture-backend-20261117/summary-descriptor.json)
and [original component evidence](../../artifacts/verification/topology-native-capture-backend-20261117/summary.json)
contains source SHA256 identities, reproducible source archive, environment,
command outcomes and log hashes. Final source remained unchanged during capture.
Go1.26.10/linux-amd64 ran:

- `go test -race -json ./internal/neighborcapture -count=1`:102 current named pass events,
  zero failures and two explicit native prerequisite skips.
- `go vet ./internal/neighborcapture`: exit0.
- `go test ./internal/neighborcapture -run '^$' -fuzz '^FuzzParseBounded$' -fuzztime=5s -parallel=2`:
  exit0,509,450 executions in the final run.
- `go test -c ... ./internal/neighborcapture` with
  linux/arm64,linux/386,windows/amd64,darwin/amd64: all exit0. These are compile
  checks; unsupported Windows/macOS capture remains an explicit error.

Tests exercise malformed packets, mandatory ordering and lengths, checksums,
typed identities, selected protocols, all resource stops, duplicate/collapsed
rows, latest withdrawals, distinct explicit observers, JSON restart/tampering,
context cancellation and joined receive/close errors. Initial fixture literals
and missing-End negative tests were corrected: zero Ethernet padding can supply
a valid LLDP End TLV. The retained initial Linux386 compilation failure required
replacing direct SYS_SETSOCKOPT with Go's architecture-aware wrapper; the final
target passes. No security checks or existing tests were weakened.

`TestNativeFiniteLLDPCDPAndPacketProvenance` and
`TestNativeSelectedProtocolAndCancellation` require the principal's
`scripts/run-neighbor-capture-lab.py`. Before test-only transmission they enforce
an independent network namespace, single-user UID mapping and precisely the
owned ncapture0/npeer0/lo interface set. Opt-in with inadequate isolation fails;
it does not skip. The runner transmits synthetic frames only on these owned
interfaces. The initial frozen
[installed001](../../artifacts/verification/topology-native-integration-20261117/installed001/lab.json)
failed before transmission because the normal-user namespace could not read
`/proc/1/ns/net`; owned cleanup succeeded. That failed attempt remains evidence.

The current guard uses the runner's actual inherited parent network namespace
descriptor, opened on `/proc/self/ns/net` before unshare and preserved with
`pass_fds`. `NOC_TEST_NEIGHBOR_PARENT_NETNS_FD` supplies only its decimal FD
number. Both parent and currently readable self descriptors must pass Fstat,
nsfs filesystem type and NS_GET_NSTYPE(CLONE_NEWNET) checks, and have different
device/inode identities. Missing, invalid, regular-file, other-namespace-type
and same-namespace descriptors are denied. The UID mapping and exact interface
census remain required. No asserted path or environment text establishes
isolation; the inherited kernel object does. A new descriptor-negative unit test
passes without transmission. The guard-only change passes102 component race
events/two opt-in skips, scoped vet and Linux386 compilation. Production capture
source is unchanged. The integrated report will record the fresh namespace and
API run; the failed original attempt is not qualified by component checks.

## Remaining qualification

Kernel queue drops are not collected. Copied/wire-byte and truncation counters
do not establish lossless network capture. Actual vendor/device advertisements,
hardware offloads/VLAN representation, passive network loss, managed fleet
operation and accountable estate acceptance remain open. The retained original
is the delivered Ethernet byte sequence, not a claim of capturing a physical
wire FCS or reconstructing offloaded tags. No Windows/macOS, SNMP polling,
automatic topology completeness, production deployment or local spool
host/storage/key-loss recovery qualification is claimed.

Next executable action: run the principal's frozen-source isolated native and
existing HTTPS/database delivery runner, fix any scoped capture failure, then
link that independent result from the integrated task record. No schema or
destructive migration is introduced by this package.
