# Local Sentinel collection of AETHER ATLAS API logs

This development profile enrolls the existing local host asset and collects only
the local AETHER ATLAS API's output. It does not collect system/authentication
logs, install a host service, or expose a LAN listener. Existing Telegraf metrics,
PostgreSQL, VictoriaLogs and login credentials are preserved.

From the repository root with the documented Go/Node/OpenSSL toolchains:

```bash
python3 scripts/configure-local-sentinel.py
python3 scripts/configure-local-sentinel.py --connect
```

The first command prepares private certificates, a separate native original
storage key, managed input and endpoint configuration under `.local/sentinel-dev`.
It compiles the actual API and native daemon before touching a working console.
The second command checks the existing loopback development installation and
local host asset, restarts its launcher, then proposes and approves the exact
configuration through the existing authenticated API using the operator and
reviewer **development test accounts**. This verifies two-account authorization;
it is not independent human production approval. No approval control is disabled.

The development issuer lasts 90 days and the loopback server certificate 30 days.
Certificates contain explicit CA/server usages and localhost/127.0.0.1 SANs.
They are private to this setup; no certificate is installed in system trust.
The native listener uses `https://127.0.0.1:9443` and requires direct native mTLS
after one-use-token enrollment. Endpoints pin the local issuer. Missing/expired
or conflicting retained credentials fail closed; the helper never regenerates
keys to reopen retained state. This is not an organizational production PKI.

The managed configuration disables Sentinel system metrics to preserve existing
Telegraf ownership. It enables one input, `aether-api-log-v1`, for
`.local/sentinel-dev/api.log`. The launcher appends the actual API stdout/stderr
there and also mirrors it to its terminal output. The file is private and capped
at 64 MiB; overflow stops the launcher with existing bytes preserved. No automatic
rotation/deletion is configured. Review archival before sustained use.

Sentinel receives its own private identity and separate 64 MiB/10,000-event metric
and log queues, each with 16 MiB free-space reserve. Queue/identity/key/configuration
files must be preserved together. Central log originals still use the separately
configured [Log Intelligence spool](../log-intelligence/DEPLOYMENT.md). A local
disk or a passing receipt/index query does not prove host-loss recovery.

The ordinary `make dev` launcher loads this profile. It waits for an enrolled
identity and API readiness before starting the native daemon, and owns that
process alongside the API, store and console. Stop it with Ctrl+C before starting
another launcher. The connect helper leaves one running development instance;
open `http://127.0.0.1:9258` rather than starting a second instance.

In **Integrations**, inspect the host under native endpoint enrollment/configuration.
In **Log Intelligence → Sources**, the native source appears after the first
accepted log and shares the enrolled host's certificate/source/site authority.
Search its records in Explorer. The helper adds one explicitly labeled
`AETHER_SENTINEL_LOCAL_VERIFICATION_…` development marker and verifies its exact
protected original and indexed visibility; that marker is test data. Startup and
later API output are actual service logs. No detection rule is enabled by setup.

Retained local evidence is `artifacts/verification/local-sentinel-api-logs.json`.
After a second `--connect` run has captured normal restart evidence, use
`python3 scripts/configure-local-sentinel.py --verify` for read-only checks of
retained identities/keys, both exact marker originals, no duplicate replay,
TLS/client-authentication denials, source visibility and acknowledged queue drain.
Follow [enrolled log boundaries](LOGS.md), [transport](TRANSPORT.md) and
[the local setup plan](../plans/LOCAL-SENTINEL-API-LOGS.md). Installed distribution,
fleet/resource, signed packages, power/host loss and coordinated stores/keys
recovery remain separate production gates.

## Expanded host profile — 20 November 2026

This host now has an independently approved expanded log configuration. It keeps
the original API input and enables discovered current host/application text
logs plus the entire readable live journal. Installer syslog, partitioning,
Xorg, hardware/firmware and installed-package records, rotated logs and package
history are staged for bounded native backfill. Current files' complete retained
prefixes are preserved before starting their ongoing tails. Live inputs stay
enabled while historical batches use the remaining32-input slots.

The profile and current approved revision persist across normal `make dev`
restarts. To resume unfinished finite imports, run
`python3 scripts/configure-local-host-logs.py --connect`; it reads the retained
storage profile and checkpoints. Run only one configuration/import controller.
The current finite importer runs independently and retains its progress/output
in private `.local/sentinel-dev/host-import.log`.
The selected home destination is
`/home/maverick/.local/share/aether-atlas/host-logs-20261120`, separate from the
older retained home stores. Originals, index and native queue were copied and
hash-checked while stopped. Original keys and previous copies are retained.

This source uses `Africa/Tripoli` for zone-less local timestamps. Journal entries
with explicit epoch timestamps keep their source clock. Previously committed
future-skew events remain unchanged. Use an explicit historic search interval
of31days or less; May31–June2,2026 includes the OS installer records. A current
24-hour query does not include correctly dated installer events.

Oversized ClickHouse history is preserved as verified encrypted archives.
`python3 scripts/archive-local-journal.py` preserves a finite older whole-journal
export, with independent decryption/hash/count verification, before the fixed
live boundary. These archives are not automatically indexed. The searchable
original store remains bounded to one million events; archive preservation and
finite checkpoint capture do not certify complete searchable history or queue
drain. Backpressure retains checkpoints and must remain visible.

Administrator authentication through the system dialog successfully ran the
prepared read-only ACL helper; all60 discovered files and selected directories
now pass access checks. For a later host that needs access, run
`sudo python3 scripts/host-log-access.py --user maverick --apply` in its terminal.
No password is requested or stored by the setup. Installer credential
databases, sysstat databases and binary journals are not read as text log files.
Missing/deleted history cannot be recovered by enabling collection.

See [the host-history plan](../plans/LOCAL-HOST-LOG-HISTORY.md) and
[actual activation evidence](../../artifacts/verification/local-host-logs-20261120.json).
