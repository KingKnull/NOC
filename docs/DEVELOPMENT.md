# Build and commission the local installation

13 November monitoring-loop increment: the [controlled component scenario](MONITORING_LOOP_ACCEPTANCE.md) and guarded runner are prepared for installed Telegraf, real HTTPS/SQL/store/worker paths, separate paging callbacks and retained recovery assessment. Compilation and harness checks pass; live execution is not established because sockets and disposable services are unavailable. [Verification](../artifacts/verification/monitoring-loop-harness-020.json). GOV-001/G1 and production readiness remain open.

Implementation version: 0.1.0. This is an engineering foundation. See [build status](BUILD_STATUS.md) for verification and release gaps.

Schema 020 adds [signed snapshot backups, complete installation manifests and read-only restore inspection](BACKUP_AND_RESTORE_PROOFS.md), plus [encrypted storage and independent key recovery](ENCRYPTED_BACKUP_STORAGE.md). Follow those procedures for recovery evidence; genuine encryption, live restore/PITR and independent operational release remain unqualified.

[Complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) adds a raw logical archive checked against current signed checkpoints inside the exact exported snapshot. [Recovery review format 3](RECOVERY_REVIEW.md) requires independent archive/inspection signatures and the exact original pre-quarantine inspection. Follow the content runbook for all command flags and independent trust inputs. Actual permitted-host recovery, original mutable-history preservation and operational release remain unfinished.

## Supported build tools

Use Linux, Go 1.26.10 or a compatible patched 1.26 toolchain, Node.js 24, npm, PostgreSQL 17, Python 3.11+ for connector/SQL checks, OpenSSL and Docker Engine with Compose v2 for container commissioning. The API, event/paging/coverage workers and `nocctl` are Go. The console is React 19, TypeScript and Vite. The first Telegraf adapter uses Python standard-library SQLite/HTTP/TLS; it requires no pip packages.

Runtime services belong to your local installation. Initial source builds require dependency/image access or a prepared internal mirror/cache. A source checkout alone is not an offline release bundle. Frontend direct dependencies and the current npm lockfile are present; installed direct versions match the declarations. Clean disconnected installation and reproducible release images still need qualification on the build machine.

## Local development

From the repository root:

```bash
make install
make dev
```

The launcher starts PostgreSQL through a private Unix socket, builds the API, runs its event and coverage workers, and starts the console at `http://127.0.0.1:9258`. No production network is monitored. It seeds two workspaces, synthetic device faults and reviewed-example runbook content. Services deliberately show unknown health.

For **Log Intelligence**, first configure its local VictoriaLogs store and protected spool using [the log deployment guide](log-intelligence/DEPLOYMENT.md). The development launcher loads that retained configuration and starts the store on subsequent runs; without it, log endpoints accurately report `logs_unconfigured`.

For host/API logs, follow [Splunk Universal Forwarder setup](log-intelligence/SPLUNK-FORWARDER.md). The selected UF runs in an independent unprivileged user service and forwards raw mutual TLS to Atlas. `make dev` loads its pinned receiver profile and no longer starts Sentinel or opens its historical queues. The historical [native profile](sentinel/LOCAL-API-LOGS.md) remains recovery documentation.

Read the generated development credentials from `.local/dev-credentials.json`. The launcher never prints the password. `.local` and the database socket directory have mode `0700`; development password login binds to loopback. Do not expose this profile to the LAN. `NOC_GO` can select the Go executable; `NOC_PG_BIN` can select PostgreSQL binaries. If using an existing development database, set `NOC_DATABASE_URL` to its commissioning connection; development bootstrap creates a restricted runtime role separately.

`make dev` and `npm run dev` put Go's build cache in `.cache/go-build` and temporary build/link files in the private `.cache/go-tmp` directory. This avoids exhausting a small memory-backed `/tmp` filesystem. Set `GOTMPDIR` to an absolute directory on another filesystem to override the scratch location; the launcher creates it if needed. If a build reports `no space left on device`, check both free bytes and inodes on the scratch and output filesystems with `df -h` and `df -i`.

Local password development also creates **Development reviewer (test account)**. Its login is stored in `.local/dev-reviewer-credentials.json` with mode `0600` (default username `reviewer@local`). It is a lead scoped to **Core network → Local host**, so a single developer can exercise the two-account Telegraf approval flow. Submit enrollment using the operator login, then sign out and sign in with the reviewer login to approve it. The requesting account still cannot approve its own proposal. Restart an older development launcher to create the account; the Telegraf setup helper performs that restart itself. Bootstrap preserves an existing reviewer's disabled state and membership restrictions and refuses to overwrite a conflicting identity. The reviewer is neither created nor accepted outside local development. This test account models the workflow; production approval requires a separate authorized person.

Verification:

```bash
make check
make test
make build
cd backend
go test -race ./... -count=1 -timeout=5m
```

The SQL harness creates a disposable PostgreSQL standalone cluster. Its successful catalog/constraint/permission checks do not prove live row filtering or pgx pooling. To run the live RLS tests, set `NOC_TEST_ADMIN_URL` to a `postgres://` URI for a dedicated PostgreSQL test server and run `make schema-test`. The test administrator must create/drop disposable databases and roles. Never point this variable at a production server.

## Local HTTPS and OIDC commissioning

Create installation-specific credentials and certificates:

```bash
node deployment/configure.mjs --host noc.local --identity-host identity.noc.local
make images
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml up -d postgres identity gateway
make migrate
```

After pulling later source updates into a running Docker Compose commissioning profile, rebuild and recreate the application containers with `make redeploy` (equivalent to `make images` followed by recreating `api` and `worker`). Running `make build` alone updates local `bin/*` binaries and `frontend/dist/` on the host without updating the running container image.

The generator refuses to overwrite an existing deployment directory. The generated secrets and Keycloak realm are protected by enclosing `0700` host directories. Some bind-mounted files have mode `0644` so the unprivileged containers can read their assigned files; the enclosing directories restrict host access. Back up this installation configuration securely. The root signing key for the commissioning CA is never mounted into application containers.

Set local DNS for both hostnames to the gateway address, and trust `.local/deployment/secrets/root.crt` on the commissioning workstation. This CA is a commissioning convenience: replace its certificates with your organization’s approved local PKI before a pilot. The generated leaf certificate expires after 90 days. API outbound TLS uses this CA for local identity discovery; add approved trust roots when adding other local gateways.

By default ingress binds to `127.0.0.1:443`. Set `NOC_BIND_ADDRESS` in the generated `compose.env` to the intended management interface only when LAN commissioning is ready. PostgreSQL, identity HTTP, API HTTP and workers have no published ports; their Docker network is internal. The public operator endpoint and OIDC issuer use HTTPS. The application has no development-password mode or synthetic data in this profile.

Open the local identity URL. Sign in as `local-idp-admin` using the secret in `.local/deployment/secrets/keycloak_admin_password`. Create an operator in the `noc` realm and record its immutable user ID (OIDC subject). Create a workspace and explicitly enroll that identity:

```bash
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml run --rm nocctl workspace-create --name "Core network"
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml run --rm nocctl member-enroll --issuer https://identity.noc.local/realms/noc --subject VERIFIED_LOCAL_SUBJECT --username operator --name "Local Operator" --workspace WORKSPACE_UUID --role admin
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml run --rm nocctl workspace-info --workspace WORKSPACE_UUID
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml run --rm nocctl workspace-transition --workspace WORKSPACE_UUID --state active --version CURRENT_VERSION --reason "Local commissioning reviewed"
make up
```

Use the workspace ID printed by `workspace-create`, which starts suspended. Read `CURRENT_VERSION` from `workspace-info` (initially 1), enroll a whole-workspace admin and explicitly activate after review. Add `--site "Tripoli DC"` to later enrollment to limit a membership to that site; repeat the option for multiple sites. Omitting sites grants the specified role across that workspace. Membership changes are audited. API requests and stream heartbeats reread membership rather than trusting roles embedded in an old session. See [workspace lifecycle](WORKSPACE_LIFECYCLE.md) for pause, archival and retention limits.

API startup may retry while Keycloak initializes. Readiness remains unavailable until the database schema and event/coverage-worker heartbeats are available in the base Compose profile. The commissioned paging override additionally requires a paging-worker heartbeat. The console reports configuration and health; it does not certify HA, backups or successful paging merely because processes started.

## Configure Telegraf collection

Follow [Telegraf enrollment, generated configuration and local time-series commissioning](TELEGRAF_COLLECTION.md). The supported templates cover Linux hosts, VMware, SNMPv3 devices and HTTP/TCP probes. The NOC owns independent enrollment/config approval, VictoriaMetrics sample ingestion and heartbeat/sample gap alarms. OpenTelemetry is deferred until application traces are needed. Onboard assets manually; automatic inventory discovery is future collector work.

## Configure local paging

Set these variables for the worker using an installation-specific Compose override or service configuration:

```text
NOC_PAGING_URL=https://paging.noc.local/noc/events
NOC_PAGING_ALLOWED_HOSTS=paging.noc.local
NOC_PAGING_TOKEN_FILE=/run/secrets/local_paging_token
NOC_FALLBACK_PAGING_URL=https://paging-independent.local/noc/events
NOC_FALLBACK_PAGING_ALLOWED_HOSTS=paging-independent.local
NOC_FALLBACK_PAGING_TOKEN_FILE=/run/secrets/fallback_paging_token
```

Mount the approved gateway credential and trust chain; grant the worker a narrowly controlled network path to that on-premises gateway. The default internal network intentionally has no path to hosts outside the container network. Production paging requires HTTPS and an explicitly allowed hostname. HTTP loopback is permitted only in the development profile.

The installation generator creates four separate outgoing/callback paging tokens. Enroll the two outgoing credentials with your local gateways; configure callbacks using the two separate API credentials. Existing deployment directories are never overwritten: installations generated before these files existed must provision the additional credentials explicitly.

Set `NOC_PAGING_URL`, `NOC_PAGING_ALLOWED_HOSTS`, `NOC_FALLBACK_PAGING_URL`, `NOC_FALLBACK_PAGING_ALLOWED_HOSTS`, `NOC_PAGING_CALLBACK_WORKSPACES` (comma-separated enrolled UUIDs) and `NOC_PAGING_NETWORK` in the private Compose environment. Place the approved gateway trust chain in `.local/deployment/secrets/paging_ca.pem`, readable by the assigned worker container. Commission that external Docker network and its narrowly allowed gateway routes. Then apply the supplied override:

```bash
docker compose --env-file .local/deployment/compose.env -f deployment/compose.yaml -f deployment/paging.override.yaml up -d api worker
```

The override mounts outgoing credentials on the worker, callback credentials on the API, and requires paging-worker readiness. It is optional until real gateways are commissioned. It does not deploy an SMS/voice/mail provider or broaden the base installation's network path automatically. Keep the override in subsequent Compose commands for that installation.

Request and independently approve **On-call coverage** and **Paging routes** in the console. Enroll distinct primary/secondary responders and continuous effective intervals. Missing coverage holds pages visibly. The gateway receives stable notification/root identity, stage, recipient, local route reference and the original acknowledgement deadline. It must deduplicate `Idempotency-Key` across retries. A 2xx response records `gateway_accepted`; device delivery and human acknowledgement remain separate. Failure retries use durable attempts/backoff, then dead-letter after five attempts. Deadline-driven secondary and independent fallback stages preserve the original deadline.

See [the implemented response contract](RESPONSE_COORDINATION.md) for callbacks, shift boundaries and policy revocation, and [the independent watchdog](WATCHDOG.md) for separate-host installation. Fixture evidence exists; real failure → page → acknowledge → restore and timezone/DST coverage remain pilot gates.

## Classification policy commissioning

The console's **Classification policies** view creates immutable source/condition/site rules with bounded current-record preview, distinct approval, interval activation and retirement. Source severity remains separate evidence. Apply all matching migrations through `make migrate` before using the updated application (current schema 020 includes lifecycle, retained monitoring evidence, retention/hold controls and recovery reconciliation); startup/readiness reject incompatible migration sets. See [POLICY_CONTROL.md](POLICY_CONTROL.md) for preview limits, source reconciliation and revision behavior.

Asset investigation now proposes independently approved expected-check profiles and shows periodic check coverage. Configure reviewed Telegraf item mappings after asset commissioning; see [MONITORING_COVERAGE.md](MONITORING_COVERAGE.md). For installation troubleshooting, `nocctl doctor` and `nocctl support-export --output <new-local-path>` produce fixed bounded local diagnostics; see [LOCAL_DIAGNOSTICS.md](LOCAL_DIAGNOSTICS.md). Neither operation uploads evidence.

Use **Discovery review** for fleet import from complete local Telegraf group snapshots. Commission an explicit connector site/scope hash, review identity/owner/fields, then assign expected checks. See [INVENTORY_RECONCILIATION.md](INVENTORY_RECONCILIATION.md) for source/configuration authority, batches, drift/absence and abandoned-snapshot repair.

## Lifecycle and evidence reports

The console's **Workspace lifecycle** view supports versioned suspension, activation and gated archival by whole-workspace admins. Retained evidence roles can inspect inactive workspaces without live streams or operational controls. Archival retains data and revokes connector credentials; it does not implement removal or legal holds. See [WORKSPACE_LIFECYCLE.md](WORKSPACE_LIFECYCLE.md).

**Evidence reports** provides an incident opening cohort with recorded restoration durations and a current observation report. CSV uses fixed metadata fields, formula protection and current permission checks. Reports have a 2,000-scoped-record limit per collection and do not calculate historical uptime. See [REPORTS_AND_EXPORTS.md](REPORTS_AND_EXPORTS.md) for formulas and failure behavior.

## Major incidents and platform measurements

Major incident command, workstreams, issued-update records and formal reviews are available in the incident investigation pane. Reassignment preserves commitments, repeated cycles retain separate reviews, and handover snapshots freeze outstanding task evidence. See [MAJOR_INCIDENTS.md](MAJOR_INCIDENTS.md) for permissions, state gates and current delivery limits.

The optional local Prometheus profile requires the generated metrics identity and a reviewed offline image digest. It exposes authenticated metrics and preliminary worker/backlog rules without sending alerts automatically. See [PLATFORM_METRICS.md](PLATFORM_METRICS.md) for the override, age definitions and commissioning checks.

## Backups and signed offline bundles

Compile the binaries with `make build`. `nocctl backup --output /secure/path/noc.dump` uses `NOC_BACKUP_URL` (or its `_FILE` form), a dedicated backup identity and the installed PostgreSQL client. It writes a custom-format logical archive with mode `0600` and refuses to overwrite the destination. Back up local identity/configuration/secrets separately. Logical database backup does not provide PITR; perform an isolated restore rehearsal before relying on it.

Prepare the exact reviewed images, configuration templates, migrations, notices and documentation in a release directory. Keep installation secrets and signing private keys outside that directory. Use the administration binary:

```bash
bin/nocctl bundle-keygen --private /secure/offline-signing.key --public /secure/noc-release.pub
bin/nocctl bundle-seal --directory /release/noc-0.1.0 --release 0.1.0 --key /secure/offline-signing.key
bin/nocctl bundle-verify --directory /release/noc-0.1.0 --key /trusted/noc-release.pub
```

The verifier checks the Ed25519 signature, every file hash/size, missing/undeclared files, and symlink rejection. Provision trust independently from the release being verified. The current manifest does not yet enforce architecture/upgrade compatibility, SBOM policy, key revocation or rollback rules. Do not treat signature verification alone as a qualified installation or upgrade.

## Current environment evidence

Backend compilation, domain/HTTP tests, race checks, Go vet, SQL standalone checks, certificate/configuration tests and adapter spool tests can run in the authoring environment. Installed React/types dependencies now match the pinned declarations and current lockfile; strict TypeScript checking and the Vite production build passed. Syntax checks passed separately. Actual browser execution remains denied by socket restrictions and no rendering/interaction success is claimed. Docker startup, live sockets, OIDC exchange, real Telegraf/gateway requests and restore exercises have not been verified here. Automatic approval review rejected an elevated development-server launch because sandbox approval is disabled. Run the commissioning checks on a permitted local build/test host to close these gaps.

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) is now mandatory in recovery review format 3. Capture/fresh check require `NOC_REFERENCE_URL_FILE` for a second isolated complete reference restore, verify its full signed snapshot in the same read-only transaction, compare exact original rows with permitted recovery transformations and retain raw audit/lifecycle/receipt prefixes. Standalone SQL and bounded metadata/CLI checks pass; actual pgx/restore/encryption/custody/PITR/external dependencies, release and measured recovery objectives remain unqualified. Earlier format-1/2 review artifacts require genuine recapture through this procedure. This increment introduced no migration; the current migration set ends at 021 and the [Go/SQL recovery compatibility blocker](RECOVERY_SCHEMA_COMPATIBILITY.md) remains open.

## Recurring on-call commissioning

Use [the recurring-calendar runbook](ONCALL_CALENDARS.md) to create weekly/alternating shifts, review timezone/DST choices and provision separately reviewed holiday replacements. The API, workers and React console must use this same build; drain/stop older workers before admitting recurring rows. Schema remains 020. [Atomic replacements](ONCALL_REPLACEMENTS.md) now add reviewed handoff/withdrawal and stable old routing bindings. Full pgx/browser/gateway, mixed-version rollback, replacement qualification and enterprise capacity remain open gates.
