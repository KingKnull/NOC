# Installed monitoring, recovery and console qualification — 15 November 2026

Five controlled installed-component scopes now pass against retained frozen
source. This advances the authorized full roadmap without changing Sentinel
source, processes, identity or operational stores. The earlier unexecuted and
failed evidence retains its original outcome; these are new runs.

Implementation: `IMPLEMENTED` for explicit native-SQL exclusion in the existing
pilot runner and the qualification/continuity records.
Verification: `PASSED` for the five scopes below and the isolated console build.
Qualification: `PILOT_VALIDATED` for these controlled technical combinations;
the full G0–G6/enterprise objective remains `UNQUALIFIED` and active.
Blocker: `NONE` for independent development. Commissioned device/IdP/gateway
versions, real recipients/operators and independent acceptance remain required.

## Executed evidence

| Scope | Executed path and outcome | Evidence and limits |
| --- | --- | --- |
| Monitoring loop | Telegraf1.40.3 → trusted HTTPS API → authenticated VictoriaMetrics → non-owner PostgreSQL17/schema030; all9 connected stages pass. One fault/page, three identical replays with unchanged detector/freshness, distinct delivery/engagement callbacks, numeric clear and retained incident assessment/closure | [Run](../../artifacts/verification/roadmap-installed-20261115/monitoring-loop-001.json); controlled HTTP target/test gateway and SQL identities, in-process API/workers, accelerated cadence. No independent recipient/human or production IdP qualification |
| Linux collector reliability | Debian13/amd64 real CPU/memory/disk/disk-I/O/network/system/internal inputs; API and store outages, Telegraf SIGKILL/WAL replay, duplicates, token rotation/disablement/site negatives and post-store domain rollback; all6 stages pass with race detection.962 samples exported for7 verified metric/unit families | [Run](../../artifacts/verification/roadmap-installed-20261115/linux-reliability-001.json); exact current host combination, ephemeral TLS and controlled failures. No arbitrary hardware, service-user/systemd, power/host loss or fleet support |
| Interrupted COMMIT recovery | Separate actual API processes, deferred PostgreSQL COMMIT rejection and API SIGKILL after real store acceptance; retained original batches/WAL/admission, unchanged failed domain and exact retry/store/duplicate behavior; all5 stages pass with race detection.5 API and5 collector processes started/reaped | [Run](../../artifacts/verification/roadmap-installed-20261115/commit-recovery-001.json); synthetic two-metric file input, actual Telegraf disk WAL/HTTPS/SQL/VM. No arbitrary syscall/storage/fleet qualification |
| Full platform recovery | Genuine snapshot archive/encryption/restore, quarantine/access rollback/retry, installation census/current-access checks, held current-content snapshot, raw-row reference/review/tamper checks;4 required top-level tests/13 pass events,47 SQL cases, zero skips/failures, race detection | [Run](../../artifacts/verification/roadmap-installed-20261115/platform-recovery-001.json); complete declared database boundary. Actual collector originals/keys, VictoriaMetrics/VictoriaLogs contents, PITR/HA and independent custody remain separate |
| Operator console | Built React console against actual HTTPS API/non-owner PostgreSQL;5 required top-level tests/5 pass events,47 SQL cases, zero skips/failures, race detection.17 browser checks cover keyboard login, saved-view reload, committed/re-read acknowledgement, incident creation/persistence, dialog focus, disconnect/reconnect,9 axe scans at five widths and no external requests/page errors | [Run](../../artifacts/verification/roadmap-installed-20261115/operator-console-001.json); Chrome157.0.8103.78,320/375/768/1024/1440 widths. Labeled synthetic training records, local-password identity and ephemeral test CA; no API interception, human screen-reader or production-identity qualification |

Go1.26.10/Linux amd64, Telegraf binary SHA256
`a2654e3fa00b96700c95ef909b0b0ace30f442c371c34e5eab4ef76c1f164964`,
and cached VictoriaMetrics image ID
`sha256:4bd592341587d669b7f57d54bbb82bd21ac8675f4e24234b7703a7c0f85197d8`
bind the component runs. No image was pulled. Each collector lab starts a uniquely
named resource-limited disposable container and a separate private PostgreSQL
cluster on random literal-loopback ports; only those owned resources are stopped.
The frozen console build passes TypeScript/Vite, retaining the existing900.29kB
JavaScript bundle warning. Existing dependencies are reused through a snapshot
`node_modules` symlink; the package manifests/lock and built bytes are retained.

## Source, cleanup and scope

The existing commit-lab freeze/archive functions capture568,570 and778 source
identities in three snapshots. Required SQL-test files and frontend/build sources
are added and byte-checked for their respective scopes. Source archives and the
44-file built console archive are retained in
[the aggregate](../../artifacts/verification/roadmap-installed-20261115/summary.json).
Every snapshot and runner's before/after identity remains unchanged throughout
its execution. Current worktree comparison finds7/6/4 independently changed
inputs respectively; exact paths/hashes are disclosed in
[source/cleanup validation](../../artifacts/verification/roadmap-installed-20261115/source-cleanup-validation.json).
Passing frozen runs do not qualify every later concurrent working-tree edit.

All five runners exit0 with cleanup complete. Independent process/container
inspection finds zero remaining matching disposable PostgreSQL processes or
collector-lab containers. The commit scenario retains exact5/5 API and5/5 agent
start/reap counts. Go/SQL raw output hashes and mode0600 match in both pilot runs;
private credentials remain outside public evidence. No migration, production
deployment, operational process restart, collector lock deletion or stored data
cleanup occurred.

The pilot runner adds `--exclude-native`, which records excluded native SQL IDs
for any chosen suite. Both full recovery and operations executed this option,
excluding exactly the dedicated Sentinel certificate-upgrade case. No required
platform recovery/operator test was excluded. The default full suite retains
its original complete SQL selection; the database-only suite retains its declared
native exclusion. This tooling choice honors the user's reserved native scope
without weakening the database schema, application authorization or validators.

An initial scratch-script syntax error happened before source freeze/execution;
the corrected freeze and all actual lab/build commands succeeded. Earlier
ROADMAP-RECOVERY-002 platform compilation and generic native-fixture failures
remain historical failures; the owner's current compilation repair enabled these
new full platform runs. No native repair was made here.

## Pilot designation and remaining objective

The user supplied `sanad`, then clarified `all of them` for installation,
accountable operator and reviewer. [The pilot matrix](../PILOT_SUPPORT_MATRIX.md)
records **Sanad** in those roles. This is a designation, not actual human
acceptance or a new installed account. The same owner/reviewer does not satisfy
independent-review qualification. Intended hardware/device, IdP/directory and
paging-gateway/recipient versions and protected commissioning details remain
unsupplied; this technical lab must not be described as that production estate.

Reproduce from frozen retained source with the documented disposable prerequisites:

```bash
TMPDIR=/var/tmp GOCACHE="$PWD/.cache/go-build" NOC_GO=/path/to/go1.26/bin/go \
  python3 scripts/run-collector-lab.py --run --scenario monitoring-loop \
  --evidence /path/to/new-monitoring-evidence.json
```

Use `--race --scenario linux-reliability` or `--race --scenario commit-recovery`
for the other collector scopes. After building matching console assets, use
`qualify-pilot-components.py --run --suite recovery --race --exclude-native` or
`--suite operations --race --exclude-native`, with a fresh `--evidence` path.
These commands create their own disposable services, never migrate an installed
database. Preserve actual sources, image/tool identities and cleanup evidence.

Next executable work: commission/qualify local OIDC identity and current-session
revocation against PostgreSQL and the real browser, then coordinated actual
originals/key/SQL/metric/log-store restoration and release/failure gates. Obtain
the intended Sanad estate/gateway details and separate review before claiming
supported human operation. Remaining deterministic capability implementation,
measured capacity, device depth, signed offline lifecycle, HA/PITR and G0–G6
acceptance remain part of the unchanged full roadmap objective.
