# Signed retention checkpoints and recovery inspection

17 November current schema032 extension: new captures use payload schema2 with
required `topology_connectors`, the complete sorted connector/site/state/profile
census with explicit empty arrays. Full immutable profile definitions and legal
proposal/approval/revocation histories are included; connectors/profiles/history
count toward the same20,000 records/16MiB complete-capture bound. Referenced actors
retain signed membership identity hashes. Offline Source/Envelope schema1 and
signing domain remain unchanged. Legacy payload schema1 bytes/signatures remain
readable but cannot establish current governance of a profile-bearing restore.
[ADR-037](decisions/TOPOLOGY_PROFILE_RECOVERY.md) defines exact owner-only quarantined
import, original preservation, compatibility and rollback. The historical
schema020/021 finding below is superseded by [current schema admission](RECOVERY_SCHEMA_COMPATIBILITY.md).

Implementation 0.1.0 · schemas 018–020 · partial F-031/F-044. The platform now captures a complete bounded retention source, signs it offline with separately provisioned Ed25519 trust, verifies it against an independently expected digest and produces a read-only recovery plan. Schema 019 adds durable installation quarantine and restrictive access application; see [recovery quarantine](RECOVERY_QUARANTINE.md). Schema 020 adds [deletion/control reconciliation](RECOVERY_EVIDENCE.md). Operational release, protected external storage, full workspace removal and complete backup/PITR recovery remain implementation and qualification work. See [build status](BUILD_STATUS.md).

## Capture and custody

A currently active whole-workspace administrator creates the source through:

`POST /api/v1/workspaces/{ws}/retention/checkpoints`

Body: `{"reason":"Current recovery evidence after reviewed cleanup"}`. Session authentication, CSRF and optional durable `Idempotency-Key` apply. The capture lock freezes workspace lifecycle/enrollment, current member identities and workspace domain commits while the source is read. It takes the workspace lock before identity locks. The source and access audit commit with the mutation cache. No signing key is held by the API.

The source contains the persistent installation UUID, database schema, capture ID/time/actor/reason, source UI cursor, workspace/floor metadata, complete current memberships with active/role/site/identity fingerprints, credential active flags, retention policies, legal holds, cleanup runs with exact manifests, control history and deletion ledger. Membership fingerprints bind user ID to the immutable issuer/subject pair without exporting either value. Credential tokens/hashes, passwords, sessions, CSRF/OIDC state, raw inventory bodies and arbitrary top-level control fields are excluded. Legal reasons and control history remain sensitive organizational evidence.

The source is limited to **20,000 total records and 16 MiB**. An incomplete history/ledger, malformed proof, unknown nested evidence or an exceeded budget fails the whole capture; the platform never labels a sample a complete recovery checkpoint. The current format is a bounded checkpoint and requires future streaming/partition work for larger retained estates.

The capture ID is `payload.capture_id`. A whole-workspace administrator or auditor can reread it with:

`GET /api/v1/workspaces/{ws}/retention/checkpoints/{id}`

Download checks current authority and records access. Capture and download work for suspended/archived retained workspaces. Ordinary operators and site-limited roles cannot access this workspace-wide source. Cached retries preserve the original capture and time; create a new request identity to obtain a new source after a change.

`installation_identity` is created once by schema 018. It is retained in backups and binds checkpoints to that installation. Runtime accounts cannot change it. Earlier-schema backups do not provide this identity and are not accepted by this recovery inspector. A migration-generated identity on an unrelated restore is not evidence that it belongs to the original installation.

## Offline signing and independent verification

Move the captured source to an approved local signing host through the installation's custody process. Record the source fingerprint and verify its provenance before signing. Keep the private key outside API/worker runtime access. Existing `nocctl bundle-keygen` can create an Ed25519 key pair; provision distinct evidence and release-signing keys through independent trust channels.

```bash
bin/nocctl bundle-keygen --private evidence-private.pem --public evidence-trusted-public.pem
bin/nocctl evidence-seal --source retained-source.json --key evidence-private.pem --output retained-checkpoint.json
```

`evidence-seal` requires a private PKCS#8 Ed25519 PEM key with no group/other permissions. It validates the complete source before signing and publishes a new `0600` file through a synchronized temporary file and exclusive hard link. It never overwrites an existing destination. Evidence reads reject a symlink at the final path and bound regular-file size.

The command reports the SHA-256 of the exact signed checkpoint bytes. Preserve that digest in independently protected custody alongside the trusted public key, workspace/installation/capture identity and expected current checkpoint. Preserve both checkpoint and trusted digest after relevant cleanup, hold, access or lifecycle changes; a prior checkpoint cannot describe later revocations. Automatic archive publication, lag monitoring and proof of WORM/immutable storage remain unimplemented.

```bash
bin/nocctl evidence-verify --checkpoint retained-checkpoint.json --key evidence-trusted-public.pem --expected-sha256 CURRENT_CUSTODIED_CHECKPOINT_SHA256
```

Verification requires the independently expected checkpoint digest. A public key bundled with the source is not selected automatically. The checkpoint signature uses a separate `noc/evidence-checkpoint/v1` context binding kind, key fingerprint, signing time and canonical payload digest. The verifier rejects wrong keys/digests, signature or payload tampering, duplicate JSON keys, unknown typed/record fields, future capture/signing clocks, unsupported schema, invalid original review intervals, duplicate/missing sequence entries, missing policies/run/ledger evidence and inconsistent counts/hash provenance.

A valid old signature alone does not establish that the artifact is current. The expected digest must come from current protected custody. File modification time is not used as that authority. The signer authenticates reviewed bytes and key context; it does not prove that the source database, observations or human narratives were truthful. A signed ordinary local file still requires protected storage and monitored custody.

## Read-only recovery plan

Restore into an isolated target and retain access controls while inspection occurs. Use a separately controlled database-owner identity through `NOC_RECOVERY_URL` or its `_FILE` form. API runtime credentials cannot select this commissioning path.

```bash
bin/nocctl recovery-plan --checkpoint retained-checkpoint.json --key evidence-trusted-public.pem --expected-sha256 CURRENT_CUSTODIED_CHECKPOINT_SHA256 --output recovery-review.json
```

The CLI first verifies the checkpoint, then reads the target in a **read-only repeatable-read** transaction. It checks the schema, persistent installation UUID and workspace. It reads positive membership/credential/control metadata, only the exact prior-deletion batch keys and only the held target IDs named by the verified checkpoint. It does not export restored raw payloads or credentials. Metadata bounds fail the inspection rather than hiding rows.

The deterministic plan identifies:

| Finding | Proposed action or blocker |
| --- | --- |
| Restored batch matches the authenticated prior deletion proof | Reapply that original inventory body compaction |
| Batch absent from this backup | Record absence; no fabricated body or snapshot |
| Batch already compacted by the matching run | Record already-applied state |
| Changed payload hash, connector, count or compaction run | Block reconciliation |
| Restored deletion ledger differs from the checkpoint prefix | Block reconciliation |
| Target contains newer/uncaptured controls or a later UI cursor | Block reconciliation |
| Active target workspace | Block operational resumption workflow |
| Current protective hold points to missing restored content | Block reconciliation and preserve the signed proof |
| Restored membership absent/inactive under the current baseline or reuses a user ID with a different identity | Propose membership revocation |
| Restored role/site permissions exceed the current baseline | Propose the permission intersection |
| Restored connector token still active | Propose revocation before explicit recommissioning |

Role/site intersection never expands restored authority or invents a new membership. Disjoint nonempty site scopes revoke membership rather than turning an empty intersection into whole-workspace access. Incomparable roles retain only common read authority. Restored source credentials are proposed for revocation, including credentials whose current baseline was active; fresh explicit recommissioning is still needed to prevent stale credential reuse.

The output declares `mode=dry_run_only` and `apply_supported=false`. A compatible plan proves only that the inspected metadata passes those checks. **No payloads, memberships, credentials, holds or ledgers are changed.** It does not authorize startup or prove restoration. The CLI exits 2 after publishing a plan containing blockers; malformed trust/domain/inspection failures publish no plan. It writes no checkpoints or access audit into the inspected database because that transaction is read-only.

Schema 019 implements durable installation quarantine, restored session/OIDC/credential revocation and atomic restrictive access reconciliation with exact signed-byte retention. Use [the quarantine workflow](RECOVERY_QUARANTINE.md). Schema 020 implements [atomic compaction/control/ledger reconciliation](RECOVERY_EVIDENCE.md); independent review/release and qualification remain necessary. F-044 is incomplete. A normal-state backup still requires explicit isolated recovery quarantine before runtime startup.

## Verification and remaining qualification

Nine evidence/recovery-plan Go race cases cover separate key/digest trust, context/payload tampering, duplicate keys, complete history/ledger provenance, canonical round trips, bounds/exact numeric proofs, exclusive private publication, symlink rejection, deterministic nonmutating plans, site/role/identity revocations, wrong domains, changed payloads, active/newer targets, missing holds, already-applied/absent batches and duplicate restored ledger entries.

Four platform cases cover complete capture of real domain cleanup proofs, positive projection, independent signing, retained download, concurrent mutation retry, changed-content conflict, revoked scope, source failure rollback and inactive admin/auditor boundaries. PostgreSQL standalone checks cover persistent identity, forced policy catalog, capture authority locks, local shape/identity and append-only grants. These do not prove live concurrent pgx/session locking, separate-host custody, restore execution or enterprise storage qualification. See [retention controls](RETENTION_AND_HOLDS.md) and [deployment recovery requirements](DEPLOYMENT_AND_SECURITY.md).
