import assert from "node:assert/strict";
import test from "node:test";
import { build } from "esbuild";
import { compile } from "svelte/compiler";
import { mkdtemp, readFile, writeFile, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

const temporary = await mkdtemp(join(tmpdir(), "atlas-detectors-"));
let domain;
try {
  const result = await build({ stdin: { contents: "export * from './src-svelte/logDetectors';", resolveDir: resolve(import.meta.dirname, ".."), loader: "ts" }, bundle: true, write: false, platform: "node", format: "cjs", logLevel: "silent" });
  const output = join(temporary, "domain.cjs"); await writeFile(output, result.outputFiles[0].contents);
  domain = createRequire(import.meta.url)(output);
} finally { await rm(temporary, { recursive: true, force: true }); }

const definition = { id: "detector-one", type: "volume", name: "Fixture volume", enabled: false, group_by: ["hostname"], window_seconds: 300, threshold: 3.5, min_samples: 20, learning_seconds: 86400, cooldown_seconds: 900, severity: "warning" };
const detector = { id: definition.id, version: 4, workspace_id: "workspace-a", state: "disabled", site: "Fixture site", definition };
const page = { items: [detector], count: 1, complete: true, model_version: "fixture-stats", note: "Fixture configuration" };
const overview = { detectors_total: 1, detectors_enabled: 0, total_anomalies: 0, baselines_total: 0, baselines_by_state: {}, engine_state: "disabled", model_version: "fixture-stats", counts_complete: true, storage: { available: true, backend: "fixture-store" } };

test("detector metadata requires exact counts, usable versions and consistent scoped state", () => {
  assert.equal(domain.parseDetectorPage(page, "workspace-a").items[0].version, 4);
  const seeded = { ...detector, definition: { ...definition, id: "" } };
  assert.equal(domain.parseDetectorPage({ ...page, items: [seeded] }, "workspace-a").items[0].id, detector.id);
  assert.equal("id" in domain.detectorStateBody(seeded, "enabled"), false);
  assert.equal(domain.parseDetectorPage({ ...page, complete: false }, "workspace-a").complete, false);
  for (const bad of [null, {}, { ...page, count: 0 }, { ...page, count: 1.5 }, { ...page, complete: undefined }, { ...page, items: [detector, detector], count: 2 },
    { ...page, items: [{ ...detector, version: 0 }] }, { ...page, items: [{ ...detector, workspace_id: "foreign" }] },
    { ...page, items: [{ ...detector, state: "enabled" }] }, { ...page, items: [{ ...detector, state: ["disabled"] }] }, { ...page, items: [{ ...detector, definition: { ...definition, id: "other" } }] },
    { ...page, items: [{ ...detector, definition: { ...definition, min_samples: 1 } }] }]) {
    assert.throws(() => domain.parseDetectorPage(bad, "workspace-a"));
  }
  assert.deepEqual(domain.parseDetectorPage({ ...page, items: [], count: 0 }, "workspace-a").items, []);
});

test("detector state changes preserve authored settings across every family without identity replay", () => {
  for (const type of ["volume", "frequency", "novelty", "statistical", "behavioral", "sequence"]) {
    const original = { ...detector, definition: { ...definition, type, group_by: null, novelty_min_count: 3, rare_share: 0.01, min_repetitions: 4, baseline_update: "frozen", exclude_templates: ["literal"], sequences: [{ name: "Fixture sequence", steps: [{ category: "authentication", min_count: 5 }], max_gap_seconds: 600, window_seconds: 1800, min_occurrences: 1, identity_fields: ["user_name"] }] } };
    const before = structuredClone(original);
    const body = domain.detectorStateBody(original, "enabled");
    const { id, ...authored } = original.definition;
    assert.deepEqual(body, { ...authored, enabled: true, state: "enabled" });
    assert.equal("id" in body, false); assert.equal("version" in body, false); assert.equal("site" in body, false);
    body.sequences[0].steps[0].min_count = 99;
    assert.deepEqual(original, before);
  }
});

test("unsupported fields, oversized definitions and no-op state changes cannot silently overwrite settings", () => {
  const future = { ...detector, definition: { ...definition, future_policy: { retained: true } } };
  assert.equal(domain.parseDetectorPage({ ...page, items: [future] }, "workspace-a").items.length, 1);
  assert.match(domain.detectorStateBlocker(future), /preserve/);
  assert.throws(() => domain.detectorStateBody(future, "enabled"), /preserve/);
  assert.throws(() => domain.detectorStateBody(detector, "disabled"), /different/);
  assert.throws(() => domain.detectorStateBody({ ...detector, definition: { ...definition, exclude_templates: ["界".repeat(12000)] } }, "enabled"), /budget/);
});

test("detector update confirmation binds identity, scope, revision, settings and both activation fields", () => {
  const enabled = { ...detector, version: 5, state: "enabled", definition: { ...definition, enabled: true } };
  assert.equal(domain.confirmedDetector(enabled, detector, "enabled", "workspace-a").version, 5);
  const reordered = { ...enabled, definition: Object.fromEntries(Object.entries(enabled.definition).reverse()) };
  assert.equal(domain.confirmedDetector(reordered, detector, "enabled", "workspace-a").version, 5);
  for (const bad of [{ ...enabled, version: 4 }, { ...enabled, site: "Other site" }, { ...enabled, workspace_id: "foreign" },
    { ...enabled, id: "other", definition: { ...enabled.definition, id: "other" } },
    { ...enabled, definition: { ...definition, threshold: 99, enabled: true } }, { ...enabled, definition }]) {
    assert.throws(() => domain.confirmedDetector(bad, detector, "enabled", "workspace-a"));
  }
  assert.equal(domain.detectorStateBody(enabled, "disabled").enabled, false);
});

test("only active administrators and leads with a session CSRF token can configure detectors", () => {
  for (const role of ["viewer", "auditor", "operator", "engineer", "unknown"]) assert.equal(domain.mayConfigureDetectors({ role, state: "active" }, "csrf"), false);
  for (const role of ["admin", "lead"]) {
    assert.equal(domain.mayConfigureDetectors({ role, state: "active" }, "csrf"), true);
    assert.equal(domain.mayConfigureDetectors({ role, state: "suspended" }, "csrf"), false);
    assert.equal(domain.mayConfigureDetectors({ role, state: "active" }, ""), false);
  }
});

test("engine overview retains bounded counts, unknown states and failed-storage evidence", () => {
  assert.equal(domain.parseDetectorOverview(overview).detectors_enabled, 0);
  assert.equal(domain.parseDetectorOverview({ ...overview, counts_complete: false }).counts_complete, false);
  assert.equal(domain.parseDetectorOverview({ ...overview, storage: { available: false, backend: "fixture-store" } }).storage.available, false);
  assert.match(domain.engineExplanation("detecting"), /does not confirm/);
  assert.match(domain.engineExplanation("future-state"), /unknown/);
  for (const bad of [{}, { ...overview, detectors_enabled: 2 }, { ...overview, counts_complete: undefined }, { ...overview, baselines_by_state: { ready: -1 } }, { ...overview, storage: { available: "true", backend: "fixture-store" } }]) assert.throws(() => domain.parseDetectorOverview(bad));
});

test("method descriptions distinguish numeric decisions from novelty and sequence rules", () => {
  assert.match(domain.detectorMethod("volume"), /Median\/MAD/);
  assert.match(domain.detectorMethod("novelty"), /no generic z-score/);
  assert.match(domain.detectorMethod("sequence"), /no generic z-score/);
  assert.match(domain.detectorMethod("behavioral"), /authentication or IAM events with both user_name and hostname/);
  assert.match(domain.detectorMethod("behavioral"), /minimum prior-sample requirement applies separately to each user/);
});

test("the active detector component compiles without accessibility warnings", async () => {
  const source = await readFile(resolve(import.meta.dirname, "../src-svelte/AnomalyDetectors.svelte"), "utf8");
  const result = compile(source, { filename: "AnomalyDetectors.svelte", generate: "client" });
  assert.deepEqual(result.warnings.filter(w => w.code.startsWith("a11y")), []);
});
