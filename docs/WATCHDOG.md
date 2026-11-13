# Independent local outage watchdog

Implementation 0.1.0 · Updated 5 November 2026. This implements the independent probe/outbox portion of F-033. Fixture/restart tests verify state transitions, challenge-bound readiness and delivery contracts. Separate-host network, power-loss, real gateway and operational exercises remain required.

Run [watchdog.py](../watchdog/watchdog.py) on another Linux host with Python 3.11+. Its SQLite state and fallback gateway must remain available when the NOC application, database or primary paging gateway fails. Use independent power/network paths where the deployment requires them; different DNS names alone do not prove failure independence. Do not place this watchdog inside the main NOC Compose stack.

## Commissioning

Install the script under `/opt/noc-watchdog/watchdog.py`. Copy [the example configuration](../watchdog/config.example.json) to `/etc/noc-watchdog/config.json`, place approved local CA certificates in `/etc/noc-watchdog/local-ca.pem`, and put a dedicated gateway bearer credential in `/etc/noc-watchdog/gateway-token`. Enroll that credential and `noc.platform-emergency` route on the independent gateway. Keep the gateway token root-owned with mode `0600`; configuration and CA contain no secret and must be readable by the systemd service.

Configure local DNS, host allowlists, probe URLs and the approved gateway endpoint. Install [the systemd unit](../deployment/noc-watchdog.service) on that host, then run:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now noc-watchdog.service
sudo journalctl -u noc-watchdog.service
```

The unit uses a dynamic identity, private `0700` state directory, read-only system paths and systemd file credentials. The example token path corresponds to its `LoadCredential` name. Restrict outbound network paths at the host firewall. Apply updates from reviewed local artifacts; the daemon uses no package downloads, cloud APIs or NOC database credentials.

Read local state without probes or pages, including while the service owns the writer lock:

```bash
sudo python3 /opt/noc-watchdog/watchdog.py --config /etc/noc-watchdog/config.json --status
```

`--once` performs real probes and can send real pages. It is a commissioning command, not a dry run. There is no HTTP status server: another independently operated monitor must check the service, `last_checked` age, local disk budget and pending outbox. A daemon that dies cannot report its own death.

## Probe and delivery behavior

The required `noc-readiness` and `primary-gateway` probes use explicitly allowlisted HTTPS with the configured CA. Each endpoint must return HTTP 200 and a JSON object with the configured `status` string **and the current request's challenge**. NOC readiness is `/health/ready`; enable `NOC_REQUIRE_PAGING_READY=1` through the paging deployment override so it includes the paging-worker heartbeat. The base Compose profile also requires the coverage-worker heartbeat; evaluation deadline age still needs separate monitoring. Gateway readiness needs an equivalent local endpoint or adapter. Arbitrary HTML health pages and status-only JSON are rejected.

For every attempt the watchdog generates a new 256-bit random challenge, sends `X-NOC-Health-Challenge: <64 lowercase hexadecimal characters>` and requests `Cache-Control: no-cache, no-store`. After actually checking its current readiness, the endpoint returns:

```json
{
  "status": "ready",
  "health_protocol": "challenge-v1",
  "health_challenge": "<the exact challenge from this request>"
}
```

The NOC endpoint validates the header, runs its existing dependency/fence checks, then adds the two fields to a successful response. Ordinary callers may omit the header. Malformed/repeated challenges return 400; recovery quarantine and unavailable dependencies still reject readiness. The endpoint retains `Cache-Control: no-store`.

The watchdog reports `health_freshness_unverified` for missing/mismatched challenge or protocol, and `probe_deadline_exceeded` when a completed response exceeds the configured timeout measured on its monotonic clock. These are unsuccessful observations: they cannot advance recovery hysteresis or turn an active outage healthy. Challenges are not stored in the outbox or error text. The request-bound response relies on TLS peer authentication and an honest endpoint performing the check; a proxy must not simply attach a new challenge to cached health. It does not prove event completeness, device health, service restoration or an uncompromised server.

**Commissioning compatibility:** deploy the matching API before updating the watchdog and qualify `challenge-v1` on the primary gateway/adapter. An older status-only endpoint is deliberately unverified by this watchdog and will trigger its failure threshold. No status-only fallback is inferred. Existing SQLite episodes/outbox/routing identity remain compatible; retain their durable state through the update.

The watchdog verifies TLS and hostnames, refuses redirects and URL credentials/query strings, ignores proxy environment settings, bounds responses and loads the gateway token from its credential file for every attempt. No endpoint, response body or credential is logged on errors. The fallback hostname must differ from every probed host; operational failure-domain independence still needs deployment evidence.

The default failure threshold is three consecutive failed cycles, and recovery requires two consecutive fresh healthy cycles. Partial recovery followed by failure keeps the same active episode. Polling is sequential; thresholds describe cycles, not an exact 30-second guarantee. Python transport timeouts are per socket operation; a slow trickle can delay a cycle beyond the configured budget, although the completed late response cannot establish health. Monitor `last_checked` age externally. Probe/request timeouts and scheduler delays add to detection latency. Historical counters, episode identities and the outbox commit together in SQLite with WAL and full synchronization.

An outage enqueues one `firing` message. Recovery enqueues one `recovered` message with the same occurrence identity and a distinct notification identity. Repeated failure cycles do not create duplicate firing pages. A new outage after confirmed recovery gets a new occurrence. Recovery waits for acceptance of the corresponding firing message, including across restart.

Messages use `Idempotency-Key: notification_id`. The gateway must durably deduplicate them. A lost response leaves the message pending under the same identity. Retry backoff caps at five minutes without dropping pending work. A 2xx response records gateway acceptance only. The watchdog does not assert device delivery or human acknowledgement and does not use the NOC callback API while that API is down.

Pending outbox capacity defaults to 10,000. Capacity exhaustion rolls back the transition and makes the service fail visibly; the transition can be retried after delivery/storage repair. Accepted delivery history is retained locally for 30 days and pruned in bounded batches. Pending messages are never pruned. Routing/identity/probe changes are rejected against existing durable state; stop and reconcile/export that state before intentionally commissioning a changed policy. Token/CA rotation does not change the stored route fingerprint.

## Gateway payload

```json
{
  "schema_version": 1,
  "kind": "platform_watchdog",
  "watchdog_id": "noc-watchdog-secondary-host",
  "notification_id": "70000000-0000-4000-8000-000000000001",
  "occurrence_id": "80000000-0000-4000-8000-000000000001",
  "probe": "noc-readiness",
  "state": "firing",
  "occurred_at": 1793707200.0,
  "route_ref": "noc.platform-emergency",
  "summary": "NOC platform probe noc-readiness firing",
  "error_class": "probe_unavailable"
}
```

`occurred_at` is UTC Unix seconds from the watchdog host. Configure local time synchronization. Use the watchdog identity/probe/occurrence for grouping; the notification identity is the retry key. The independent gateway adapter must support this payload alongside the [workspace paging contract](RESPONSE_COORDINATION.md), and must not call a missing API to decide its emergency recipient.

## Acceptance evidence still required

### Optional collector-host capacity instance

`capacity_probes` optionally configures up to 16 local disk inspections alongside the required readiness/gateway endpoints. Each item declares `name`, absolute `config_file`, `configuration_sha256`, `collector_id`, `config_revision`, `storage_budget_bytes` and `reserve_free_bytes`. Digests must be 64 lowercase hexadecimal characters, UUIDs canonical, names unique across all probes and byte limits positive bounded integers. Watchdog JSON is bounded to 64 KiB and duplicate keys are rejected throughout the document. The [example](../watchdog/collector-capacity.example.json) needs actual commissioning identities; its zero digests are placeholders.

Run this as a distinct collector-host instance with the [capacity systemd unit](../deployment/noc-collector-capacity.service), its own state, route and gateway credential. Install the bundled inspector at `/opt/aether-atlas/scripts/check-collector-buffer.py` beside the `/opt/aether-atlas/watchdog/watchdog.py` tree. The separate-host endpoint-only service and its routing fingerprint retain their existing behavior when `capacity_probes` is absent.

The inspector reads configuration and filesystem metadata, checks pinned identity before scanning and changes no spool files. `capacity_attention` and `capacity_unverified` advance failure hysteresis; only `capacity_within_declared_limits` advances recovery. A capacity notification has `kind=collector_capacity_watchdog`, collector/configuration identities and a capacity-only measurement scope. Persisted occurrence/retry/recovery ordering, outbox bounds and gateway-acceptance limits use the existing state engine. Capacity policy changes require retained-state reconciliation, just like routing changes.

`--status` labels endpoint and capacity rows separately and reads their last recorded state without inspection or network calls. The readiness preflight continues to qualify **endpoint readiness only**; it does not qualify the capacity path. Inspect the actual collector config using [the capacity checker](COLLECTOR_BUFFERING.md), then commission local capacity alarms separately. [Current local alarm evidence](../artifacts/verification/collector-capacity-watchdog-020.json) proves filesystem/state/fixture-transport behavior; actual systemd permissions, gateway delivery and host failure independence remain open. The monitor enforces no disk quota and cannot establish queue emptiness, oldest sample age or device/service recovery.

### Installed endpoint and delivery exercises

Run on the actual separate host with approved emergency recipients. Stop the API, event worker, paging worker and primary gateway individually. Verify failure hysteresis, real emergency delivery, recovery ordering, gateway outage/restart, lost-response deduplication, watchdog restart and disk-full behavior. Confirm alarms remain deliverable during main-host power loss. These synthetic health probes do not prove the full collector → event → incident → human path; qualify that path separately and maintain external monitoring for this watchdog.

Replay an earlier successful readiness response under a new challenge, remove its freshness fields, delay it past the budget and hold its status at `ready` while a dependency is stopped. The outage must remain active until genuinely fresh successful checks complete the recovery threshold. [Current source verification](../artifacts/verification/watchdog-freshness-020.json) covers fixture transport, API handlers and state persistence; it does not complete the actual TLS/gateway/separate-host gate.

Check the configured real TLS endpoints separately before enabling paging:

```bash
python3 scripts/check-watchdog-readiness.py --config /etc/noc-watchdog/config.json --output /secure/new-readiness-proof.json
```

This command performs one fresh probe per configured endpoint. It does not send pages, read the paging token or open/change watchdog SQLite state. It returns 0 only when all probes pass, 1 for unverified readiness and 2 for configuration/trust/output failure. The optional evidence file is private and refuses overwrite; it records UTC time, routing fingerprint, protocol, Python/TLS versions, bounded error classes and probe durations without URLs, tokens or challenge bodies. Passing this preflight proves only the configured endpoint checks at that moment; perform outage, independent-recipient, restart and power-loss exercises separately.
