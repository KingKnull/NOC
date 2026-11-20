import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { rollingLogSearch, buildLogQuery, logSearchSummary, logPageSummary, logResultSummary, logResultPageLabel, logPageQuality, logSeverityExplanation, LogFieldAvailability, logOriginalBytes, logResponseValid, LogDashboard, LogEventTable, AnomalyQueue, AnomalyOverviewPanel, anomalyResponseValid, createElement, renderToStaticMarkup } = await loadUI("export { rollingLogSearch, buildLogQuery, logSearchSummary, logPageSummary, logResultSummary, logResultPageLabel, logOriginalBytes, logResponseValid, LogDashboard, LogEventTable, AnomalyQueue, AnomalyOverviewPanel, anomalyResponseValid } from './src/LogIntelligence'; export { logPageQuality, logSeverityExplanation, LogFieldAvailability } from './src/LogExplorerTools';");

test("automatic queries slide the applied interval and release snapshot cursors without changing the applied filter", () => {
  const params = new URLSearchParams(rollingLogSearch('q=application%3Asshd&cursor=old&as_of=old&limit=100&case_sensitive=true', 1, new Date('2026-11-15T10:00:00Z')));
  assert.equal(params.get('q'), 'application:sshd');
  assert.equal(params.get('from'), '2026-11-15T09:00:00.000Z');
  assert.equal(params.get('to'), '2026-11-15T10:00:00.000Z');
  assert.equal(params.get('case_sensitive'), 'true');
  assert.equal(params.has('cursor'), false);
  assert.equal(params.has('as_of'), false);
  for (const hours of [0, -1, NaN, 745]) assert.throws(() => rollingLogSearch('', hours));
});

test("log filters preserve quoted source values and exclude unsupported scope fields", () => {
  assert.equal(buildLogQuery('severity:error OR severity:critical', { hostname: 'server \"01\"', source_id: 'source-one', workspace_id: 'foreign', source_ip: '' }), '(severity:error OR severity:critical) AND hostname:"server \\"01\\"" AND source_id:"source-one"');
  assert.equal(buildLogQuery('', { hostname: '  server01  ', severity: 'warning' }), 'hostname:"server01" AND severity:"warning"');
});

test("search summaries distinguish measured totals, page counts and completeness", () => {
  assert.equal(logSearchSummary({ count: 100, count_exact: false, complete: false, duration_ms: 42 }), '100 events returned; total not measured · 42 ms · incomplete result');
  assert.equal(logSearchSummary({ count: 2, count_exact: true, complete: true, duration_ms: 7 }), '2 matching events · 7 ms · query complete');
  assert.equal(logSearchSummary({ count: 205513, count_exact: true, complete: false, next_cursor: "next", duration_ms: 7 }), '205,513 matching events · 7 ms · more matching events; next page available');
});

test("page scope separates the 100-row bound from exact query totals and applied order", () => {
  const result = { events: Array.from({ length: 100 }, () => ({})), count: 205513, count_exact: true };
  assert.equal(logPageSummary(result, "limit=100&ascending=false", 1), "Page 1 · 100 events shown · 205,513 matching events in the selected window · Newest first · up to 100 events per page");
  assert.match(logPageSummary({ ...result, count: 100, count_exact: false }, "limit=100&ascending=true", 2), /Page 2 · 100 events shown · total matching events not measured · Oldest first/);
  assert.equal(new URLSearchParams(rollingLogSearch("", 744, new Date("2026-11-15T10:00:00Z"))).get("from"), "2026-10-15T10:00:00.000Z");
});

test("unknown severity and parse outcomes remain independently counted and explained", () => {
  const rows = [{ severity: "unknown", parse_status: "unparsed" }, { severity: "unknown", parse_status: "parsed" }, { severity: "warning", parse_status: "unparsed" }, { severity: "", parse_status: "failed" }];
  assert.deepEqual(logPageQuality(rows), { unknownSeverity: 3, unparsed: 2, failed: 1 });
  assert.match(logSeverityExplanation(rows[1]), /parsing succeeded.*no supported severity/);
  assert.match(logSeverityExplanation(rows[0]), /retained as plain text/);
  assert.match(logSeverityExplanation(rows[3]), /parsing failed.*remains searchable/);
  const html = renderToStaticMarkup(createElement(LogFieldAvailability, { events: rows, onFilter() {} }));
  assert.match(html, /3 with unknown severity · 2 unparsed · 1 failed parses/);
  assert.match(html, /displayed events, not installation totals/);
  assert.match(html, /does not mean parsing failed or the event is harmless/);
  assert.match(html, /Filter unknown severity/);
  assert.match(html, /Filter unparsed events/);
});

test("original-byte decoding preserves binary evidence", () => {
  assert.deepEqual([...logOriginalBytes({ raw_base64: '/wAK' })], [255, 0, 10]);
});

test("malformed backend replies cannot become valid event, health or query evidence", () => {
  for (const path of ['/logs/search?q=*', '/logs/analytics/overview', '/logs/health', '/logs/events/event-one', '/logs/investigations/incident-one']) {
    assert.equal(logResponseValid(path, null), false);
    assert.equal(logResponseValid(path, { items: [] }), false);
  }
  assert.equal(logResponseValid('/logs/search?q=*', { events: [], count: 0, complete: true, as_of: '2026-11-14T10:00:00Z' }), true);
});

test("event messages and source names render as escaped untrusted content", () => {
  const event = { event_id: 'event-one', timestamp: '2026-11-14T10:00:00Z', severity: 'error', hostname: '<script>host</script>', source_name: '<img src=x onerror=bad>', message: '<script>window.pwned=true</script>', application: 'sshd', event_category: 'authentication' };
  const html = renderToStaticMarkup(createElement(LogEventTable, { events: [event], onOpen() {} }));
  assert.doesNotMatch(html, /<script>|<img/);
  assert.match(html, /&lt;script&gt;window.pwned/);
  assert.match(html, /&lt;img src=x/);
});

test("dashboard displays actual data while unavailable storage and source counters stay explicit", () => {
  const analytics = { total_events: 17, events_per_second: 0.5, critical_events: 3, warning_events: 2, sources: [{ value: 'firewall', count: 17 }], hosts: [], severities: [{ value: 'critical', count: 3 }], timeline: [{ timestamp: '2026-11-14T10:00:00Z', count: 17 }], complete: true, as_of: '2026-11-14T10:00:00Z' };
  const html = renderToStaticMarkup(createElement(LogDashboard, { analytics }));
  assert.match(html, /17 events across 1 intervals/);
  assert.match(html, /Unavailable/);
  assert.match(html, /Storage health is unavailable/);
  assert.doesNotMatch(html, /All systems healthy|Simulated|99\.9/);
});

test("anomaly responses are validated before render and malformed payloads are rejected", () => {
  assert.equal(anomalyResponseValid('/logs/anomalies', { items: [{ id: 'a', explanation: 'x' }], count: 1 }), true);
  assert.equal(anomalyResponseValid('/logs/anomalies', { items: [], count: 0 }), true);
  assert.equal(anomalyResponseValid('/logs/anomalies', { items: 'nope', count: 0 }), false);
  assert.equal(anomalyResponseValid('/logs/anomalies', { items: [] }), false);
  assert.equal(anomalyResponseValid('/logs/anomaly-overview', { total_anomalies: 2, engine_state: 'learning', storage: { available: true, backend: 'victorialogs' } }), true);
  assert.equal(anomalyResponseValid('/logs/anomaly-overview', { total_anomalies: 2 }), false);
  assert.equal(anomalyResponseValid('/logs/baselines', { items: [{ key: 'volume|hostname=a' }], count: 1 }), true);
  assert.equal(anomalyResponseValid('/logs/baselines', { items: [{ id: 'b' }], count: 1 }), false);
  assert.equal(anomalyResponseValid('/logs/baselines', { items: [{ key: 'k' }] }), false);
  assert.equal(anomalyResponseValid('/logs/detectors', { items: [{ id: 'd', definition: { type: 'volume' } }], count: 1 }), true);
  assert.equal(anomalyResponseValid('/logs/detectors', { items: [{ id: 'd' }], count: 1 }), false);
  assert.equal(anomalyResponseValid('/logs/anomalies/abc', { id: 'abc', explanation: 'why' }), true);
  assert.equal(anomalyResponseValid('/logs/anomalies/abc', { id: 'abc' }), false);
  // Regression: the queue request carries a query string. Matching the raw path
  // made every shape check miss, so a malformed queue payload was accepted.
  assert.equal(anomalyResponseValid('/logs/anomalies?limit=200', { items: [], count: 0 }), true);
  assert.equal(anomalyResponseValid('/logs/anomalies?limit=200', { items: 'nope', count: 0 }), false);
  assert.equal(anomalyResponseValid('/logs/anomalies?limit=200', { items: [] }), false);
  assert.equal(anomalyResponseValid('/logs/anomalies?state=open&severity=warning', { items: [{ id: 'a' }], count: 1 }), true);
  // The detail route must not be confused with the queue route.
  assert.equal(anomalyResponseValid('/logs/anomalies/a1?limit=1', { id: 'a1', explanation: 'why' }), true);
  assert.equal(anomalyResponseValid('/logs/anomalies/a1?limit=1', { items: [], count: 0 }), false);
  // Trailing slashes and non-object payloads are not silently accepted.
  assert.equal(anomalyResponseValid('/logs/anomalies/', { items: [], count: 0 }), true);
  assert.equal(anomalyResponseValid('/logs/anomalies', null), false);
  assert.equal(anomalyResponseValid('/logs/anomalies', []), false);
  // An anomaly-shaped path with no recognized shape must not default to valid.
  assert.equal(anomalyResponseValid('/logs/anomalies/unknown-shape', { items: [], count: 0 }), false);
});

test("anomaly queue renders expected, observed, deviation and method without inventing values", () => {
  const noop = async () => {};
  const anomaly = { id: 'anom-1', version: 1, state: 'open', severity: 'critical', type: 'volume', description: 'Log volume increase for hostname=web1', hostname: 'web1', group_key: 'hostname=web1', group_values: { hostname: 'web1' }, window_start: '2026-11-20T09:55:00Z', window_end: '2026-11-20T10:00:00Z', detected_at: '2026-11-20T10:00:05Z', expected_baseline: 12, observed_value: 480, deviation_score: 39.2, anomaly_score: 96, confidence: 1, score_breakdown: { deviation: 50, rarity: 5, criticality: 12.5 }, explanation: 'Observed 480 events ... not a compromise probability.', detection_method: 'median/MAD robust z-score', model_version: 'anomaly-stats-v1', baseline_state: 'ready', event_ids: ['e1', 'e2'] };
  const html = renderToStaticMarkup(createElement(AnomalyQueue, { anomalies: [anomaly], count: 1, canWrite: true, canConfigure: false, busy: false, onFeedback: noop, onInvestigate: noop, onEvaluate() {} }));
  assert.match(html, /Log volume increase for hostname=web1/);
  assert.match(html, /480/);
  assert.match(html, /median\/MAD robust z-score/);
  assert.match(html, /not a compromise probability/);
  assert.match(html, /Open investigation/);
  const empty = renderToStaticMarkup(createElement(AnomalyQueue, { anomalies: [], count: 0, canWrite: false, canConfigure: false, busy: false, onFeedback: noop, onInvestigate: noop, onEvaluate() {} }));
  assert.match(empty, /No anomalies persisted yet/);
  assert.doesNotMatch(empty, /0 anomalies detected|All clear/);
  const disabled = renderToStaticMarkup(createElement(AnomalyOverviewPanel, { overview: { total_anomalies: 0, open_anomalies: 0, critical_anomalies: 0, warning_anomalies: 0, info_anomalies: 0, templates_tracked: 0, baselines_total: 0, baselines_by_state: {}, detectors_total: 6, detectors_enabled: 0, engine_state: 'disabled', model_version: 'anomaly-stats-v1', detection_method: 'median/MAD', storage: { available: true, backend: 'victorialogs' }, evidence_store: 'VictoriaLogs + journal', attack_chain_claimed: false }, canConfigure: false, busy: false, onEvaluate() {} }));
  assert.match(disabled, /disabled/);
  assert.match(disabled, /No detector is enabled/);
  assert.doesNotMatch(disabled, /detecting/);
});

test("compact result summaries preserve exact page totals and unknown or incomplete outcomes", () => {
  const result = { events: [], count: 155310, count_exact: true, complete: false, next_cursor: "next", duration_ms: 541 };
  assert.equal(logResultSummary(result, "limit=100", 1), "155,310 events · 541 ms · Page 1 of 1,554");
  assert.equal(logResultPageLabel({ count: 0, count_exact: true }, "limit=100", 1), "Page 1 of 1");
  assert.match(logResultSummary({ ...result, count_exact: false, next_cursor: undefined }, "limit=100", 2), /total not measured.*Page 2 · total unknown · incomplete result/);
});

test("field success chip requires observed parsed events and never claims success for empty or unavailable parsing", () => {
  const render = events => renderToStaticMarkup(createElement(LogFieldAvailability, { events, onFilter() {} }));
  assert.match(render([{ severity: "info", parse_status: "parsed" }]), /✓ All events parsed/);
  assert.doesNotMatch(render([]), /All events parsed/);
  assert.doesNotMatch(render([{ severity: "info" }]), /All events parsed/);
  assert.match(render([{ severity: "unknown", parse_status: "parsed" }]), /Field availability/);
});
