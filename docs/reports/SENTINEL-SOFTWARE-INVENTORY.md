# Native software inventory integration evidence

15 November 2026. **Implementation: IMPLEMENTED. Verification: PASSED for the
declared inventory/component/installed/recovery/API/frontend scope. Qualification:
PILOT_VALIDATED for the bounded native-process/mTLS/PostgreSQL inventory workflow.**
Complete native/Linux/platform release and coordinated multi-store recovery remain
UNQUALIFIED. The broad repository race run is incomplete and failed; it is not
included in passing verification. ENG-002 remains IN_PROGRESS.

## Delivered behavior

The optional approved dpkg collector reads the actual local status database with
bounded no-follow regular-file/source-generation checks. Exact versions, multiarch
identity and complete/partial/unavailable coverage enter `aether/sentinel-record/v1`
originals through a separately provisioned encrypted events queue. The queue shares
the stable native producer, has its own persistent sequence and deletes only on
an exact matching receipt. Identity/configuration transitions preserve retained
originals and quiesce the producer. Independent typed backoff prevents healthy
numeric deliveries from accelerating failed typed retries.

Migration **029** adds immutable typed receipts, software snapshots and reviewed
publication pointers, forced RLS, scoped FKs, current authority/version/order fences,
and deferred receipt/snapshot and review/pointer commit constraints. Current schema,
runtime grants, checkpoint compatibility and complete-ledger recovery guards advance
together. Admission retains encrypted original fsync before SQL receipt/snapshot/
audit commit; failures retain a retryable orphan. Current collector disable,
revocation, scope change and unauthorized capture deny admission without dropping
queued evidence.

The existing React Sentinel panel mounts real summary/detail/publication APIs.
Publication requires a current lead/admin different from both configuration actors,
an expected version and a reason. Exact lost-reply reconciliation is scoped to the
same actor/reason/version/current pointer. Initial complete metadata lists added
observations with no prior basis. Only complete newer same-scope snapshots support
added/changed/absent comparison; partial/unavailable/changed scopes never invent
removal. Backend authorization remains decisive.

[ADR-017](../decisions/SENTINEL_TYPED_SOFTWARE_INVENTORY.md),
[implementation plan](../plans/SENTINEL-TYPED-SOFTWARE-INVENTORY.md),
[operation/storage/recovery contract](../sentinel/SOFTWARE-INVENTORY.md) and
[collector details](../sentinel/SOFTWARE-INVENTORY-COLLECTOR.md) retain bounds and
limitations. The product remains deterministic and AI-free.

## Installed evidence

Final [installed005](../../artifacts/verification/sentinel-software-installed-029-005.json)
and its [event log](../../artifacts/verification/sentinel-software-installed-029-005.jsonl)
pass one required test, zero failures/skips, unchanged frozen source, Go/runner exit0.
The runner builds the actual child executable from that frozen backend and records
its SHA256. It uses genuine TLS1.3/mTLS and a PostgreSQL17 runtime role proven
non-owner/non-superuser/non-BYPASSRLS. The API is an embedded HTTPS test listener;
no production or standalone deployment is implied.

The separate native process observed **2,039 actual host dpkg packages**. A deliberate
receipt SQL fault left an exact encrypted central orphan and one retained endpoint
ciphertext. During a six-second fault window, typed retry attempts remained bounded
while multiple real numeric samples continued to commit. SIGKILL/reaping, central
journal reopen and child restart replayed the same event/producer/sequence/hash;
the accepted receipt acknowledged the retained item. Graceful shutdown also reaped
the child. Current fixture resources/databases/roles were removed; the shared lab
was preserved.

The test rejects reused sequences with a different event, capture before certificate
validity, self-review by either configuration actor, detached publication and detached
receipt commits, changed publication retry reason, older replacement, partial
publication, site authority removal, unscoped/foreign workspace reads, immutable
receipt/history writes, disabled current scope and revoked identity. Revocation and
collector disable preserve inspectable original evidence. Current-schema readiness
and idempotent migration replay pass.

**Delta/partial/older snapshots are explicitly synthetic fixtures.** Their changed
version `9:99.0~explicit-fixture` and one removed observation test deterministic
comparison only. No host package was installed, removed or modified. The first
snapshot and numeric collection are actual host reads. Synthetic browser data never
reaches an installation.

## Executed checks

Environment: Linux, Go1.26.10, PostgreSQL17 isolated loopback55489 lab, actual
GnuPG/AES256, Node24.16.0 and Chromium157. Workspace-local Go cache/tmp and private
credential subprocess environment. Source base `f832b43` plus preserved shared
uncommitted changes; source manifests, rather than HEAD alone, identify tested code.

| Check | Actual result and retained evidence |
| --- | --- |
| Complete native library races | [native002](../../artifacts/verification/sentinel-software-native-regression-029-002.json): 213 passed test/subtest events, zero failures/skips; actual2039-package independent dpkg-query comparison enabled |
| Scoped native/platform races | [platform002](../../artifacts/verification/sentinel-software-platform-regression-029-002.json): 19 pass events, zero failures, eight external skips excluded |
| Corrected fixture/typed/workload races | [corrective001](../../artifacts/verification/sentinel-software-corrective-029-001.json): 25 pass events, zero failures/skips |
| Real installed process/API/SQL | [installed005](../../artifacts/verification/sentinel-software-installed-029-005.json): one required pass, zero failures/skips, actual frozen child binary and unchanged source |
| Schema029 archive/encrypt/independent-key restore | [recovery001](../../artifacts/verification/sentinel-software-recovery-029-001.json): 19 pass events, zero failures/skips; exact generated/native/typed receipt/snapshot/publication metadata and sequence9007199254740993 preserved |
| Additive028→029 preservation/replay | [upgrade002](../../artifacts/verification/sentinel-software-upgrade-029-002.log): one real standalone PostgreSQL check passes; existing workspace/metric balances/capture-authority function preserved and complete guards advanced |
| Current schema replay/fingerprint/older quota bridge | [schema001](../../artifacts/verification/sentinel-software-schema-029-001.log): three real standalone PostgreSQL checks pass |
| API contract | [api002](../../artifacts/verification/sentinel-software-api-029-003.log): 23 checks pass, zero skips; software helper retained alongside concurrent recover-issuance API |
| Frontend regressions | [final frontend](../../artifacts/verification/sentinel-software-frontend-final-029-001.json): source hashes unchanged; 177 tests pass, zero failures/skips; explicit TypeScript check exits0 |
| Hydrated software component | [browser](../../artifacts/verification/sentinel-software/browser.json): 17 intercepted offline cases pass, including320/420/1100px, scope changes, independent publication, empty/loading/error and lost-reply behavior |
| Frontend build | [final build](../../artifacts/verification/sentinel-software-frontend-final-029-001-build.log): TypeScript/Vite exit0; existing bundle-size warning retained |
| Backend static/build | [vet002](../../artifacts/verification/sentinel-software-vet-029-002.log) and [build002](../../artifacts/verification/sentinel-software-backend-build-029-002.log): complete frozen installed005 backend vet/build exit0 |

Platform002's eight skips are: separate log PostgreSQL receipts, two expiry cases,
native/VM installed projection, enrolled logs/actual VL, renewal/actual VM+VL,
approved expired lost-issuance recovery, and typed inventory installed acceptance.
Only the last is covered here by installed005; the other seven retain their separate
reports/qualification and are not passing by inheritance. Schema standalone checks
do not qualify live RLS; installed005 proves its own non-owner RLS behavior.

The schema029 recovery fixture adds retained typed receipt/snapshot/publication rows
to the existing PostgreSQL exported-snapshot archive and genuine encrypted independent-
key restore. References/hashes/credentials are explicitly unusable SQL fixtures;
no real package/original-key/endpoint-key restoration is claimed. Immutable restored
typed provenance rejects tamper. Prior schema028 archive evidence remains historical.

## Failed and incomplete checks

Attempts001/002 component checks hit concurrent missing platform helper definitions.
Component003 had an unauthenticated GET fixture; component004 expected403 instead
of the existing401 current-identity rejection. Corrective001 passes those corrected
cases. Installed001 failed test compilation; installed002 expected409 instead of
the existing412 conflict response. Installed003/004/005 pass, with004/005 adding the
stronger retry/numeric-progress/site/capture-time/sequence negatives.

[Broad race001](../../artifacts/verification/sentinel-software-regression-029-001.json)
retains 767 pass events, two failed tests, eleven skips and the platform's default
ten-minute timeout. The outer runner exited143 before writing its normal result;
its recovered report makes no source-before continuity claim. This is **FAILED and
incomplete**, not full backend verification. The frozen runner omitted the external
example YAML; a report SQL fixture used a nonexistent workspace and failed its cursor
FK before exercising isolation. The corrected runner preserves required examples,
and the fixture now seeds a real foreign workspace in its own disposable database.
Corrective001 and native002 prove these corrections. Full remaining platform races
need an appropriately budgeted follow-up; the timeout establishes no specific paging
defect by itself.

Upgrade001 failed an ambiguous SQL assertion variable and is retained; upgrade002
qualifies the corrected check. All historical attempts and raw logs remain intact.
No security setting was disabled to obtain a pass.

## Reproduction, source identities and remaining work

[The qualification runner](../../scripts/run-sentinel-software-qualification.py)
creates unique frozen snapshots, writes source identities before execution, bounds
Go tests to five minutes, builds the exact native child and records real outcomes.
It refuses existing evidence. Database modes require explicit disposable-lab scope
and a passwordless literal-loopback `noc_acceptance_lab` URL. Password files must
be private, owned, no-follow regular files; their content is never recorded.

```bash
python3 scripts/run-sentinel-software-qualification.py \
  --mode installed --name software-installed-next \
  --disposable-lab \
  --admin-url 'postgres://noc_build_admin@127.0.0.1:55489/noc_acceptance_lab?sslmode=disable&connect_timeout=5' \
  --password-file /path/to/private/lab-password
```

Put the documented Go toolchain on PATH or use `--go /absolute/path/to/go`.
The same runner supports `native`, `platform` and `recovery` modes; native requires
no database. Read PostgreSQL/GnuPG prerequisites before database modes. No live
estate target, production deployment, production credential change or destructive
production migration is authorized by this runner.

[Aggregate hashes and source manifests](../../artifacts/verification/sentinel-software-final-029-001.json)
pin exact artifacts/archives and current relevant source identities. Frozen installed
and corrective source archives preserve tested code; later shared-tree edits do not
inherit qualification. The standalone frontend/API artifacts have their own source
identities and are separate from installed process qualification.

Blocker: **NONE for continued safe implementation.** Full Linux/platform gates remain
open: other package managers/held-package scope, batching/retention reclamation,
typed FIM/security/container/database/hardware/network families, supported resource/
fleet/long-offline/ENOSPC/EDQUOT/inode/power/host-loss failures, signed packages/
updates/rollback, coordinated actual authority/endpoint/original/store-key restore,
HA/PITR/RPO/RTO and independent production acceptance. Concurrent approved identity
recovery work remains independently owned and qualified. Next native task: define
typed read-only FIM observations and approved policy/review integration using this
existing record/receipt architecture, while preserving the separate storage/fleet
and full-regression gates.


Final [documentation/contract/archive check](../../artifacts/verification/sentinel-software-doc-check-029-001.json)
passes453 local links,29 artifact pins, two complete source archive/manifest comparisons,
1,432 API references and183 unique operations. The isolated Sentinel software generator
matches the retained API alongside certificate recovery. Final frontend check/test/build
source hashes are unchanged. Subsequent unrelated shared operator/alert-health source
changes are listed in the aggregate and do not inherit installed005 qualification.
