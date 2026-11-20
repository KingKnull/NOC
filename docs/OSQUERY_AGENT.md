# The osquery agent (TEL-023)

`noc-osquery-agent` runs one reviewed osquery revision on one host and submits
signed captures. It is small on purpose: it runs what it was told to run and
reports exactly what happened. Every interpretive decision — freshness, drift,
absence, incident state — happens on the server, where the revision and the
clock are authoritative.

## What the agent will not do

These are governance rules from [ADR-045](decisions/OSQUERY_ZEEK_SCOPE.md), not
implementation conveniences:

- It never decides that something is absent. Absence is a server-side
  comparison between what a revision asked and what a host reported.
- It never treats a failure as an empty result. An unrunnable or failing
  `osqueryi` reports `error`; reporting `missing` there would claim the host was
  examined and had nothing, which is a different and false fact.
- It never omits a declared query. A query it did not run is reported as `error`
  with a reason, because omission would surface at the server as `absent`.
- It never runs a statement the server would refuse. Configuration is validated
  with the platform's own revision validator.
- It never skips a submission sequence. A skip is exactly the collection gap the
  server refuses, so a failed submission stops the agent instead.

## Trust model

| Question | Answer |
| --- | --- |
| What authorizes a submission? | The host's Ed25519 signature over the envelope, verified against an **enrolled** public key |
| What protects it in transit? | TLS 1.3 or newer. The route refuses plain HTTP before it evaluates any proof |
| Does the agent hold an operator credential? | No. It never has a session cookie or CSRF token, and it must not be given one |
| What does the signature prove? | Authorship of exactly these bytes, by exactly this key, at this sequence. Never secrecy |
| What does a refused submission mean? | That the submission was refused. Never that the host did not run |

## Configuration

```json
{
  "schema_version": 1,
  "server_url": "https://noc.example.internal",
  "workspace_id": "10000000-0000-4000-8000-000000000001",
  "host_key": "lab-host-1",
  "key_id": "lab-host-1-key-1",
  "private_key_file": "/etc/noc/agent.key",
  "pack_id": "20000000-0000-4000-8000-000000000001",
  "pack_revision": 3,
  "pack_hash": "…64 hex characters…",
  "osquery_path": "/usr/local/bin/osqueryi",
  "interval_seconds": 300,
  "queries": [
    {"id": "packages", "sql": "SELECT name, version FROM deb_packages",
     "columns": ["name", "version"], "key": "name",
     "interval_seconds": 3600, "max_age_minutes": 1440}
  ]
}
```

The configuration file and the private key file must **not** be group- or
world-readable; the agent refuses to start otherwise. `pack_id`,
`pack_revision` and `pack_hash` must name one exact reviewed revision — the
server independently checks them against the stored revision, so a stale
configuration is refused rather than silently collected against a different
revision.

The private key file holds the Ed25519 seed (base64) or a full base64 private
key. Anything else — including a truncated key — is refused, never padded.

## Enrolling a host

```bash
# 1. Enroll the host (operator, engineer session).
curl -X POST "$NOC/api/v1/workspaces/$WS/osquery/hosts" \
  -H 'Content-Type: application/json' -H "X-CSRF-Token: $CSRF" -b "$COOKIE" \
  -d '{"host_key":"lab-host-1","hostname":"lab-host-1","platform":"linux","reason":"Lab host"}'

# 2. Enroll the public half of the host's key.
curl -X POST "$NOC/api/v1/workspaces/$WS/osquery/agent/keys" \
  -H 'Content-Type: application/json' -H "X-CSRF-Token: $CSRF" -b "$COOKIE" \
  -d '{"host_key":"lab-host-1","key_id":"lab-host-1-key-1","public_key":"…base64…","reason":"Lab host key"}'
```

A key never creates a host: enrollment is deliberate and comes first. One public
key authorizes exactly one host. Rotation starts a new key id at sequence 1;
retirement is terminal.

## Commands

| Command | What it does |
| --- | --- |
| `version` | Machine-readable build identity |
| `check-config --config F` | Validates the configuration and prints what it will run. Reads no host state |
| `capture --config F` | Runs the revision and prints the capture as JSON. Submits nothing |
| `submit --config F --sequence N` | One capture, sealed and submitted |
| `run --config F [--sequence N]` | Capture-and-submit on the declared interval until interrupted |

Exit codes: `0` success, `1` a failure the operator must see (invalid config or
key, capture failure, refused submission), `2` a usage error. A non-zero exit is
never accompanied by a claim of success.

## Reading the result

```bash
# The projected host state: what this host's runs currently support.
curl "$NOC/api/v1/workspaces/$WS/osquery/hosts/$HOST/state?pack_id=$PACK&fresh_seconds=86400" …

# The accepted submission stream: sequence, gaps, receipts.
curl "$NOC/api/v1/workspaces/$WS/osquery/agent/submissions?host_key=lab-host-1" …
```

`error` means the query failed, `missing` means it ran and matched nothing,
`value` means it answered, and `absent` means the revision asked and the host did
not report. None of the four establishes that a host lacks a fact.

## Operating notes

- Run the agent under a supervisor that restarts it; a stopped agent produces a
  collection gap, which the server reports as `absent`, not as health.
- Monitor the exit code. The agent exits non-zero rather than dropping a capture,
  so a supervisor that ignores exit codes will hide real failures.
- Rotate keys by enrolling a new key id and pinning the configuration to it; do
  not reuse a sequence across keys.
- Backdate nothing. The agent signs its own clock and the server refuses an
  expired, future-dated or replayed envelope.
