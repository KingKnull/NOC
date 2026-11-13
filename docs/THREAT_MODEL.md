# Threat model and assurance

Status: proposed v0.2 · 3 November 2026

## Assets and trust boundaries

Protect device credentials and privileged management paths, local identities/session material, workspace-scoped operational records, deployment/signing/recovery keys, telemetry/evidence and safe control of changes. The NOC can reach sensitive infrastructure, so an application compromise has operational impact even when it is locally hosted.

Trust boundaries include operator browser → HTTPS/API; identity/directory → session/membership; collector/NMS → event ingestion; API/workers → database/vault; worker → paging/storage/management targets; administrator → nodes/installer; and release media → artifact verification. Local infrastructure ownership is explicit.

The host root, database superuser and vault/key administrators remain highly trusted. RLS and object prefixes reduce application-path mistakes but do not make these administrators unable to access data. Separate identities, network controls, protected audit copies and approved dedicated profiles address that trust.

## Abuse-case register

| ID | Abuse/failure | Required control | Verification |
| --- | --- | --- | --- |
| T-01 | User guesses another workspace's resource/export/cursor | Membership/scopes/audiences, composite references, RLS and authorized objects/streams | AC-01–AC-04, AC-14 |
| T-02 | SQL injection or compromised runtime changes RLS context | Parameterized SQL, bounded query surfaces, least privilege, runtime/host hardening and incident containment | AC-02, AC-31; review residual full-runtime compromise |
| T-03 | Connector forges ownership/workspace or floods intake | Credential binding, immutable mappings, validation, byte/event/backlog limits and fair scheduling | AC-05, AC-15, AC-18 |
| T-04 | Configured URL reaches metadata, vault or unapproved management target | Approved destination/protocol/network allowlist, redirect/DNS-resolution controls and egress firewall | AC-31 |
| T-05 | Forged/replayed login, gateway callback or stale session | Trusted issuer/PKCE/state/nonce, session/CSRF controls, machine signatures/nonces and revocation | AC-04, AC-13, AC-31 |
| T-06 | Engineer approves own maintenance/support privilege | Separate requester/recipient/approver, exact scope/expiry and immutable approval audit | AC-03, AC-26, AC-27 |
| T-07 | Markdown/upload/export delivers script or formula injection | Sanitized rendering, type/size/depth bounds, quarantine/scan, authorized downloads and safe CSV | AC-16, AC-17, AC-31 |
| T-08 | Stale worker repeats changes after lease takeover | Conditional generation/expiry fencing, stable side-effect IDs and ambiguous-result repair | AC-08, AC-25 |
| T-09 | Tampered/offline release compromises the NOC | Independently trusted manifest signature, digest/compatibility verification, controlled keys/SBOM and staged upgrade | AC-21, AC-30, AC-35 |
| T-10 | Logs/support bundle leak credentials or restricted evidence | Structured redaction, bounded scope, explicit local export and no automatic transmission | AC-17, AC-31, AC-35 |
| T-11 | Backup/evidence alteration or shared restore revives revoked access | Checksums/protected manifests, separated archive powers/keys, hold/deletion ledger and isolated restoration | AC-19, AC-36 |
| T-12 | Privileged diagnostics becomes arbitrary network execution | Local bastion/gateway, target/action allowlists, ephemeral vault access, approval, session logging and stop controls | AC-43 |

Destination validation must address redirects and DNS rebinding; a string-prefix hostname check is insufficient. Internal RFC1918 destinations are legitimate only when explicitly approved for that connector. Metadata/loopback/vault/admin destinations are not general diagnostic targets.

## Identity and privileged access

Use local OIDC/MFA and verified issuer/subject. Explicitly approve AD/LDAP group-to-role mappings; default unmatched identities receive no operational scope. Mutation and support-grant permissions cannot be expanded by request fields.

Emergency accounts use local approved custody, narrow scopes, monitored invocation and retrospective review. Recovery through the administrative host does not create an unprotected network backdoor. Privileged sessions in v1 have named actor, exact target/purpose, deadline, approval where required and recorded/audited activity according to policy.

## Signing and supply chain

Build from pinned dependencies; produce an SBOM and notices; scan source/dependencies/images in a controlled build environment. Sign the release manifest and verify all included artifact hashes on-site before installation. Record builder/source identity and reproducibility/provenance evidence. Offline operators can verify trust without reaching a remote service.

Key rotation and revoked-compromised keys need a tested recovery trust path. Approved upgrade compatibility is part of the manifest. Signature validity does not establish that a release is functionally safe; staging, migrations and acceptance tests remain required.

## Evidence integrity and data handling

Audit critical actions in the same transaction as state changes, then protect copies outside ordinary application write/delete permissions. Evidence has checksum, source/time, actor/policy context and protected manifest. Corrective records append. A signed manifest authenticates the signer/key context; it does not prove the original observation was truthful.

Local records retain operational/restricted audience. Legal holds and deletion/revocation survive retention and recovery. Optional AI retrieval and telemetry queries enforce the same authorization at source and presentation. Export/support diagnostics run locally with bounded fields, size and redaction.

## Release security gate

Review the supported host/network profile, threat controls, negative authorization suite, source/credential redaction, artifact trust, offline installation and restore. Keep abuse fixtures and evidence associated with requirements. No unresolved isolation, unbounded privileged-execution, credential exposure or critical integrity defect passes production acceptance.
