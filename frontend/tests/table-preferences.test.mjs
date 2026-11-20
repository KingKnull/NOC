import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { normalizeTablePreferences, recordTableColumns, AccountPreferences, createElement, renderToStaticMarkup } = await loadUI(`
  export { normalizeTablePreferences, recordTableColumns } from './src/tablePreferences';
  export { AccountPreferences } from './src/OperatorPreferences';
`);

test("untrusted browser preferences cannot hide required alert context or produce unbounded widths", () => {
  const columns = recordTableColumns("alerts");
  assert.deepEqual(normalizeTablePreferences({ hidden: ["record", "status", "owner", "context", "context", "fake"], widths: { record: -1, context: 1e10, status: NaN, owner: "300", fake: 900 } }, columns), {
    hidden: ["context"], widths: { record: 220, context: 640 },
  });
  for (const value of [null, [], false, "bad", { hidden: false, widths: false }]) assert.deepEqual(normalizeTablePreferences(value, columns), { hidden: [], widths: {} });
  assert.deepEqual(normalizeTablePreferences({ widths: { record: 321.7 } }, columns).widths, { record: 322 });
});

test("each operational table retains identity and state; optional owner column is domain-specific", () => {
  for (const kind of ["alerts", "assets", "incidents", "audit", "services"]) {
    const safe = normalizeTablePreferences({ hidden: ["record", "context", "status", "owner"] }, recordTableColumns(kind));
    assert.equal(safe.hidden.includes("record"), false);
    assert.equal(safe.hidden.includes("status"), false);
    assert.equal(safe.hidden.includes("owner"), kind !== "alerts");
  }
});

test("density preferences remain presentation-only and legacy preferences stay compatible", () => {
  const columns = recordTableColumns("alerts");
  for (const density of ["compact", "standard", "comfortable"]) {
    assert.equal(normalizeTablePreferences({ density, workspace: "foreign", record: "secret" }, columns).density, density);
  }
  for (const density of [null, {}, [], 32, "tiny", "", "COMPACT"]) {
    assert.deepEqual(normalizeTablePreferences({ density }, columns), { hidden: [], widths: {} });
  }
});

test("the live sidebar accurately labels OIDC, local and unavailable identity methods", () => {
  for (const [authMode, expected] of [["oidc", "OIDC identity"], ["local", "Local identity"], ["other", "Identity method unavailable"]]) {
    const markup = renderToStaticMarkup(createElement(AccountPreferences, { name: "Operator", role: "lead", authMode, theme: "dark", density: "comfortable", onTheme() {}, onDensity() {}, onSignOut() {} }));
    assert.ok(markup.includes(expected));
    if (authMode !== "local") assert.equal(markup.includes("Local identity"), false);
  }
});
