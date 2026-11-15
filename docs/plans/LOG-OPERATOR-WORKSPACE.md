# Log and metric operator workspace

15 November 2026. User-authorized implementation; one engineer, existing React19/
TypeScript/Vite framework. Implementation IN_PROGRESS; verification NOT_RUN;
qualification UNQUALIFIED. This extends the authorized Sentinel task, including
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
