# Splunk Universal Forwarder cutover — 21 November 2026

User direction replaces the earlier Sentinel repair objective: retire the local
Sentinel collector and use Splunk Universal Forwarder with AETHER ATLAS remaining
the receiving/search platform. The user explicitly selected Atlas/raw TLS after
the lack of Splunk indexer acknowledgements was explained.

Scope: install the supplied Debian amd64 UF package under the private local
profile, validate vendor configuration, add an explicit raw-TLS newline listener
beside unchanged RFC5425 syslog, commission an independently approved local source
with pinned client identity, select UF persistently for development starts and
stop Sentinel collection/autostart. Preserve its keys, 10,000-event backlog,
receipts and historical originals. Do not erase native schema/evidence history.

Acceptance:

- Existing RFC5425 remains octet-counted. Only explicit `tls-raw` configuration
  permits newline framing; TLS/client CA, fingerprint, source and loopback/CIDR
  authority are enforced. Reject missing client identity and oversized frames.
- The downloaded real UF process sends a labelled cutover test and a genuine
  subsequent API log to Atlas; verify searchable events and exact protected
  original hashes. UF remains independent of the development launcher.
- Sentinel process and automatic collection are disabled; future `make dev`
  loads UF receiver configuration without touching native locks/keys/queues.
- Preserve historical capture separately. Raw transport has no per-event durable
  acknowledgement, source-offset provenance or Splunk S2S metadata. Do not claim
  lossless/exactly-once delivery, recovered Sentinel backlog, CPU metric coverage
  or production qualification. Document initial file-tail cutover boundaries.
- Run focused Go listener/source tests, native configuration validation, launcher
  tests, real ingestion/scope/TLS denials and relevant frontend checks.

Rollback: stop the UF user service and retain its checkpoints/queues. Atlas can
remain available for inspection. Restoring native collection requires an explicit
operator decision, source reapproval and the retained manual API/native profile;
there is no Sentinel collector selector or automatic `make dev` fallback. Do not
replay or delete old records automatically. No destructive migration or production
deployment is part of the local cutover.

Completion and boundaries: see [the installed verification report](../reports/SPLUNK-FORWARDER-CUTOVER-20261121.md).
The final journal path uses the packaged Splunk journald input with its vendor
checkpoint; the intermediate scripted JSON path is disabled and retained only
as diagnostics. Native raw MESSAGE delivery, file probe/original and service
independence are checked separately. Historical overlap, fragmented intermediate
journal records and raw transport ambiguity are not erased or described as
recovered/lossless history.

## Operational continuation — 21 November 2026

The user requested continuation after local cutover. A subsequent read observed
both the API and UF receive SIGKILL at 01:45:24 local; the journal does not identify
the sender. The user-owned replacement launcher reached readiness after retained
original validation. Do not attribute this event to collector exit propagation
or OOM without evidence, restart a second owner, or change core-service failure
policy to conceal it.

Add a bounded local status command which reads the selected profile, service and
process identity, certificate validity/renewal dates, authenticated receiver TLS,
source acceptance and source-filtered search observations. Treat quiet/stale or
missing data separately from stopped/disconnected services. It must not start or
stop processes, alter selection/permissions/keys/checkpoints, enable sources,
inject logs, or read protected originals. Normal authenticated API reads may
create the existing login/search audit/history. Test offline, malformed/private
profile, wrong identity, expiry and quiet-data cases; verify the running local
installation and preserve all prior cutover evidence.

Continuation result: IMPLEMENTED/PASSED for local inspection. `make forwarder-status`
uses the shared canonical listener binding, checks an established Atlas socket
owned by the actual UF executable, validates the receiver certificate, and keeps
acceptance/search clocks and quiet data separate. Nineteen scoped Python checks,
syntax, actual Make/Python invocations and the live source/storage observations
pass. No service/process/queue/key/source/security change was performed by this
continuation. The 01:45:24 SIGKILL sender remains unknown; later external launcher
replacement/readiness windows were observed without starting another owner.
