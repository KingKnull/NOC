import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { surroundingQuery, sessionQuery, validTailSnapshot, queryCompletions, explorerAnalyticsMatches } = await loadUI("export { surroundingQuery, sessionQuery, validTailSnapshot } from './src/LogOperatorViews'; export {queryCompletions} from './src/LogQueryBar'; export {explorerAnalyticsMatches} from './src/LogExplorerTools';");
test("forensic pivots bind host and source, preserve quoted identities and include the boundary event", () => {
  const event = { hostname: 'host "one"', source_id: 'source-one', timestamp: '2026-11-15T10:00:00Z', process_id: '42', structured_fields: { session_id: 'session "x"' } };
  const around = surroundingQuery(event);
  assert.equal(Date.parse(around.to) - Date.parse(around.from), 10001);
  assert.match(around.q, /hostname:/); assert.match(around.q, /source_id:/);
  assert.match(sessionQuery(event), /process_id:"42"/); assert.match(sessionQuery(event), /structured_fields.ppid:"42"/);
  assert.equal(sessionQuery({ ...event, process_id: '', structured_fields: {} }), null);
  assert.equal(surroundingQuery({ ...event, hostname: '' }), null);
});
test("tail snapshots reject foreign queries, duplicate identities, excess rows and ambiguous clocks", () => {
  const event = { event_id: 'one', timestamp: '2026-11-15T10:00:00Z', message: '<script>untrusted</script>', structured_fields: {} };
  const value = { events: [event], as_of: event.timestamp, complete: true, overflow: false, limit: 100, query: { q: 'severity:error', hours: 24, case_sensitive: false } };
  assert.equal(validTailSnapshot(value, 'severity:error', 24, false), true);
  for (const invalid of [{ ...value, as_of: 'invalid' }, { ...value, events: [event, event] }, { ...value, events: Array.from({ length: 101 }, (_,i) => ({ ...event, event_id: String(i) })) }, { ...value, limit: 200 }]) assert.equal(validTailSnapshot(invalid, 'severity:error', 24, false), false);
  assert.equal(validTailSnapshot(value, 'severity:info', 24, false), false);
});
test("autocomplete uses observed values without losing dotted structured keys", () => {
  assert.ok(queryCompletions('host:ser', [{ hostname: 'server "one"' }]).includes('host:"server \\"one\\""'));
  assert.ok(queryCompletions('str', [{ structured_fields: { pid: 42 } }]).includes('structured_fields.pid:'));
});
test("severity histogram rejects inflated, duplicate or unknown severity buckets", () => {
  const query = { q: '', from: '2026-11-15T10:00:00Z', to: '2026-11-15T10:01:00Z', as_of: '2026-11-15T10:01:00Z', case_sensitive: false, bucket_seconds: 60 };
  const bucket = { timestamp: query.from, severity: 'error', count: 2 };
  const value = { query, complete: true, as_of: query.as_of, total_events: 2, timeline: [{ timestamp: query.from, count: 2 }], severity_timeline: [bucket] };
  const params = new URLSearchParams({ ...query, case_sensitive: 'false' });
  assert.equal(explorerAnalyticsMatches(value, params), true);
  for (const rows of [[{ ...bucket, count: 3 }], [bucket, bucket], [{ ...bucket, severity: 'foreign' }], []]) assert.equal(explorerAnalyticsMatches({ ...value, severity_timeline: rows }, params), false);
});
