# Log and metric operator workspace

15 November 2026. User-authorized implementation; one engineer, existing React19/
TypeScript/Vite framework. Workspace implementation IMPLEMENTED; scoped verification
PASSED; read-only local API/store/default-browser path PILOT_VALIDATED. Full installed
stream/custody/capacity qualification remains UNQUALIFIED. [Completion evidence](../reports/LOG-OPERATOR-WORKSPACE.md)
records actual results and limits. This extends the authorized Sentinel task, including
optional HTTPS per-agent token authentication and truthful real-log visibility.

Design: compact dark operator workspace; one heading and navigation/refresh row,
monospaced multiline command bar, removable facet pills, slim field sidebar with
page-scoped value distributions, and a persistent evidence drawer. Existing color,
type, authentication and evidence controls remain authoritative. Motion communicates
stream/selection state. No external component inspiration or dependencies needed.

Current implementation boundary: reuse VictoriaLogs exact counts for stacked
severity buckets; fingerprint at most 5,000 authorized indexed events under a
15-second budget, reporting truncation and frequency-derived rarity, never an
ML anomaly score. SSE supplies the newest 100 matching events in a rolling
window every two seconds, rechecks session and membership before every frame,
expires after five minutes, and reports overflow rather than promising lossless
delivery. Host/source/time-bound surrounding and PID/session queries use the
existing search API in an independent drawer. Freeze captures explicit IDs and
opens the existing incident/reason/custody acquisition flow; only its server
manifest establishes preservation. No schema, store or dependency changes.

Acceptance:

- Actual native delivery and searchable local logs, automatic initial explorer
  search, live ingestion health/collectors/saved-query pivots in empty states.
  Preserve raw originals, failed parse counts and unavailable historical evidence.
- Single scoped refresh in navigation, aligned checkboxes, compact query with
  Ctrl+Enter, lexical highlighting, bounded local autocomplete and removable pills.
  Replace metric collector paging controls with accessible searchable combobox and
  incremental scoped option loading, preserving selected collector identity.
- Deterministic fingerprint patterns with measured frequency/rarity and sparklines;
  disclose examined events, truncation and uncertainty. No Drain3/ML/AI dependency
  or unsupported millions-event/causal/anomaly claims.
- Query-bound severity histogram with brush navigation and actual detection markers;
  complete/count/clock/security bindings remain verified independently of styling.
- Surrounding host events and observed session/PID links in drawer, exact query
  scope and bounded time. Chronology/parent identifiers do not prove causality.
- Authenticated bounded SSE live tail, current-authority rechecks, disconnect/backoff,
  freeze exact event references and acquire originals through existing audited
  SHA256 evidence/investigation controls. No browser-only custody assertion.
- Backend authorization/negative/stream/recovery tests; frontend type/build/regression
  and browser keyboard/refresh/default/empty/pivot/freeze checks. Report actual live
  store evidence separately from disposable component/installed qualification.

Existing Sentinel installed configuration/systemd/journald/signed offline Linux
release scope remains active under [its plan](SENTINEL-INSTALLED-RELEASE.md).

Startup follow-up: a retained near-1-GiB journal exceeded its 30-second census
deadline. Add a bounded configurable initialization allowance, retain complete
original/quota validation and verify timeout preservation/retry. Local startup uses
300 seconds and waits for readiness before Sentinel/console continuation. Derive
stacked volume/total/severity from one external-store aggregate so asynchronous
indexing cannot make those measurements contradict each other. Separate reads do
not establish an immutable external index snapshot. No migration or key change.

Blocker NONE for this increment. Native HTTPS per-agent token / optional mTLS is
still unfinished; existing native certificate authorization remains mandatory.
Next executable action and independent qualification gates are in the completion report.
