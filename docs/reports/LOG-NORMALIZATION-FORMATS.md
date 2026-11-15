# Unknown log fields and application formats — 15 November 2026

The Unknown-heavy newest log page had two actual causes: missing application
parser coverage and a default24-hour/newest100 view that excluded older structured
logs. This increment adds ClickHouse text, default Go slog and exact VMware USB
grammars, plus truthful page/window/field-availability controls. Sentinel and the
shared launcher/API, enrollment/configuration and retained originals remain intact.

Implementation: `IMPLEMENTED` for normalization and explorer behavior.
Verification: `PASSED` for the declared library/component/browser and read-only
indexed compatibility scopes below. Qualification: `UNQUALIFIED` for installed
new-ingestion and production. Blocker: the owner must load the reviewed backend
before new live admissions use it; that shared-service operation was not performed.
The authorized full roadmap remains incomplete.

## Actual diagnosis

[Initial read-only index snapshot](../../artifacts/verification/log-unknown-20261115/index-baseline.json)
at19:34 UTC contains205,513 indexed rows:

| Parser/status | Rows | Observed metadata |
| --- | ---: | --- |
| plain/unparsed | 153,247 | No extracted severity/hostname/application; newest30/30 later sampled headers were ClickHouse text. |
| journald/parsed | 49,205 | Reported host `debian`; most rows have explicit severity. Many dates are October/November2. |
| rsyslog-rfc3339/parsed | 3,061 | False hostname `-INFO`2,983, `-WARNING`44, `-NOTICE`34;100 examined program headers identify `vmware-usbarbitrator`. |

Unknown severity accounts for156,308 rows in that snapshot. The ClickHouse header
contains a dotted date, microseconds, numeric thread bracket, query context,
angle-bracket Poco level and logger. The old normalizer retained it as plain text
and used collector-observed time instead of the source clock. An early simplistic
shape detector missed that grammar; its original evidence is retained rather than
used to claim the text had no metadata. VMware's explicit `-LEVEL` was mistaken
for the generic RFC3339 hostname position.

[Actual authenticated API reads](../../artifacts/verification/log-unknown-20261115/api-read-errors.json)
at19:44 UTC subsequently returned200 for every declared query:

| Query | Matching total | Returned rows |
| --- | ---: | ---: |
| Latest24 hours | 157,219 | 100, newest plain records; next cursor present |
| 31days, `parse_status:parsed` | 54,485 | 100; next cursor present |
| 31days, `parser_name:journald` | 51,982 | 100; next cursor present |
| 31days, `severity:info` | 48,014 | 100; next cursor present |

Health returned200/storage available,236,778 retained journal events and zero
unconfirmed files. The source list contains one enabled `SENTINEL · debian` source
and an archived test source. These are dated, independently changing snapshots;
physical index row counts, distinct query IDs and retained originals have separate
contracts. Their numeric difference alone does not establish data loss or complete
collection coverage. The first API503 remains an observed transient failure, not
a diagnosed permanent outage. [101 unique current row projections](../../artifacts/verification/log-unknown-20261115/search-projection-diagnosis.json)
had no timestamp/ordering errors. No search validator or VictoriaLogs adapter was
changed for this diagnosis.

## Resulting behavior and preservation

The strict parsers use explicit source levels and complete bounded headers.
ClickHouse preserves original `log.level`, logger name, thread and optional query
context. Trace→debug and Fatal→critical are disclosed mappings; the bracket never
becomes PID. Go accepts canonical DEBUG/INFO/WARN/ERROR. VMware requires its exact
program, decimal PID and bounded opaque bracket header before generic rsyslog
dispatch, preserving ordinary hostname compatibility. Source-local clocks disclose
timezone inference; invalid timestamps retain failure and their original value.
Unsupported formats still remain searchable with Unknown and explicit parse status.

No hostname, facility or PRI is invented for application formats that omit them.
New logger/application values participate in configured redaction. Original bytes,
raw hash, event/workspace/site/source/asset identity and configured source authority
remain intact. New parser names and optional structured/provenance values extend
the existing envelope; no schema, dependency, endpoint or migration changes occur.

The explorer places Previous/Next above the table, separates displayed rows/page
from query totals, shows applied UTC bounds/order, and offers Last31 days and
bounded custom intervals. Separate displayed-page Unknown/unparsed/failed counts
and filters explain missing fields without treating Unknown as harmlessness or
failure. Parsed records without supported severity have a specific explanation.
Older-than31-day records require an earlier custom interval. Current authorization
still controls all windows and pages.

Accepted/indexed receipt replay returns the verified retained original before
`Normalize`. Historical normalized originals and indexed envelopes are not
rewritten. A backend upgrade affects new normalized admissions, not the appearance
of already admitted Unknown records. Restart/replay cannot be advertised as
historical repair.

## Executed verification and limits

- [Parser evidence](../../artifacts/verification/log-unknown-20261115/parser/summary.json):
  21 top-level/68 race pass events, zero skips/failures; scoped logintel vet and
  owned formatting/diff checks pass. Historical baseline failures reproduce4 Go,
  8 ClickHouse and4 VMware cases. The introduced1024-repeat RE2 initialization
  failure is retained; corrected bounded1000 grammar passes final002.
- [Frozen library evidence](../../artifacts/verification/log-unknown-20261115/library/summary.json):
  84 top-level/277 race pass events, zero skips/failures,45 source/dependency inputs
  and zero current source drift. Two explicitly excluded tests would write to a
  real store or read native enrollment files. Attempt001 missed a dbschema source
  dependency in its isolated lab; that setup failure remains retained separately.
- [Masked indexed compatibility](../../artifacts/verification/log-unknown-20261115/library/indexed-compatibility.json):
  46 unique ClickHouse and93 unique VMware inputs pass new-parser/explicit-level,
  timestamp, absent-host/facility/priority, logger/thread/PID, scope and masked-input
  byte/hash checks. ClickHouse compatibility assumes UTC; component tests cover
  configured+02:00. VMware reconstructs its header from normalized indexed time,
  old `-LEVEL` field and retained masked message because original spelling was
  not fetched. This is compatibility evidence, not exact-original or installed
  ingestion qualification. Only hashes/IDs/results were saved; no event bodies.
- [Frontend final003](../../artifacts/verification/log-unknown-20261115/frontend/run-003/summary.json):
  typing/build,18 selected components and16 browser fixtures pass, zero skips or
  flaky tests,149 pinned inputs and zero final drift. Pagination/as_of boundaries,
  31-day/oldest history, parsed-without-severity, removable pivots, access-error
  clearing and320px reflow/axe pass. Initial14pass/2 fixture-call-recording failures
  remain retained. The existing900.28kB/249.24kB gzip bundle warning remains.

Exact command/source/artifact hashes belong to the linked manifests and the
[aggregate](../../artifacts/verification/log-unknown-20261115/summary.json). Browser tests used a dedicated intercepted-fixture server. No installed
native tests, source writes, original downloads, reindex, collector restart,
shared-service restart, production operation or migration occurred. No whole
concurrent backend, production, capacity, loss-free collection or full roadmap
qualification is claimed.

[Final parser-upgrade replay regression](../../artifacts/verification/roadmap-continue-20261115/parser-upgrade/report.json)
independently passes one parent/six format-state subtests with races, zero
skips/failures, Go1.26.10 and66 unchanged scoped source identities. An explicit
historical fixture for each format is replayed in accepted and indexed states;
the complete original, receipt/source metadata/count/freshness, journal usage,
exact collector provenance (including offsets above2^53) and existing index copy
stay unchanged. A new producer occurrence of identical bytes uses the current
parser and is separately indexed; the old original remains frozen afterward.
This uses authorized in-memory API fixtures, an encrypted private temporary
journal and test index, not installed SQL/native/store qualification. Final002
adds exact fresh-provenance and after-index preservation assertions beyond the
passing earlier001; both executions remain retained.

## Next executable action

The owner loads the reviewed API build at a suitable shared-service boundary,
then verifies genuinely new admitted ClickHouse/Go/VMware records and their
source-timezone configuration. Existing normalization stays historical; a future
historical repair requires separately scoped preservation/reconciliation work.
Use Last31 days/custom intervals, structured-parser filters and pagination for
retained history now. Continue installed session/stream/custody and coordinated
recovery/identity/estate/monitoring gates from the existing roadmap records, leaving
Sentinel to its owner.
