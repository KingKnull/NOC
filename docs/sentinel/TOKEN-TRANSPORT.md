# Optional HTTPS per-agent transport token

mTLS remains the default. The server and native binary must both support
[ADR-032](../ARCHITECTURE_DECISIONS.md#adr-032--optional-per-agent-https-token-transport)
before using token mode. [Verification](../reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md)
covers bounded native/API/SQL/restart tests, not full distribution or production
qualification. The existing local development profile remains mTLS.

First enroll normally using the independently approved one-use enrollment token.
The long-lived transport token is a separate secret; it neither enrolls an agent
nor replaces its identity, issuer-signed configuration or certificate lifetime.

As the endpoint's owning account, generate an unused private file:

```sh
aether-sentinel generate-transport-token \
  --transport-token-file /var/lib/aether-sentinel/transport/token-001
```

The command publishes a random256-bit token as a0600 regular file and prints
only `{"token_sha256":"…"}`. Existing files are never overwritten. Give the
printed fingerprint to an engineer through the existing provisioning workflow;
never copy the token's contents into the console, YAML, arguments or logs.

In Integrations, inspect the agent's Transport authentication panel. Propose
HTTPS with per-agent token, its fingerprint and a change reason. A different
current lead/admin approves the exact latest proposal. The panel reports the
accepted server policy separately from endpoint connectivity. Proposal expiry,
scope/proposer revocation, stale revisions and superseded proposals deny approval.

After approval, set these endpoint-owned fields alongside its existing pinned
origin/CA/workspace/identity settings:

```yaml
control_plane:
  authentication: token
  token_file: /var/lib/aether-sentinel/transport/token-001
  # Retain the other required existing control_plane settings.
```

Restart through the owning service/launcher after preserving the approved local
configuration. Keep the identity, applied cache and encrypted queues intact. Token
mode sends exactly one Bearer header over direct verified TLS1.3 and sends no
client certificate. The token cannot authorize another agent/workspace, plaintext,
expired identity or revoked source. Accepted receipts still govern record deletion.
Renewal activation additionally signs the exact next-key/request/agent/workspace/
prior/next-certificate binding with the new private key.

Rotation creates a **new file**, proposes its new fingerprint and requires new
independent approval. Point local `token_file` to that file after approval; queued
records retain their original capture certificates. The old token immediately
loses authority and its fingerprint cannot be reused. A mode/rotation mismatch
may pause delivery while the local configuration is corrected; it does not clear
queues or grant mTLS fallback.

To return to mTLS, independently approve mTLS, set `authentication: mtls`, remove
`token_file` from the local configuration, and restart with the retained current
certificate. No token fallback exists. Before any binary downgrade, restore a
compatible approved mTLS configuration and verify cache/state reader compatibility;
older strict signed-cache/user-selector readers may still refuse current state.
Production credential/mode/deployment changes require the repository's explicit
approval workflow. This document prepares the procedure and changes no live agent.
