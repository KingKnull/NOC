# Native neighbor acquisition integration

17 November 2026; NET-TOPOLOGY-003, AETHER-PRINCIPAL-001 coordinating the
user-authorized backend, database/delivery and frontend agents.
[ADR-038](../decisions/TOPOLOGY_NATIVE_CAPTURE.md) and
[acceptance plan](../plans/TOPOLOGY-NATIVE-CAPTURE.md) define the bounded scope.

Implementation: IMPLEMENTED. Verification: PASSED for the declared component,
isolated synthetic Ethernet, durable delivery, actual PostgreSQL/HTTPS and console
scope below. Qualification: UNQUALIFIED for actual devices, fleet operation,
host-loss recovery and production. Blocker: NONE for this local increment.
The complete roadmap, full NET-004/NET-008 and release gates remain open.

## Working software

`backend/internal/neighborcapture` strictly parses LLDP/CDP and captures receive-only
Linux Ethernet on an explicit interface with finite time/frame/byte budgets.
The approved observer asset namespaces stable exact typed neighbor row IDs;
changing lifetime/optional packet content cannot create duplicate current edges.
The latest frame/receipt per row wins, including repeated advertisements and
zero-TTL withdrawals. Separate frame hashes preserve selected original bytes;
duplicate/collapsed counters disclose input reduction. Passive coverage stays
incomplete and local hold age does not claim a remote-cache clock.

`backend/internal/neighbordelivery` and `backend/cmd/noc-neighbor-capture` provide
protected config/hash/local binding, exclusive bounded durable original/receipt
publication, actual status and finite capture/drain/run. HTTPS requires TLS1.3,
trusted exact origin and a protected reread credential; redirects/proxies are
disabled. Only bound exact 202 receipts establish local acknowledgment; lost/
malformed replies and revoked authority preserve immutable pending bytes/IDs.
Acknowledged originals remain retained. Whole-archive streaming validation
checks integrity/census without loading every retained original into memory.

Topology originals now expose actual source-row identities, exact stored ordinals,
typed endpoints and lifetime/unknown values accessibly. Source/corroborating batch
switches cannot relabel cached originals. Approved profiles give read-only intake
guidance with their real bindings. Source text/digests never assert native device
authenticity. Existing API routes, schema032, roles, RLS, profile review, quarantine,
collector behavior and census semantics stay intact. Makefile and Dockerfile build
the finite tool; neither installs/enables a privileged service.

## Executed evidence

| Scope | Result |
| --- | --- |
| Capture parser/engine/security formats |102 final race pass events/2 explicit native opt-in skips, scoped vet; earlier final fuzz509,450 executions and four capture-package compilation targets pass. [Capture report](TOPOLOGY-NATIVE-CAPTURE-BACKEND.md) preserves scope and source identities. |
| Durable delivery/config/CLI |120 frozen race pass events/zero skips, vet, CLI build/help,572 source/archive identities and8 artifact hashes independently pass; whole-archive and limited pending corruption/security/restart/HTTPS failures exercised. [Delivery report](TOPOLOGY-NATIVE-DELIVERY.md). |
| Root frozen component integration |142 race pass events/2 explicit native-prerequisite skips. Those two tests are executed separately in the real isolated packet phase below. |
| Real AF_PACKET in owned user/network namespace |Three native tests/zero skips pass: namespace descriptor denials, synthetic LLDP/CDP provenance/finite capture, selected-protocol/cancellation behavior. Dedicated veth ncapture0/npeer0; no shared-interface acquisition or device write. |
| Actual API and restricted PostgreSQL17.12/schema032 |Two race tests/zero skips pass. Synthetic Ethernet parser→durable restart→actual HTTPS→normalized original/SQL graph; lost/malformed replies, credential rotation/reread, exact retries and profile revocation exercised. Changed TTL0 retains a second original while updating one stale neighbor row. |
| Root independent evidence |602 current source/archive identities and13 artifact hashes match; native/API named outcomes, source freeze, command exits and owned cleanup pass with zero deltas. [Independent result](../../artifacts/verification/topology-native-integration-20261117/installed002-independent.json). |
| Console fixtures |19 scoped units/type/build and20 browser cases pass,855 captured inputs/44 build files/22 artifact hashes independently verified. Includes exact selected/corroborating rows, unknown/zero lifetime, malformed originals, escaped text, delayed batch switching and keyboard/mobile axe. [Frontend report](TOPOLOGY-NATIVE-FRONTEND.md). |
| Actual console PostgreSQL/HTTPS/React |Normal/race each7 browser phases/22 actual API reads with zero page/API/blocked/axe failures;1,462 frozen inputs/44 build files/33 artifact hashes pass. Frontend-owned current inputs agree; later capture-test/delivery-streaming deltas outside the UI runtime scope remain explicit. |
| Current project command |`make verify` exits0: frontend typecheck/256 unit passes/no skips/build; full Go vet/default `go test ./... -count=1` passes; Python443 tests/134 explicit prerequisite skips; all binaries including the new CLI build. Default Go output does not enumerate optional live skips and is not installed qualification. Existing961.62kB bundle warning remains. [Command/log](../../artifacts/verification/topology-native-integration-20261117/make-verify001.json). |

Root positive lab command (finished, do not poll or repeat without a new reason):

```bash
python3 scripts/run-neighbor-capture-lab.py --run --go /home/maverick/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.26.10.linux-amd64/bin/go --evidence artifacts/verification/topology-native-integration-20261117/installed002
python3 artifacts/verification/topology-native-integration-20261117/verify-native-evidence.py
```

[Frozen lab/commands](../../artifacts/verification/topology-native-integration-20261117/installed002/lab.json)
and [source archive](../../artifacts/verification/topology-native-integration-20261117/installed002/source.tar.gz)
retain actual identities. Independent verification reads the archive without
extracting it. Private lab credentials/spools are not published. Owned network
namespaces and PostgreSQL are closed; no production deployment/migration or
credential/device change occurred. The runtime image was not built/run here;
Go build evidence does not certify container capabilities or commissioning.
The additional CGO-disabled CLI build matching the Dockerfile mode exits0;
[command/binary identity](../../artifacts/verification/topology-native-integration-20261117/cli-cgo0-build001.json)
records its exact result. Container startup/capability qualification remains open.

## Retained failures and limits

Root memory001/002 failed spool initialization with a group-writable temporary
fixture parent. Explicit0700 fixture protection fixed it; production file checks
remain strict. Memory003 passed the earlier slice; memory004 race passes stable
row/withdrawal integration. Installed001 failed both native guards before any
test transmission because reading another user's `/proc/1/ns/net` was denied.
Installed002 uses an inherited actual baseline namespace FD opened before unshare:
kernel nsfs/type checks and different inode/device are mandatory, alongside UID
mapping and exact interface census. Tests deny same/wrong/invalid descriptors.
No isolation check was disabled. All failed runs and their cleanup remain retained.
Frontend earlier theme-transition sampling/timeout and corrected row-switching
checks keep separate source/result evidence; no contrast/security test was removed.

Kernel queue drops are not measured; counters are not a lossless capture SLA.
Delivered Ethernet originals do not reconstruct physical FCS/offloaded tags.
Only selected admitted frames are preserved; other input is not acknowledged.
LLDP/CDP spoofing, host administrator compromise and missing advertisements remain
uncertainty. Signed distribution/upgrades, central collector fleet/loss health,
local spool retention/holds/host-loss backup qualification, actual vendor/device
estates, remote SNMP/MIB acquisition, Windows/macOS tool operation and full
ARP/FDB/cable/circuit/VLAN/dependency topology remain open.

NET-004/NET-008 catalogue source flags are now partial; original requirements and
unchecked full acceptance remain preserved. Generated catalogue consistency is
still blocked by the seven missing historical artifacts under MASTER-EVIDENCE-001;
the master crosswalk reflects current editable source without inventing evidence.
HA/fencing/capacity/RPO/RTO, newer physical hold/ledger/multistore recovery and
independent operator/screen-reader/security/production acceptance remain open.

Next local task: implement measured Linux AF_PACKET kernel-drop/receive accounting
with explicit unsupported/unknown states and meaningful isolated saturation tests
under NET-004/TEL-004; preserve exact originals/receipts and capture admission
bounds. Then extend read-only SNMP/MIB collection only through approved target/
credential policies. Actual commissioned devices require their real permitted
endpoints and accountable qualification; do not fabricate them.
