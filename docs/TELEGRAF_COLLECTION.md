# Telegraf collection and enrollment

The fixed [service diagnostics profile](SERVICE_DIAGNOSTICS.md) adds independent DNS/TCP/certificate/HTTPS evidence to approved collection and the existing response cockpit. Numeric fault rules still require their own review and approval.

13 November telemetry admission increment: the existing schema-021 prototype now has exact complete policy parsing, the existing 2,000-sample envelope, atomic attempted-write/series accounting, explicit permanent vs temporary capacity errors and fail-closed retained-state checks. A current-bound read-only collector view projects integer credits and withholds workspace usage from site-scoped engineers. [Runbook](TELEMETRY_ADMISSION.md), [verification](../artifacts/verification/telemetry-capacity-021.json). Native WAL quotas/disk reserve, measured capacity, live pgx/RLS/multi-replica/Telegraf/store/outage and browser/operator/G1 qualification remain open. No dependency or migration is introduced by this increment.

Telegraf is the primary collector for hosts, VMware, firewalls/devices over SNMPv3 and network probes. OpenTelemetry is deferred until application traces are needed.

The data path is **Telegraf → authenticated NOC ingress → local VictoriaMetrics**. PostgreSQL retains connector identity, approved configuration, sample receipts, monitoring profiles and alarm history. Raw numeric series remain in VictoriaMetrics, with a 30-day retention setting in the supplied deployment override. This collection increment added no raw time-series table or migration; the current migration set ends at 021, which adds PostgreSQL admission buckets and a series registry.

## Automated setup for the installed local Linux agent

From the NOC project directory, run:

```bash
python3 scripts/connect-local-telegraf.py
```

The [setup helper](../scripts/connect-local-telegraf.py) runs as your normal desktop user and uses `sudo` for Docker access when needed and for system service installation. It starts an authenticated, loopback-only VictoriaMetrics store, persists the local development telemetry settings, stops this project's development launchers and their descendants, and recovers leftover Vite/API listeners owned by you on ports 9258/8728. It waits for both ports to clear, starts the NOC and verifies stable database readiness and successful login before creating this machine's integration, asset and Linux-host enrollment. It waits for a **different lead/admin** to approve that enrollment in the NOC, then exports the approved configuration, tests inputs as the Telegraf user and starts collection. It confirms fresh heartbeat, source-sample timestamps and CPU series before enabling the service. A failed test preserves the existing collector configuration; a failed service/delivery check restores it and its prior running state. Existing NOC enrollment and telemetry data remain available for a resumed run.

The helper starts the development console itself. Run it on its own while commissioning; simultaneous `make dev` startup can compete for the same ports. The development launcher stops each API/npm/Vite process group before shutting down its managed PostgreSQL instance. If setup is interrupted, stop the old helper with Ctrl+C before running the updated helper again. Its private enrollment state resumes the existing integration. An approver must use their own lead/admin identity in the same workspace and site; the person who submitted enrollment cannot approve it.

For **local development testing**, the launcher creates a separate **Development reviewer (test account)** login scoped to **Core network → Local host**. If you are upgrading a running development console, stop the old helper with Ctrl+C and rerun the command above once; this restarts the console and creates the test login while preserving your pending enrollment. Keep the helper running when it reaches the approval wait:

1. Read `.local/dev-reviewer-credentials.json` locally for the username and password. The default username is `reviewer@local`.
2. Open `http://127.0.0.1:9258`, sign out of the operator account and sign in with the reviewer login.
3. In **Core network → Integrations**, open **Telegraf · YOUR_HOSTNAME** and select **Approve enrollment and monitoring**.
4. The waiting helper continues with configuration and collection verification after approval. Sign back into the operator account when you finish testing.

Using these two test logins exercises account separation, but does not establish independent human review. The test reviewer cannot approve other sites or workspaces and is unavailable outside local password development. Production approval still requires a separate authorized person. For non-default development sites/workspaces, enroll an appropriately scoped independent identity.

The helper selects the versioned VictoriaMetrics image used by the [official quick start](https://docs.victoriametrics.com/victoriametrics/quick-start/), resolves its repository digest and starts the container with that immutable digest. Supply `--image REPOSITORY@sha256:DIGEST` for an already reviewed offline image. It defaults to the development **Core network** workspace when available, or your sole active administrator workspace. Use `--workspace ID` to select another workspace and `--site NAME` for an explicit site; otherwise the helper uses the membership's site or `Local host`. Credentials and resumable state stay under the private `.local` directory and are never printed. Later `npm run dev` invocations reuse the generated telemetry settings unless you supply an explicit telemetry URL.

For a read-only check without configuring services:

```bash
python3 scripts/connect-local-telegraf.py --check
```

This helper applies to the same-machine development console at `http://127.0.0.1:9258`. It cannot turn a sandboxed coding session into host administrator access. The development launcher provisions the labeled test reviewer; the helper waits for manual approval and never self-approves enrollment. Production and remote collectors use the HTTPS commissioning steps below.

## Commission the time-series store

New installation configuration includes a separate protected `telemetry_password` file. Existing installations must create `.local/deployment/secrets/telemetry_password` with a random 24+ character password readable by the assigned containers; preserve the private enclosing directories. Select a reviewed offline VictoriaMetrics image digest in the private Compose environment as `NOC_VICTORIAMETRICS_IMAGE`, then start:

```bash
docker compose --env-file .local/deployment/compose.env \
  -f deployment/compose.yaml -f deployment/telemetry.override.yaml up -d
```

The [documented VictoriaMetrics password flag](https://docs.victoriametrics.com/victoriametrics/) reads the mounted secret through `-httpAuth.password=file:///run/secrets/telemetry_password`, keeping the password value out of command arguments.

The override publishes no VictoriaMetrics port. The API reaches its authenticated HTTP endpoint only on the existing internal Docker network, with `NOC_TELEMETRY_ALLOW_INTERNAL_HTTP=1` explicitly enabled there. For a separate management host, configure an approved HTTPS origin, `NOC_TELEMETRY_ALLOWED_HOSTS` and `NOC_TELEMETRY_PASSWORD_FILE`; install the organization’s CA trust. Redirects and proxy-environment forwarding are disabled. Keep the override in later Compose commands. Back up the telemetry volume separately from PostgreSQL; VictoriaMetrics HA, snapshots, retention/hold integration and capacity qualification remain commissioning work.

### Local development console at port 9258

The local browser address is `http://127.0.0.1:9258`. The `npm run dev` launcher does not start a time-series store. For a same-machine development installation, start an authenticated VictoriaMetrics instance bound to loopback. Run these commands from the NOC project directory after setting `NOC_VICTORIAMETRICS_IMAGE` to the reviewed image digest:

```bash
: "${NOC_VICTORIAMETRICS_IMAGE:?Set the reviewed VictoriaMetrics image digest}"
python3 - <<'PY'
from pathlib import Path
import secrets
directory = Path('.local/telemetry-dev')
directory.mkdir(mode=0o700, parents=True, exist_ok=True)
password = directory / 'password'
if not password.exists():
    with password.open('x') as output:
        output.write(secrets.token_hex(32))
directory.chmod(0o700)
# Bind mounts retain the host owner/mode; allow the isolated container to read
# this file while the private enclosing directory protects it on the host.
password.chmod(0o644)
PY
docker run -d --name noc-victoriametrics-dev --restart unless-stopped \
  --publish 127.0.0.1:8428:8428 \
  --mount type=volume,source=noc_telemetry_dev,target=/storage \
  --mount "type=bind,source=$PWD/.local/telemetry-dev/password,target=/run/secrets/telemetry_password,readonly" \
  "$NOC_VICTORIAMETRICS_IMAGE" \
  -storageDataPath=/storage -retentionPeriod=30d \
  -dedup.minScrapeInterval=1ms \
  -httpAuth.username=noc \
  -httpAuth.password=file:///run/secrets/telemetry_password
```

For an existing container, use `docker start noc-victoriametrics-dev` instead of creating it again. Restart the local development launcher with these variables so the API can store samples:

```bash
NOC_TELEMETRY_URL=http://127.0.0.1:8428 \
NOC_TELEMETRY_ALLOWED_HOSTS=127.0.0.1 \
NOC_TELEMETRY_ALLOW_INTERNAL_HTTP=1 \
NOC_TELEMETRY_PASSWORD_FILE="$PWD/.local/telemetry-dev/password" \
npm run dev
```

The loopback HTTP addresses apply to collection on this same machine. Use the HTTPS deployment and installed CA when enrolling a collector on another machine. After enrollment, the collector panel must no longer show **Commission the local time-series store before starting collection**. That panel indicates configuration presence; receiving fresh samples establishes delivery.

## Enroll and approve a collector

1. In **Integrations → Add integration**, select `telegraf`, assign a site, and save the one-time credential in the local secret system. Ingress is blocked until enrollment is independently approved.
2. Add an asset, bind it to this integration and the same site, and give it a stable upstream identity such as `telegraf:host:workstation-01`. One integration binds to one monitored asset. A site collector monitoring a vCenter uses the vCenter/source asset, with individual VM/host identities retained as series labels. Reviewed per-VM asset discovery/mapping is a later extension.
3. Open the integration’s **Telegraf collector → Enroll collector** panel. Choose the asset and template, supply the approved target, and set a heartbeat freshness budget of 120–86,400 seconds. Record the reason.
4. A **different lead or administrator** approves enrollment. Approval activates the immutable configuration revision and two expected checks: `telegraf:heartbeat` and `telegraf:samples`. Warnings use a 60-second persistent gap delay and 600-second commissioning grace. Approval replaces this asset’s prior monitoring profile; review that replacement with the enrollment.
5. Use **Approved Telegraf configuration → Generate configuration → Download**. The exported TOML contains credential-variable references; the NOC never re-exports the stored connector credential or upstream passwords.

Templates have fixed input/output plugins and no arbitrary command/exec settings:

| Template | Inputs / targets | Local credentials |
| --- | --- | --- |
| `host_linux` | CPU, memory, disk, disk I/O, interfaces and system metrics | NOC ingress token |
| `vsphere` | Approved HTTPS vCenter SDK endpoint, VM and ESXi metrics | `VSPHERE_USERNAME`, `VSPHERE_PASSWORD`, `/etc/telegraf/vsphere-ca.pem` |
| `snmp_v3` | One approved literal IP, authPriv, uptime and numeric IF-MIB counters/status | SNMP user in approved config; `SNMP_AUTH_PASSWORD`, `SNMP_PRIV_PASSWORD` |
| `probe_http` | One approved HTTP/HTTPS URL without credentials/query; redirects disabled | NOC ingress token |
| `probe_tcp` | One approved literal IP and TCP port | NOC ingress token |

The SNMP template supplies generic interface evidence; it does not claim firewall HA, VPN, sessions, licences or vendor-specific health. vSphere resource/metric permissions, counters and plugin versions require qualification on the actual vCenter. Windows hosts, ICMP/DNS probes and dedicated vendor profiles are later supported-template work.

## Install on the collector host

Install an approved Telegraf build with the selected input plugins. Place the generated config at `/etc/telegraf/telegraf.conf` and the NOC CA at `/etc/telegraf/noc-ca.pem` for HTTPS. Provision a protected environment file readable by the Telegraf service:

```text
NOC_INGRESS_TOKEN=THE_SAVED_ONE_TIME_CREDENTIAL
```

Add the upstream variables from the table when needed. The supplied [systemd unit](../deployment/telegraf-noc.service) reads `/etc/telegraf/noc.env`; install it as an alternative to the distribution’s default Telegraf service, avoiding two collectors with the same config. Validate the generated config and plugin reads with the installed Telegraf version before starting the service:

```bash
telegraf --config /etc/telegraf/telegraf.conf --test
sudo systemctl daemon-reload
sudo systemctl enable --now telegraf-noc
```

Run validation with the protected environment available to that process. `--test` tests inputs; it does not prove successful NOC delivery. Confirm **Last heartbeat**, **Last source sample** and **Inspect time-series samples** in NOC after starting. Example metric names: `telegraf_cpu_usage_idle`, `telegraf_mem_used_percent`, `telegraf_disk_used_percent`, `telegraf_snmp_uptime_ticks`, `telegraf_http_response_response_time`. Exact vSphere/field names come from the qualified plugin output.

### Already installed on this Linux machine

Complete the enrollment steps above, choosing **Linux host**, then download the approved `telegraf.conf`. Installing Telegraf alone does not create a NOC integration or supply its token. Run the following in Bash from the NOC project directory, adjusting the downloaded file path when needed. The NOC-generated ingress token contains hexadecimal characters.

```bash
telegraf_config="$HOME/Downloads/telegraf.conf"
test -f "$telegraf_config" || { echo 'Download the approved configuration first.'; exit 1; }
sudo cp -a /etc/telegraf/telegraf.conf \
  "/etc/telegraf/telegraf.conf.pre-noc.$(date +%Y%m%d%H%M%S)"
sudo install -o root -g telegraf -m 0640 "$telegraf_config" /etc/telegraf/telegraf.conf
sudo install -o root -g root -m 0644 deployment/telegraf-noc.service \
  /etc/systemd/system/telegraf-noc.service
read -r -s -p 'Saved NOC integration token: ' telegraf_token
printf '\n'
if [[ ! "$telegraf_token" =~ ^[a-f0-9]{64}$ ]]; then
  unset telegraf_token
  echo 'Expected the saved 64-character hexadecimal integration token.'
  exit 1
fi
printf 'NOC_INGRESS_TOKEN=%s\n' "$telegraf_token" | \
  sudo sh -c 'umask 077; cat > /etc/telegraf/noc.env'
unset telegraf_token
sudo systemd-run --wait --pipe --collect \
  --property=User=telegraf --property=Group=telegraf \
  --property=EnvironmentFile=/etc/telegraf/noc.env \
  /usr/bin/telegraf --config /etc/telegraf/telegraf.conf --test
```

For HTTPS, install the NOC CA before testing. Inspect the test log for input errors even when Telegraf exits with status zero. Once validation succeeds, switch from the distribution service to the supplied unit:

```bash
sudo systemctl disable --now telegraf
sudo systemctl daemon-reload
sudo systemctl enable --now telegraf-noc
sudo journalctl -u telegraf-noc -n 50 --no-pager
```

Within about one minute, use **Refresh heartbeat** and inspect `telegraf_cpu_usage_idle` in the integration panel. Fresh heartbeat and source-sample timestamps plus returned series confirm the connection. HTTP 503 indicates an unavailable/unconfigured time-series store; a configuration-revision rejection means the currently approved config needs to be downloaded again. The backup retains the previous distribution configuration for restoration if commissioning fails.

## Failure and update behavior

Every config includes `inputs.internal`, a 60-second collection interval and a 10-second output flush. JSON uses nanosecond timestamps, batches of at most 100 metrics, and the approved configuration hash as a tag. Ingress authenticates the connector, checks active workspace, approved revision and current asset/site binding, filters numeric fields/allowed labels, and assigns workspace/connector/asset/site labels itself. Sample clocks cannot exceed local time by 60 seconds or be more than 24 hours old. Payloads are bounded to 256 KiB and 2,000 numeric samples per batch.

Successful store acceptance precedes coverage updates and the HTTP 204 response. Store outages return HTTP 503 so Telegraf can retry its buffered output. VictoriaMetrics deduplicates repeated series/timestamps at 1 ms resolution. This is at-least-once delivery, not a distributed atomic transaction: a retry can follow a successful store write and an interrupted coverage commit. Backend coverage receipts deduplicate heartbeat/sample clocks. Replayed old batches never update last-seen to the retry time or recover a silent-agent alarm. Ordinary operational samples cannot substitute for the internal heartbeat, and a heartbeat cannot prove all target plugins succeeded.

### Operational admission during changes and failures

After the external store accepts a batch, one workspace domain transaction reloads the approved collector, asset/source/site binding and exact monitoring-profile snapshot, and rechecks the active credential hash and credential generation. It commits both heartbeat/sample coverage receipts and projections, coverage recovery, numeric detector state, paging intents, audit/cursors and connector clocks together. Configuration or profile replacement, disablement, site/source rebinding or credential rotation prevents the batch's operational admission. A pending configuration proposal preserves the current approved binding.

A conflict on the second coverage clock or a later numeric failure rolls back the first clock and its recovery too. HTTP 409 `coverage_conflict` means reconcile contradictory source clocks or configuration; transient coverage dependencies return HTTP 503 `coverage_unavailable`; changed binding returns HTTP 412. Raw time-series writes may already exist in all these cases. They do not establish committed coverage or observed recovery. Retry transient failures with the identical batch; reconcile a rejected/expired revision before replaying buffered data.

New collector approvals bind the monitoring profile to `collector_definition_hash`. Accepted check projections and immutable history retain their accepting collector hash. Prior-definition evidence stays `before_collector_configuration`; legacy unbound evidence stays `collector_configuration_unverified` under a bound profile. A prior definition's permitted future skew cannot qualify a replacement profile or block its first earlier source clock. Exact retries retain the original receipt and provenance.

These are additive JSON metadata changes under schema 020. Existing profiles/receipts are not rewritten. Install matching API/worker builds and independently approve a new collector revision to establish the bound-profile contract; drain the old WAL before deployment. Legacy and source-neutral profiles without an expected collector hash retain their existing time-based semantics. Credential rotation increments an internal generation, including repeated rotations under an identical clock; clients cannot set this generation or observation provenance through ordinary fields.

[Admission verification](../artifacts/verification/collector-admission-020.json) includes the failing pre-fix regression: an old batch returned HTTP 412 yet published two current checks under the new profile. The final tests cover replacement/revocation/rebinding, whole-transaction rollback, old skew/new clock ordering, immutable history and pending proposals. This is deterministic handler/domain evidence with a substituted telemetry store, not live distributed PostgreSQL/RLS/gateway qualification. PostgreSQL serialization and credential checks still require installed concurrent acceptance. External store writes are intentionally outside the domain transaction; no atomic cross-system guarantee is claimed.

The default generated Telegraf output buffer holds 10,000 metrics in memory. A collector restart or exhausted buffer can lose unsent samples. [Approved native disk buffering](COLLECTOR_BUFFERING.md) is now an optional enrollment choice for Telegraf 1.40.3, with synchronization, private revision-separated directories and reviewed storage/restart evidence. The upstream disk WAL remains experimental and has no built-in size/age cap. Real HTTP/store/power-loss/storage-exhaustion qualification, measured outage budgets, automatic rejected-backlog repair and enterprise backpressure remain open; do not claim continuous history across unqualified gaps.

The existing coverage worker raises and recovers warnings independently of agent process state. In the integration pane, heartbeat status is `never_seen`, `current` or `silent`; fresh internal samples recover the heartbeat warning. Paging still requires independently commissioned on-call coverage/routes. Approved [numeric conditions](METRIC_CONDITIONS.md) now add exact-series thresholds, hysteresis and sampled firing/recovery windows. Optional [per-rule numeric evidence coverage](NUMERIC_EVIDENCE_COVERAGE.md) detects missing/untrusted selected values even with current heartbeats. Commission actual CPU/disk/probe units and result semantics before support claims; rates and compound/enum condition logic remain unfinished. Silent/missing-stream alarms remain separate.

Configuration changes create a new proposal while the current revision stays active. After independent approval, export and deploy the new config on the collector. Old-revision batches are rejected until the new hash is deployed. Configuration generation is central; remote rollout/automatic agent polling, staged rollout acknowledgements and rollback campaigns are later work. Credential rotation changes the protected collector environment and requires a restart. Disable revokes the credential; a separate enrollment is required to bind another asset.

Time-series queries use the operator’s current workspace/site/asset scope and the originally stored site label and an exact metric name, over the last hour at 60-second steps, with a 2 MiB response bound. There is no public unrestricted MetricsQL endpoint. VM/interface labels under one collector share that collector asset’s access scope; per-resource authorization requires separate integrations or a future reviewed resource mapping.

Returned store evidence is now checked before export: a complete successful matrix, exact metric/workspace/connector/asset/site labels, approved string resource labels, at most 256 unique series and 61 ordered finite points per series within the requested millisecond-resolution interval. Null/malformed points, foreign scope, duplicate series/timestamps/JSON keys, differently cased field aliases, warnings, partial-result flags and unsupported fields return HTTP 503 `telemetry_unavailable`. The entire result is rejected when any series fails; validated portions are not exported. Store statistics and informational messages are excluded from the operator response.

A valid empty matrix remains empty and a genuine numeric zero remains zero. Neither a query success nor an empty result changes connector health or proves a device/service healthy. Before export, the API reauthenticates the session, reloads current site scope and rechecks the approved configuration/asset/source/site binding. A completed revocation, scope withdrawal, disablement or replaced binding during the external query prevents export; pending proposals and ordinary heartbeat updates leave the approved binding valid. The response retains the original query snapshot time.

This validation checks the declared response contract; a store can still omit evidence without marking the result partial, or supply false values with matching labels. Installed store compatibility, live concurrent pgx/RLS/revocation semantics and independent source/completeness assurance remain qualification work. Rechecking before export does not retract bytes already sent or establish atomic revocation with a later network write. See [the query-validation evidence](../artifacts/verification/telemetry-query-020.json).

### Source-sample evidence and console refresh

The telemetry response includes the approved `definition_hash` and a `sample_freshness` projection at `as_of`. Ingress retains the accepting definition hash with the newest accepted source-sample clock. Samples are ordered within their accepting definition; the first accepted sample under a replacement definition may supersede the previous definition's later, skewed clock. Identical retries preserve the connector version. Ordinary connector creation/action fields cannot set this provenance metadata.

`not_observed` means no accepted source-sample clock is recorded. `clock_unverified` means the sample or approval clock is invalid or ahead of the snapshot. Both return a null age, preserving the distinction from a genuine zero-second age. `configuration_unverified` identifies legacy sample metadata without accepting-definition provenance. `before_configuration` identifies a different accepting definition or a sample predating current approval. Only known, current-definition clocks can be `current` or `stale` against the approved freshness budget. These observations establish neither device health nor independently truthful/complete source telemetry.

The newest accepted sample does not reveal the oldest queued sample, queue emptiness or remaining replay time. `local_backlog_age_status` stays `unverified` for every source-sample state; the separate [capacity inspector](COLLECTOR_BUFFERING.md) also leaves those claims unverified. Ingress still rejects batches more than 24 hours old before writing to the telemetry store.

The collector panel binds heartbeat, configuration and sample replies to their request and current collector/site/approved configuration/account/authority context. Context changes clear the old evidence and drafts; superseded replies are ignored, including A→B→A transitions. New or failed sample refreshes clear the prior samples, and changing the metric invalidates its pending query. Sample requests retain a separate snapshot and cannot overwrite the heartbeat observation. Missing or contradictory response metadata remains unverified. Deploy matching API/console builds for this evidence contract.

[Sample/console verification](../artifacts/verification/collector-evidence-020.json) covers 30 targeted backend race cases, 71 frontend source/static cases, 12 API contracts, strict production build, fixture typing and Go vet/API build at that snapshot. Eight hydrated browser cases are prepared but have not executed: native Chromium failed on sandbox socket restrictions. They are not passing browser evidence. Installed HTTP/store/identity/RLS/gateway qualification, oldest-WAL-age measurement and outage/drain envelopes remain open. The operational-admission section above records the current configuration-race fix and its separate installed qualification limits.

## Qualification

[Preserved-batch replay review](COLLECTOR_REPLAY_REVIEW.md) checks up to 64 KiB of supplied serialized JSON against current approval and returns snapshot/hash-bound diagnosis without delivery, state changes or repair authority. Ingress and review now share exact-key/recursive-duplicate/UTF-8 parsing and numeric normalization. Duplicate keys and case aliases are rejected before store writes. Actual spool export, quarantine, approved repair and replay remain separate work.

Domain/HTTP tests cover independent approval, config/credential boundaries, authoritative sample labels, internal plugin identity, wrong-revision rejection, backend failure/retry, old-heartbeat replay, silent-agent alarms/recovery and query/site isolation. Transport tests verify VictoriaMetrics framing/authentication and failure behavior. Local Telegraf 1.40.3 loaded the generated Linux-host configuration and emitted a JSON batch of 63 metrics; NOC normalization accepted 589 numeric samples and both coverage clocks. This qualification used a file output with the same JSON batch serializer. The sandbox blocked network-interface reads and restricted disk device access, so full host-plugin qualification remains required. It did not establish live HTTP delivery, VictoriaMetrics or browser compatibility. Qualify real SNMP/vCenter/probe targets, store restart/dedup/retention, collector stop/restart, credentials and real paging on a permitted host before operational reliance.

## Numeric condition alerts

[Approved numeric conditions](METRIC_CONDITIONS.md) add independently reviewed exact-series threshold/hysteresis policies and sampled firing/recovery windows after telemetry-store acceptance. Configure them in the existing collector panel against actual resource tags and units. Missing selected values, stale/replayed/conflicting/future/ambiguous evidence cannot prove threshold recovery. Optional [selected-value gap alarms](NUMERIC_EVIDENCE_COVERAGE.md) evaluate independently on ingestion and the shared coverage worker; only new trusted evidence recovers those gaps. Policy/config replacement retires both detectors and retains their faults; separate operator validation is labeled as assessment. This does not qualify real devices, rates or device/service availability.
