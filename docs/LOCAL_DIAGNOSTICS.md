# Local doctor and support export

Implementation 0.1.0 · F-045/B-30 foundation. The CLI produces a selected diagnostic snapshot on the administrative host. It performs no upload.

```bash
./bin/nocctl doctor --api https://noc.local --ca-file /etc/noc/local-ca.pem
./bin/nocctl support-export --api https://noc.local --ca-file /etc/noc/local-ca.pem --output /var/tmp/noc-support.json
./bin/nocctl support-export --offline --output /var/tmp/noc-offline.json
```

Set `NOC_METRICS_TOKEN_FILE` to the independent installation metrics credential to include platform gauges. The token is sent only to the configured origin's `/metrics` path. HTTPS verifies installed/system trust plus an optional local CA PEM. Redirects are refused and proxy environment variables are ignored. `--development` permits HTTP only on loopback.

The report contains schema/CLI version, creation time, OS/architecture, fixed probe names/outcomes/HTTP codes, safe remediation guidance and selected numeric installation gauges. It inspects `/health/live`, `/health/ready` and optionally `/metrics`, with five-second probe deadlines. Health response bodies are limited to 64 KiB; metrics to 1 MiB. Only recognized, unlabelled finite nonnegative gauges are retained; missing measurements remain absent. The allowlist includes coverage worker heartbeats, active due/paused schedules and oldest active evaluation deadline age. Source error messages and request/response headers are excluded.

The export never walks the installation directory or collects environment contents, database records, incident/decision narratives, user/device identifiers, logs, metric label text, credentials or endpoint URLs. It writes one bounded JSON file with mode 0600, synchronizes it and publishes without overwriting an existing destination. The CLI prints its SHA256 for local evidence tracking. `doctor` exits nonzero when an executed check fails; absent metrics/offline checks are explicitly unknown. Export still succeeds when probes fail, so local evidence can be retained during an outage.

This is a snapshot from the CLI's network vantage point. It does not certify device coverage, local OIDC exchange, independent watchdog operation, paging delivery, backups, HA or enterprise capacity. Offline mode collects CLI/platform metadata only. The export is not a complete support archive or an application audit event; access and transfer remain explicit local administrative actions. Signed export provenance, installer diagnostics and qualified real-host network/source failures remain release work. See [platform metrics](PLATFORM_METRICS.md) and [build status](BUILD_STATUS.md).
