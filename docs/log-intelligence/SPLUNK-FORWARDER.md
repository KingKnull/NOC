# Splunk Universal Forwarder to AETHER ATLAS

The local collection choice from 21 November 2026 is Splunk Universal Forwarder
(UF), with Atlas retaining ingestion, protected originals, rules and search.
Sentinel autostart is removed from the development launcher. Its former identity,
keys, encrypted queues, receipts and backend compatibility are retained for
separate recovery; this change does not recover the old 10,000-event queue.
After exact UF delivery verification, the old native log source is disabled
through the audited/versioned API; its historical records are retained.
See [ADR-051](../ARCHITECTURE_DECISIONS.md#adr-051--splunk-universal-forwarder-with-the-atlas-raw-tls-receiver)
and the [cutover plan](../plans/SPLUNK-FORWARDER-CUTOVER.md).

## Local setup and operation

**Requested final placement:** the five files are now in
`/opt/splunkforwarder/etc/system/local`, with the existing instance `server.conf`
merged rather than replaced. Certificate paths reference that directory; actual
native btool and byte/permission checks pass. Pre-change files are privately
backed up under `/var/backups/aether-atlas/splunk-system-local-20261121T021221Z`.
The earlier app-local copies remain unchanged at lower precedence. Edit the
system-local inputs for future journal commissioning. This copy did not restart
the service or verify delivery; the enabled input scope is still the probe only.

**Current installation:** at the user's request on 21 November 2026 the old
project-local package and user service were stopped and deleted, with verified
private recovery-state retention. The five-file Atlas app is now installed under
`/opt/splunkforwarder/etc/apps/atlas_forwarder` and passes actual native btool,
hash and permission checks. The system service was not restarted; activation
and delivery proof remain open. Host journal collection is still disabled.
Use the [current host runbook](../../deployment/splunk-forwarder/README.md).
The package/service commands below are historical; do not recreate the removed
runtime or use its old status/custody helpers for the installed system service.

**Already installed UF on the host?** Use the
[host-installed forwarder configuration](../../deployment/splunk-forwarder/README.md)
and `python3 scripts/prepare-installed-splunk-forwarder.py`. It stages an Atlas
app for `/opt/splunkforwarder` without extracting another package or modifying
services. The package helper below remains specific to the earlier project-local
installation. The two service/configuration paths are distinct; stop the old
collector during a reviewed cutover and retain its state. The installed system
account cannot directly read the old private API/custody log files.

Use the existing local development installation and its privately retained
operator/reviewer test identities. This helper is specifically scoped to the
reviewed amd64 UF 10.6.2.5 Debian download; it validates the package hash, extracts
it under `.local/splunk-forwarder/package`, and never installs a system package or
runs as root. A local hash identifies the inspected download; it is not independent
vendor signature verification or production package qualification. The supplied
package's license acceptance is part of starting UF.

```bash
python3 scripts/configure-local-splunk-forwarder.py --package /approved/path/splunkforwarder-10.6.2.5-b07ce3b48d58-linux-amd64.deb
python3 scripts/configure-local-splunk-forwarder.py --package /approved/path/splunkforwarder-10.6.2.5-b07ce3b48d58-linux-amd64.deb --connect
systemctl --user status aether-splunk-forwarder.service
python3 scripts/configure-local-splunk-forwarder.py --verify
make forwarder-status
```

The second command approves a new Atlas log source using the existing development
two-account workflow, selects UF in `.local/collector-selection.json`, restarts
only the owning local development launcher, and enables a separate unprivileged
user service. Development two-account approval is not independent human production
review. The setup retains state on failure; inspect the private `commissioning.log`
and `launcher.log` before retrying. A retry completes draft approval, refuses an
operator-disabled source, retains keys/cursors and never resets file positions.

Later `make dev` starts the Atlas receiver and console, while systemd owns UF.
Stopping UF leaves Atlas available; stopping Atlas leaves UF running. No second
development stack should be started over occupied ports. The service is enabled
for the user's manager session; unattended boot without login requires separately
reviewed user-manager/linger or system-service provisioning.

For diagnosis, `make forwarder-status` (or
`python3 scripts/inspect-local-splunk-forwarder.py`) reads the selected private
profile, the service and its actual executable, its established receiver socket,
retained journal checkpoint,
server TLS identity, certificate validity/renewal dates, API readiness, approved
source, acceptance clock, storage availability and a source-filtered search
observation. It never starts/stops a process, changes file permissions or source
configuration, resets a checkpoint, injects a log or fetches protected originals.
Normal authentication/search reads create the existing API audit/history.

Exit zero means the required checks passed. Acceptance and search observations
are reported separately as `recent`, `stale_or_quiet`, `unobserved` or
`clock_ahead`; quiet data is a warning, not an assertion of an outage or delivery.
Use `--freshness-seconds 600` on the Python command to change the default
five-minute observation threshold (allowed range: 10–86,400 seconds). A search
reads the last hour of event time and is not an ingestion queue census. The TLS
probe sends no event and does not prove an application acknowledgement. Even
recent successful observations cannot establish gap-free raw forwarding.

```bash
systemctl --user stop aether-splunk-forwarder.service
systemctl --user start aether-splunk-forwarder.service
```

Local management TCP and Splunk Web are disabled. Generated configuration, TLS
keys, seed credentials, cursors and queues remain inside private directories;
do not copy these into version control, tickets or terminal output. Keep the
fishbucket, persistent queues, CA and keys across restarts. The local leaf
certificates expire after 30 days (CA: 90 days); reviewed renewal is required
before expiry. The helper refuses incomplete retained key sets and does not
silently regenerate trust.

## Transport and collection contract

- The explicit Atlas listener is `tls-raw`, `newline`, `127.0.0.1:17414`, with
  TLS 1.2 or newer, verified client CA, pinned client certificate SHA-256,
  `127.0.0.1/32` peer scope, workspace/source and approved asset/site identity.
  UF verifies the server CA, name and TLS version. Other identities are denied.
- Existing `tls` means RFC5425 octet-counted syslog and continues to reject
  newline framing. The raw mode is a distinct deployment opt-in.
- UF uses `sendCookedData=false`, `useACK=false`, one outbound connection and
  no compression. Blank lines are separators; accepted originals contain each
  line without its LF/CRLF delimiter. Lines over 65,536 bytes are rejected and
  drained under the connection deadline so the following complete line survives.
  EOF without a newline is incomplete; binary/multiline source reconstruction is
  not provided by this path.
- Inputs include Atlas API output, readable previously approved host files and
  Splunk's packaged `journald://atlas_local` input. Raw journal output carries
  `MESSAGE` text; the native checkpoint, cursor and S2S structured fields are
  not transported as original JSON. Vendor internal, script and destructive
  batch inputs are disabled. Unreadable files are reported; root access and
  additional host permissions are not granted.
- First file commissioning uses a one-time follow-tail boundary, then turns
  `followTail` off. Existing history is intended to be excluded, but unchanged
  files without a persisted seek checkpoint and changed/truncated files can
  replay history. Native journal commissioning first selects only a labelled
  test identifier. After exact `MESSAGE` verification, it broadens to readable
  host entries using the same vendor-generated
  `var/lib/splunk/modinputs/journald/atlas_local.checkpoint`. The helper never
  fabricates/resets that checkpoint and fails closed if a previously activated
  checkpoint is missing. A crash/restart can replay data. The earlier scripted
  journal attempt produced fragmented JSON and is disabled; its private cursor
  and queue remain diagnostic history. This is an explicit new journal boundary,
  not a claim to have reconstructed the earlier interval.

Raw TCP/TLS supplies **no Splunk indexer or per-event durable application ACK**.
Source file paths/offsets, S2S metadata and stable producer event IDs do not cross
this transport. The listener authenticates the bound source; it does not attest
the original file or deduplicate replays. Connection loss, oversized lines,
shutdown and receiver rejection can lose events; file/journal replay can duplicate
them. New receipts/originals and search visibility remain separate observations.
Do not claim lossless/exactly-once delivery, old-backlog recovery, FIM, software
inventory, CPU metric replacement, fleet or production qualification.

## Verification and recovery

The helper validates native configuration with `splunk btool check`, sends an
explicitly labelled cutover probe and verifies searchable content against its
authorized protected original and SHA-256. During indexing backlog it may repeat
the same labelled probe at ten-second intervals within a bounded deadline; those
are deliberate test duplicates. Setup success alone does not certify capacity.
Use the console's Splunk forwarder/source view and Log explorer, filtering by the
new source ID. Enabled configuration is not proof that UF is running or delivering.

Retain original journals, encryption keys, native queues and both collectors'
checkpoints during diagnosis. To halt the new path, stop the UF user service;
keep Atlas available for inspection. Restoring historical Sentinel collection
requires an explicit operator decision, disabling the UF path, and its retained
manual native configuration; `make dev` no longer automatically reactivates it.
Never remove native lock files or replay quarantined receipts to make a startup
pass. No database schema/destructive migration is part of this cutover.

Vendor references: Splunk's [third-party raw TCP forwarding](https://help.splunk.com/?resourceId=Splunk_Forwarding_Forwarddatatothird-partysystemsd),
[UF outputs configuration](https://help.splunk.com/en/data-management/forward-data/universal-forwarder-manual/10.6/forward-data/configure-forwarding-with-outputs.conf),
and the supplied package's `etc/system/README/{inputs,outputs,server}.conf.spec`.
