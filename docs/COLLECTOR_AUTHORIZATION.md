# Signed collector host authorization and current claims

B-41 now includes retained authority snapshots, separate Ed25519 sealing/verification, managed host challenges and a current one-use API claim. [Evidence](../artifacts/verification/collector-authority-020.json) separates cryptographic/domain tests, process/filesystem fixtures and a real offline CLI from unqualified HTTPS/PostgreSQL/service-user operation. The separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now consumes a fresh claim under the same managed locks and preserves exact originals. Selected unchanged native replay is now [staged behind the fence](COLLECTOR_SELECTED_REPLAY.md); [local release/reblocking](COLLECTOR_LOCAL_RELEASE.md) now has exact repair-bound process and installed managed-spool evidence. [Original-preserving backout](COLLECTOR_BACKOUT.md) now uses separate exact original/current evidence, independent approval and a fresh claim while keeping both fences. Postbackout reconciliation/restart and actual API/store delivery remain unfinished. The standalone commands described here preserve the host restart fence and do not repair or resume a collector.

The [repair approval workflow](COLLECTOR_REPAIR.md) remains authoritative for the plan, independent loss acceptance and separate release review. The [managed host path](COLLECTOR_HOST_FENCING.md) supplies scoped local leases and restart control. A valid signature authenticates an exact snapshot; it does not establish that its actors, configuration or approval remain current. A separate API claim checks those facts at use time.

## Trust and supported scope

Provision one independently reviewed Ed25519 public key on the API and host. Keep its private key with the separate signer. API configuration uses `NOC_COLLECTOR_REPAIR_PUBLIC_KEY_FILE` and `NOC_COLLECTOR_REPAIR_PUBLIC_KEY_ID`; the ID is SHA256 of the raw 32-byte Ed25519 public key, rather than the PEM file. The configured key must match that ID at startup. Absent signing trust disables these routes with 503. Public-key rotation currently requires a coordinated API restart and host configuration update; production key custody/rotation is unqualified.

The host also requires an independently reviewed verifier executable SHA256, signed-envelope SHA256, installation UUID, workspace UUID, HTTPS API origin and CA. These identities must come from the installation's commissioning/custody records. A key ID copied from an untrusted signed envelope is insufficient. Session cookie/CSRF values reside in a private 0600 file, never command-line arguments or retained receipts. Public keys, CA files and executables must exclude group/other write permissions; the host rejects symlinked ancestors and hardlinked/nonregular inputs.

Build the matching CLI with the supported Go 1.26 toolchain:

```bash
cd backend
go build -buildvcs=false -trimpath -o /path/to/reviewed/nocctl ./cmd/nocctl
chmod 0755 /path/to/reviewed/nocctl
sha256sum /path/to/reviewed/nocctl
```

Review and retain the source/build identity independently. The host executes the hashed open ELF inode and copies bounded authorization/key bytes to a private temporary directory for verification. The verifier receives CPU/address-space/output bounds and a 12-second wait. Signature verification grants no execution or release permission by itself.

## Challenge, capture and signature

1. Fence central admission and the managed collector. Preserve the original configuration/WAL and the selected private `fence-observation-UUID.json`. The approved plan's `local_fence_sha256` must bind the exact bytes of that observation. Complete the existing independent plan/loss review.
2. Create a managed challenge with the same operating identity, configuration and control root. The tool holds both locks, checks the observation's collector/repair/nonce/boot/configuration binding and verifies the reviewed Telegraf binary/version. It records an immutable `challenge-UUID.json` with a five-minute deadline, exact fence/report/configuration/binary hashes, boot identity and lock device/inodes.
3. Capture current API authority for that challenge. The returned source binds installation/schema, current connector version/generation, definition/profile/site/asset, active credential fingerprint/generation, exact plan/challenge bytes and current proposer/approver/release authority. Capture is persisted with the connector/audit/cursor commit. A matching retry returns the same original snapshot/deadline.
4. Independently review the retained source SHA256, then seal its original bytes with the separate signer. The source expires within five minutes and no later than the host challenge or approval. An expired, ambiguous, incomplete, substituted or mismatched source cannot be sealed/verified. Signing preserves exact plan/challenge strings and uses a domain-separated envelope, payload digest and key ID.

```bash
python3 scripts/collector-authority.py challenge \
  --config /etc/telegraf/telegraf.conf --collector COLLECTOR_UUID \
  --revision APPROVED_DEFINITION_SHA256 --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control \
  --binary /usr/bin/telegraf --binary-sha256 REVIEWED_TELEGRAF_SHA256 \
  --fence-nonce RETAINED_NONCE --fence-observation fence-observation-UUID.json \
  --purpose quarantine
```

Use the returned `challenge_json` string verbatim, or read the retained control file without changing its bytes. The printed wrapper also includes its SHA256 and file name. Release challenges use `--purpose release`; they require the separately committed central release and its independent current reviewer for the API source. Obtain a fresh retained fence observation for the same repair/nonce. Release signs that current observation separately from the immutable executed plan and report; quarantine retains equality with the original plan observation. A release challenge or claim does not remove the local fence.

```bash
nocctl collector-repair-seal \
  --input /path/to/private/authority-source.json --expected-sha256 REVIEWED_SOURCE_SHA256 \
  --key /path/to/separate/private-ed25519.pem \
  --output /path/to/private/new-signed-authorization.json

nocctl collector-repair-verify \
  --input /path/to/private/signed-authorization.json --expected-sha256 SIGNED_SHA256 \
  --key /path/to/trusted/public-ed25519.pem --key-id INDEPENDENT_KEY_ID \
  --output /path/to/private/new-verification.json
```

The verification output explicitly sets `current_authority_claim_required=true`. It is an inspection result, not a reusable execution receipt. The signer must finish within the existing deadlines; a new signature cannot extend the source's approval/challenge validity.

## Current claim and retained local outcome

`claim` verifies the signed artifact, then reacquires the managed locks and compares the retained challenge/fence/report/configuration/binary/boot/lock identities. It publishes a private durable claim intent **before** contacting the API. HTTPS hostname/certificate validation uses the independently configured CA/origin; redirects and proxy inheritance are disabled. Responses are bounded at 64 KiB. A separate HTTP worker has a 12-second parent wait, bounded CPU/address-space/output and explicit kill/reap on timeout, covering DNS, TLS and slowly delivered headers/body. Individual network timeouts and a checked read budget add rejection inside that process. This is local process containment, not live network qualification.

The API reauthenticates after reading the body and rechecks current workspace/site/actor and retained proposer/approver/executor/release-reviewer eligibility inside the workspace transaction. Current definition/profile/asset/site, active credential fingerprint/generation, installation, source/repair version/generation, plan/approval state and deadlines must still match. The claim consumes the authority once with the host's nonce. Concurrent distinct-nonce claims have one winner. A same-nonce retry rechecks current facts and returns the original decision only while its original deadline remains valid; it never renews the decision.

The decision expires within 30 seconds and no later than the signed source. This is a bounded authorization decision at claim time, not instantaneous distributed revocation after the claim. Any eventual executor must validate current local evidence and complete its authorized operation within the decision/deadline contract. A saved receipt or old verification output cannot authorize a later operation.

The host verifies response actor, authority/repair/operation/challenge/envelope/nonce/version and deadline bindings, rechecks its live locks and records a private immutable `authorization-claim-UUID.json`. An already recorded local claim cannot be claimed again. A lost or rejected response leaves the intent and fence intact; a retry uses the same nonce. A successful server claim followed by local failure remains uncertain and requires investigation. Do not switch nonces or capture a new authority to mask it. The API refuses reauthorization of an unresolved claimed operation; release remains a distinct operation after its execution report.

```bash
python3 scripts/collector-authority.py claim \
  --config /etc/telegraf/telegraf.conf --collector COLLECTOR_UUID \
  --revision APPROVED_DEFINITION_SHA256 --configuration-sha256 CONFIGURATION_SHA256 \
  --control-root /var/lib/telegraf-noc/control \
  --binary /usr/bin/telegraf --binary-sha256 REVIEWED_TELEGRAF_SHA256 \
  --fence-observation fence-observation-UUID.json \
  --authorization /path/to/private/signed-authorization.json --authorization-sha256 SIGNED_SHA256 \
  --verifier /path/to/reviewed/nocctl --verifier-sha256 VERIFIER_SHA256 \
  --public-key /path/to/trusted/public-ed25519.pem --key-id INDEPENDENT_KEY_ID \
  --api-origin https://noc.example --ca /path/to/trusted/ca.pem \
  --session-file /path/to/private/operator-session.json \
  --workspace WORKSPACE_UUID --installation INSTALLATION_UUID
```

The session file has exactly `session_cookie` and `csrf_token` string fields containing the actual operator session values. Obtain them through the installation's approved session/credential handling procedure. Do not put them into plan/challenge files or command arguments. The API requires the claim actor to match the authority source's requester; a different operator needs a different current source/review flow.

Claim output retains `host_execution_status=not_started`, `local_fence_release_status=not_performed` and `service_recovery_status=unverified`. Archive/selection hashes and execution reports still bind operator-provided evidence; this claim tool does not inspect the corresponding archive/selection or prove a repair. The eventual executor must validate those exact retained files before changing a spool. The standalone claim supplies authorization controls. Use the separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) directly for its supported local operation; a saved standalone claim receipt cannot authorize later execution. The [selected native executor](COLLECTOR_SELECTED_REPLAY.md) now stages exact approved replay frames; [local release/reblocking](COLLECTOR_LOCAL_RELEASE.md) now uses its fresh independent claim and real repair lineage. Full spool rollback and live API/store delivery remain unfinished. The host restart fence remains in place.

## API contracts

Both endpoints are `POST /api/v1/workspaces/{ws}/connectors/{id}/collector-repair-{suffix}` with CSRF/session, current `If-Match` and an exact 64 KiB maximum body. No query fields or null/non-string body fields are accepted. Responses are sources/claims, rather than whole connector records; their current metadata also appears in `collector_repair.host_authorization` and `host_claim`.

| Suffix | Required body fields | Result |
| --- | --- | --- |
| `authority` | `operation`, `repair_id`, `plan_sha256`, `challenge_json` | Retained unsigned source with `source_version` and original deadline |
| `claim` | `signed_json`, `signed_sha256`, `claim_nonce` | One-use decision with original `valid_until`, source/connector versions and explicit host uncertainty |

`quarantine` requires an approved fenced episode without a reported execution. `release` requires the reported execution and separately committed central release; only that current independent release reviewer may request/claim its source. No-change cancellation is outside this signed host contract. All records use the existing schema 020 connector JSON/audit/member/credential/workspace locking; no migration or additional signing private key is introduced into the API.

## Evidence and remaining work

Go tests cover signature/domain/hash/shape/clock/plan/challenge/release guards, current actor and credential/profile/approval/installation changes, capture/claim retries, concurrent claims and post-body authentication. Python fixtures execute the real offline Ed25519 CLI while testing retained managed locks, exact local bindings, changed evidence, uncertain delivery/retry, duplicate local use and response/header/origin guards. Their API transport is an explicit double and their managed binary is a small ELF fixture; they are not HTTPS, Telegraf, SQL or production qualification.

The separate [quarantine-all executor](COLLECTOR_QUARANTINE.md) now retains original native files through an atomic directory exchange. The [selected native executor](COLLECTOR_SELECTED_REPLAY.md) also stages approved unchanged frames, with installed replay compatibility proven only on an isolated copy. The separate [local release executor](COLLECTOR_LOCAL_RELEASE.md) now binds the real journal/originals, preserves the archived fence and has installed actual managed-spool replay evidence under test authority. Independent consumed-claim review retains old claims and requires a fresh source. Continue with actual API/store delivery, containment, full spool backout and custody/holds. Enforced quotas, actual oldest queued age and sustained drainage, installed PostgreSQL/RLS/identity/HTTPS/key-custody, systemd/reboot/power-loss and the full operator workflow remain open. All full-scope TEL-003/TEL-020 acceptance remains unqualified.

13 November consumed-backout retry increment: exact local expired-claim/current-layout evidence now supports separate independent API claim review and a fresh signed replacement source. Complete old source/claim/review history and the permanent release block remain intact; new claim and cached retries recheck reviewer eligibility. Host execution rejects changed original/current/evidence before claim and exchange, including consumed claims with no backout intent. [Runbook](COLLECTOR_BACKOUT.md), [evidence](../artifacts/verification/collector-backout-retry-020.json). Postbackout reconciliation/restart, expired approval/unclaimed-source renewal, custody/holds, quotas and live recovery acceptance remain unfinished; B-41/TEL-003/TEL-020 stay partial and unqualified.
