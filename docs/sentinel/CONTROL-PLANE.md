# Native Sentinel control plane

This is the existing Go platform's certificate-bound native endpoint boundary, adopted by [ADR-014](../ARCHITECTURE_DECISIONS.md#adr-014--enrolled-native-endpoint-transport-and-durable-receipts). It preserves existing Telegraf/device collection and the React console. Read [deployment](DEPLOYMENT.md), [native transport/protocol](TRANSPORT.md), and the current source before commissioning an installation. The product remains AI-free.

## Trust and enrollment

Native enrollment uses a separately configured direct TLS1.3 listener. Operator sessions stay on the normal API. No forwarded identity header authenticates an endpoint. Omitting native configuration keeps the feature disabled; partial configuration fails startup. The application loads an independently provisioned issuing CA certificate/private PKCS8 key and storage key. It never generates a CA at startup. Native trust and server TLS trust are separate provisioning decisions; see deployment examples.

An authenticated engineer proposes the exact existing workspace, asset, site name, hostname and initial strict managed YAML. A different current lead/admin reviews and approves those immutable values. Approval returns a random256-bit token once, with a15-minute expiry. PostgreSQL retains only its hash; list/detail/audit records exclude token plaintext and private issuance fields. A repeated approval returns a conflict and cannot reveal that token. If delivery is uncertain, refresh state and create another reviewed proposal when necessary; never assume an undisplayed token can be recovered.

The endpoint submits protocol1, hostname and signed PKCS10 CSR over TLS. The server checks the current proposer/reviewer roles/site access, workspace, asset scope, token expiry and CSR signature/key bounds. It atomically binds a unique agent, native source connector, certificate and initial approved revision. The native source has no Telegraf credential and does not replace an asset's existing source. Client certificates contain exactly `urn:aether:sentinel:agent:<uuid>` and `urn:aether:sentinel:workspace:<uuid>` URI SANs, client-auth usage, a random serial and at most30days' validity, constrained to CA expiry.

An exact token plus canonical CSR/request retry within the original expiry and current authority returns the original active issuance. A different CSR, hostname, scope or inactive/revoked issuance fails; it never creates another agent/certificate. Issuance is serialized with the existing workspace transaction/cursor lock, and schema027 adds composite foreign keys, uniqueness, forced workspace RLS and immutable write fences.

Every native request rechecks the verified TLS chain against configured native trust, exact URI identities, current persisted certificate fingerprint, revocation, expiry, active workspace/site asset and native source binding. No UI visibility or caller-supplied telemetry label establishes authority. The first producer UUID becomes immutable; a different producer is rejected as a clone/replacement claim. This detects differing producer identities; it cannot distinguish two endpoints sharing the same stolen certificate/private key and producer state. Protect endpoint identity directories accordingly.

## Operator API

All operator routes below require the existing session. Mutations also require CSRF and current role/site authorization inside the domain transaction. `ws` and `id` are UUIDs; `site` uses the existing site name. Revisions are canonical positive decimal **strings**, including values larger than JavaScript's exact integer range.

| Method and workspace-relative path | Input | Result and authorization |
| --- | --- | --- |
| `GET /sentinel` | — | `enabled`, bounded `agents`, `enrollments`, `configurations`, limits; scoped read |
| `POST /sentinel/enrollments` | `site`, `asset_id`, `hostname`, `configuration_yaml` | Enrollment proposal; engineer; required `Idempotency-Key` |
| `POST /sentinel/enrollments/{id}/approve` | `{}` | Enrollment plus once-only `enrollment_token` and expiry; distinct lead/admin |
| `GET /sentinel/agents/{id}` | — | Agent plus immutable configuration history; scoped read |
| `POST /sentinel/agents/{id}/revoke` | `reason` | Revoked agent; lead/admin; no certificate resurrection |
| `POST /sentinel/agents/{id}/certificates/{request}/recover-issuance` | `previous_sha256`, `csr_sha256`, `reason` | Current scoped lead/admin approves/audits exact existing valid pending issuance after prior expiry; no new certificate or authority; see [recovery runbook](RENEWAL.md#explicit-recovery-of-a-lost-pending-issuance) |
| `POST /sentinel/agents/{id}/configurations` | `configuration_yaml` | Immutable proposed increasing revision; engineer; required `Idempotency-Key` |
| `POST /sentinel/agents/{id}/configurations/{revision}/approve` | `{}` | Approved revision and desired agent configuration; distinct lead/admin |

Prefix these paths with `/api/v1/workspaces/{ws}`. Proposal idempotency keys are1–128characters: exact repeated intent returns the current record for its original ID; changed payload returns409. Current authorization is rechecked before returning a cached record. Approval tokens are never cached. Initial caps are100retained enrollment proposals and100retained agents per workspace,32configuration records per agent and100000sample receipts per workspace. Capacity failures preserve prior evidence; no API silently deletes or paginates away records to obtain capacity.

## Native protocol and configuration

Enrollment is `POST /api/v1/sentinel/{ws}/enroll` with a bearer enrollment token. The enrolled agent uses `/api/v1/sentinel/{ws}/agents/{id}` with its certificate:

| Path | Behavior |
| --- | --- |
| `POST /heartbeat` | Persist last contact, source observation, producer/boot and bounded queue report; return active state and desired revision/hash |
| `GET /configuration` | Return the current approved managed YAML, decimal revision and canonical hash |
| `POST /configuration/ack` | Validate approved revision/hash and persist endpoint-reported `applied`; echo that exact acknowledgment |
| `POST /samples` | Strict protocol/provenance validation, durable exact original, transactional receipt/audit/cursor; return stable accepted receipt |

Managed YAML excludes control-plane origins/allowlists, trust/private-key paths, identity directories and queue settings. Optional collectors are enabled only by separately reviewed managed configuration. Native receiver admission checks configured collector families, measurement bounds and source provenance. Process command-line collection requires explicit configuration approval; process selection and service-unit identities remain bounded. Probe admission binds approved target IDs, host/protocol/port, resolver/query type where applicable and the known numeric metric/unit names. Local origins/keys/queue cannot be changed through managed configuration.

Desired configuration and endpoint-reported applied configuration are independent. Enrolling or approving a revision does not claim it was applied. A heartbeat is contact evidence, not monitoring coverage, source freshness, service health or recovery proof. Missing observations remain missing. An approved earlier revision may deliver queued samples without rewriting their original configuration identity.

## Originals, receipts and projection

Sample JSON is strict, duplicate/unknown fields are rejected, and the canonical full request is bounded to4MiB. Its event UUID, producer UUID, sequence, collector, captured certificate fingerprint, approved configuration identity and observation time are validated. Exact counters remain canonical decimal strings. Untrusted labels cannot supply workspace/site/asset/source authority.

The sample journal uses an independently provisioned storage key with HKDF purpose `noc/sentinel-sample-journal/v1`, AES-GCM authenticated encryption and scope/event-associated identity. Files/directories are private; readers reject symlinks, FIFOs and unsafe mutable/special files. Interprocess locks, exclusive publication and file/directory `fsync` precede an accepted response. A duplicate event accepts identical canonical content only. Receipt metadata and safe audit/UI change commit in the existing workspace transaction; PostgreSQL stores no unbounded raw sample series.

If SQL fails after the journal has durably published an original, the API returns no success, the endpoint retains its immutable queue head, and an exact retry reuses that original. The orphan is retained. Restarting with the same provisioned storage key preserves access. Wrong keys, scope/content conflicts and ciphertext changes fail closed. The journal bounds records/bytes and retains originals; it has no automatic pruning API. Default provisioning is1GiB/100000records with an8MiB free-space reserve. Supported configuration bounds are8MiB–1TiB and1–100000records. Capacity exhaustion requires reviewed retention/storage planning; expanding space does not prove recoverability.

Receipt state `accepted` means durable original plus committed metadata. A bounded projector uses the existing VictoriaMetrics and shared workspace/source telemetry admission policy. It reserves each attempted batch in PostgreSQL, performs external I/O outside the domain transaction, then commits progress under current authority, generation and lease fences. It distinguishes `indexed`, `retry_pending` and `quarantined` from accepted. A failed/ambiguous write is retryable and does not refund attempted-write capacity. Retries can repeat a time-series write; this is not an exactly-once cross-store transaction. Float64 metrics are a projection and cannot replace the exact encrypted original.

Projection offsets survive restart; leases expire after interrupted work. Revoked, re-scoped, mismatched or unavailable current authority prevents an indexed claim. If authority changes during an external write, that store may have received data before the fenced database commit fails. The receipt remains unconfirmed until subsequent review/retry; no rollback of the external metric store is claimed.

## Qualification and remaining work

[Frozen schema027 native acceptance](../../artifacts/verification/sentinel-native-installed-027-005.json) passed15 test/subtest events without skips, including actual native client/TLS1.3, non-owner PostgreSQL17, SQL-failure orphan/restart/retry and actual VictoriaMetrics1.154.0 query/value verification. The [integration report](../reports/NATIVE-DISCOVERY-INTEGRATION.md) pins that scope and preserves failed attempts. Concurrent certificate history028 extends current source and requires separate validation; this evidence is not a schema028/full recovery proof.

Source/component evidence must identify its exact source revision/hashes and actual commands/outcomes. Tests with fixture identities establish their local scope; they do not qualify a production IdP, endpoint estate, distribution package, certificate-renewal service, complete monitoring coverage or operational recovery targets. Installed verification separately uses real TLS, a non-owner PostgreSQL17 role and optional commissioned disposable VictoriaMetrics. Consult the source-bound verification artifacts before making claims.

This first native control plane issues one certificate with no renewal path. Expiry stops endpoint collection/transport and preserves captured-fingerprint backlog; identity replacement must never rewrite queued fingerprints. Production certificate rotation/renewal, approved packages/updates, broader endpoint collector families, retention/forensic export, HA and multi-store backup/restore/PITR/RPO/RTO verification remain explicit subsequent work. A PostgreSQL restore or journal restart alone does not demonstrate full recovery. Preserve issuing trust, endpoint private keys, storage keys, encrypted originals, receipt metadata and metric store through a separately tested recovery plan.
