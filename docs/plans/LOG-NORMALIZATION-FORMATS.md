# Log field availability and application formats — 15 November 2026

The user asked why the log explorer shows Unknown and where the other logs are,
while continuing the non-Sentinel roadmap. Sentinel belongs to the other computer;
its code, configuration, enrollment, processes and retained data stay untouched.

## Observed cause and scope

Read-only retained-store inspection found a dominant plain/unparsed class with
ClickHouse text headers. Its explicit levels, logger and dotted source timestamp
were not recognized. A separate RFC3339 VMware USB application format treated
`-INFO`/`-WARNING`/`-NOTICE` as hostname. Go's default slog text also lacked support.
The default newest100/24-hour explorer concealed older structured journal logs.

Add strict bounded grammars for these three formats and expose the applied
window, pagination, matching totals and separate severity/parse availability.
Preserve JSON/Syslog compatibility, current authority, scope, original bytes,
redaction, receipt/index boundaries and missing host/facility/priority values.
Do not add dependencies, migration, storage, endpoints or historical reindexing.

## Acceptance and failure boundaries

- Recognize only complete headers and explicit supported levels. Preserve source
  level and timezone inference; invalid source clocks remain failed with the
  original timestamp retained. Message keywords cannot supply severity.
- ClickHouse's numeric bracket is a thread ID, not PID. Query/logger/header
  values are untrusted data and must participate in existing redaction.
- VMware recognition requires the exact known program and full header so a
  generic RFC3339 hostname `-INFO` remains compatible.
- Previously accepted/indexed events retain their original normalization on
  replay. A new occurrence may use the new parser. Do not repair originals or
  existing indexed envelopes to obtain a passing result.
- The explorer distinguishes100 returned rows from the query total, exposes
  Previous/Next before the table, and offers31-day/custom historical windows.
  Missing severity, plain text and failed parses have separate explanations.
- Test strict positives/negatives, timezone/history, bytes/scope/redaction and
  accepted/indexed replay. Run scoped races and frontend component/build/browser
  checks, including320px accessibility. Pin exact sources and retain failures.

## Rollout and evidence

Read existing masked indexed material through an isolated normalization harness;
this is compatibility evidence, not a new-ingestion installed pilot. Never fetch
originals or write synthetic lines into the shared source. Use fixture browsers
and owned disposable test state only. Do not restart the shared launcher/API or
native collector. The owner must load the reviewed backend before future live
admissions can use these parsers; historical Unknown remains historical.

Record outcomes in [the report](../reports/LOG-NORMALIZATION-FORMATS.md), the
existing log ledger, task registry and build/status index. Full roadmap and
installed/estate/identity/stream/custody/multi-store recovery gates remain open.
