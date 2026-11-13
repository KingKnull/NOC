# Managed collector release and restart blocking

B-41 includes [collector-release.py](../scripts/collector-release.py), which releases a repaired managed collector only under a **fresh signed current API claim**. It verifies the exact completed quarantine report, immutable plan/journal/archive/selection, full retained originals and rebuilt native spool under the same coordination and lease locks. It archives the active fence without changing spool data or starting Telegraf. [Current evidence](../artifacts/verification/collector-local-release-020.json) covers source tests and installed Telegraf resuming the actual managed selected spool with test keys, an API claim double and a fixture sink. Live API/VictoriaMetrics delivery and service recovery remain unqualified; TEL-003/TEL-020 remain partial and B-41 remains incomplete.

## Obtain and execute release authority

Complete the [quarantine workflow](COLLECTOR_QUARANTINE.md) or [selected rebuilding workflow](COLLECTOR_SELECTED_REPLAY.md). Preserve the original spool, archive, exact full selection, quarantine journal, completion report and their hashes. Report the SHA256 of the **actual private completion file** through the existing central execution workflow, then obtain its independent release review. Central admission release and local restart release are separate decisions.

Refresh the managed fence observation for the same repair/nonce, create a `release` challenge, obtain a current release source from `collector-repair-authority`, and separately seal it as described in [collector authorization](COLLECTOR_AUTHORIZATION.md). Release uses a fresh observation while retaining the original executed plan and completion-report hash. The requester must be the current independent central release reviewer. Do not first consume this claim through the standalone `claim` command.

Execute with the exact reviewed identities and paths:

```sh
python3 scripts/collector-release.py release \
  --config "$REVIEWED_CONFIG" --collector "$COLLECTOR_ID" \
  --revision "$DEFINITION_SHA256" --configuration-sha256 "$CONFIGURATION_SHA256" \
  --control-root "$CONTROL_ROOT" --quarantine-authority-id "$QUARANTINE_AUTHORITY_ID" \
  --archive "$REVIEWED_ARCHIVE" --selection "$REVIEWED_SELECTION" \
  --authorization "$SIGNED_RELEASE" --authorization-sha256 "$SIGNED_RELEASE_SHA256" \
  --verifier "$REVIEWED_NOCCTL" --verifier-sha256 "$NOCCTL_SHA256" \
  --public-key "$TRUSTED_PUBLIC_KEY" --key-id "$TRUSTED_KEY_ID" \
  --binary "$REVIEWED_TELEGRAF" --binary-sha256 "$TELEGRAF_SHA256" \
  --fence-observation "$CURRENT_OBSERVATION_NAME" \
  --api-origin "$NOC_HTTPS_ORIGIN" --ca "$TRUSTED_CA" --session-file "$PRIVATE_SESSION_FILE" \
  --workspace "$WORKSPACE_ID" --installation "$INSTALLATION_ID"
```

The quarantine authority ID identifies the original executed exchange; the release authority ID is a new signed source. Changed/missing completion evidence, differing plans, original/replacement tamper, invalid selection or an incomplete exchange are rejected before API contact. After a fresh claim, exact native inspection is repeated before fence commitment. The signed envelope and ready/intent records are retained privately and synchronized first. A saved receipt or inspection cannot resume execution.

## Commit point and interrupted work

The observable commit is Linux `renameat2(RENAME_NOREPLACE)` moving `fence.json` to `released-fence-FENCE_NONCE.json`. The original inode and bytes remain intact. `release-protocol.json` enables restart validation: absence of a fence alone no longer permits a managed launch. A complete current intent/ready/envelope/claim/repair lineage and the exact archived fence are required, together with the released configuration and binary.

An interruption **before** that move retains the active fence and blocks restart. An interruption **after** it may leave a committed release even when no result reached the operator. A failed postcommit sync or observed deadline expiry produces no successful completion report; it does not prove that restart remained blocked. Individual filesystem syscalls can stall and are not forcibly interrupted. The result distinguishes observed commit, completed directory sync and observed deadline timing; storage power-loss durability remains unqualified.

Inspect while the managed collector is stopped:

```sh
python3 scripts/collector-release.py inspect \
  --config "$REVIEWED_CONFIG" --collector "$COLLECTOR_ID" \
  --revision "$DEFINITION_SHA256" --configuration-sha256 "$CONFIGURATION_SHA256" \
  --control-root "$CONTROL_ROOT"
```

`active_fence_retained` and `release_commit_observed` describe current namespace observations, not delivery/recovery or power-loss durability. Inspection takes both locks, changes no data and resumes no claim. An unfenced legacy collector without a release protocol/record cannot produce release evidence. Malformed or missing protocol, intent, ready, signed envelope, claim or repair records fail closed; linked/replaced ready/envelope files and substituted archived fence inodes cannot qualify a restart.

After confirmed release, use the existing managed `run`/service path with the exact released configuration and binary. The release command itself does not launch Telegraf. Once it runs, native spool data may be consumed normally; do not certify the earlier staged bytes as still-current or restore old spool data using release authority. Confirm actual source delivery and independently verified service recovery separately.

## Restore blocking and review a consumed claim

`abort` grants only restoration of restart blocking. Supply the same configuration/control bindings as inspection and `--authority-id "$RELEASE_AUTHORITY_ID"`. It requires the bound local release claim receipt and exclusive locks. If commitment occurred, it checks the original archived fence hash **and inode** before moving that exact fence back. It archives the release intent, retains all original/rebuilt spool data and records whether a prior commit was observed. When an interrupted restoration leaves no durable commit observation, prior commit history remains explicitly unverified (`prior_release_commit_observed=null`); it is never rewritten as proof that release did not occur. This is **not spool rollback**, does not retract delivered metrics and cannot stop an active collector while its lease is held. An abort retry requires its current recorded fence identity.

For another attempt after a consumed release claim, first restore and verify blocking locally. Then a current independent lead/admin, distinct from the original release requester/proposer/executor, may POST `collector-repair-claim-review` with current `If-Match`, CSRF and these exact string fields: `repair_id`, `plan_sha256`, `execution_sha256`, prior `authority_id`, prior `claim_nonce`, `review_evidence`, its exact SHA256 as `review_sha256`, and `local_fence_release_status=not_committed_block_verified`. The old claim must have expired. The API rechecks original actors, credentials, approved definition/profile/site, installation, immutable report/plan and original approval lifetime. Its `verification_status=operator_report_only` explicitly does not prove host blocking.

This review increments the connector version and permits a fresh challenge, capture, signature and one-use claim. The original claim/review remain in bounded histories and audit; they are not erased to reset one-use protection. Reviewer withdrawal also gates fresh claim/cached retry. The local executor still rejects a missing active fence or changed repaired spool, regardless of an operator assertion in the API. Use the exact returned source promptly; renewal after an expired **unclaimed replacement source** is not qualified by this increment. An unfinished or malformed state must be preserved for independent review rather than manually clearing the one-use records.

Later completed repair episodes archive the previous intent under its authority ID while a new active fence exists; previous fences and original spool directories remain preserved. [Original-preserving backout](COLLECTOR_BACKOUT.md) now has a separate exact original/current plan, independent approval and fresh one-use claim; it keeps restart and admission fenced. Postbackout reconciliation/restart and cleanup/holds remain unfinished.

## Trust and qualification boundary

Initial execution independently verifies Ed25519 through the pinned real `nocctl` verifier and obtains a current HTTPS claim. Normal managed restart validates the retained **trusted private control-state lineage**, hashes and inode bindings; it does not reverify Ed25519 or reuse a historical envelope as a fresh API decision. Privileged writers able to rewrite the private namespace, direct collector launches and external spool writers remain outside the managed lock/trust contract. Production service-user separation, key custody and namespace protection still require qualification.

Installed Telegraf 1.40.3 restored/emitted the selected original scalar, tags and nanosecond clock from the actual managed repaired spool, while the full original spool and fence bytes remained preserved. That exercise uses deterministic file input, test signing keys, an API claim double and a successful exec sink. It does not qualify real PostgreSQL/RLS/identity/HTTPS, VictoriaMetrics, devices, paging, sustained backlog/drain/outage limits, service-user/systemd/reboot, power loss, operational custody/holds or independent recovery acceptance. Full spool rollback/backout, enforced quotas and actual live backlog-age measurement remain required.

13 November consumed-backout retry increment: exact local expired-claim/current-layout evidence now supports separate independent API claim review and a fresh signed replacement source. Complete old source/claim/review history and the permanent release block remain intact; new claim and cached retries recheck reviewer eligibility. Host execution rejects changed original/current/evidence before claim and exchange, including consumed claims with no backout intent. [Runbook](COLLECTOR_BACKOUT.md), [evidence](../artifacts/verification/collector-backout-retry-020.json). Postbackout reconciliation/restart, expired approval/unclaimed-source renewal, custody/holds, quotas and live recovery acceptance remain unfinished; B-41/TEL-003/TEL-020 stay partial and unqualified.
