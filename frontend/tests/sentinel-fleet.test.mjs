import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { fleetState, fleetRows } = await loadUI("export {fleetState,fleetRows} from './src/SentinelFleet';");
const now = Date.parse('2026-11-15T10:00:00Z');
const agent = { id: 'one', hostname: 'server01', site: 'Tripoli', state: 'active', last_contact_at: '2026-11-15T09:59:00Z', desired_config_revision: '9007199254740993', desired_config_sha256: 'a'.repeat(64), applied_config_revision: '9007199254740993', applied_config_sha256: 'a'.repeat(64) };
test("fleet contact classification keeps missing, future, revoked and reported failure distinct", () => {
  assert.equal(fleetState(agent, now), 'current');
  assert.equal(fleetState({ ...agent, last_contact_at: undefined }, now), 'unknown');
  assert.equal(fleetState({ ...agent, last_contact_at: '2026-11-15T11:00:00Z' }, now), 'unknown');
  assert.equal(fleetState({ ...agent, state: 'revoked' }, now), 'revoked');
  assert.equal(fleetState({ ...agent, last_contact_at: '2026-11-15T09:00:00Z' }, now), 'offline');
  assert.equal(fleetState({ ...agent, applied_config_revision: '9007199254740992' }, now), 'applying');
  assert.equal(fleetState({ ...agent, reported_queue: { state: 'capacity' } }, now), 'attention');
});
test("fleet filters intersect real identities without hiding inactive rows by default", () => {
  const offline = { ...agent, id: 'two', hostname: 'server02', last_contact_at: '2026-11-15T09:00:00Z' };
  assert.equal(fleetRows([agent,offline], '', '', '', '', now, 300).length, 2);
  assert.deepEqual(fleetRows([agent,offline], 'SERVER', 'offline', 'Tripoli', agent.desired_config_sha256, now, 300).map(a => a.id), ['two']);
  assert.equal(fleetRows([agent,offline], '', '', 'Other site', '', now, 300).length, 0);
});
