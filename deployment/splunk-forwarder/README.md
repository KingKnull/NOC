# Use the host-installed Splunk Universal Forwarder

This configuration targets the existing Linux installation at
`/opt/splunkforwarder`, managed by `SplunkForwarder.service` as `splunkfwd`.
Atlas remains the destination at **127.0.0.1:17414**, using raw newline-framed
mutual TLS. This is not a Splunk indexer/S2S listener on port 9997. UF requires
`sendCookedData = false`, `useACK = false` and `compressed = false` here.

**Current diagnosis, 2 December 2026:** the installed service has been running
since 21 November at 04:13:34 Africa/Tripoli, but its effective input list still
has only an empty commissioning file enabled. Journald is disabled and the old
29 real file monitors were not migrated. Atlas readiness/storage and a verified
TLS listener pass; the source has no recent events. Restarting by itself cannot
restore missing inputs. See the [installed diagnosis](../../docs/reports/SPLUNK-FORWARDER-CUTOVER-20261121.md#missing-input-diagnosis--2-december-2026).
The next action is explicit real-input migration with service-account access and
capture-boundary checks, followed by exact delivery proof. No configuration or
service change was made during that read-only diagnosis. The preparation helper
still exports a commissioning profile; it does not migrate the old capture scope.

**Current configuration location, 21 November 2026:** the user explicitly
requested `/opt/splunkforwarder/etc/system/local`. The current files are:

```text
/opt/splunkforwarder/etc/system/local/inputs.conf
/opt/splunkforwarder/etc/system/local/outputs.conf
/opt/splunkforwarder/etc/system/local/server.conf
/opt/splunkforwarder/etc/system/local/ca.pem
/opt/splunkforwarder/etc/system/local/client-combined.pem
```

These five files are owned by `splunkfwd:splunkfwd`, mode 0600, matching the
existing private system-local configuration convention. The original
`server.conf` settings are preserved; only the Atlas CA path was added/updated.
Output client-certificate and server CA paths now reference this directory.
The pre-change destination is privately backed up at
`/var/backups/aether-atlas/splunk-system-local-20261121T021221Z`.
Actual native btool and read-back/hash/permission checks pass. The service
remained active with PID 646887 throughout this copy and was not restarted;
loading the new files and delivery verification remain open.

The earlier app-local files below are retained unchanged as lower-precedence
source/rollback material. **Make future input/output/server edits in
`etc/system/local`**; editing the old app-local copies will not override them.
The preparation helper still stages the earlier app layout and is not a
system-local installer. Do not overwrite the instance's merged `server.conf`
with its small CA-only template.

**Earlier removal/copy state, 21 November 2026:** the user requested removal of the old
project-local forwarder. Its user service and extracted package are deleted;
its 421 configuration/state files (19,355,550 bytes), including queues and
checkpoints, are verified in the private recovery directory
`.local/splunk-forwarder/retired-project-forwarder-20261121T014537Z`.
The five-file Atlas app is now copied into
`/opt/splunkforwarder/etc/apps/atlas_forwarder`, with actual native btool,
hash and permission verification. The installed service remains active with
the same PID; **it has not been restarted to load the app**, and delivery is not
verified. Only the labelled file input is enabled; host journald remains disabled.

The files in `atlas_forwarder/local/` are public configuration only. The helper
prepares the usable private app, including the **existing pinned client
certificate/key and CA certificate**, under:

```text
.local/splunk-forwarder/installed-app/atlas_forwarder/
  local/inputs.conf
  local/outputs.conf
  local/server.conf
  auth/ca.pem
  auth/client-combined.pem
```

No server private key, CA private key, Atlas password, old queue or checkpoint is
exported. The same host/source/client identity is reused; only one collector may
own its active capture. The bundle is secret: do not commit, attach or print it.
The CA setting is instance-wide and `defaultGroup = atlas` selects the default
output. This profile assumes this is a **dedicated Atlas forwarder**. Review
existing outputs, deployment-server apps and effective precedence before using
it on an instance serving other destinations.

## Prepare without changing either running service

From the repository root:

```bash
python3 scripts/prepare-installed-splunk-forwarder.py
```

This requires the retained, commissioned Atlas profile, selected source and TLS
files. It validates the listener/client pin, client key pairing, and current
client/server certificate trust and lifetime. It reuses trust rather than
generating a certificate that Atlas would reject. Expired or incomplete trust
requires reviewed renewal. Differing previous exports are preserved and refused;
archive/review them before regenerating after an intentional configuration change.
The helper disables the installed vendor monitor/batch/script/fschange inputs
in the generated `inputs.conf`. It never installs, stops or starts anything,
grants access, changes Atlas source state, or touches either instance's queues.

The staged input is **only a labelled commissioning file**. Journald is disabled
until its read permission and initial scope are reviewed. Preparation does not
mean the installed service is delivering.

## Earlier app installation as administrator (historical)

The system-local placement above supersedes this earlier app-local installation.
These are historical manual host steps, not actions performed by the preparation helper.
Review them before execution. Keep `make dev`/the existing Atlas receiver running.
Do not run the old `configure-local-splunk-forwarder.py --connect`: it starts the
project-local package rather than configuring the host installation.

First confirm that `/opt/splunkforwarder/etc/apps/atlas_forwarder` does **not**
already exist. If it exists, stop and privately back it up/review it; do not copy
over an unknown configuration. Keep the installed instance's existing
`etc/system/local/server.conf`, credentials, identity, fishbucket and queues.

```bash
bundle="$PWD/.local/splunk-forwarder/installed-app/atlas_forwarder"
target=/opt/splunkforwarder/etc/apps/atlas_forwarder
sudo test ! -e "$target"
# Continue only if the preceding check succeeds.
sudo install -d -o root -g splunkfwd -m 0750 "$target" "$target/local" "$target/auth"
sudo install -o root -g splunkfwd -m 0640 "$bundle/local/inputs.conf" "$target/local/inputs.conf"
sudo install -o root -g splunkfwd -m 0640 "$bundle/local/outputs.conf" "$target/local/outputs.conf"
sudo install -o root -g splunkfwd -m 0640 "$bundle/local/server.conf" "$target/local/server.conf"
sudo install -o root -g splunkfwd -m 0640 "$bundle/auth/ca.pem" "$target/auth/ca.pem"
sudo install -o root -g splunkfwd -m 0640 "$bundle/auth/client-combined.pem" "$target/auth/client-combined.pem"
sudo install -d -o splunkfwd -g splunkfwd -m 0700 /opt/splunkforwarder/var/log/atlas-input
sudo -u splunkfwd sh -c 'umask 077; : >> /opt/splunkforwarder/var/log/atlas-input/probe.log'
sudo -u splunkfwd env SPLUNK_HOME=/opt/splunkforwarder SPLUNK_ETC=/opt/splunkforwarder/etc LD_LIBRARY_PATH=/opt/splunkforwarder/lib /opt/splunkforwarder/bin/btool check
sudo -u splunkfwd env SPLUNK_HOME=/opt/splunkforwarder SPLUNK_ETC=/opt/splunkforwarder/etc LD_LIBRARY_PATH=/opt/splunkforwarder/lib /opt/splunkforwarder/bin/btool outputs list tcpout:atlas --debug
sudo -u splunkfwd env SPLUNK_HOME=/opt/splunkforwarder SPLUNK_ETC=/opt/splunkforwarder/etc LD_LIBRARY_PATH=/opt/splunkforwarder/lib /opt/splunkforwarder/bin/btool server list sslConfig --debug
sudo -u splunkfwd env SPLUNK_HOME=/opt/splunkforwarder SPLUNK_ETC=/opt/splunkforwarder/etc LD_LIBRARY_PATH=/opt/splunkforwarder/lib /opt/splunkforwarder/bin/btool inputs list --debug
```

Inspect btool output privately; other installed apps can contain sensitive
settings. Effective `server = 127.0.0.1:17414`, raw mode, client certificate,
server verification and Atlas CA path must match the supplied configuration.
`etc/system/local` has higher precedence than app-local settings; the app alone
cannot override a conflicting system-local setting. Verify all unintended inputs
are disabled, not just that `btool check` exits zero. Do not restart if settings
conflict or if the receiver/source is unavailable. Never turn verification off
to work around a TLS failure. Use native `bin/btool` as above: this installation's
`splunk btool` CLI wrapper attempts recursive ownership repair and warns about
the deliberately root-owned app. Do not chown the installation to suppress it.

## Cut over and prove a labelled event

The earlier host read found both services active. The old
`aether-splunk-forwarder.service` and package have since been removed at the
user's explicit request; do not recreate them. The installed app is copied and
validated. Restarting the installed service to load it and proving delivery are
the remaining activation steps. A restart briefly interrupts that service and
requires the operator's activation decision.

```bash
sudo systemctl restart SplunkForwarder.service
sudo systemctl status SplunkForwarder.service --no-pager
marker="ATLAS_INSTALLED_UF_TEST_$(date -u +%Y%m%dT%H%M%SZ)_$$"
printf '%s\n' "$marker" | sudo -u splunkfwd tee -a /opt/splunkforwarder/var/log/atlas-input/probe.log
```

In Atlas Log explorer, search for that exact marker and the retained source:

```text
source_id:51b3ecfa-403c-44bf-a9b7-369d166ad8b1 AND "ATLAS_INSTALLED_UF_TEST_..."
```

Use the actual printed marker in place of the final quoted sample. The source
ID is this installation's retained identity; for another installation use the ID
printed by its preparation helper. With authorized original-read permission,
check that the protected original equals the marker bytes without the trailing
newline and verify its SHA-256. Search can lag ingestion. If absent, inspect
the installed UF's private `var/log/splunk/splunkd.log`, Atlas readiness/source
state, TLS dates, effective btool settings and listener port; a running service
or open TCP socket alone does not prove receipt.

After this cutover, the old **`make forwarder-status` and `--verify` helper still
target the project-local service**, so they are not installed-service checks.
Use the system service, installed-instance btool/private logs and an Atlas
source-filtered delivery observation. The old package commissioning/custody
helpers also target that old home; do not rerun them for the installed instance.
Atlas's source view is configuration and acceptance evidence, not a process probe.

## Enable the host logs you want to collect

For host journald, explicitly review the service account's journal access. Adding
`splunkfwd` to `systemd-journal` grants access to the system journal and is a host
permission change; it is not performed automatically:

```bash
sudo usermod -aG systemd-journal splunkfwd
sudoedit /opt/splunkforwarder/etc/system/local/inputs.conf
```

Set `disabled = false` **only in `[journald://atlas_installed]`**, retaining the
`journalctl-identifier = atlas-uf-installed-check` restriction initially. Restart
`SplunkForwarder.service` so its new group membership/configuration takes effect.
Check service-account read access and send a distinct labelled event:

```bash
sudo -u splunkfwd journalctl -q -n 1 -t atlas-uf-installed-check
logger -t atlas-uf-installed-check "ATLAS_INSTALLED_JOURNAL_TEST_$(date -u +%Y%m%dT%H%M%SZ)_$$"
```

Verify that exact journal MESSAGE in Atlas and its original. Only then remove
`journalctl-identifier` and restart again to collect all readable host journal
entries. Retain the newly generated checkpoint at
`/opt/splunkforwarder/var/lib/splunk/modinputs/journald/atlas_installed.checkpoint`.
This is a new capture boundary; don't fabricate a checkpoint, copy the old
instance's fishbucket/cursor while it runs, or claim continuity of old capture.
Do not broaden scope if the native checkpoint or exact MESSAGE is unverified.

Add individual file monitors only after reviewing the actual path, read access,
volume and history boundary. For example, if this existing file is intentionally
readable by `splunkfwd`:

```ini
[monitor:///var/log/nginx/access.log]
disabled = false
index = main
sourcetype = nginx_access
followTail = 0
crcSalt = <SOURCE>
_TCP_ROUTING = atlas
```

`followTail = 0` allows initial retained-file history to be read; it is not a
new-lines-only boundary. File and journal overlap/replays can duplicate events.
No recursive `/var/log` wildcard, destructive batch input, root service, recursive
chmod/chown or broad permission grant is needed by this profile.

The existing project API/probe/custody logs are under a `0700` private `.local`
profile with `0600` files. **They are not collected by the system account through
this app.** Do not make `.local` accessible or apply ACLs that break its private
profile checks. Complete API/custody coverage needs a separately reviewed,
bounded handoff owned by the application and readable only by the forwarder;
that handoff is not implemented by this configuration task. Stopping the old
service therefore ends its direct collection of those private files. Keep those
files intact for reviewed recovery; do not label the host-only scope full parity.

## Rollback and transport limits

If commissioning fails after activation, stop `SplunkForwarder.service` and
preserve its app, logs, fishbucket, queue and checkpoint for diagnosis. The old
user service/runtime was deleted; simply enabling it is no longer a rollback.
Restoring that runtime would require a separate operator decision, the reviewed
vendor package and the preserved private configuration/state archive. Do not
recreate it automatically, run overlapping host capture, disable the shared
Atlas source, erase state, uninstall the host package, or regenerate pinned trust.
Review any newly granted journal membership separately. Atlas may stay running
throughout diagnosis or a separately reviewed restoration.

Raw forwarding has **no per-event durable application or Splunk indexer ACK**.
Original S2S source metadata/file offsets do not cross the raw transport. Atlas
authenticates the bound source; it cannot attest the original file path, deduplicate
replays or reconstruct arbitrary multiline/binary records. Newline framing caps
each line at 65,536 bytes. Outages/rejections can lose events; replay can duplicate
them. No lossless, historical recovery, fleet or production qualification is implied.

See the [existing receiver/transport contract](../../docs/log-intelligence/SPLUNK-FORWARDER.md)
and the installed package's `etc/system/README/{outputs,inputs,server}.conf.spec`.
