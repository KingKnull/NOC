import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const { metricNumber, operationalTimestamp } = await loadUI("export {metricNumber, operationalTimestamp} from './src/operationalFormatting';");

test("operational clocks are UTC and retain unknown/missing distinctions", () => {
  assert.equal(operationalTimestamp("2026-11-16T15:14:13+02:00", true), "2026-11-16 13:14:13 UTC");
  assert.equal(operationalTimestamp("2026-11-16T15:14:13+02:00"), "13:14 UTC");
  assert.equal(operationalTimestamp(), "Not observed");
  assert.equal(operationalTimestamp("invalid"), "Unknown");
});

test("metric units define precision without falsifying tiny nonzero measurements", () => {
  assert.equal(metricNumber(42.84, "percent"), "42.8");
  assert.equal(metricNumber(68, "percent"), "68.0");
  assert.equal(metricNumber(12.44, "ms"), "12.4");
  assert.equal(metricNumber(0.0124, "seconds"), "0.012");
  assert.equal(metricNumber(0.02, "percent"), "2.00e-2");
  assert.equal(metricNumber(0, "percent"), "0.0");
  assert.equal(metricNumber(-0, "percent"), "0.0");
  assert.equal(metricNumber(Number.NaN, "percent"), "Unrepresentable");
  assert.equal(metricNumber(Number.MAX_VALUE, "bytes"), "1.80e+308");
  assert.equal(metricNumber(1.23456789, "unspecified"), "1.23457");
});
