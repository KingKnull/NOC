import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const {
  RELATIVE_WINDOWS, MAX_WINDOW_MS, boundsLabel, carryIntent, describeSpan,
  intentBounds, isRelativeWindow, recallIntent, rememberIntent, validIntent,
  metricWindowFields, intentFromFields, portableIntent, carryNotice, LOG_MAX_WINDOW_MS,
} = await loadUI(`export {
  RELATIVE_WINDOWS, MAX_WINDOW_MS, boundsLabel, carryIntent, describeSpan,
  intentBounds, isRelativeWindow, recallIntent, rememberIntent, validIntent,
  metricWindowFields, intentFromFields, portableIntent, carryNotice, LOG_MAX_WINDOW_MS,
} from './src/evidenceWindow';`);

const NOW = Date.parse("2026-11-20T12:00:00Z");
const absolute = { kind: "absolute", from: "2026-11-20T08:00:00Z", to: "2026-11-20T09:30:00Z" };

test("a window survives leaving and returning to a tool in the same scope", () => {
  const store = new Map();
  rememberIntent(store, "flows", "ws-core", { kind: "relative", window: "6h" });
  rememberIntent(store, "logs", "ws-core", absolute);
  // Returning to each tool recovers exactly what was applied, not its default.
  assert.deepEqual(recallIntent(store, "flows", "ws-core"), { kind: "relative", window: "6h" });
  assert.deepEqual(recallIntent(store, "logs", "ws-core"), absolute);
  // Defaults are only ever the caller's fallback, never substituted silently.
  assert.equal(recallIntent(store, "flows", "ws-other"), null);
});
test("switching actor or scope never restores prior evidence", () => {
  const store = new Map();
  rememberIntent(store, "logs", "ws-core", absolute);
  // A different workspace is a different scope, even in the same session.
  assert.equal(recallIntent(store, "logs", "ws-research"), null);
  // A different tool is a different intent, not a shared one.
  assert.equal(recallIntent(store, "flows", "ws-core"), null);
  // An empty/absent scope cannot key into another workspace's window.
  assert.equal(recallIntent(store, "logs", ""), null);
  // Scopes stay independent rather than last-writer-wins.
  rememberIntent(store, "logs", "ws-research", { kind: "relative", window: "15m" });
  assert.deepEqual(recallIntent(store, "logs", "ws-core"), absolute);
  assert.deepEqual(recallIntent(store, "logs", "ws-research"), { kind: "relative", window: "15m" });
});
test("malformed intent is rejected instead of coerced to a plausible default", () => {
  for (const bad of [
    null, undefined, {}, "1h", { kind: "relative", window: "2h" }, { kind: "relative" },
    { kind: "absolute", from: "not-a-clock", to: "2026-11-20T09:00:00Z" },
    { kind: "absolute", from: "2026-11-20T09:00:00Z", to: "2026-11-20T08:00:00Z" },
    { kind: "absolute", from: "2026-11-20T08:00:00Z", to: "2026-11-20T08:00:00Z" },
    { kind: "absolute", from: "2026-11-18T08:00:00Z", to: "2026-11-20T09:00:00Z" },
  ]) {
    assert.equal(validIntent(bad), null, JSON.stringify(bad));
  }
  for (const window of RELATIVE_WINDOWS) {
    assert.equal(validIntent({ kind: "relative", window })?.window, window);
  }
  assert.equal(validIntent(absolute)?.kind, "absolute");
  assert.equal(isRelativeWindow("2h"), false);
});
test("a rejected intent does not overwrite a good one, and never becomes a default", () => {
  const store = new Map();
  rememberIntent(store, "flows", "ws-core", { kind: "relative", window: "1h" });
  assert.equal(rememberIntent(store, "flows", "ws-core", { kind: "relative", window: "bogus" }), null);
  assert.deepEqual(recallIntent(store, "flows", "ws-core"), { kind: "relative", window: "1h" });
  // Storing garbage into an empty scope must leave it empty. Coercing it to a
  // plausible default would present an interval the operator never chose.
  const fresh = new Map();
  assert.equal(rememberIntent(fresh, "flows", "ws-new", { kind: "absolute", from: "x", to: "y" }), null);
  assert.equal(recallIntent(fresh, "flows", "ws-new"), null);
  assert.equal(fresh.size, 0);
});
test("carrying an absolute interval into a relative-only tool is explicit, never silent", () => {
  // Flows accept relative windows only, so an absolute interval is not applied.
  const unsupported = carryIntent(absolute, "flows", NOW);
  assert.equal(unsupported.state, "unsupported");
  // The operator is told why, and what the supported alternative is.
  assert.match(unsupported.detail, /relative windows only/);
  assert.match(unsupported.detail, /1h 30m/);
  assert.match(unsupported.detail, /nearest supported range 1h/);
  // It must not claim equivalence or quietly substitute the nearest range.
  assert.doesNotMatch(unsupported.detail, /equivalent|applied|using/);
  // The same interval is applied where it can be expressed.
  assert.equal(carryIntent(absolute, "logs", NOW).state, "applied");
  // Relative intent carries anywhere.
  const relative = { kind: "relative", window: "6h" };
  assert.deepEqual(carryIntent(relative, "flows", NOW), { state: "applied", intent: relative });
  assert.deepEqual(carryIntent(relative, "logs", NOW), { state: "applied", intent: relative });
  assert.deepEqual(carryIntent(null, "flows", NOW), { state: "none" });
});
test("relative intent becomes concrete UTC bounds, and those bounds are displayed", () => {
  const bounds = intentBounds({ kind: "relative", window: "6h" }, NOW);
  assert.equal(bounds.to, "2026-11-20T12:00:00.000Z");
  assert.equal(bounds.from, "2026-11-20T06:00:00.000Z");
  // An absolute interval is evaluated exactly as given, not re-derived from now.
  assert.deepEqual(intentBounds(absolute, NOW), { from: absolute.from, to: absolute.to });
  // The label always shows evaluated bounds so a relative window cannot be
  // mistaken for an exact interval.
  assert.equal(boundsLabel({ kind: "relative", window: "1h" }, NOW),
    "Applied UTC 2026-11-20T11:00:00.000Z to 2026-11-20T12:00:00.000Z");
  assert.match(boundsLabel(null, NOW), /not yet evaluated/);
  assert.equal(describeSpan(MAX_WINDOW_MS), "24h");
  assert.equal(describeSpan(90 * 60_000), "1h 30m");
  assert.equal(describeSpan(15 * 60_000), "15m");
});

test("the displayed bounds are the ones actually evaluated", () => {
  // A relative window is evaluated once and the same instants are shown, so a
  // log search and a flow view can be compared on concrete UTC bounds.
  const relative = { kind: "relative", window: "1h" };
  const bounds = intentBounds(relative, NOW);
  assert.equal(boundsLabel(relative, NOW), `Applied UTC ${bounds.from} to ${bounds.to}`);
  // A window longer than either tool supports never round-trips silently.
  const longSpan = { kind: "absolute", from: "2026-11-17T12:00:00Z", to: "2026-11-20T12:00:00Z" };
  assert.equal(validIntent(longSpan), null);
  // The log tool can express an absolute interval; flows cannot.
  const applied = { kind: "absolute", from: "2026-11-20T10:00:00Z", to: "2026-11-20T11:00:00Z" };
  assert.equal(carryIntent(applied, "logs", NOW).state, "applied");
  assert.equal(carryIntent(applied, "flows", NOW).state, "unsupported");
});

test("a window carries into the metric tool in both of its forms", () => {
  // Metrics can express a relative window directly.
  assert.deepEqual(metricWindowFields({ kind: "relative", window: "6h" }, NOW),
    { window: "6h", start: "", end: "" });
  // And an absolute interval as a custom range, exactly as requested.
  const applied = { kind: "absolute", from: "2026-11-20T10:00:00Z", to: "2026-11-20T11:00:00Z" };
  assert.deepEqual(metricWindowFields(applied, NOW),
    { window: "custom", start: applied.from, end: applied.to });
  // The metric control holds up to 24h, matching the contract; a longer span is
  // already rejected by validIntent, so nothing approximates it here.
  // Exactly 24 hours is the maximum and is accepted; one second more is not.
  assert.ok(validIntent({ kind: "absolute", from: "2026-11-01T00:00:00Z", to: "2026-11-02T00:00:00Z" }));
  assert.equal(validIntent({ kind: "absolute", from: "2026-11-01T00:00:00Z", to: "2026-11-02T00:00:01Z" }), null);
  // A 24h absolute interval is still expressible exactly.
  const day = { kind: "absolute", from: "2026-11-19T12:00:00Z", to: "2026-11-20T12:00:00Z" };
  assert.deepEqual(metricWindowFields(day, NOW), { window: "custom", start: day.from, end: day.to });
  assert.equal(metricWindowFields(null, NOW), null);
});
test("a tool's own applied fields read back into the same intent", () => {
  // Round trip: what the operator applied is what gets remembered.
  assert.deepEqual(intentFromFields("1h", "", ""), { kind: "relative", window: "1h" });
  const applied = intentFromFields("custom", "2026-11-20T10:00:00Z", "2026-11-20T11:00:00Z");
  assert.deepEqual(applied, { kind: "absolute", from: "2026-11-20T10:00:00Z", to: "2026-11-20T11:00:00Z" });
  // A malformed custom range is not remembered as evidence.
  assert.equal(intentFromFields("custom", "", ""), null);
  assert.equal(intentFromFields("custom", "2026-11-20T11:00:00Z", "2026-11-20T10:00:00Z"), null);
  assert.equal(intentFromFields("2h", "", ""), null);
  // Every metric range the control offers is expressible as intent.
  for (const window of RELATIVE_WINDOWS) assert.deepEqual(intentFromFields(window, "", ""), { kind: "relative", window });
});

test("a log interval longer than the investigation window is not carried as comparable", () => {
  // Logs legitimately search up to 31 days; the window contract is bounded at 24h.
  const week = { kind: "absolute", from: "2026-11-13T12:00:00Z", to: "2026-11-20T12:00:00Z" };
  // It is a real interval for the log tool, which searches up to 31 days...
  assert.ok(validIntent(week, LOG_MAX_WINDOW_MS));
  assert.equal(validIntent(week), null);
  // ...but it is not portable to flows or metrics.
  assert.equal(portableIntent(week), null);
  assert.match(carryNotice(week, "flows"), /longer than flows accepts/);
  assert.match(carryNotice(week, "flows"), /168h/);
  // A 24h interval is portable and produces no notice.
  const day = { kind: "absolute", from: "2026-11-19T12:00:00Z", to: "2026-11-20T12:00:00Z" };
  assert.deepEqual(portableIntent(day), day);
  assert.equal(carryNotice(day, "flows"), null);
  // Relative windows carry unconditionally and say nothing.
  assert.deepEqual(portableIntent({ kind: "relative", window: "24h" }), { kind: "relative", window: "24h" });
  assert.equal(carryNotice({ kind: "relative", window: "24h" }, "metrics"), null);
  assert.equal(carryNotice(null, "flows"), null);
});

test("each tool remembers intent under its own span limit", () => {
  const week = { kind: "absolute", from: "2026-11-13T12:00:00Z", to: "2026-11-20T12:00:00Z" };
  const store = new Map();
  // The log tool searches up to 31 days, so a 7-day applied interval is kept.
  assert.deepEqual(rememberIntent(store, "logs", "ws-core", week), week);
  assert.deepEqual(recallIntent(store, "logs", "ws-core"), week);
  // The investigation tools accept at most 24h, so the same value is refused
  // there rather than silently shortened.
  assert.equal(rememberIntent(store, "flows", "ws-core", week), null);
  assert.equal(recallIntent(store, "flows", "ws-core"), null);
  assert.equal(rememberIntent(store, "metrics", "ws-core", week), null);
  // Exactly 31 days is the log maximum.
  assert.ok(rememberIntent(store, "logs", "ws-core", { kind: "absolute", from: "2026-10-20T12:00:00Z", to: "2026-11-20T12:00:00Z" }));
  assert.equal(rememberIntent(store, "logs", "ws-core", { kind: "absolute", from: "2026-10-19T12:00:00Z", to: "2026-11-20T12:00:00Z" }), null);
});
