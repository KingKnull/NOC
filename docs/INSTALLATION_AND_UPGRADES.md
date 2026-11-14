# Installation, offline upgrades and local administration

Status: proposed v0.2 · 3 November 2026

## Delivery contract

Ship the NOC suite for one qualified Ubuntu Server LTS host profile first, with VM and physical-host compatibility recorded. Operators use the local browser endpoint. Every supported release includes a full-install bundle and a qualified incremental update path.

The organization supplies approved base-OS installation/patch media or an internal package mirror. The application release bundles required OCI images, compiled administration CLI, UI assets, migrations, configuration templates and documentation. No runtime package fetch, remote CDN, hosted sign-in or online activation is required.

## Release bundle contents

```text
release-manifest.json
release-manifest.signature
nocctl/<architecture>/nocctl
images/<component>.oci.tar
configuration/templates/
migrations/
host-profiles/
checksums/
sbom/
licenses/
docs/install/ upgrade/ rollback/ recovery/
```

The manifest records release/build identity, architecture, minimum host/runtime versions, component/image/CLI hashes, schema compatibility, installed-version upgrade paths, required free space, trust/key IDs, backup requirements and known limitations. Hash verification detects corruption; signature verification against an independently trusted key authenticates the manifest.

Distribute signing trust through an approved administrative channel. A key included only inside an untrusted bundle is not sufficient trust. Support offline key rotation/revocation through signed policy with independently provisioned recovery trust; keep rollback behavior and previously compromised keys explicit.

## Planned `nocctl` command surface

The full production command surface below remains planned. The current CLI implements `status`, `doctor`, `support-export`, `migrate`, `workspace-create`, `workspace-info`, `workspace-transition`, `member-enroll`, `backup`, `bundle-keygen`, `bundle-seal` and `bundle-verify`; exact usage is in [DEVELOPMENT.md](DEVELOPMENT.md) and [LOCAL_DIAGNOSTICS.md](LOCAL_DIAGNOSTICS.md). Doctor/export use fixed bounded probes and metadata, not arbitrary installation logs. Current bundles use `manifest.json` and `manifest.sig` and verify file integrity/signatures; the complete compatibility/trust/update contract below is still required.

| Operation | Required behavior |
| --- | --- |
| `preflight` | Check host/architecture, local DNS/time/CA, disk/IOPS budget, ports, runtime and supported upgrade path |
| `bundle verify` | Verify signature/trust, manifest hashes, notices and component compatibility before import |
| `install` | Import verified images, configure services and create initial deployment metadata with restartable steps |
| `configure` | Validate local endpoints/policies; store secret references rather than print secret values |
| `node enroll` | Explicitly approve node identity/role/network scope and issue time-bounded enrollment material |
| `status` / `doctor` | Show local node/component health, coverage/dependency checks and safe remediation guidance |
| `backup` / `restore verify` | Execute approved backup/isolated restoration checks with ownership and evidence |
| `upgrade plan` / `upgrade apply` | Verify compatibility/space/backups, stage approved migration and controlled service rollout |
| `rollback plan` | Declare application/schema compatibility and exact recovery actions before rollback |
| `support export` | Produce bounded redacted diagnostics locally; no automatic upload |

Administrative operations require host/application authority, audited invocation and a defined lock/fencing mechanism to prevent competing installers/upgraders.

## First installation

1. Provision approved hosts/networks/storage and record power/virtualization failure domains.
2. Prepare local DNS, internal time source, CA trust and required base-OS/runtime packages from approved media/mirrors.
3. Verify the release signature/hashes on the administrative host before importing images.
4. Run host/network/storage preflight; select lab, pilot or redundant production profile.
5. Initialize local identity/vault/recovery material with one-time administrator enrollment; prohibit shared/default production passwords.
6. Install the release's database/application services and configure restricted runtime credentials, local HTTPS and backup targets. Redis is required only if that release implements and qualifies a Redis role; current Compose includes none.
7. Set up ordinary operator/admin accounts, MFA and optional AD/LDAP mapping; separate emergency identities and recovery keys.
8. Enroll approved monitoring/site connectors and gateways, configure local schedules, and test failure/recovery/acknowledgement.
9. Run isolation, offline, artifact and backup smoke checks, then retain installation evidence and ownership.

Keep production secrets out of `.env.example`, shell history, diagnostics and screenshots. Recovery keys/material are separately secured and tested. Collector/node enrollment uses approval and short-lived tokens; node possession alone does not grant arbitrary management targets.

## Upgrade sequence

Record installed release/schema/components and verify the qualified path. Review release notes, policy/configuration diffs, dependency versions and backups. Reserve disk for images, migration working space and WAL; staged upgrades must not fill the database volume.

Stage the same signed artifact in the disconnected test environment first. Use expand/migrate/contract schema changes and restartable checkpointed backfills. Upgrade one application replica at a time where versions are compatible, monitor health/queue/SLIs, and maintain fenced worker generations. Identity/vault/NMS/base-OS upgrades have their own compatibility and recovery plans.

Require a recorded go/no-go after representative sign-in, alert/incident actions, local paging, stream reconnect and archival checks. Preserve the previous qualified artifact, migration evidence and audit. Never pull mutable `latest` images during an upgrade.

## Rollback and repair

Application rollback is allowed only while the schema/configuration remain compatible. Irreversible migrations require a preapproved recovery point and isolated restore plan. Rolling back the database can lose newer data and repeat network side effects; reconcile incidents/outbox/gateway state before reopening traffic.

Do not restore individual nodes with stale credentials/leases into a live cluster without re-enrollment and fencing. Repair commands validate ownership and current generation. A failed update leaves a visible local status, checkpoint, diagnostic record and supported retry/recovery path.

## Offline acceptance

With external internet blocked, perform full installation from approved media; local sign-in/MFA; asset import; firing/recovery/incident handling; configured local notification/acknowledgement; handover; backup verification; node diagnostics; signed update; compatible rollback; and redacted support export. Inspect network attempts and browser assets to prove no hidden online dependency.

Test gateway dependencies separately: cellular/voice hardware can use carrier infrastructure, and a WAN-disconnected site may need buffering. Internet independence does not imply operation without local power, LAN, storage or every notification path.

Schemas 018–020 provide signed evidence capture/plans, durable quarantine, restrictive access reconciliation and exact original inventory/control/hold/ledger replay. The CLI also implements [signed logical snapshot/installation manifests and read-only restore inspection](BACKUP_AND_RESTORE_PROOFS.md), plus [encrypted storage/key recovery](ENCRYPTED_BACKUP_STORAGE.md). These require independent current digest/key custody. Genuine encryption/live restore, protected custody, complete held-content recovery, PITR and independent operational release remain qualification/implementation gates; see [protected evidence](PROTECTED_EVIDENCE.md).

[Complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) now captures all supported raw tables against current signed checkpoints in the exported snapshot. [Recovery review format 3](RECOVERY_REVIEW.md) requires its separately signed backup/inspection origins and the exact original pre-quarantine inspection. Missing/fabricated content provenance and legacy reviews are rejected. The content-preservation increment introduced no migration; old review artifacts require genuine recapture through the complete procedure. The current migration set ends at 021, and the [Go/SQL compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) must be resolved before current-schema recapture can pass. The installation remains quarantined; live held recovery, original mutable-history preservation, custody, PITR/external dependencies and release remain unfinished.

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) is now mandatory in recovery review format 3. Capture/fresh check require `NOC_REFERENCE_URL_FILE` for a second isolated complete reference restore, verify its full signed snapshot in the same read-only transaction, compare exact original rows with permitted recovery transformations and retain raw audit/lifecycle/receipt prefixes. Standalone SQL and bounded metadata/CLI checks pass; actual pgx/restore/encryption/custody/PITR/external dependencies, release and measured recovery objectives remain unqualified. Earlier format-1/2 review artifacts require genuine recapture through this procedure. This increment introduced no migration; the current migration set ends at 021 and the [Go/SQL recovery compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) remains open.
