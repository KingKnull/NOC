import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { HealthBadge, ConnectionBadge, IncidentBadge, SeverityBadge, createElement, renderToStaticMarkup } = await loadUI("export { HealthBadge, ConnectionBadge, IncidentBadge, SeverityBadge } from './src/OperationalStatus';");
const render = (component, props) => renderToStaticMarkup(createElement(component, props));

test("stale evidence cannot inherit a healthy label or color", () => {
  const html = render(HealthBadge, { state: "healthy", freshness: "stale" });
  assert.match(html, /badge unknown/);
  assert.match(html, />Stale</);
  assert.doesNotMatch(html, /badge healthy/);
  for (const state of [undefined, "unknown", "unreachable", "active"]) assert.doesNotMatch(render(HealthBadge, { state }), /badge healthy/);
});

test("connection and incident workflows do not imply measured infrastructure health", () => {
  for (const state of ["connected", "disconnected", "stale", undefined]) assert.doesNotMatch(render(ConnectionBadge, { state }), /badge healthy/);
  for (const state of ["resolved", "closed", "investigating", undefined]) assert.doesNotMatch(render(IncidentBadge, { state }), /badge healthy/);
});

test("severity is always labeled and low, medium and informational remain distinct", () => {
  for (const [severity, tone] of [["critical", "critical"], ["high", "high"], ["medium", "warning"], ["low", "info"], ["informational", "neutral"]]) {
    const html = render(SeverityBadge, { severity });
    assert.ok(html.includes(`badge ${tone}`));
    assert.ok(html.includes(`>${severity}</`));
  }
  assert.ok(render(SeverityBadge, {}).includes("Severity unknown"));
});
