# AF_PACKET receive and kernel-drop accounting

17 November 2026; NET-TOPOLOGY-003 follow-up under ADR-038. This increment adds
only per-socket receive accounting to the existing finite passive capture path.
It does not create a lossless guarantee or a network-wide capture census.

## Contract

- Query Linux `PACKET_STATISTICS` exactly once, after the finite read loop and
  before closing the exact bound AF_PACKET socket. Retain `tp_packets` and
  `tp_drops` as socket-scoped counters; do not call the option repeatedly because
  Linux resets its counters on read.
- Expose one of `measured`, `unsupported`, or `unknown`. A measured zero drop count
  is explicitly present and distinct from absent measurements. Unsupported means
  the kernel rejected the known option as unsupported. Other failures and non-Linux
  fixture readers are unknown with bounded reason codes, never zero.
- Do not alter API observation meaning, source rows, original bytes, capture
  completeness, selected-interface authority, protocol filters, or queue policy.
  The capture remains `complete:false`; socket counters cannot quantify loss
  before packet delivery to this socket or prove that all network advertisements
  were seen.
- Existing persisted capture records without the new accounting fields remain
  readable as legacy unmeasured records. New capture results always emit an
  explicit state.

## Verification

Add unit coverage for counter decoding, state validation and failure mapping;
add an isolated user/network-namespace test which reduces only its dedicated test
socket receive buffer, sends a bounded synthetic multicast burst without draining,
and demonstrates positive socket receive and drop counters. Keep all interface,
namespace, provenance, receipt and current-authority guards. Reject unsupported or
malformed counter structures explicitly; do not weaken the native test runner.

Run scoped package tests/races/vet, the existing owned namespace lab and CLI build
when Go 1.26.10 and the required Linux namespace capabilities are available. No
migration, new dependency, production interface capture, credential/device change
or service enablement.
