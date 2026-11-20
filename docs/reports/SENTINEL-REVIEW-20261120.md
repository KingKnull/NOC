# Sentinel current-source review — 20 November 2026

Sentinel has a substantial working Linux implementation, but the full release
remains **IN_PROGRESS / PARTIAL / UNQUALIFIED**. This review answers the requested
missing-feature assessment, the duplicate-instance error, dashboard removal and
email/Telegram/SMS/Outlook questions. It authorizes no roadmap execution or live
change. Older absence claims must be reconciled with current source.

Review implementation: **IMPLEMENTED**. Review verification: **PASSED** for the
inspection, reproduced configuration defect and scoped checks below. Review
qualification: **NOT_APPLICABLE**; product qualification stays **UNQUALIFIED**.
Blocker: **NONE** for the assessment. Remediation is **NOT_STARTED** by this review.

## The reported startup error

The host process check found PID **3370926**, started 20 November at 20:44:03
host-local time, running `.local/sentinel-dev/aether-sentinel run --config
.local/sentinel-dev/sentinel.yaml` with absolute paths. The user command attempted
another instance against those same directories. Native `lockedDirectory` uses
exclusive nonblocking flock; `sentinel_instance_active` is the ownership fence,
not evidence of corrupted state or a missing enrollment.

The sandbox process list could not see the host process. A permitted read-only
host `ps -C aether-sentinel -o pid,ppid,lstart,args` identified it. Read-only native
`inspect-installation` identified identity, metrics and log queue lock paths.
No process was stopped and no lock, credential, configuration or queue was changed.
Process presence alone does not establish collection or delivery health.

Keep the existing instance running when using the dashboard. If a manual instance
is needed, first stop its owning development launcher in its original terminal,
then start exactly one owner. Never delete `instance.lock` or `.collector.lock`:
recreating a locked inode could permit competing writers and lock metadata may
contain retained accounting. See [local operation](../sentinel/LOCAL-API-LOGS.md).
The native CLI should explain the duplicate-instance remedy directly; the
[development preflight](../../scripts/local-sentinel.mjs) already does so.

## Implemented capabilities that should be preserved

| Area | Current implementation | Remaining acceptance boundary |
| --- | --- | --- |
| System metrics | Exact kernel counters; interval aggregate/per-core CPU percentages; memory/swap, load, uptime, disk, filesystems, interface counters | Estate, long-run resources/cardinality, independent source coverage; VM numeric projection remains float64/ms |
| Enrollment and management | Per-agent identity, mTLS, independently approved optional HTTPS token mode, reviewed configurations and signed offline configuration cache | Production identity/PKI, clone/key loss, CA replacement/compromise and full installed lifecycle |
| Renewal | Scheduled renewal, immutable capture history, interrupted issuance/activation recovery and bounded expiry pilots | Expired/unissued recovery and CA/history lifecycle; current source must not inherit historical qualification |
| Logs | File/journald sources, encrypted checkpointed queue, stable originals/receipts, input observations, durable refusal/gap accounting, attempt fairness and central search | Admission fairness, poison handling, sustained fleet/estate/large-history capacity |
| Software and FIM | Native dpkg snapshots, explicit-file hashing, typed originals/receipts, independent publication/baselines and operator-created FIM incidents | Other package managers, recursive/watch coverage if required, actor attribution and broader custody/recovery |
| Process/service/probe collection | Scoped process counters/RSS/threads, read-only systemd snapshots; TCP/DNS/TLS/HTTPS probes | Process percentages/executable inventory; commissioned service/permission/transition and integration estate |
| Packaging/recovery components | Signed offline Debian packages, compatible update/rollback/uninstall; authenticated interrupted-publication recovery | Commissioned system-account install, distro/architecture matrix, staged fleet rollout and actual multi-store recovery |

Sources: [native factory](../../backend/internal/sentinel/schedules.go),
[enrolled runtime](../../backend/internal/sentinel/daemon.go),
[native ledger](../sentinel/README.md),
[signed releases](SENTINEL-SIGNED-RELEASES.md),
[approved configurations](SENTINEL-APPROVED-CONFIGURATION.md) and
[FIM incidents](SENTINEL-FIM-INCIDENTS.md).

## Prioritized gaps and improvements

Urgency here follows the engineering charter and does not change catalogue priorities.

| Urgency | Finding and concrete improvement | Evidence / owning work |
| --- | --- | --- |
| P1 | **Finite retention eventually prevents normal operation.** Add visible remaining budgets and a governed archive/reclamation design preserving original, receipt, deduplication, authority and audit references. Merely hiding agents does not recover retained capacity. | [Store limits](../../backend/internal/platform/sentinel_store.go); migrations [027](../../backend/db/migrations/027_sentinel_control.sql), [028](../../backend/db/migrations/028_sentinel_certificates.sql), [029](../../backend/db/migrations/029_sentinel_records.sql): 100 agents/enrollments per workspace, 32 configurations and 64 certificates per agent, 100,000 samples/typed records per workspace, 4,096 typed records per agent. These are retained counts, not active-only limits. No reclamation was implemented here. |
| P1 | **Typed head failure can block both software and FIM.** Define reviewed disposition/quarantine with immutable retained originals and explicit pending versus rejected states; keep current authority and receipt fences. | [DeliverRecord](../../backend/internal/sentinel/records_client.go) peeks one shared FIFO head and ACKs only a matching receipt; [FIM operating contract](../sentinel/FILE-INTEGRITY.md) explicitly documents cross-category blocking. Disabling an old capture scope can deny replay indefinitely. |
| P1 | **Backlog and sustained capacity remain partially verified.** Complete the existing changed-worker finite qualification, then declared continuous/fleet admission, outage/replay and resource envelopes. | SEN-INDEX-037: current [worker](../../backend/internal/platform/logs_worker_receipts.go) already selects one bounded **80-record/8MiB** batch. The old “80-item product change NOT_STARTED” statement is stale. Current task records retain pending standalone005 acceptance; its inspected aggregate still says `running`, which is not a completion pass. Preserve index/rule/claim deadlines. |
| P1 | **Complete operational recovery is still open.** Verify endpoint identity/pending/queue keys, protected originals, SQL, VictoriaMetrics and VictoriaLogs together, with failure injection on supported filesystems. | Existing SEN-STORAGE-007 and recovery gates; controlled syscall/tmpsfs cases and SQL-only restores do not certify power/media/host loss. O_TMPFILE/proc-descriptor publication requirements need real filesystem/service-user qualification. |
| P1 | **Renewal blockers are under-reported.** Report impending CA expiry/history exhaustion before an agent is stranded; define approved same-agent recovery rather than resetting identity. | [RenewalDue](../../backend/internal/sentinel/renewal.go) withholds renewal at 64 fingerprints or when the CA cannot extend validity. The enrolled runtime initializes reported renewal to `current` and does not emit the already-defined `ca_expiry`/`capacity` states on these paths. Source finding, not an executed expiry reproduction in this review. |
| P2 | **Dashboard removal is missing.** Implement an authorized, audited remove/archive lifecycle that revokes intake, removes the endpoint from the ordinary active fleet, and retains accessible historical evidence. Keep irreversible erasure as a separate retention-governed operation. | [Dashboard](../../frontend/src/SentinelPanel.tsx) offers “Revoke this agent”; [backend revoke](../../backend/internal/platform/sentinel_operators.go) disables its source. [Schema027](../../backend/db/migrations/027_sentinel_control.sql) permits only active/revoked agent states; no native archive/delete route exists. Revoked records remain in the default fleet and count toward retained limits. |
| P2 | **Dashboard-generated starter YAML is invalid.** Replace unsupported `collection_interval_seconds` / `collectors.host_metrics` fields with the actual `system`/optional collector schema; generate exact next revisions without Number precision loss. | “Insert starter YAML” and the no-history prefill fallback in [SentinelPanel](../../frontend/src/SentinelPanel.tsx). A private file containing the current starter was rejected with exit1 by the freshly built native CLI. A private copy of the documented example passed. Both controls also use `Number(...)+1` for an otherwise exact uint64 revision contract; that precision risk was source-inspected only. |
| P2 | **Alert channel onboarding is missing.** Add explicit delivery configuration/status, secret references, destination approvals and truthful test outcomes for the requested providers, reusing the existing paging outbox. | Existing PAG-010 SMTP, PAG-011 SMS and PAG-013 Telegram below. No direct SMTP/Microsoft Graph/Telegram/SMS adapter was found. No provider message was sent. |
| P2 | **Collector coverage is narrower than the specification.** Define the supported first-release profiles, then add justified gaps: RPM/other managers, network address/routes/connections inventory, hardware/SMART/sensors and database/container/application profiles. | [Config](../../backend/internal/sentinel/config.go), [system collector](../../backend/internal/sentinel/system.go), [process collector](../../backend/internal/sentinel/processes.go) and [remaining-family plan](../plans/SENTINEL-NEXT-FAMILIES.md). Existing probes and application log files do not establish those complete inventory/metric families. |
| P2 | **Linux release acceptance is incomplete.** Qualify the actual hardened system-account installation, upgrades/rollback/uninstall, permissions and representative Debian/RPM estate before broad distribution. | [Prepared service](../../deployment/aether-sentinel.service); existing Debian13/amd64 disposable dpkg and user-manager pilots. Windows/macOS remain future scope. Fleet rollout/resource and production acceptance are separate. |

The local [host-history report](LOCAL-HOST-LOGS-20261120.md) also records a bounded
10,000-event queue, partially reconciled 51-snapshot import and millions of older
journal records retained as encrypted archives. Those archives are not searchable
events. Current capture checkpoints, receipts and index counts must be reconciled
before claiming complete history; this review did not change the active import.

## Where email, Telegram, SMS and Outlook currently belong

The current navigation is **Operations → Paging routes**, **On-call coverage**
for recipients, and **Paging outbox** for attempts, accepted/unknown delivery and
human acknowledgment. [Route forms](../../frontend/src/CreateDialog.tsx) accept
primary/fallback **gateway route references**; they contain no provider settings.
This explains why there is no SMTP host, Outlook account or Telegram bot field.

[PagingFromEnv](../../backend/internal/platform/config.go) configures one primary
and one fallback [HTTPS webhook transport](../../backend/internal/platform/paging.go):
`NOC_PAGING_URL`, `NOC_PAGING_ALLOWED_HOSTS`, `NOC_PAGING_TOKEN_FILE`, plus
`NOC_FALLBACK_PAGING_URL`, `NOC_FALLBACK_PAGING_ALLOWED_HOSTS` and
`NOC_FALLBACK_PAGING_TOKEN_FILE`. Callback tokens and enrolled workspace allowlists
are separate. See [deployment configuration](../DEVELOPMENT.md). These are gateway
credentials, not SMTP credentials, bot tokens or SMS provider credentials.

| Requested channel | Actual current status | Required next work |
| --- | --- | --- |
| Email/SMTP | Generic outbound HTTPS gateway exists; native SMTP and commissioned mail delivery are missing (PAG-010) | Select and commission the SMTP/gateway contract; protect credentials and recipients; distinguish acceptance, delivery uncertainty and acknowledgment |
| Outlook / Microsoft365 | No direct Outlook/Graph adapter or account-setup form | Declare whether the approved mail relay or Microsoft Graph is required, including the deployment's authentication policy; extend the existing email work rather than pretending gateway references are mail accounts |
| Telegram bot | No native bot adapter or qualified gateway mapping (PAG-013) | Approved chat destinations and protected token; bounded retries/fallback and provider-specific acceptance semantics |
| SMS gateway | No native provider/SMPP adapter or commissioned recipient path (PAG-011) | Choose the actual gateway, recipient mapping, authenticated delivery receipts and ambiguous/fallback behavior |

HTTP success at the gateway is acceptance only. It cannot establish recipient
delivery or human acknowledgment. Existing paging intents, leases, stable delivery
IDs, review/callback/authorization and deadline fences should remain the common
pipeline; adding a second notification system would duplicate those controls.

## Executed verification and limits

Revision: `5b58f574b742e295fbc28c386e1b1c1b0a1c047a` plus preserved concurrent
frontend/document work. [195 completion source identities](../../artifacts/verification/sentinel-review-20261120/source-identities.json)
and [results](../../artifacts/verification/sentinel-review-20261120/summary.json)
are retained. Tests used the shared checkout, not a frozen installed image.

| Check actually executed | Outcome |
| --- | --- |
| Go1.26.10 native/logcollector/typed/control/proof/auth/CLI tests | **224 top-level tests / 768 passing test events**, seven packages exit0; **11 explicit opt-in skips** |
| Go1.26.10 platform tests matching `^(TestSentinel\|TestNativeListener\|TestLogWorker\|TestLogIndexBatch)` | **45 top-level tests / 161 passing test events**, exit0; **23 explicit installed/database/store skips** |
| Scoped Go vet for those seven packages and platform | Exit0 |
| Native CLI build to `/tmp/noc-sentinel-review-20261120` | Exit0; binary hash retained |
| Node24.16 Sentinel component suites, `--test --test-isolation=none frontend/tests/sentinel*.test.mjs` | **40 named tests**, exit0, zero skips |
| Current dashboard starter / private documented example | Starter rejected exit1; documented example accepted exit0; artifact inputs/results retained |
| Read-only host process / installation inspection | Existing instance and three lock directories identified; no live state mutation |

Go commands used `GOTOOLCHAIN=local GOMAXPROCS=2` and the existing workspace
Go cache. Initial native/API attempts failed when the sandbox denied localhost
listeners; permitted retries passed. Initial Node default-isolation output counted
only seven file wrappers, so it is not used as named-test evidence; the explicit
isolation follow-up reports the 40 named cases. Exact outputs and the 34 skipped
Go test identities remain in the retained results. No race, new installed lab,
browser, full application suite or provider-delivery acceptance ran here.

This review changes documentation only. No migration, deployment, live service,
credential, agent, firewall or outbound notification changed. The next bounded
implementation candidate is the invalid starter/duplicate-instance guidance fix,
followed by the requested audited agent-removal and channel-setup design. Existing
SEN-INDEX-037 qualification continues to be tracked independently; this review
does not start or close it.
