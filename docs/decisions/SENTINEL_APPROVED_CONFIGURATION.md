# ADR-028 support — approved configuration signatures and cache

The native online issuer already owns enrollment/renewal issuance. Reuse its
provisioned `crypto.Signer` for an explicitly domain-separated, bounded canonical
configuration approval message, only after current mTLS/tenant/site/asset/source
authorization and approved-row lookup. Do not add a PKI, store, signing endpoint or
arbitrary-byte signing capability. Support Ed25519, RSA-PSS/SHA256 and ECDSA/SHA256
only with the existing admitted issuer key strengths. Bind issuer fingerprint,
workspace/agent/asset/source/site, revision, canonical managed hash, exact YAML hash,
format/algorithm and UTC signing time. The endpoint verifies against its enrolled
issuer. This proves a retained approved artifact, not current desired state forever,
runtime execution or truth on a key-owning compromised endpoint.

Negotiate `format=approved-v1` on the existing configuration route. New clients
never consume the old unsigned response. Optional paired historical revision/hash
parameters serve exact approved legacy adoption, fenced by the server's applied
high-water mark. Existing unsigned GET remains an upgrade contract, not production
signed-management qualification. Stale heartbeat/ACK cannot lower applied revision;
historical telemetry remains accepted through its separate receipt/config contract.

Store a versioned signed JSON envelope at historical `applied.yaml` (JSON is valid
YAML), preserving original configuration YAML as a field. It is the sole runtime cache.
Legacy plaintext adoption needs authenticated online verification; no unsigned offline
fallback. Old strict readers refuse new envelopes/candidates. Downgrade must preserve
the approved artifact and unfinished transitions. No production execution/migration
is authorized by this development decision.

Use anonymous exclusive initial publication and shared complete replacement candidates
with a distinct SHA256 derivation from the current endpoint Ed25519 seed, bound to
origin/workspace/agent/current fingerprint. Server signatures grant approval; local
HMAC grants only exact publication/prior-state integrity. Configuration and renewal
candidates cannot coexist in an ordinary transition. Identity loading may admit a
configuration candidate read-only; the configuration owner validates local policy and
initialization before mutation. Never promote it under renewal/telemetry authority.
Validate signed current/proposed scope, schema, increasing revision, local log/FIM
scope, collector initialization, same pinned locked inode and exact files before
publication/recovery. Failed writes retain prior cache and explicit uncertainty;
acknowledgment follows actual initialized activation, not candidate existence.

Initial cache selection may be at or above enrollment revision. Signed cached state
survives ordinary renewal while its issuer and asset binding remain the same.
Renewed enrollment metadata carries the server's desired revision, which can exceed
the independently applied revision. Only inspection/activation of an existing signed
cache may verify below that metadata after validated certificate-history renewal;
fresh selection keeps the floor, and exact-prior/increasing-revision publication
continues to reject rollback. Legacy unsigned adoption still requires an online exact
approved lookup. Local
whole-directory rollback or a compromised issuer requires independent control-plane/
recovery checks and is not prevented by a local HMAC. Test bounded component crypto,
native/API behavior, kernel/crash recovery separately from installed production gates.
