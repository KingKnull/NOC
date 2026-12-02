# Local Splunk Universal Forwarder cutover — 21 November 2026

Implementation: **IMPLEMENTED**. Verification: **PASSED for the bounded local
cutover below**. Qualification: **UNQUALIFIED** for fleet, sustained capacity,
gap-free capture, recovery and production. Blocker: **NONE** for the local
replacement. This supersedes Sentinel intake repair as the active collection
objective; it does not close the old quarantined-receipt recovery work.

The user requested replacing Sentinel and explicitly selected AETHER ATLAS as
the destination after the raw transport acknowledgement limitation was explained.
[ADR-051](../ARCHITECTURE_DECISIONS.md#adr-051--splunk-universal-forwarder-with-the-atlas-raw-tls-receiver),
[plan](../plans/SPLUNK-FORWARDER-CUTOVER.md), and
[operating contract](../log-intelligence/SPLUNK-FORWARDER.md) define the scope.

## Installed outcome

- The supplied **Splunk Universal Forwarder 10.6.2.5 amd64** Debian package is
  extracted under the private local profile and runs as the unprivileged current
  user in enabled `aether-splunk-forwarder.service`. Its reviewed file SHA-256 is
  `0853b8e0adfdf626f7a2561859002cdbdbe5222c6375e3a402142cc1534ef922`.
  This is identification of the local download, not independent vendor signing
  qualification. No root package installation, production deployment or schema
  migration occurred.
- Atlas remains the receiver, encrypted-original owner and search platform.
  Raw mutual TLS uses `127.0.0.1:17414`, client CA and fingerprint pinning, explicit
  source/workspace and peer CIDR. UF validates the server CA and name. Existing
  RFC5425 TLS remains octet-counted; raw newline mode is a separate opt-in.
- New source: `51b3ecfa-403c-44bf-a9b7-369d166ad8b1`, **Splunk UF · local host**.
  Existing development operator/reviewer identities performed the versioned
  two-account source workflow. This is not independent human production review.
- Source `0f805284-bdbe-47fe-8e8e-797fbd709ff6` is disabled through the audited
  source lifecycle API after successful UF delivery. Sentinel is absent as a
  process, port 9443 is closed and `make dev` no longer builds/launches it or
  consults its lock/profile. Inherited `NOC_SENTINEL_*` variables are stripped.
  Historical backend compatibility, enrollment, source, receipts and originals
  remain. Disabling the source is a new audit/version record, not history deletion.
- Inputs are 25 readable prior host files plus API output and the labelled probe
  file, and the packaged `journald://atlas_local` modular input. Native journal
  `MESSAGE` delivery was verified before broadening the initial identifier scope;
  the generated checkpoint is retained. Vendor internal/script and destructive
  batch inputs are disabled. No additional root capabilities were granted.
- The actual console source view, source-filtered search and separate authorized
  original dialog were verified in Chromium 157 with no page errors. Screenshots
  and exact protected-original hashes are retained.

## Executed evidence

Artifacts are under
[`artifacts/verification/splunk-forwarder-cutover-20261121/`](../../artifacts/verification/splunk-forwarder-cutover-20261121/).
`source-hashes.json` identifies the changed product/helper/test files; this
checkout also contains unrelated concurrent Svelte and rule work, which was
preserved. Evidence timestamps use UTC; this report's date uses local time.

| Check | Actual result and boundary |
| --- | --- |
| `node --test --test-isolation=none scripts/local-forwarder.test.mjs scripts/local-logs.test.mjs scripts/dev-processes.test.mjs scripts/local-sentinel.test.mjs` | 25 passed, zero failed/skipped; private profile, locks, bytes and child lifecycle regressions. |
| `python3 -m unittest discover -s tests/integration -p test_splunk_forwarder_setup.py -v` | Three passed; approval retry, refused disabled/foreign source, native checkpoint preservation and vendor-input disablement. |
| Full `go test ./internal/logintel` | 118 top-level tests/331 passing test events; two explicit live-VictoriaLogs opt-in skips. `logintel-tests.jsonl` preserves exact names. |
| `go test ./internal/platform -run 'Test(RawTLS\|LogIngestion\|LogCollectorSource\|LogSource)' -count=1` | Three top-level tests/eight passing test events, zero skips. Actual deployment-bound mTLS fixture tests wrong pin, peer, workspace and disabled source, plus exact retained originals. `platform-tests.jsonl`. |
| Raw/syslog/RFC6587 focused tests normally and under `-race`; deployment raw-binding test under `-race` | Passed. Numeric-leading lines, blank separators, draining oversized raw lines without losing the next line, anonymous denial and unchanged syslog framing. Disposable fixture evidence only. |
| `go vet ./internal/logintel ./internal/platform` | Passed with the documented Go 1.26.10 toolchain. |
| `npm --prefix frontend run check`, `test`, `build` | Passed with Node 24.16.0; 20 current frontend cases, zero skipped. Concurrent Svelte code is the served entrypoint. |
| `splunk btool check`, Node/Python syntax and scoped diff checks | Passed for the final native journald/raw TLS configuration. Generated vendor passwords/license-pool state are retained on retries. |
| `configure-local-splunk-forwarder.py --verify` | Passed after the raw receiver correction and again after native journald activation. `activation.json` records the exact file probe event and original SHA-256. |
| Real source/UI/original | `browser.json`, `forwarder-source.png`, `forwarded-original.png`; real login/API/store, no response fixtures. The original preview exactly matches the labelled probe. |
| Genuine application event | `installed.json` verifies a real API startup line against the private API log and original SHA-256, separately from probes. |
| Native journald | `native-journald-activation.json` verifies exact MESSAGE; `journal.json` independently verifies a different identifier after full readable-host scope was enabled. Vendor checkpoint survives actual service stop/start. |
| Actual lifecycle/security | `installed.json`: stop UF → API ready and UI HTTP 200; restart UF → active; anonymous/plaintext rejected, trusted-CA but unpinned client produces no searchable test event; ports 9443/8089/8000 closed; no native collector. `final-state.json` also confirms no inherited native environment. |
| Historical retention | All **10,000** pending native `.event` files and **10,009** enumerated queue/identity/key files match their recorded sizes and SHA-256. `legacy-retention-before.json` is a hash census taken after orderly native stop; subsequent checks match. No encrypted queue was replayed, deleted, reset or declared recovered. |

## Failures found and corrected; limits retained

Early cutover probes timed out. Actual raw file streams contain blank lines;
the strict syslog reader closed those connections. The explicit raw mode now
ignores blank separators and drains oversized lines with bounded memory and the
existing read deadline, preserving subsequent complete lines. Syslog retains its
strict behavior. Regression, race and installed verification followed the fix.

The initial scripted journal attempt first used incompatible journalctl options,
then produced fragmented JSON via raw output. It is **disabled**, replaced by
Splunk's packaged journald input, and its cursor/queue and intermediate received
records remain diagnostic history. The native input was commissioned in a
labelled identifier scope before reusing its vendor checkpoint for readable host
scope. No checkpoint was fabricated. Current raw journal originals are MESSAGE
text; they are not full original journal JSON or cursor attestations.

The one-time EOF file boundary does not prove exclusion of every historical
line: previously unchanged files without persisted seek data replayed older
content after follow-tail was disabled. The final source's received counter
(49,080 at the recorded final-state snapshot, still increasing) includes overlap,
diagnostics and labelled tests; it is not a count of unique new host events.
Some earlier attempts have ambiguous delivery and retained staged receipts.
No history was deleted to hide those observations.

Raw TLS has no per-event durable application or Splunk indexer acknowledgement,
stable producer identity or original file offsets. Newline framing excludes line
delimiters, ignores empty lines, rejects records above 65,536 bytes and cannot
reconstruct arbitrary binary/multiline originals. Connection loss, rejection,
shutdown and receiver outages can lose events; replays can duplicate them.
Asynchronous indexing can lag acceptance. There is no lossless/exactly-once,
old-backlog recovery, CPU metric, FIM, software-inventory or production claim.

The service is enabled for the user's systemd manager, not certified for
unattended boot without login. Local leaf certificates expire after 30 days
(CA: 90); renewal remains an operating requirement. The unprivileged vendor
process logs an OOM-score-adjustment permission warning; no privileges or
security controls were relaxed to suppress it. The concurrent Svelte migration's
tall sidebar/content spacing remains separate UI parity work; this task did not
redesign that console.

Next action: operate the documented UF service and renew local TLS before expiry;
separately scope reviewed recovery of the retained native quarantined receipts.
Restoring native collection would require explicit cutover/source reapproval;
there is no automatic launcher fallback. Do not start that recovery or other
roadmap work merely because this local replacement is complete.


## Operational status continuation — 21 November 2026

Implementation: **IMPLEMENTED**. Verification: **PASSED** for this inspection
increment. Qualification remains **UNQUALIFIED** for lossless/fleet/recovery/
production operation. Blocker: **NONE** for the status tool; the sender of the
kill event described below remains unidentified.

`make forwarder-status`, backed by `scripts/inspect-local-splunk-forwarder.py`,
now checks the private selection against the commissioner's shared canonical
binding, actual UF process identity, a UF-owned established socket to Atlas,
retained native journal checkpoint, server TLS identity, certificate dates,
API readiness, source scope/enabled state, storage availability and source-filtered
search evidence. It separates recent acceptance from recent search projection.
Empty, quiet, stale, future-clock and missing observations remain explicit;
quiet is a warning and does not mean either delivery or outage. Exit zero means
required checks passed, never lossless capture. The TLS probe sends no log event
and does not claim an application ACK.

The tool does not start/stop processes, change permissions or configuration,
rotate credentials, re-enable sources, reset checkpoints, inject logs, or read
protected originals. Existing login/search audit/history is a normal consequence
of authenticated API reads. No backend, frontend, database/schema, runtime memory
policy or dependency change was needed. The setup's listener dictionary was
extracted into one shared function rather than duplicating its identity policy.

Executed verification:

- `python3 -m unittest discover -s tests/integration -p 'test_splunk_forwarder_*.py' -v`:
  **19 passed**, zero failed/skipped. Cases include active-but-disconnected UF,
  unavailable Atlas/TLS, wrong process/certificate/source, malformed search,
  disabled source, missing/symlink checkpoint, quiet data, expiry/renewal and
  redaction of authentication exceptions. Tests prohibit mutating helper calls.
- Python compilation, the actual `make forwarder-status` target, and direct
  Python inspection pass. The live check observes an established socket owned
  by UF, TLS1.3 server identity, ready API, enabled source, available storage and
  recent acceptance/search observations. No fixture responses are used by that
  live invocation. Source event counters include the previously documented
  overlap/diagnostics and are not unique-delivery counts.
- The actual local client/server certificates expire **20 December 2026 at
  23:04:36 UTC**; the CA expires **18 February 2027 at 23:04:36 UTC**. The tool
  warns within seven days and reports expired/not-yet-valid certificates as
  failures; it does not silently renew them.
- Evidence is isolated under
  `artifacts/verification/splunk-forwarder-cutover-20261121/status-followup/`
  (`status.json`, `make-status.log`, `tests.log`, `source-hashes.json`). Prior
  cutover artifacts remain historical snapshots rather than being overwritten.

During the first continuation read, the old API launcher log and user-service
journal showed both API and UF receive SIGKILL at **01:45:24 local on 21 November
2026** (23:45:24 UTC on 20 November). The available journal does not identify the
sender or establish an OOM cause. A user-owned replacement development launcher
was already validating retained originals, then became ready; another external
launcher replacement produced a later readiness window. No process was signalled
or duplicate owner started by this continuation. The inspector correctly reported
UF active but receiver/API unavailable during one window, and then passed against
the ready installation. Core-service failure policy and security were unchanged.

Next action: use the status command for local diagnosis and arrange reviewed TLS
renewal before expiry. If unexplained SIGKILL recurs, collect authorized process/
service audit evidence of its sender; do not attribute it to UF or suppress core
failures without evidence. Native backlog recovery and product roadmap work remain
separate from this completed continuation.

## Host-installed forwarder configuration — 21 November 2026

The user requested configuration for UF already installed on the machine,
replacing use of the project-local package. This continuation **prepares that
configuration**; it does not claim the host installation was cut over.

Host inspection observed the installed `splunkforwarder` Debian package at
10.6.2.5, `/opt/splunkforwarder`, and active `SplunkForwarder.service` as
`splunkfwd` (PID 499918 at the snapshot). The legacy user service was also active
(PID 498981). These are transient process observations, not delivery proof.
The system account is distinct from the current user's private project profile.

Implementation: **IMPLEMENTED** for configuration preparation. Verification:
**PASSED** for that bounded scope; host installation/effective configuration and
delivery **NOT_RUN**. Qualification: **UNQUALIFIED** for installed/full-parity,
continuity, fleet and production. Blocker: **NONE** for the requested preparation;
administrator cutover/permissions and private-log handoff remain separate work.

Public templates are under `deployment/splunk-forwarder/atlas_forwarder/local/`.
`scripts/prepare-installed-splunk-forwarder.py` exports exactly three configuration
files, the CA certificate and the existing pinned client certificate/key, under
private, git-ignored `.local/splunk-forwarder/installed-app/atlas_forwarder`.
It exports no server/CA private key or Atlas credential. It validates the selected
listener, exact client certificate, matching client key, trusted client/server
chains and certificate lifetimes. It refuses changed retained exports, does not
replace trust, and makes no service/source/selection/checkpoint/queue change.
The generated app disables 19 vendor file/script/batch/fschange input stanzas.
Initially only the labelled test file is enabled; journal access and scope require
the documented commissioning decision.

The [administrator runbook](../../deployment/splunk-forwarder/README.md) preserves
the installed instance's identity and system-local configuration, uses a separate
root-owned/group-readable app, and requires effective btool precedence checks
before stopping the old user service and restarting the installed service. The
same Atlas source/client identity is reused; do not disable that shared source
or run overlapping host capture. Exact labelled search/original proof is required
after installation. Optional journal membership, restricted identifier testing,
subsequent broadening and rollback are explicit manual steps. No host permission
grant or service interruption was performed by this continuation.

Ten preparation checks pass: raw authenticated output settings; CA path; enabled
probe; disabled/restricted journal; all 19 vendor input overrides; exact five-file
export allowlist; private non-symlink app paths; unchanged-byte repeat generation;
git exclusion of the secret bundle; and Python compilation. Certificate/key/trust/
lifetime validation runs during successful preparation. Native installed btool
`check` and outputs/server/inputs lists then pass against the app merged with the
relevant installed public defaults, metadata, specifications and bootstrap
`conf.conf` in an isolated temporary directory. Expected raw/TLS/CA/client/input
stanzas were asserted in the output rather than trusting exit zero alone.

Earlier verification attempts were insufficient: direct native btool could not
write its installed log under the unprivileged account; incomplete isolated trees
omitted bootstrap `conf.conf` and returned no effective stanzas despite exit zero.
Broad default/metadata copy attempts encountered unreadable authentication/local
metadata and were narrowed to public required files; no private host auth/local
metadata was copied. Initial failed/incomplete output is retained, and the later
`native-summary.json` supersedes those attempts for the isolated app scope. This
does not verify the running host's higher-precedence `etc/system/local`, deployment
apps, actual TLS connection, source acceptance, or search/original delivery.

Evidence: `artifacts/verification/installed-splunk-config-20261121/` contains the
preparation summary, native final/initial logs and summaries, and source hashes.
No TLS key contents or credentials are stored in these evidence artifacts.
No unrelated backend/frontend suites were run for this configuration increment.

The old API/probe/custody files remain private `0600` files under `0700` project
directories. They are **not readable by `splunkfwd` and not collected by this app**.
Stopping the old service ends its direct collection of them. Do not relax the
profile's permissions/ACL checks or claim collection parity: a bounded, separately
permissioned handoff needs its own implementation/review. The old status/setup/
custody helpers still target the extracted package/user service and must not be
used to infer installed-service health. Raw no-ACK/replay/line-framing limits from
the earlier transport contract remain unchanged.

Next action: follow the reviewed administrator installation and labelled delivery
proof, then journal commissioning; explicitly decide private application/custody
handoff scope before claiming full replacement. No schema migration, production
deployment, package reinstall, security relaxation or roadmap implementation was
performed by this configuration request.

## Old-runtime removal and host app copy — 21 November 2026

The user subsequently explicitly requested stopping/deleting the old forwarder
and copying the input/other files to the installed forwarder. This supersedes the
earlier two-active-services and prepared-only snapshot. Implementation is
**IMPLEMENTED**, verification **PASSED** for removal/copy/effective configuration,
qualification **UNQUALIFIED** for activated delivery, full capture parity,
continuity, fleet and production. There is no blocker for the completed requests;
activation and commissioning remain separate operating actions.

At 01:45:43 UTC on 21 November 2026 (03:45:43 Africa/Tripoli), removal verification
showed `aether-splunk-forwarder.service` not-found/inactive with MainPID 0, no
project-local UF processes, and the extracted `.local/splunk-forwarder/package`
and user unit absent. The exact service/owned executable were checked before the
stop; removal was restricted to that runtime and unit. After an orderly stop,
all retained `etc`/`var` configuration, credentials, diagnostic logs, checkpoints
and queues were copied to private
`.local/splunk-forwarder/retired-project-forwarder-20261121T014537Z` and verified
against content/mode/symlink manifests before deleting the package. The archive
contains 421 regular files, 19,355,550 bytes; a subsequent read verifies the
archive again. Socket/FIFO state is not a recovery-state claim. Atlas's separate
profile/TLS/selection/prepared-app hashes are unchanged. API readiness and UI
returned HTTP 200 after removal. The installed system service remained active
with the same PID 499918 and was not signalled or reconfigured by removal.

The requested copy then installed exactly:

```text
/opt/splunkforwarder/etc/apps/atlas_forwarder/local/inputs.conf
/opt/splunkforwarder/etc/apps/atlas_forwarder/local/outputs.conf
/opt/splunkforwarder/etc/apps/atlas_forwarder/local/server.conf
/opt/splunkforwarder/etc/apps/atlas_forwarder/auth/ca.pem
/opt/splunkforwarder/etc/apps/atlas_forwarder/auth/client-combined.pem
```

The target was absent before copying. All five installed SHA-256 values match
the reviewed private bundle and all files are readable as `splunkfwd`.
Directories are `root:splunkfwd` mode 0750; files are mode 0640. Existing
`etc/system/local/server.conf` bytes and installed-service state/PID match their
before-copy snapshots. No server private key, CA private key, old fishbucket or
old journal checkpoint was copied into the installed service. Its probe file was
created without truncation. No test event was injected and no source state or
Atlas database/schema was changed.

Actual native `bin/btool` check and effective output/server/input lists run as
`splunkfwd` pass against the real installed configuration. Assertions verify
`127.0.0.1:17414`, raw/non-compressed/no-indexer-ACK forwarding, mandatory server
certificate/name verification, expected client path and effective Atlas CA.
All 19 vendor file/script/batch/fschange inputs are disabled, the labelled probe
monitor is enabled and `journald://atlas_installed` is disabled. Local parsing
normalizes btool's HOME/ETC macro and relative-script expansions before comparing
stanzas; initial parser mismatches did not cause configuration rewrites.

The first non-interactive sudo attempt required authentication and stopped before
any `/opt` write; absent target/empty review directory were read back before the
authenticated retry. Authentication used the local terminal prompt; no supplied
credential was written into scripts, command arguments or evidence files. The
first `splunk btool` wrapper attempted ownership repair and warned because this
app is intentionally root-owned. Native `bin/btool` bypasses that wrapper and
checks cleanly without ownership changes; its successful checks supersede that
warning. The runbook now uses native btool rather than recommending a recursive
ownership change. No private effective-config logs were published in artifacts.

Evidence is under
`artifacts/verification/installed-splunk-config-20261121/removal/` (`before.json`,
`after.json`) and `installation/summary.json`, with source identities and the
read-back assertion script. Detailed btool logs remain in private
`.local/splunk-forwarder/installed-host-review/`. The private retirement marker
records the archive location. Preparation was rerun after removal and still
works without recreating the old package. No unrelated application suites were
run for this installed configuration operation.

The installed service was **not restarted**, so the copied app has not been
loaded by that already-running process. Installed forwarding/delivery remains
**NOT_RUN**. Its initial enabled input is only the labelled test file; journal
access/scope and private API/custody file handoff are still uncommissioned. The
old user runtime is removed and cannot be resumed with a simple enable/start;
restoring it requires a separate reviewed reinstall/recovery decision.

Next action: operator activation of `SplunkForwarder.service`, exact labelled
event/search/authorized-original verification, then journal commissioning and a
separately scoped private-log handoff. Do not infer delivery from copied files,
an enabled Atlas source, btool success or a running pre-restart process.

## Requested system-local placement — 21 November 2026

The user explicitly corrected the destination to
`/opt/splunkforwarder/etc/system/local`. Implementation **IMPLEMENTED**,
verification **PASSED for file placement/effective configuration**, qualification
**UNQUALIFIED for activated delivery/parity/production**, blocker **NONE** for
this requested copy. No service restart or collection-scope expansion was made.

Preflight found the destination contained its instance `server.conf` and README;
the previously installed app was now service-owned, and the system service's
PID was 646887. Those differences from the older app-copy snapshot were already
present, not initiated or reversed by this operation. Source app files were read
and retained unchanged. Existing destination files were backed up privately to
`/var/backups/aether-atlas/splunk-system-local-20261121T021221Z`, with before-file
hash/ownership/mode metadata and private native diagnostics. No source app was
removed and no old runtime was restored.

The resulting destination contains `inputs.conf`, `outputs.conf`, `server.conf`,
`ca.pem` and `client-combined.pem`, all `splunkfwd:splunkfwd` mode 0600, matching
the existing private server-config convention. Inputs and certificate/key bytes
match the source. Outputs change only the Atlas client-certificate path to
`/opt/splunkforwarder/etc/system/local/client-combined.pem`. The instance
`server.conf` is **not overwritten with the CA-only template**: its other
settings are preserved and only `[sslConfig] sslRootCAPath` is set to
`/opt/splunkforwarder/etc/system/local/ca.pem`. Ambiguous duplicate target
sections/keys would fail closed. No server/CA private key was introduced.

Scoped pre-write merge checks cover an absent SSL section, an existing section
with other settings, and replacement of a prior CA path, retaining other
configuration fields. Python compilation passes. The administrator operation
read back all five files and verified exact new bytes, owner/group and mode;
it compares other server fields before/after. Actual native btool runs as the
service account before/after with explicit SPLUNK_HOME/SPLUNK_ETC and verifies
the effective CA and client paths. All reads/checks pass. Running service state
and PID match across the operation; it was not restarted or signalled.

The summary is at
`artifacts/verification/installed-splunk-config-20261121/system-local/summary.json`.
Only path/hash/result metadata is exposed there. Original configuration and
detailed effective-config diagnostics remain in the root-private backup.
The supplied authentication credential was used only at the local sudo prompt,
not embedded in scripts/arguments or saved in evidence. No unrelated application
suites, database/schema migration, production deployment or permission broadening
were performed for the location correction.

System-local now has precedence over the retained app copies. The runbook's
journal edit path is corrected accordingly; its previous app installation
commands are historical. The preparation helper still stages an app layout and
must not be used to replace the merged instance server file. Only the existing
probe input is enabled; journal collection is disabled. Delivery remains NOT_RUN
until a separate restart and exact event/original check. Next: operator activation
of the installed service, proof of delivery, then journal/private-log commissioning.


## Missing-input diagnosis — 2 December 2026

The user reported no new logs after removal of the old project forwarder.
The read-only installed inspection confirms an **incomplete input migration**:
the copied configuration is a commissioning profile, not the old capture scope.
No runtime configuration, permission, service, queue or checkpoint was changed
by this diagnosis; no event was injected or protected original read.

Implementation: **IMPLEMENTED** for diagnosis only. Verification: **PASSED**
for the stated installed configuration/API/TLS observations. Qualification:
**UNQUALIFIED** for delivery, capture parity, continuity and production.
Restoration remains unfinished; service-account access and the new capture/
backfill boundary must be checked before activating migrated real inputs.

Observed at 23:12:57 UTC on 1 December 2026 (01:12:57 Africa/Tripoli on
2 December):

- `SplunkForwarder.service` is active as `splunkfwd`, PID 710386, with start
  time **21 November 2026 at 04:13:34 Africa/Tripoli**. This is later than the
  system-local copy. The earlier statement that no later activation had been
  observed is historical; a restart alone cannot supply the missing inputs.
- Actual native `bin/btool` input/output/server reads as `splunkfwd` exit zero.
  The sole enabled file monitor is
  `/opt/splunkforwarder/var/log/atlas-input/probe.log`; this file is **0 bytes**.
  `[journald://atlas_installed]` has `disabled = true` and retains the
  `journalctl-identifier = atlas-uf-installed-check` commissioning restriction.
  The 19 vendor capture stanzas remain disabled.
- The retained old `etc/system/local/inputs.conf` has **29 enabled file
  monitors**, including API/custody files and explicit host log files, plus
  enabled `[journald://atlas_local]`. None of those real file monitors is
  present in the new effective input list. The old journal checkpoint and
  fishbucket remain retained, not migrated or reset.
- The effective output is still `127.0.0.1:17414`, raw/uncompressed, without
  indexer ACK, with output certificate/name verification enabled. Client and
  CA paths resolve to the requested `etc/system/local` files. The separate
  server-management SSL default is not the TCP output verification setting.
- A forwarder-owned established socket was observed during the initial read;
  a later socket snapshot was empty. The receiver subsequently passed an exact
  retained-server-identity TLS 1.3 check. These are point-in-time observations,
  not a continuous-connection or event-delivery claim.
- Atlas API readiness and log storage availability pass. The bound source is
  enabled, with `last_received_at = 2026-11-21T03:13:38.262257215Z`
  (**05:13:38 Africa/Tripoli on 21 November**), `received_events = 205978`,
  and zero events returned by the bounded source-only last-hour search.
  That historical counter is not unique delivery evidence for this instance.
- The inspected recent UF throughput observations report zero events and zero
  processed output. Retained UF logs include connection refusals at
  **00:42:35 Africa/Tripoli on 2 December**. Those receiver interruptions are
  additional historical observations; they do not explain away the confirmed
  absence of real enabled inputs.
- The account currently belongs only to `splunkfwd`. A one-entry journal read
  succeeds, but this does **not** establish access to the complete host journal
  or the private application logs. No group/ACL permission was added.

Evidence: `artifacts/verification/installed-splunk-config-20261121/diagnosis-20261202/read-only-observation.json`
contains the bounded API/TLS observation and retired monitor inventory; the
interactive diagnostic returned the actual effective input/output settings,
probe metadata and filtered UF operational metrics. Configuration/key contents
and credentials are not published in the evidence artifact. Source revision:
`ee5e0c2c5fa25078df38faa1cf6651da5f398f91`; unrelated dirty work is preserved.
The initial `/readyz` HTTP request returned 404 because it is not the readiness
route; the later existing API client's actual readiness check passes. A cached
sudo attempt required authentication before any privileged read; subsequent
terminal authentication succeeded without saving credentials.

Next action: restore the previously requested explicit real input scope into
`/opt/splunkforwarder/etc/system/local/inputs.conf`, checking each path as
`splunkfwd`, preserving TLS, existing checkpoints and queues, and reviewing
initial history/replay behavior. Commission journald with verified intended
read scope; flipping `disabled` alone leaves its test identifier restriction.
Private `0700`/`0600` API/custody paths need the documented bounded handoff rather
than recursive chmod/chown. After configuration activation, prove an exact
labelled event in Atlas search and authorized original bytes. Until then this
is a diagnosed collection gap, not repaired or qualified capture. The user’s
broader database audit remains unfinished and is not closed by this diagnosis.
