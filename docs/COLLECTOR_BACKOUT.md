# Original-preserving collector backout

[collector-backout.py](../scripts/collector-backout.py) restores the exact preserved original spool under a separate current signed backout claim. One Linux atomic directory exchange retains both directory identities: the original becomes active, and the **actual reviewed current spool**, including supported recovery artifacts, occupies the retained sibling. The managed restart fence remains unchanged. [Current verification](../artifacts/verification/collector-backout-retry-020.json) includes filesystem interruption/rejection tests and installed Telegraf after managed selected replay with test keys and an API claim double. B-41 and TEL-003/TEL-020 remain incomplete and unqualified.

## Prepare exact evidence

Stop the managed collector and obtain exclusive coordination/lease locks through the managed host workflow. After a prior local release, first use the [release abort/reblocking operation](COLLECTOR_LOCAL_RELEASE.md) to restore the exact original fence. Backout refuses a pending release intent. It cannot stop a running lease holder or retract delivered metrics.

Retain the completed original all/selected quarantine plan, journal, report, full original archive and complete ordered record selection. The original directory must still match those native bytes and its original inode. The current active directory must be the original exchange's replacement inode; it may now contain different bytes after collector replay. Do not substitute the earlier staged replacement snapshot for current evidence.

Create two new private artifacts outside the managed spool parent and control namespace:

```sh
python3 scripts/collector-backout.py plan \
  --config "$REVIEWED_CONFIG" --collector "$COLLECTOR_ID" \
  --revision "$DEFINITION_SHA256" --configuration-sha256 "$CONFIGURATION_SHA256" \
  --control-root "$CONTROL_ROOT" --fence-nonce "$FENCE_NONCE" \
  --quarantine-authority-id "$QUARANTINE_AUTHORITY_ID" \
  --archive "$REVIEWED_ARCHIVE" --selection "$REVIEWED_SELECTION" \
  --current-snapshot "$NEW_CURRENT_SNAPSHOT" --output "$NEW_BACKOUT_PLAN" \
  --custody-reference "$RESTORATION_CUSTODY_REFERENCE"
```

The current snapshot is a bounded raw inventory, not a decode, repair or replay decision. Supported entries are private regular files, with safe bounded names, beneath private immediate output directories on the same filesystem. Links, nested directories, public files, changed content/membership/identities and budget violations are rejected. Recovery artifacts such as `.START` files can be preserved without claiming they are replayable. Limits include 1,024 files, 64 MiB of raw current content and a 60-second inspection budget; individual filesystem syscalls may stall. Snapshot input/control reads are limited to 1 MiB. Artifact creation refuses overwrite.

## Independent central review and host execution

The API supplies six scoped POST actions at `/api/v1/workspaces/{ws}/connectors/{id}/collector-repair-backout-{action}`. Use current session/CSRF/If-Match and exact string fields; see [OpenAPI](../api/openapi.json).

1. `propose`: `repair_id`, exact `plan_json`, `reason`. Proposal increments the repair generation and fences admission, including requests already past an external-store write. It retains the original repair proposal, report and claim history.
2. `approve`: `repair_id`, `plan_sha256`, `restoration_acceptance`. A separate current lead/admin reviews restoration of **every original record**, including rejected or already-delivered records. Approval lasts at most one hour and grants no restart or delivery authority.
3. Refresh the same managed fence observation and create a host challenge with `--purpose backout`, using [collector-authority.py](COLLECTOR_AUTHORIZATION.md). `authority` receives `repair_id`, `plan_sha256`, `challenge_json` and returns a separate source bound to current installation, credentials, profile, site, actors, original evidence and current snapshot.
4. Seal that source separately using the current pinned `nocctl` and approved Ed25519 trust. Do not consume it with a standalone claim. Execute the local backout directly:

```sh
python3 scripts/collector-backout.py backout \
  --config "$REVIEWED_CONFIG" --collector "$COLLECTOR_ID" \
  --revision "$DEFINITION_SHA256" --configuration-sha256 "$CONFIGURATION_SHA256" \
  --control-root "$CONTROL_ROOT" \
  --archive "$REVIEWED_ARCHIVE" --selection "$REVIEWED_SELECTION" \
  --current-snapshot "$NEW_CURRENT_SNAPSHOT" \
  --authorization "$SIGNED_BACKOUT" --authorization-sha256 "$SIGNED_BACKOUT_SHA256" \
  --verifier "$REVIEWED_NOCCTL" --verifier-sha256 "$NOCCTL_SHA256" \
  --public-key "$TRUSTED_PUBLIC_KEY" --key-id "$TRUSTED_KEY_ID" \
  --binary "$REVIEWED_TELEGRAF" --binary-sha256 "$TELEGRAF_SHA256" \
  --fence-observation "$CURRENT_OBSERVATION_NAME" \
  --api-origin "$NOC_HTTPS_ORIGIN" --ca "$TRUSTED_CA" --session-file "$PRIVATE_SESSION_FILE" \
  --workspace "$WORKSPACE_ID" --installation "$INSTALLATION_ID"
```

The executor verifies exact original/current bytes and evidence before contacting the claim API. The API rechecks current proposer/reviewer, credentials, source version/generation and installation. A source lasts at most five minutes; a nonrenewable one-use claim lasts at most thirty seconds. The executor consumes it under the same locks and rechecks both trees before the exchange. Changed evidence after claim consumes authority without authorizing a later retry. Historical quarantine/release signatures grant no backout power.

5. `report`: `repair_id`, `plan_sha256`, `report_sha256`, `report_evidence`. Retain the hash of the actual private host completion file after inspection. Central reporting records `verification_status=operator_report_only`; it keeps admission fenced and does not certify local execution or recovery. The contextual repair console implements proposal, independent approval, inspected report and expired-claim review as described below.

## Contextual operator console

Open the current disk-buffered collector and expand **Restore preserved originals under fences**. After the original repair execution report exists, an engineer can upload the exact private backout plan, review its original/current evidence and custody reference, enter a reason and explicitly accept the remaining uncertainty. The proposal sends the unchanged UTF-8 file text. A different current lead/admin can inspect both exact retained plans and independently approve full-original restoration. After a backout proposal, the old repair reset/rebind/release controls are unavailable.

The console checks workspace/site/collector/configuration/credential binding, exact original plan and consumed quarantine-claim provenance, SHA256 hashes, distinct safe inode identities and bounded UTF-8 custody. It shows the original/current evidence together, retains exact plan disclosures and identifies approval/source/claim expiry. A captured claim is explicitly distinct from completed host execution. The backend still checks current memberships, installation, signing trust and optimistic version; the console cannot establish current host custody or spool integrity.

After local execution and read-only inspection, the claim requester can record the private completion file's SHA256 and decision evidence. An expired consumed claim can instead receive independent review: upload the exact local retry-proof file, at most 4,000 UTF-8 bytes, while the original approval remains current. The console checks the proof against the retained current source/claim/plan and hashes the prior claim using Go's map key ordering. The reviewer differs from both requester and original executor. Recorded reports/reviews retain `operator_report_only`; retry review permits only a fresh capture, independently signed source and new host claim.

File reads and drafts are discarded when connector version, actor or review permissions change. Duplicate submissions are held synchronously. An unverified save result retains the draft and holds further submissions until a fresh collector read. There are no console controls for source capture, signing, claim consumption, spool exchange, fence removal or restart. Expired approval/unclaimed-source renewal and postbackout reconciliation/restart remain unfinished.

[Console verification](../artifacts/verification/collector-backout-console-020.json) records strict TypeScript/build, frontend/markup and real httptest API-record/Go-hash checks separately from installed qualification. The hydrated file/crypto/permission/submission fixture is prepared with `node scripts/smoke-collector-backout-console.mjs --prepare`; native Chromium execution is unavailable in the current sandbox (`EPERM`). Browser/keyboard/mobile/accessibility and live host/API/database identity qualification remain open.

## Interruption and inspection

Before exchange, synchronized signed-source/current-snapshot/intent records and a durable backout block are published. That block supersedes the old local repair-release executor even if backout later fails. The commit is `renameat2(RENAME_EXCHANGE)` between the active and retained directory names, followed by parent sync and verification of both trees. The exact active fence stays in place.

SIGKILL before exchange leaves the current spool active; SIGKILL after exchange leaves originals active. Both versions remain retained in either case. Postcommit sync failure or deadline uncertainty produces no successful completion, even when the namespace exchange is observable. Preserve all files and inspect commitment rather than repeating the claim:

```sh
python3 scripts/collector-backout.py inspect \
  --config "$REVIEWED_CONFIG" --collector "$COLLECTOR_ID" \
  --revision "$DEFINITION_SHA256" --configuration-sha256 "$CONFIGURATION_SHA256" \
  --control-root "$CONTROL_ROOT" --authority-id "$BACKOUT_AUTHORITY_ID" \
  --archive "$REVIEWED_ARCHIVE" --selection "$REVIEWED_SELECTION"
```

Inspection requires current locks, exact fence/evidence/control lineage and both inode/content mappings. It reports `backout_not_observed` or `backout_commit_observed`, mutates nothing and resumes no claim. Inspection relies on trusted private retained state; it is not fresh API authorization or independent signature verification. Missing/corrupt/linked evidence and changed spools cannot certify a backout. A committed mapping with no durable backout block fails closed. Power-loss durability remains unqualified.

## Review and retry an expired consumed attempt

An observed **current uncommitted layout** can now receive a separate review and fresh execution claim. This does not reuse the old claim. Keep the original/current spool, old signature, full snapshot, receipts, intents and permanent backout block. Both fences must remain in place. A committed layout cannot qualify for this retry.

After the old claim expires, generate exact local evidence using its original signed envelope and the original current snapshot:

```sh
python3 scripts/collector-backout.py retry-proof \
  --config "$REVIEWED_CONFIG" --collector "$COLLECTOR_ID" \
  --revision "$DEFINITION_SHA256" --configuration-sha256 "$CONFIGURATION_SHA256" \
  --control-root "$CONTROL_ROOT" \
  --archive "$REVIEWED_ARCHIVE" --selection "$REVIEWED_SELECTION" \
  --authorization "$PREVIOUS_SIGNED_BACKOUT" --current-snapshot "$NEW_CURRENT_SNAPSHOT" \
  --output "$NEW_RETRY_EVIDENCE"
```

This command holds both locks, checks the exact original/current bytes and inode layout, verifies the retained expired claim's binding to the previously verified envelope and checks any permanent block lineage. It can inspect a claim consumed **before any backout intent was written**. It retains the prior source privately and creates a new private external evidence file without overwriting data. It does not verify a fresh signature, contact the API, resume a claim, modify either spool or authorize restart. Current namespace evidence cannot clear delivered/rejected records or establish past power-loss history.

A current independent lead/admin may POST `collector-repair-backout-claim-review` with current CSRF/If-Match and exact string fields: `repair_id`, `plan_sha256`, old `authority_id`, old `claim_nonce`, the exact file text as `evidence_json`, and its SHA256 as `evidence_sha256`. The reviewer must differ from the requester and original executor. Evidence must follow claim expiry and be at most one hour old. The original backout approval must still be unexpired, and all actors, credentials, installation and original plan must remain current. The result explicitly says `operator_report_only` and `fresh_backout_capture_only`; the API has no independent host observation.

Create a fresh `backout` challenge, capture a replacement source, seal it separately and execute the earlier `backout` command with the new signature **and** `--retry-evidence "$NEW_RETRY_EVIDENCE"`. The unchanged original plan and the exact review/evidence are bound in the optional non-null `backout_retry` source field. Install matching API/nocctl/host scripts: old verifiers reject this extension. No standalone claim should be consumed first.

Capture archives complete old source/claim/review records in a bounded 100-attempt history. It does not delete one-use evidence. The retry reviewer remains an authority prerequisite for replacement capture, claim and cached same-nonce retries. Changed proof, receipt, source, snapshot or current spool is rejected locally before claim and rechecked before exchange; a changed receipt after new claim consumes authority without exchanging spools. The first permanent block remains intact, and each execution receives its own immutable attempt block/intent. Inspection recognizes the new committed mapping without repointing the old block or resuming old authority.

A review permits one new capture; same-challenge retrieval returns its unchanged current source. It does not renew a subsequently expired unclaimed replacement source, extend approval, clear a malformed history or renew an old claim. Another consumed attempt requires a new expired-claim observation and independent review. Approval renewal after expiry, postbackout reconciliation and restart remain unfinished.

## Remaining acceptance

This operation grants `restore_original_keep_fenced`, with duplicate delivery and service recovery explicitly unverified. Both central admission and managed restart remain blocked; old central release/refresh cannot reuse loss approval after a backout proposal. Consumed-backout review/retry now has the separate controls above. Postbackout reconciliation, a fresh authorized restart path, approval/source renewal after expiry, retention/holds and cleanup remain unfinished. Do not manually remove the backout block or reset one-use records.

The current installed exercise interrupts backout before exchange, retains its expired claim and uses a separately signed reviewed retry with actual Telegraf 1.40.3 native originals/current data after selected replay, a real decoder and Ed25519 CLI, test keys, a doubled API claim and an exec sink. It verifies complete original restoration, unchanged displaced current files, both directory identities and managed restart blocking. It does not qualify real HTTPS/PostgreSQL/RLS/identity/VictoriaMetrics/device delivery, duplicate/rejected-record handling, service-user/systemd/reboot, power loss, key custody, quotas, live backlog/drain limits or independently verified service recovery. Configuration rollout rollback is a separate unfinished capability.
