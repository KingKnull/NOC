# Approved configuration integrity and publication recovery

Part of SEN-STORAGE-007 and the Sentinel security/management release requirements.
Implementation IMPLEMENTED; verification PASSED for the frozen component scopes
in the [report](../reports/SENTINEL-APPROVED-CONFIGURATION.md); qualification
UNQUALIFIED for installed/production operation; blocker NONE. Signing, actual
TLS/API-client integration, legacy adoption and durable cache publication/recovery
are complete within that scope. Installed non-owner SQL/native-process acceptance
is the next executable action.

Continuation scope: preserve the existing implementation and complete its API
contract, actual TLS/domain tests, controlled SIGKILL initial/replacement/legacy/
recovery boundaries and disposable byte/inode ENOSPC checks. Verify that renewal
advertising a newer desired revision preserves a previously signed local cache;
fresh selection retains the enrollment floor and cache replacement stays monotonic.
Freeze source/evidence and retain earlier regression failures. No production
process, credential, database or migration changes are part of this increment.

Current `applied.yaml` is unsigned and parsed on disconnected startup. Its local
canonical hash is not proof of central approval. Add negotiated `format=approved-v1`
to the existing native configuration GET. New clients require a scope-bound signed
approval over canonical revision/hash and exact YAML bytes. Only the provisioned
online native issuer signs an already-authorized approved row; no new key/store or
unrestricted signing API. Existing unsigned response remains for upgrade compatibility
and does not qualify an old agent. Historical revision/hash lookup supports online
legacy adoption and must not fall below server-recorded applied revision. Apply
the same monotonic reporting fence to heartbeat/configuration ACK; retained historical
telemetry remains independently authorized by the existing contracts.

Keep one authoritative signed envelope in the existing `applied.yaml` path. Original
YAML is retained inside it; old strict readers refuse the new format. An unsigned
legacy file requires online exact approved revision/hash verification before use.
Never accept an unsigned fallback offline or advertise local signatures as runtime
attestation. Reuse unnamed initial publication and complete authenticated replacement
candidates, under separate identity-derived configuration publication authority.
Before promotion validate signature, scope, schema, prior revision/hash, local FIM/
log scope, collector initialization and exact prior file/lock/namespace. Preserve
unknown/invalid/stale candidates and last valid cache on failed writes. Coordinate
configuration candidates with renewal without guessing order or sharing authority.

Verify real signing algorithms supported by the provisioned issuer, malformed/foreign/
unsigned/future/tampered approvals, stale report/adoption fences, connected and offline
daemon behavior, legacy migration, initial/replacement/recovery SIGKILL boundaries,
real kernel byte/inode pressure, API/client compatibility, race/vet/build/OpenAPI and
evidence. Installed SQL/stores/proxy/filesystem/production qualification stays separate.
