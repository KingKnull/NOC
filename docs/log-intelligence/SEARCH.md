# Log search and analytics

Operators search through `GET /api/v1/workspaces/{ws}/logs/search`. The Go API supplies the current workspace and allowed sites; neither the query nor log content can choose those permissions. Read authority is rechecked after the backend operation before results are returned. The backend is private and requires an installation-managed credential.

Supported parameters are `q`, `from`, `to`, `as_of`, `limit`, `cursor`, `case_sensitive`, and `ascending`. The API also accepts its documented export format. Unknown or repeated parameters are rejected. Supply explicit RFC3339 `from`/`to` boundaries for a repeatable investigation. The time window is `[from,to)`; event timestamps at the upper boundary belong to the next window.

See [QUERY-LANGUAGE.md](QUERY-LANGUAGE.md) for expression semantics and field aliases.

## Pagination and total counts

The console starts with the newest100 matching events in the last24 hours. This
is a page within an event-time window, not all retained logs. The result heading
shows returned rows/page separately from the matching total and applied UTC
boundaries; Previous/Next sit above the table. Select Last31 days or a custom
interval (maximum31 days per query) to inspect older history, and use Oldest first
or a filter such as `parser_name:journald` to find older structured records.
For records older than31 days, choose an earlier bounded custom interval.

Field availability counts describe only displayed events. Unknown severity means
no supported level was extracted; it does not imply harmlessness or a parse
failure. `parse_status:unparsed` means retained plain text, while
`parse_status:failed` identifies a parser failure. Parsed journal/application
records can still omit severity or hostname. These filters preserve the current
query and authority; they do not invent metadata or reparse historical records.

Events are sorted by normalized timestamp and a stable event-ID ordering key. Timestamp ties therefore have a deterministic order. Pages use a cursor bound to workspace, allowed sites, query, time boundaries, case setting, direction, limit, and the original `as_of`. Changing these values requires a fresh search. The cursor is untrusted input; all scope and event boundaries are validated independently.

Responses contain:

```json
{
  "events": [],
  "count": 0,
  "count_exact": true,
  "complete": true,
  "as_of": "2026-11-14T12:00:00Z",
  "duration_ms": 3
}
```

`count` is the total number of distinct matching event IDs in the selected authorized window, before the cursor. It is calculated by the backend, not by adding sampled pages. `complete=false` with `next_cursor` means another page exists; it does not mean a backend shard returned partial data. Cluster partial responses are disabled, and malformed, foreign-scope, misordered, oversized, and duplicate-conflicting backend rows fail the request.

Delivery retries can physically repeat an event in VictoriaLogs. Search deduplicates the stable event envelope before paging; totals count distinct event identities. Repeated messages with different producer identities remain separate events.

`as_of` excludes events received after the original request cutoff. This provides repeatable boundaries during ordinary new ingestion, but VictoriaLogs has no transactional snapshot across separate queries. Late replay of an older accepted event into the index and concurrent retention can change a later page or count. Results do not claim a transactionally frozen backend dataset. Preserve investigation evidence when a fixed independently verifiable event set is required.

## Event details and originals

`GET /api/v1/workspaces/{ws}/logs/events/{id}` reads a scoped masked event. The search index contains a typed event envelope, parser provenance, structured fields, and the original content hash. It does not contain exact unredacted original bytes.

The separately authorized `/events/{id}/original` endpoint retrieves the encrypted journal original and records its access. Availability of a searchable record does not guarantee that its ordinary original remains retained indefinitely. Preserved evidence has its own lifecycle and protections.

## Exact analytics

The analytics backend computes total events, average events per second over the selected window, critical/warning events, top sources, hosts, severities, categories, applications, source/destination IPs, and a volume timeline from stored events. Each group counts unique event IDs so retry duplicates do not inflate rates or thresholds. Top lists contain up to 20 entries and are intentionally top lists rather than a complete inventory.

Analytics endpoints also accept one relative `window`: `15m`, `1h`, `6h`,
`24h`, `7d`, or `31d`. The window ends at the request's `to` boundary (current
UTC time by default) and cannot be combined with `from`. Explicit `from`/`to`
boundaries remain available for repeatable requests. This parameter is
analytics-only; event search continues to reject it. Unknown and repeated
parameters are rejected independently by each endpoint.

Volume buckets are UTC time buckets. The analytics backend accepts bucket durations from one minute through one day and at most 500 intervals; the current operator handler selects one minute. Large windows that exceed that handler's bucket budget fail visibly rather than returning a sampled timeline. Empty buckets have no stored events; the console may render them as zero within a successfully completed covered window. An unavailable backend never becomes an empty successful chart.

Collector/source counters and storage health are separate operational metadata, not log-event-derived totals. The API marks bounded source enumeration incomplete when its source budget is exceeded.

## Export

CSV and JSON exports use the same scoped search and current-authority recheck. An export page has the same bounded paging contract as interactive search; a page is not labeled a complete export of a larger result set. CSV text is escaped for spreadsheet use by the application. Export metadata and access auditing belong to the existing platform audit transaction.

Source and severity identifiers displayed by logs are untrusted text. The console renders log content as text; operators must never execute commands, follow arbitrary URLs, or inject HTML merely because they appeared in a log message.

## Active console scope — 21 November 2026

The active Svelte explorer implements bounded query/range/order/case controls,
cursor paging, explicit applied parameters, honest exact/unmeasured totals,
message expansion, quoted field pivots and paused ten-second relative refresh.
It reads masked event detail through `/events/{id}`. Original inspection remains
a separate explicit audited action for admin/lead/auditor roles, verifies the
event identity and digest, and keeps a bounded ephemeral UTF-8 preview. Denial,
close or scope destruction clears prior original content. A matching checksum
is not proof of source truth, retention or recovery.

The API analytics/export contracts above remain supported backend contracts;
full histogram, interactive export/save, streaming and incident/evidence parity
are not implemented by this bounded explorer increment. Saved-search records on
their separate route do not establish save-from-explorer parity. See the
[current implementation/verification report](../reports/LOG-EXPLORER-REFINEMENT.md#active-svelte-explorer-continuation--21-november-2026).

## Backend verification

`victorialogs_test.go` includes transport, scope, cursor, malformed-response, raw-data, and budget tests. Its real backend case runs only when `AETHER_LOG_TEST_URL` and `AETHER_LOG_TEST_PASSWORD` are set:

```bash
cd backend
AETHER_LOG_TEST_URL=http://127.0.0.1:9438 \
AETHER_LOG_TEST_PASSWORD=YOUR_LOCAL_TEST_PASSWORD \
go test ./internal/logintel -run 'Query|Victoria' -count=1
```

The real case writes masked envelopes, retries them, searches both pages, checks foreign workspace/site exclusion, and verifies exact totals and analytics. It ran successfully against VictoriaLogs v1.54.0 on 14 November 2026. This controlled local evidence does not qualify enterprise load, HA, or production devices.
