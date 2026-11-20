import assert from 'node:assert/strict';
import test from 'node:test';
import { loadUI } from './support/load-ui.mjs';
const { ResourceTable, createElement, renderToStaticMarkup } = await loadUI("export { ResourceTable } from './src/ResourceTable';");
const render = (data, action = 'condition.evidence_rejected', kind = 'audit') => renderToStaticMarkup(createElement(ResourceTable, { kind, rows: [{id: 'fixture', actor: 'metric-detector', created_at: '2026-11-20T10:00:00Z', action, data}], onSelect() {} }));
test('audit rows distinguish the detector reason and exact sample clock from audit time', () => {
  for (const reason of ['out_of_order', 'exact_replay', 'rejected_watermark']) {
    const html = render({reason, sampled_at: '2026-11-20T09:00:00.123456789Z', unexpected: 'do-not-render'});
    assert.ok(html.includes(reason) && html.includes('2026-11-20T09:00:00.123456789Z'));
    assert.ok(!html.includes('do-not-render'));
  }
});
test('missing evidence stays explicit and unrelated rows are unchanged', () => {
  assert.equal((render({reason: {}, sampled_at: 'bad-clock'}).match(/not recorded/g) || []).length, 2);
  assert.ok(!render({}, 'incident.closed').includes('Rejection reason'));
  assert.ok(!render({}, 'condition.evidence_rejected', 'assets').includes('Rejection reason'));
});
