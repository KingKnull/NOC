# Recovery quarantine and access reconciliation

14 November compatibility check: the current migration set ends at 021, while Go backup/recovery checks still require 020 and updated SQL gates require 021. The workflow below describes its original schema-020 scope and cannot qualify current-schema recovery. See the [compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) before using these procedures.

Implementation 0.1.0 · schema 019 · partial F-031/F-044. Recovery now has a durable installation-wide fence and atomic restrictive membership reconciliation. Inventory deletion replay, policy/hold/ledger reconciliation, verified backup provenance, PITR and independent operational release remain incomplete. **There is no supported recovery-release command.** See [signed checkpoints](PROTECTED_EVIDENCE.md) and [build status](BUILD_STATUS.md).

## Isolate before starting recovery

Restore into a separate isolated PostgreSQL installation. Stop application and worker processes, disconnect paging/source delivery, retain the restored installation identity, and protect the current checkpoint/public-key/digest through independent custody. The application cannot discover that an arbitrary database was restored: a backup predating the recovery fence must be quarantined explicitly before starting runtime processes. A stored normal-state row is not restore provenance.

Schema 019 adds the fence and a membership revocation flag; schema 020 adds evidence reconciliation. Checkpoints from schemas 018/019/020 use an explicitly supported additive metadata bridge to a migrated schema 020 target; earlier and future versions are rejected. Migrations do not manufacture missing installation identity or establish backup origin.

Configure the separately controlled owner connection with `NOC_RECOVERY_URL_FILE` (or the direct environment variable). This is never an API runtime credential. Do not reconnect the restored system until reconciliation and independent qualification are complete.

## Enter durable quarantine

```bash
bin/nocctl recovery-quarantine --checkpoint retained-checkpoint.json --key evidence-trusted-public.pem --expected-sha256 CURRENT_CUSTODIED_CHECKPOINT_SHA256 --reason "Isolated recovery exercise"
```

The CLI verifies the exact independently expected digest, signature and payload before connecting. The database function requires the trusted database owner, persistent installation UUID, an existing checkpoint workspace and exact schema 020 migration set. An unrelated installation is rejected.

One transaction locks the installation fence before any workspace locks, drains admitted domain commits and paging requests, then:

| Control | Applied behavior |
| --- | --- |
| Installation fence | Persist `quarantined`, recovery identity, initial workspace/checkpoint binding and receipt |
| Workspace lifecycle | Suspend every active workspace with retained lifecycle/audit evidence; retain existing suspended/archived states |
| Restored sessions | Delete all installation sessions |
| OIDC sign-in state | Delete all pending installation login state |
| Connector credentials | Revoke every active restored token, including other workspaces |
| Event jobs | Return every unfinished job to pending, clear owner/lease, increment generation; retain accepted source receipts |
| Paging intents | Cancel unfinished/restored gateway-accepted intents and increment generation; retain original delivery evidence |

Normal domain transactions retain a shared fence lock before their workspace/cursor locks. Gateway dispatch retains that lock through its bounded request, without a workspace/cursor lock; quarantine waits for admitted gateway I/O to finish. Cancellation cannot undo delivery that occurred before quarantine or withdraw a request accepted by an external gateway. Isolated-host commissioning remains required.

The operation returns a durable JSON receipt to stdout. Repeating the initial installation/workspace/checkpoint binding returns the original receipt and counts; changing that binding fails. A changed retry reason does not rewrite the first reason. Failure rolls back the whole quarantine transaction. Receipt and recovery state commit together.

API/worker startup refuses a quarantined installation. An already running API returns `503 recovery_quarantined` for operational requests and readiness. Process liveness and the independently authenticated metadata metrics endpoint remain available. Missing/unreadable fence metadata fails closed. Normal workspace transitions, retention mutation/capture functions, membership enrollment, session/OIDC creation and credential activation cannot bypass the fence. Runtime roles cannot modify the fence or fabricate recovery receipts.

## Inspect and reconcile access

`recovery-plan` remains read-only and declares `apply_supported=false`; it never applies a saved plan file. Inspect the quarantined database against independently held current evidence:

```bash
bin/nocctl recovery-plan --checkpoint retained-checkpoint.json --key evidence-trusted-public.pem --expected-sha256 CURRENT_CUSTODIED_CHECKPOINT_SHA256 --output recovery-review.json
bin/nocctl recovery-access --checkpoint retained-checkpoint.json --key evidence-trusted-public.pem --expected-sha256 CURRENT_CUSTODIED_CHECKPOINT_SHA256 --reason "Reviewed current access baseline"
```

`recovery-access` requires the existing matching installation quarantine. The initial workspace must use its original quarantine checkpoint. Other workspaces require their own current independently verified checkpoint from the same installation. It re-inspects the target inside a serializable transaction, locks the installation/workspace/member cohort, builds a fresh deterministic plan, and refuses any blocker. A supplied plan file never authorizes mutation.

The transaction revokes restored memberships absent/inactive in the current baseline or bound to a reused user identity. It restricts surviving role/site authority to the intersection. It creates no new memberships, grants no extra authority and never reactivates a revoked membership. Disjoint nonempty sites revoke access; they do not turn into global access. Incomparable roles retain common read authority only.

Membership revocation sets `memberships.active=false`, preserving foreign keys and historical ownership. Session membership projection, paging/directory authority and reviewed lifecycle/retention capture/administration checks exclude revoked memberships. Explicit enrollment can reactivate a member only outside quarantine, through the normal commissioning path.

The same transaction revokes all remaining sessions/OIDC state/active credentials again, retains the exact signed checkpoint bytes and fingerprint-bound source/plan, inserts one append-only workspace access receipt and audit record, and leaves the installation fence unchanged. The carried byte artifact has a database SHA-256 check and can be verified again against independent trust. Database-owner recovery access is audited through receipts, not through a browser session.

A successful receipt declares `state=access_reconciled`, `evidence_reconciled=false` and `release_supported=false`. Retrying the same workspace/checkpoint returns its original receipt. A different checkpoint for that already reconciled workspace fails; retries do not silently replace carried evidence or reapply privileges. Concurrent serializable conflicts require retry. A failed access phase leaves the previously committed quarantine in place.

## Remaining recovery work

This access phase carries protective evidence and proposed deletion actions. Schema 020 adds [atomic retention/control/ledger reconciliation and original inventory deletion replay](RECOVERY_EVIDENCE.md). It does not prove complete held content/backup provenance or authorize operational release. The fence has no implemented release transition; the supported workflow ends with the system quarantined. Do not manually clear it as a substitute for independent release.

Complete recovery needs qualification of the implemented historical deletion/hold/floor/control/ledger reconciliation, all-workspace completeness, verified backup/PITR provenance and separate reviewed release. Protected external custody, keys and identity backups, independent host failure exercises, live pgx/concurrent gateway qualification and capacity/storage measurements remain required.

## Verification

Go harness checks cover running API/auth/domain fencing, worker leases/coverage/routing/paging denial, changed/fabricated verification provenance, exact carried bytes and the explicit schema bridge. PostgreSQL standalone checks exercise atomic whole-installation revocation, unchanged retry, wrong identity/digest denial, partial-failure rollback, active-member authority, normal activation/token/sign-in rejection and runtime privileges. Standalone mode does not prove live RLS filtering or interprocess lock ordering.

A disposable live pgx test covers actual quarantine/access application, newer-target rollback, authority intersections, preserved membership relations, retry, signed carried-byte verification and continued activation denial. It is explicitly skipped without `NOC_TEST_ADMIN_URL`. Its existence is not a claim that it passed. See [the verification record](../artifacts/verification/summary.json).
