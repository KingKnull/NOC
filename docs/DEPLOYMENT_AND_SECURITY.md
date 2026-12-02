# On-premises deployment, security and recovery

Status: proposed v0.2 · 3 November 2026

## Deployment profiles

| Profile | Intended estate | Deployment |
| --- | --- | --- |
| Lab | 20–100 representative devices | One isolated Linux VM, test notifications, synthetic data |
| Pilot/site | 100–1,000 devices initially | Local services, real identity/paging, protected backups, declared actual redundancy |
| Enterprise verification | 10,000 devices/20 sites/5 workspaces/100 operators | Redundant local API/workers, qualified database HA, Redis HA only if included, site proxies, isolated backups and independent watchdog |

These are qualification profiles, not promised capacity. Stage on production-like hardware before expanding coverage. Physical host support starts with one qualified Ubuntu Server LTS profile; storage/network drivers and virtualization are recorded in the release matrix.

## Network and infrastructure topology

Separate operator, application, monitoring/collector, infrastructure-management, privileged-execution and backup networks as needed. Only local HTTPS and explicitly approved machine routes cross into application ingress. Database, Redis, vault and metrics remain private. Document source/destination/port/authentication for every allowed path.

Typical flows to qualify: operators and enrolled Telegraf outputs to NOC HTTPS 443; approved site collectors to vCenter HTTPS, SNMPv3 UDP 161 and HTTP/TCP probes; NOC API to private VictoriaMetrics (authenticated port 8428 in the supplied internal-network override, approved HTTPS across management hosts); local OIDC/LDAPs/DNS/NTP; workers to local paging/storage. Exact ports belong to installation preflight. Keep raw telemetry-store, SNMP, database and administration endpoints off the operator network.

Production qualification requires two or more application/worker hosts with bounded connection pools and independent failure domains; redundant ingress; supported PostgreSQL HA with fencing/quorum or an equivalent locally operated service; supported Redis failover only if the release implements a Redis role; protected backup/evidence storage outside the primary host/domain. The current application and Compose have no Redis integration or service. Database failover quorum, power/network diversity and watchdog independence must be proven. Two replicas in one VM host do not survive that host failure.

The proposed self-operated database profile uses Patroni and three etcd voters with primary/standby replication; an approved existing local HA service can replace it. A future included Redis role would use primary/replica and three Sentinel voters or an equivalent supported local service. These HA profiles are not implemented or qualified in this tree. Place voters across three independent hosts/failure domains, configure authenticated private channels and explicit promotion/fencing policy, and test minority partition behavior. A two-host installation cannot satisfy that quorum profile without a separately placed voter. Failover does not prove data-loss guarantees; choose synchronous/asynchronous replication against measured latency and the declared RPO. Any Redis takeover contract must prove conservative rate limits before unrestricted admission.

Local DNS, NTP, CA, identity and vault are explicit dependencies. The independent watchdog uses a separate host/path and tested local paging fallback. A cellular modem needs carrier service even when internet egress is blocked; voice/internal paging needs its own power/network path. Record dependencies honestly.

## Hardware starting points

| Component | Benchmark starting allocation |
| --- | --- |
| Lab VM | 8 CPU threads, 16 GiB RAM, 80 GiB SSD for small fixtures |
| Each enterprise API/worker host | 4 vCPU, 8 GiB RAM, bounded logs and connection budget |
| PostgreSQL primary/standby | Each 8 vCPU, 32 GiB RAM, at least 500 GiB SSD starting budget with measured IOPS/headroom |
| Redis, only if included | Proposed failover footprint with 2–4 GiB working-set target; unmeasured |
| Platform monitoring | Separate 4 vCPU/8 GiB starting host plus retention budget |
| NMS/proxies, identity/vault, objects/backups | Separately sized from device templates, intervals, evidence/WAL and support needs |

At 50 operational events/second, 4.32 million events arrive daily. An assumed 3-KB normalized record including indexes yields approximately 91 GB for seven days. A 400-byte dedup receipt/index footprint adds approximately 156 GB for 90 days. Approximately 247 GB is already allocated before audit/incidents/queues/WAL/working space. Measure actual records and provision additional storage; 500 GB is a starting benchmark, not a safe universal bound.

A 500-event/second, 15-minute storm adds 450,000 events. Test skewed workspaces, index growth, autovacuum/receipt cleanup, backup impact, WAL, pool saturation and live reads. Raw metrics/logs/flows require independent sizing.

## Retention and storage controls

| Record | Proposed default | Preservation rule |
| --- | --- | --- |
| Normalized raw event evidence | 7 days hot | Preserve incident-linked evidence before expiry |
| Compact dedup receipts | 90 days | Old submissions require controlled replay/reconciliation |
| Recovered alerts/history | 90 days | Active/referenced records remain |
| Incidents/handover/knowledge/audit/protected copies | 24 months | Approved retention/holds can extend |
| UI replay changes | 24 hours | Older cursor triggers full resync |
| Done jobs / dead/quarantined jobs | 7 / 30 days | Resolve/preserve live-fault and incident evidence before cleanup |
| Operational logs | 30 days | Redaction; security/evidence policy separately applies |
| Recovery points | 35 daily base-backup points plus continuous WAL | Isolated encrypted copies and approved archive policy |

Implementation checkpoint: schema 017 provides reviewed data-owner policies, protective legal holds and bounded inventory payload compaction with a deletion ledger. Monitoring, operational, audit and backup tiers remain retained policy intent. Protected external copies, receipt/journal deletion, complete workspace removal and restore-time enforcement are still required. See [retention controls](RETENTION_AND_HOLDS.md).

The organization's data owner approves retention and legal holds. Cleanup preserves live/referenced/held records even when partitions expire. Removal exports and revokes the workspace first, then applies approved retention-aware cleanup. Shared backup expiry is documented; restore reapplies the current deletion/access-revocation ledger before service resumes.

Evidence objects have checksums and protected manifests, restricted write/delete roles and monitored archive lag. A checksum detects changed bytes; independently protected/signed manifests and controlled keys provide provenance. Do not call ordinary files or a database table immutable without the corresponding protection.

## Security responsibilities

Local OIDC/MFA, scoped memberships, parameterized SQL, forced RLS and separate infrastructure identities are mandatory. Review host root/database/vault powers explicitly. Support/emergency access is time-bounded and audited. Browser mutations require CSRF checks; uploads/Markdown/CSV exports are bounded and sanitized.

OIDC commissioning must verify the issuer and every advertised authorization,
token and JWKS URL: HTTPS, no embedded credentials or fragments, and no issuer
query. Provision the site CA through the deployment trust configuration; errors
must be resolved without disabling TLS verification. API discovery/exchange/key
requests are bounded and reject server-side HTTPS-to-HTTP redirects. Secure
cross-host provider endpoints and endpoint queries remain supported.

Revocation is currently local: user activity and current role/site membership
are read for every application request. Sessions expire after eight hours, and
successful logout deletes the PostgreSQL session before clearing its cookie.
If persistence fails, logout reports an error and retains the session/cookie.
IdP account disable prevents new login but does not terminate existing app
sessions; commission local disable/session removal as part of the operational
revocation procedure until a separately approved IdP revocation integration is
implemented and qualified. MFA and AD/LDAP policy remain provider-owned acceptance
requirements.

Connector targets/protocols are allowlisted, credentials stay in the local vault, gateway callbacks authenticate and replay-check, and logs/evidence/errors redact secrets. Scan signed offline release artifacts in the controlled build environment and verify them again before local import. Outbound internet is denied unless a named optional integration requires it.

The [threat model](THREAT_MODEL.md) defines verification and residual trust. [Installation and upgrades](INSTALLATION_AND_UPGRADES.md) defines bootstrap credentials, local CA, signing keys and offline patching.

## Backup/PITR and disaster recovery

Proposed production objectives: operator API availability 99.9% monthly; operational DB RPO ≤ 5 minutes and RTO ≤ 60 minutes. Identity/vault, managed NMS/proxies and evidence storage have separate objectives. Confirm targets through tests and operational staffing.

Daily consistent base backups plus continuous WAL archive support PITR. Monitor archive delay below the RPO threshold. Replication is not protection against accidental deletion. Encrypt copies and isolate them from the primary host/site and ordinary administration credentials; use approved immutable protection where supported.

Current implementation: [signed logical snapshots/current installation manifests](BACKUP_AND_RESTORE_PROOFS.md) and [GnuPG encrypted storage/key recovery](ENCRYPTED_BACKUP_STORAGE.md) provide artifact and private-recovery handling. Genuine GnuPG and live restored-data qualification remain pending. Physical base backups/continuous WAL/PITR, protected external custody, complete held-content recovery and independent operational release are still required by the supported production profile.

[Complete current-content preservation](CURRENT_CONTENT_PRESERVATION.md) binds current signed checkpoints to the exported full raw database snapshot. [Recovery review format 3](RECOVERY_REVIEW.md) requires the separately signed content backup/restore inspection and exact original inspection, then checks all independently indexed reconciliations and a fresh complete target snapshot. Content evidence covers the captured recovery point; it does not qualify genuine ciphertext/key recovery, original mutable-history preservation, custody, PITR or operational release.

Backup database/schema, audit/jobs/outbox, evidence, identity/vault recovery/configuration, deployment manifests, certificates/signing trust and managed NMS configuration/data. Keep encryption-key recovery independent and test it. A NOC database backup alone cannot restore its telemetry systems.

Recovery order:

1. Declare the platform incident through independent paging and engage the named recovery owner.
2. Fence failed writers/gateways and select the approved recovery point.
3. Restore required local DNS/time/CA/identity/vault dependencies and database/configuration.
4. Restore evidence/NMS as required, verify workspace boundaries and apply deletion/revocation ledger.
5. Bring up compatible API/workers with bounded replay and current lease generations.
6. Reconcile upstream fault state and ambiguous notifications before normal routing.
7. Validate local sign-in, representative alerts/service state, paging and operational actions, then resume access.
8. Record measured RPO/RTO, actual lost window, affected sites and corrective actions.

Perform an isolated restore at least monthly and approved failover/site-loss exercises. Maintain offline installation media, recovery keys, current contacts and printable procedures. Test identity failure, WAN partition, storage exhaustion and primary paging loss as distinct cases. Successful backup jobs do not replace restore evidence.

[Original row preservation](ORIGINAL_ROW_PRESERVATION.md) is now mandatory in recovery review format 3. Capture/fresh check require `NOC_REFERENCE_URL_FILE` for a second isolated complete reference restore, verify its full signed snapshot in the same read-only transaction, compare exact original rows with permitted recovery transformations and retain raw audit/lifecycle/receipt prefixes. Standalone SQL and bounded metadata/CLI checks pass; actual pgx/restore/encryption/custody/PITR/external dependencies, release and measured recovery objectives remain unqualified. Earlier format-1/2 review artifacts require genuine recapture through this procedure. That historical increment introduced no migration. The current source schema and complete migration-set admission are defined by [the backend schema authority](../backend/internal/dbschema/schema.go) and [ordered migrations](../backend/db/migrations/); do not substitute the historical schema030 pilot for the current supported set. The earlier Go/SQL mismatch is historical in [recovery compatibility](RECOVERY_SCHEMA_COMPATIBILITY.md). Its bounded database evidence does not qualify coordinated external stores, key custody, PITR or operational release.
