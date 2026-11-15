# Native SENTINEL listener and operator console

The Go API can run a separate direct TLS1.3 listener for native endpoints. Operator enrollment/configuration controls remain on the existing session-authenticated API and appear under Integrations → Native endpoint enrollment and configuration. This is implemented development functionality; supported distribution packages, certificate renewal, resource qualification and complete multi-store recovery remain release work.

## Platform configuration

Provision a currently valid issuing CA certificate and matching private PKCS8 key through your controlled PKI workflow. Its signing key is available to the API for short-lived native certificate issuance; protect it as an online issuing authority. An offline root can sign that issuer. Provision the server's own currently valid leaf certificate with explicit server-authentication usage and SANs matching the origin endpoints will verify. The platform does not generate a CA or trust a proxy identity header.

Use a separate protected storage key in the existing 64-character lowercase hex format. The implemented administration command creates a synchronized private file without overwriting an existing key:

```sh
./bin/nocctl backup-keygen --output /protected-custody/sentinel-storage-key
```

The sample journal derives a separate purpose-specific key from this file. Keep a independently recoverable protected copy and include encrypted native originals in the recovery plan; a PostgreSQL backup alone does not include them.

Set all seven native settings together, with paths readable by the API service account:

```sh
NOC_SENTINEL_ADDR=127.0.0.1:9443
NOC_SENTINEL_SERVER_CERT_FILE=/etc/aether/sentinel-server.pem
NOC_SENTINEL_SERVER_KEY_FILE=/run/credentials/aether/sentinel-server-key.pem
NOC_SENTINEL_CA_CERT_FILE=/etc/aether/sentinel-issuer.pem
NOC_SENTINEL_CA_KEY_FILE=/run/credentials/aether/sentinel-issuer-key.pem
NOC_SENTINEL_JOURNAL_DIR=/var/lib/aether/sentinel-originals
NOC_SENTINEL_STORAGE_KEY_FILE=/run/credentials/aether/sentinel-storage-key
```

The loopback address is an example. Choose the approved reachable interface for an installed endpoint estate. `NOC_SENTINEL_ADDR` must contain an explicit host and nonzero port and differ from the main API listener. Omitting every setting keeps native enrollment disabled; any partial configuration fails startup. Server key files must be private regular files,0600 or stricter; TLS file reads reject symlinks, directories, FIFOs and oversized inputs. The issuing CA and storage key have their own strict readers. Avoid logging environment contents or placing keys/tokens in command-line arguments.

The dedicated listener serves only `/api/v1/sentinel/` routes. Initial enrollment uses verified server TLS plus the approved one-use token and CSR proof of possession. Agent routes default to a directly verified client chain, with separately approved [per-agent HTTPS-token mode](TOKEN-TRANSPORT.md) available. Both require current database certificate/workspace/site/asset/source authority; token mode sends no client certificate and verifies new-key possession during activation. Ordinary API proxy or HTTP transport cannot supply native identity. The existing Telegraf and device collectors retain their established paths.

The API currently bounds encrypted native originals to1GiB/100,000 records. It retains evidence when full and refuses new acceptance; no automatic purge or retention deletion is implemented. The endpoint retains unacknowledged samples in its encrypted outbox. Monitor storage consumption and arrange reviewed retention/recovery before an extended deployment. Restart/projection retry is distinct from recovery after losing storage or keys.

## Enrollment and configuration

1. Create or review the existing asset and its permitted site in inventory.
2. An engineer proposes exact asset/site/hostname and managed YAML. Use the [native configuration runbook](README.md); locally provision transport trust, identity directory and queue settings on the endpoint.
3. A different current lead or administrator reviews and approves the exact retained proposal. The response displays a short-lived token once. Reveal and transfer it through your secure provisioning channel; the console keeps it only in page memory. It is removed on browser reload, workspace/account/authority change, or explicit dismissal.
4. The actual endpoint enrolls using a private token file and persists its private identity before managed collection. See [transport and outbox](TRANSPORT.md) for actual CLI commands and failure behavior. Ambiguous enrollment retries reuse the original CSR/hostname and issuance; changing them cannot create a second identity from the token.
5. Select the enrolled endpoint in Integrations to inspect last received contact/sample, certificate expiry and paired desired/reported configuration revisions. Contact does not certify monitoring coverage. An `accepted` sample is a durable original/receipt, while metrics projection can be pending. Endpoint-reported application is not independent verification.
6. Configuration changes use a newer explicit revision and independent approval. Managed YAML cannot replace local transport trust, credentials or queue paths. Revocation records a reason and fences subsequent native delivery while retaining evidence.

Upgrade the receiver before the new native binary: it must support
`GET .../configuration?format=approved-v1` and the provisioned issuer's approval
signature. The unsigned GET remains available to old clients. A legacy local
`applied.yaml` requires online exact approved adoption before disconnected use;
old strict readers reject the signed envelope on downgrade. Preserve the cache,
identity and unfinished candidates on upgrade failure.
[Configuration recovery](../reports/SENTINEL-APPROVED-CONFIGURATION.md) records
component verification. [Subsequent installed acceptance](../reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md)
now covers fresh/legacy mTLS/token configuration and renewal/offline restart with
non-owner SQL and hardened user services. [System service provisioning](SYSTEMD.md),
signed packages and wider estate/production acceptance remain separate.

A lost mutation response can follow a committed change. Refresh retained state before another action. Proposal idempotency binds exact submitted content; approval never re-exposes a token. Losing its original response requires a separately reviewed new enrollment proposal. Do not infer failure from a timeout or show a false success.

## Verification and limits

[Browser evidence](../../artifacts/verification/sentinel-console-browser.json) exercises hydrated actual React controls against clearly labeled synthetic responses, including independent approval, token visibility/no browser persistence, exact revisions, revocation, membership changes, foreign responses and1100/420/320-pixel layouts. It does not qualify TLS, PostgreSQL, central storage or real endpoints.

Backend `TestNativeListener*` checks omitted/partial configuration, private regular-file requirements, FIFO rejection and server certificate validity/usage. Native endpoint/central component and installed evidence is recorded separately by the [control-plane runbook](CONTROL-PLANE.md) when available. Broad production, HA/PITR, certificate renewal, complete originals/metrics restore and supported fleet drain gates remain open.


Per-input log-health rollout prefers the receiver first. Native clients negotiate
`input_status` through authenticated heartbeat and fall back to the legacy body
on recontact after failure. Strict old clients receive unchanged responses when
they omit negotiation. No database or native-state migration is required. The
console explicitly discloses absent detailed observations; legacy unavailable
labels can include queue admission pressure. Preserve retained queues and current
approved scope when investigating pressure. Increasing storage or relaxing
synchronization is not implied by an admission label. See [observations and the
disposable runner](README.md#per-input-log-observations).
