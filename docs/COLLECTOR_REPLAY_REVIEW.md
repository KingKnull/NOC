# Review a preserved collector batch

The collector panel now provides **Review a preserved collector batch** for engineers, leads and administrators in an active workspace. It checks one serialized Telegraf JSON batch against the current approved collector definition. It does not send telemetry or change collection, a spool, a source clock, a revision tag or a recovery state. The [repair controls](COLLECTOR_REPAIR.md) now supply admission fencing and independent disposition/report/release review. The local quarantine/replay executor and measured backlog drainage remain unfinished.

## Operator workflow

Preserve the affected configuration and spool under the installation's evidence policy. The separate [native-WAL exporter](COLLECTOR_WAL_EXPORT.md) now captures bounded supported Telegraf 1.40.3 records without opening a mutating WAL library. Verify its private archive and select one serialized review batch, up to **64 KiB of UTF-8 bytes**. The console review accepts JSON; it does not open native WAL files or establish a stopped writer/live queue.

Open the collector's integration, choose **Review a preserved collector batch**, select the JSON file and choose **Review batch**. The console preserves its bytes and verifies the response against the file's SHA256, collector/workspace/asset, current approved revision and snapshot. Changing the file or collector/configuration/account/authority context invalidates pending results. A failed refresh clears the prior review. Downloaded review metadata should be retained in the organization's protected evidence location; the download excludes source labels, fields, values and file contents.

`passes_ingress_validation` means the supplied input passes the shared parser and normalization checks at `as_of`. It does not verify current coverage, delivery, collector credentials, dependencies or receipt-order conflicts, and grants no repair/replay authority. A batch may pass input checks while its samples are stale for the operational freshness budget or precede approval. A review can expire as time passes or the approved definition changes.

`requires_repair` reports the first encountered validation failure. It retains a null numeric-sample count; successfully processed portions are not reported as an accepted batch. Common reasons include an expired sample, a different configuration, excessive future skew, reserved scope labels, duplicate series/timestamps and invalid numeric fields. Malformed/duplicate-key/case-aliased JSON is rejected with HTTP 400 before any review or store write. This parser is shared with actual ingress, which retains its 256 KiB request bound.

The batch clock range describes only the submitted data. Missing/invalid clocks produce a null range; a future oldest clock produces null age, while a genuine zero age remains zero. **Oldest local queued-sample age and queue emptiness remain unverified.** One supplied batch cannot establish the queue's contents, order, missing records or remaining replay time.

## API and trust boundary

`POST /api/v1/workspaces/{ws}/connectors/{id}/replay-review` requires current engineering permission, session/CSRF and matching collector/asset/site access. Its body contains `collector_definition_hash` and `batch_json`, preserving the batch as text. The batch limit is 64 KiB of UTF-8 bytes; the serialized envelope also stays within 256 KiB. Query fields are rejected. Session/role/site are checked again after reading the body, and the current approved binding is read in the workspace transaction. A changed definition/binding returns HTTP 412; withdrawn workspace/site access stays unavailable.

The response contains snapshot and binding identities, `batch_sha256`, byte/metric counts, safe validation code, optional batch-clock range and explicit `admission_status=not_attempted`, `repair_authorization=not_granted`, `local_backlog_age_status=unverified`. It does not echo raw metrics, resource labels or values. Reviews are not persisted, cached, signed or attached to an incident automatically. The input hash binds supplied bytes; it does not prove truthful or complete collector observations or make the downloaded report independently authentic.

Install matching API/console builds. The existing independent collector approval and API/worker deployment requirements continue to apply. No new database schema or administrative navigation module is introduced.

## Rejected backlog remains an operational concern

Telegraf 1.40.3's [HTTP output](https://github.com/influxdata/telegraf/blob/v1.40.3/plugins/outputs/http/http.go) returns a write error for non-2xx responses by default. Its optional `non_retryable_statuscodes` instead logs that metrics are lost and returns success. The generated AETHER ATLAS configuration does not enable that discard behavior. An expired or wrong-revision batch can therefore remain in native buffering and obstruct later delivery. Do not enable discard status codes as a substitute for preserving and reviewing rejected data.

Preserving/reviewing a batch does not resolve that obstruction. A supported repair procedure still needs a fenced/stopped collector, an intact retained spool/configuration, independent loss/quarantine decisions, approved replay rules, access/audit/retention controls and verification that fresh collection resumes. Never reinterpret a running collector or a syntactically valid review as proof that this work succeeded.

## Verification and open qualification

The retained [replay/collector/numeric race log](../artifacts/verification/collector-replay-race-020.jsonl) records five replay-review regression groups from the prior increment, including a no-state-change oracle, exact source-byte hash, zero/unknown ages, expired/wrong-revision/duplicate/nonfinite cases, scope/CSRF and authority changes during body read. This historical run is separate from the [native-capture increment](../artifacts/verification/collector-wal-export-020.json). Browser execution remains unqualified; file selection, asynchronous reading, download permissions, focus, response/context binding and the full operator workflow require installed browser tests.

The [native export increment](COLLECTOR_WAL_EXPORT.md) now verifies exact capture/conversion against installed Telegraf with synthetic input and an isolated command sink. It is not qualification of real HTTP retries, VictoriaMetrics, quarantine, spool repair, power loss, exhaustion or a measured outage/drain envelope. The full F-001–F-045 and AC-01–AC-44 gates remain open for their declared installation scope.
