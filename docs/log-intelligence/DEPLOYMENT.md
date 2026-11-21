# Configure Log Intelligence

Log Intelligence uses PostgreSQL receipts, a separately encrypted original-event
spool and VictoriaLogs v1.54.0 search projections. An API reporting
`logs_unconfigured` has no storage runtime; creating a source cannot fix that.
API and log workers must use the same retained storage configuration and key.

## Local development console

Build `bin/nocctl` with the documented Go toolchain if it is not already available:

```bash
cd backend
go build -buildvcs=false -o ../bin/nocctl ./cmd/nocctl
cd ..
node scripts/configure-local-logs.mjs --victorialogs-bin /approved/local/path/victoria-logs-prod
npm run dev
```

Supply the reviewed v1.54.0 Linux executable from your prepared local distribution.
The helper checks its version, copies it into `.local/logs-dev`, provisions a
256-bit storage key using `nocctl backup-keygen`, and writes a random backend
password and fixed runtime configuration. It does not download a binary. Review
the distribution's provenance separately; its version string is not a signature.

Run one development launcher at a time. Stop it with Ctrl+C in its terminal
before starting its replacement; `make dev` and `npm run dev` start the same
launcher. Startup checks the local log/API/console ports before building or
starting services and reports occupied ports clearly. Keep `flock.lock` in place:
it protects retained data while the existing store is running.

After configuration, `npm run dev` launches VictoriaLogs on `127.0.0.1:9428`, verifies an
authenticated query, and starts the API with the retained spool configuration.
The launcher stops its store process on shutdown and keeps all storage files.
An occupied store port is a startup failure; the launcher does not adopt another
service. An explicitly supplied `NOC_LOGS_URL` keeps the administrator's complete
external runtime configuration instead of starting this local profile.

Retained original validation can exceed 30 seconds for a large journal. The API
accepts `NOC_LOGS_STARTUP_TIMEOUT_SECONDS` from 1 to 600, defaulting to 30. The local
launcher selects 300 seconds for original validation. The
[UF commissioning helper](SPLUNK-FORWARDER.md) waits separately for API readiness;
Sentinel is no longer started by the launcher. This extends the startup validation budget; it does not bypass
original authentication, locks or quotas. A timeout preserves retained data.
Review slow storage and journal size before raising the bound further. Run one
launcher and stop it in its terminal before restarting to load backend changes.

The console opens a last-24-hours search automatically. Parsing failure counters
are cumulative; use `parse_status:failed` and an appropriate historical interval
to inspect the actual retained events. Volume/total/severity use one aggregate
response. Separate queries and facet reads can change as indexing catches up;
an `as_of` receipt cutoff is not an immutable snapshot of index visibility.

Directories and the retained executable are `0700`; password, encryption key and
runtime JSON are `0600`. The password is read from a file, never included in
process arguments. The spool limit is 1 GiB / 100,000 events, with 256 MiB free-disk
reserve and 256 MiB / 25,000-event workspace limits. VictoriaLogs retains searchable
projections for 31 days and reserves 512 MiB disk. The fixed 768 MiB memory budget
has been removed: `-memory.allowedBytes=0` selects VictoriaLogs' automatic sizing
from detected host/container memory (its default `memory.allowedPercent` is 60).
The installed v1.54.0 still derives an internal per-query guard from that memory
allowance; zero does not disable the upstream guard. Query duration, concurrency,
response size and pagination remain separate controls.
These defaults are bounded configuration, not measured capacity qualification.

Repeated configuration preserves the existing key, password, binary and data.
Missing keys, public permissions, symlinks, incomplete secrets and changed runtime
destinations fail closed. Recover missing secrets through independent custody;
never delete the configuration or generate a new key to reopen retained originals.
Keep a protected copy of `storage-key` independently from this host. Local disk
does not provide host-loss recovery or a coordinated multi-store backup.

After signing in, open **Log Intelligence**. Storage health should report
VictoriaLogs available and show the protected spool. Search and analytics may be
empty until you enroll and approve a real source under [ingestion](INGESTION.md).
The setup does not create sources or synthetic log events.

## Isolated Compose installation

Configure the base installation using [development commissioning](../DEVELOPMENT.md),
build `bin/nocctl`, then provision additional log secrets:

```bash
node deployment/configure-logs.mjs
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml -f deployment/compose.logs.yaml config --quiet
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml -f deployment/compose.logs.yaml up -d
```

Keep both Compose files in subsequent commands. The initializer publishes secrets
and private module-owned volumes for UID 10001. VictoriaLogs has no published
host port; the API and worker reach it through the internal backend network.
Existing deployment credentials and encryption keys are never replaced.
The log backend's default fixed byte allowance and 1 GiB container cap have been
removed. `NOC_LOGS_BACKEND_MEMORY=0` uses automatic sizing, and
`NOC_LOGS_BACKEND_CONTAINER_MEMORY=0` applies no container memory cap. Existing
explicit deployment overrides still take precedence. Other services' limits,
original-spool quotas and disk reserves are unchanged. This local configuration
change does not deploy or recreate an existing Compose installation.
Optional mutually authenticated syslog listeners require the separate
`deployment/compose.logs-syslog.yaml` override and reviewed certificates/listeners.

Follow [security](SECURITY.md), [retention](RETENTION.md) and
[backup/restore](BACKUP-RESTORE.md) for the distinct storage and recovery boundaries.
Production changes still require explicit approval and their declared acceptance.


## Index backlog and current verification

Durable receipt acceptance precedes index visibility. The workspace worker selects one batch of at most80 receipts and8MiB of masked serialized data within a7s indexing budget; due rules keep a separate7s budget. Global workspace rotation/eight selected workspaces/two concurrent slots/15s cycle and per-item claim/version/current-authority/retry fences still apply.80 selected receipts per cycle is a bound, not a throughput guarantee. Visibility errors retain originals and stable identities for retry; do not weaken exact masked-ID verification or force storage flushes to obtain an apparent pass.

[Current finite Sentinel verification](../reports/SENTINEL-WORKSPACE-INDEX-DRAIN.md) passes actual non-race API/native/PostgreSQL/VictoriaLogs integrity and six SQL/API denial checks, but indexing waits446s after original census in the23-input synthetic case. Small buffered backend writes wait for visibility; increasing sequential batches alone did not remove that delay. Monitor persisted receipt states and independent acceptance/index clocks. The lab's profiler correction now includes WITH work-selection queries. SEN-INDEX-037 isolated backend comparison passed three20/80-item writes at roughly1.01s each, with masked identity/scope/ambiguous-retry checks; SQL/rule/changed-worker/full pipeline qualification remains pending. No80-item product worker change is implemented by this experiment. Same-host fixture retention/cleanup does not certify commissioned IdP/proxy/fleet/sustained capacity or coordinated host/key/store recovery. Historical001–003 artifacts were unavailable after runtime replacement; current004 evidence is independent. Operating storage keys/queues/configuration and deployment remain unchanged by the disposable verification.
