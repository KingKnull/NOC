import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { loadUI } from "./support/load-ui.mjs";

const srcDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../src");

const {
  APIError,
  parseAPIResponse,
  onUnauthorized,
  generateId,
  formatBytes,
  formatMetricDisplay,
  operationalTimestamp,
  setOperationalTimezoneMode,
  axisTimestamp,
  isoToUtcDateTimeLocal,
  utcDateTimeLocalToIso,
  deriveCounterRate,
  computeSeriesStats,
  LogQueryBar,
  SentinelFleet,
  AccountMenu,
  LoginScreen,
  Icon,
  renderToStaticMarkup,
  createElement,
} = await loadUI(`
  export { APIError, parseAPIResponse, onUnauthorized, generateId } from './src/api';
  export {
    formatBytes,
    formatMetricDisplay,
    operationalTimestamp,
    setOperationalTimezoneMode,
    axisTimestamp,
    isoToUtcDateTimeLocal,
    utcDateTimeLocalToIso,
  } from './src/operationalFormatting';
  export { deriveCounterRate, computeSeriesStats } from './src/MetricExplorer';
  export { LogQueryBar } from './src/LogQueryBar';
  export { SentinelFleet } from './src/SentinelFleet';
  export { AccountMenu } from './src/ConsoleDialogs';
  export { LoginScreen } from './src/LoginScreen';
  export { Icon } from './src/icons';
`);

test("parseAPIResponse handles 204, HTML gateway errors, non-JSON 200 and session expiry safely", async () => {
  const empty = await parseAPIResponse(new Response(null, { status: 204 }), "/api/v1/workspaces/w/action");
  assert.equal(empty, undefined);

  await assert.rejects(
    () => parseAPIResponse(new Response("<html><body>502 Bad Gateway</body></html>", { status: 502 }), "/api/v1/x"),
    (err) => err instanceof APIError && err.status === 502 && /502/.test(err.message),
  );

  await assert.rejects(
    () => parseAPIResponse(new Response("<!doctype html><title>Portal</title>", { status: 200 }), "/api/v1/x"),
    (err) => err instanceof APIError && err.status === 200 && /non-JSON/i.test(err.message),
  );

  await assert.rejects(
    () =>
      parseAPIResponse(
        new Response(JSON.stringify({ message: "Independent approval required." }), { status: 403 }),
        "/api/v1/x",
      ),
    (err) => err instanceof APIError && err.status === 403 && err.message === "Independent approval required.",
  );

  let expiredCalls = 0;
  const off = onUnauthorized(() => {
    expiredCalls += 1;
  });
  try {
    await assert.rejects(() => parseAPIResponse(new Response("", { status: 401 }), "/api/v1/me"));
    assert.equal(expiredCalls, 0);
    await assert.rejects(() => parseAPIResponse(new Response("", { status: 401 }), "/api/v1/workspaces/w/snapshot"));
    assert.equal(expiredCalls, 1);
  } finally {
    off();
  }
});

test("generateId returns RFC 4122 v4 UUIDs with and without crypto.randomUUID", () => {
  const uuidV4 = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
  assert.match(generateId(), uuidV4);

  const original = globalThis.crypto.randomUUID;
  Object.defineProperty(globalThis.crypto, "randomUUID", { value: undefined, configurable: true });
  try {
    const a = generateId();
    const b = generateId();
    assert.match(a, uuidV4);
    assert.match(b, uuidV4);
    assert.notEqual(a, b);
  } finally {
    Object.defineProperty(globalThis.crypto, "randomUUID", { value: original, configurable: true });
  }
});

test("formatBytes, formatMetricDisplay and UTC/axis timestamp helpers scale accurately without losing precision", () => {
  assert.equal(formatBytes(0), "0 B");
  assert.equal(formatBytes(512), "512 B");
  assert.equal(formatBytes(1024), "1.00 KiB");
  assert.equal(formatBytes(1536 * 1024), "1.50 MiB");
  assert.equal(formatBytes(2.5 * 1024 ** 3), "2.50 GiB");
  assert.equal(formatBytes(1024 ** 4), "1.00 TiB");
  assert.equal(formatBytes(Number.NaN), "Unrepresentable");
  assert.equal(formatMetricDisplay(2048, "bytes_per_second"), "2.00 KiB/s");
  assert.equal(formatMetricDisplay(84.26, "percent"), "84.3%");
  assert.equal(formatMetricDisplay(12.4, "ms"), "12.4 ms");

  setOperationalTimezoneMode("utc");
  assert.equal(operationalTimestamp("2026-11-17T08:30:45Z", true), "2026-11-17 08:30:45 UTC");
  assert.equal(
    axisTimestamp("2026-11-17T08:30:00Z", "2026-11-16T08:30:00Z", "2026-11-17T08:30:00Z"),
    "11-17 08:30 UTC",
  );
  assert.equal(
    axisTimestamp("2026-11-17T08:30:00Z", "2026-11-17T08:00:00Z", "2026-11-17T09:00:00Z"),
    "08:30 UTC",
  );
  assert.equal(isoToUtcDateTimeLocal("2026-11-17T14:25:00Z"), "2026-11-17T14:25");
  assert.equal(utcDateTimeLocalToIso("2026-11-17T14:25"), "2026-11-17T14:25:00.000Z");
  assert.equal(utcDateTimeLocalToIso("2026-11-17T14:25:30Z"), "2026-11-17T14:25:30.000Z");
  assert.equal(utcDateTimeLocalToIso("not-a-date"), "");
});

test("deriveCounterRate skips negative counter resets and wide gaps; computeSeriesStats handles extreme numbers", () => {
  const { points, resets } = deriveCounterRate(
    [
      [100, "1000"],
      [110, "2024"],
      [120, "500"], // counter reset
      [130, "1500"],
      [300, "9500"], // exceeds maxGapSeconds
    ],
    30,
  );
  assert.equal(resets, 1);
  assert.equal(points.length, 2);
  assert.equal(points[0].value, 102.4);
  assert.equal(points[1].value, 100);

  const extreme = computeSeriesStats([
    { at: 1, value: -Number.MAX_VALUE / 2, text: "lo" },
    { at: 2, value: Number.MAX_VALUE / 2, text: "hi" },
  ]);
  assert.ok(extreme && Number.isFinite(extreme.mean));
  assert.equal(extreme.mean, 0);
});

test("UI components expose a labeled multiline query with suggestions, sort buttons, OIDC/dev auth labels and RTL icon mirroring", () => {
  const queryBar = renderToStaticMarkup(
    createElement(LogQueryBar, { query: "severity:error", onQuery() {}, events: [], filters: {}, onRemove() {} }),
  );
  assert.match(queryBar, /<textarea[^>]*aria-label="AETHER query"/);
  assert.match(queryBar, /aria-autocomplete="list"/);
  assert.doesNotMatch(queryBar, /role="combobox"|aria-expanded/);
  assert.match(queryBar, /dir="ltr"/);

  const fleet = renderToStaticMarkup(
    createElement(SentinelFleet, {
      agents: [
        {
          id: "a-1",
          workspace_id: "w-1",
          site: "Tripoli",
          asset_id: "as-1",
          source_id: "s-1",
          hostname: "edge-01.tripoli",
          state: "active",
          certificate_sha256: "a".repeat(64),
          certificate_expires_at: "2027-01-01T00:00:00Z",
          desired_config_revision: "2",
          desired_config_sha256: "b".repeat(64),
          applied_config_revision: "2",
          applied_config_sha256: "b".repeat(64),
          created_at: "2026-11-17T00:00:00Z",
          last_contact_at: new Date().toISOString(),
        },
      ],
      selected: "",
      busy: false,
      onSelect() {},
    }),
  );
  assert.match(fleet, /Host <span aria-hidden="true">↑<\/span>/);
  assert.match(fleet, /Last contact <span aria-hidden="true">↕<\/span>/);
  assert.doesNotMatch(fleet, /<th[^>]*>Agent CPU<\/th>/);

  const account = renderToStaticMarkup(
    createElement(AccountMenu, {
      user: { id: "u-1", username: "sami@noc", name: "Sami Haddad", csrf_token: "t", workspaces: [] },
      active: { id: "w-1", name: "Core NOC", role: "lead", sites: ["Tripoli"], state: "active" },
      authMode: "oidc",
      onSignOut() {},
      onOpenShortcuts() {},
    }),
  );
  assert.match(account, /lead · OIDC identity/);
  assert.match(account, /aria-expanded="false"/);

  const prodLogin = renderToStaticMarkup(
    createElement(LoginScreen, {
      config: { mode: "local", development: false, training_data: false, version: "1.0.0", login_url: "" },
      onLogin() {},
      theme: "light",
      onToggleTheme() {},
    }),
  );
  assert.doesNotMatch(prodLogin, /Development credentials/);
  assert.match(prodLogin, /class="login-page theme-light" dir="ltr"/);

  const oidcLogin = renderToStaticMarkup(
    createElement(LoginScreen, {
      config: { mode: "oidc", development: false, training_data: false, version: "1.0.0", login_url: "/auth/oidc" },
      onLogin() {},
      theme: "dark",
      onToggleTheme() {},
    }),
  );
  assert.match(oidcLogin, /Sign in with identity provider \(OIDC\)/);

  assert.match(renderToStaticMarkup(createElement(Icon, { name: "chevron" })), /data-rtl-mirror="true"/);
  assert.match(renderToStaticMarkup(createElement(Icon, { name: "arrow" })), /data-rtl-mirror="true"/);
  assert.doesNotMatch(renderToStaticMarkup(createElement(Icon, { name: "shield" })), /data-rtl-mirror/);
});

test("all stylesheets keep color hex literals inside tokens.css and meet WCAG 2.2 AA / 1.4.11 contrast", () => {
  for (const entry of fs.readdirSync(srcDir)) {
    if (!entry.endsWith(".css") || entry === "tokens.css") continue;
    const content = fs.readFileSync(path.join(srcDir, entry), "utf8");
    const hexes = content.match(/#[0-9a-fA-F]{3,8}\b/g) || [];
    assert.deepEqual(hexes, [], `${entry} must use semantic color tokens instead of raw hex literals`);
  }

  const tokens = fs.readFileSync(path.join(srcDir, "tokens.css"), "utf8");
  const parseBlock = (section) =>
    Object.fromEntries([...section.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]));
  const [darkSection, lightSection] = tokens.split(".theme-light {");
  const dark = parseBlock(darkSection);
  const light = { ...dark, ...parseBlock(lightSection) };

  const lum = (hex) => {
    const channels = [1, 3, 5].map((i) => {
      const c = parseInt(hex.slice(i, i + 2), 16) / 255;
      return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * channels[0] + 0.7152 * channels[1] + 0.0722 * channels[2];
  };
  const resolveColor = (palette, value) => value.startsWith("var(") ? resolveColor(palette, palette[value.slice(4, -1)]) : value;
  let activePalette;
  const ratio = (a, b) => {
    const [hi, lo] = [lum(resolveColor(activePalette, a)), lum(resolveColor(activePalette, b))].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };

  for (const [mode, palette] of [
    ["dark", dark],
    ["light", light],
  ]) {
    activePalette = palette;
    for (const fg of ["--text", "--subtle", "--text-secondary", "--dim", "--accent", "--critical-fg", "--warning-fg", "--status-ok-fg", "--info-fg"]) {
      for (const bg of ["--bg", "--shell-bg", "--surface-deep", "--surface", "--surface-raised", "--hover"]) {
        assert.ok(
          ratio(palette[fg], palette[bg]) >= 4.5,
          `${mode} ${fg} (${palette[fg]}) on ${bg} (${palette[bg]}) must be >= 4.5:1`,
        );
      }
    }
    const accentFill = palette["--accent-fill"] || palette["--accent"];
    assert.ok(ratio(palette["--on-accent"], accentFill) >= 4.5, `${mode} --on-accent on --accent-fill >= 4.5:1`);
    assert.ok(ratio(palette["--border-strong"], palette["--surface-raised"]) >= 3.0, `${mode} --border-strong >= 3:1`);
    assert.notEqual(palette["--bg"], palette["--surface-deep"], `${mode} separates canvas from recessed wells`);
    assert.notEqual(palette["--surface"], palette["--surface-raised"], `${mode} separates cards from elevated surfaces`);
  }
});

test("unified design system keeps semantic indicators visible and preserves query editor transparency", () => {
  const styles = fs.readFileSync(path.join(srcDir, "styles.css"), "utf8");
  const exploration = fs.readFileSync(path.join(srcDir, "operator-exploration.css"), "utf8");
  const designSystem = fs.readFileSync(path.join(srcDir, "design-system.css"), "utf8");

  assert.match(styles, /\.signal-indicator\.critical\s*\{[^}]*background:\s*var\(--critical\)/);
  assert.match(styles, /\.signal-indicator\.warning\s*\{[^}]*background:\s*var\(--warning\)/);
  assert.match(styles, /\.stat-rail i\.lit\s*\{[^}]*background:\s*var\(--accent-fill\)/);
  assert.match(styles, /\.table-footer \.status-dot\s*\{[^}]*background:\s*var\(--status-ok\)/);
  assert.match(styles, /\.evidence-block,\s*\.runbook-content\s*\{[^}]*color:\s*var\(--text\)/);
  assert.match(styles, /\.nav-item\s*\{[^}]*position:\s*relative/);
  assert.doesNotMatch(styles, /\.evidence-form textarea\s*\{[^}]*color-scheme:\s*dark/);
  assert.match(exploration, /\.metric-tile meter::-webkit-meter-optimum-value\{background:var\(--accent-fill\)/);

  for (const selector of [
    ".topbar",
    ".sidebar-brand-row",
    ".nav-group-label",
    ".mode-tab-strip",
    ".command-counters",
    ".command-counter-icon",
    ".command-posture",
    ".command-priority",
    ".command-focus",
    ".command-response-board",
    ".command-bottom-grid",
    ".queue-kpi-strip",
    ".table-controls-end",
    ".active-filter-bar",
    ".filter-tabs button.selected",
    ".detail-copy-id",
    ".detail-fact-warning",
    ".empty-icon-ring",
    ".fleet-tabs",
    ".fleet-table-scroll",
    ".log-query-workbench",
    ".log-query-editor textarea",
    ".topology-canvas",
    ".flow-rail",
    ".network-investigation",
    ".platform-workspace",
    ".palette-entry-icon",
    ".wallboard-panel",
    ".shortcuts-grid",
    ".account-panel",
    ".custom-dashboard-history",
    ".metric-tile.is-critical",
    ".response-page-top",
    ".topology-history-change",
    ".retention-tabs",
    ".hist-sev-critical",
  ]) {
    assert.ok(designSystem.includes(selector), `design-system.css defines ${selector}`);
  }
  assert.match(designSystem, /\.log-query-editor textarea[^{]*\{[^}]*color:\s*transparent/);
  assert.match(designSystem, /\.app-shell \.log-table-scroll:focus-visible\s*\{[^}]*outline-offset:\s*-3px/);
  assert.match(designSystem, /background-color:\s*var\(--surface\);\s*background-image:\s*none/);
  assert.match(designSystem, /\.detail-facts > div:has\(\.technical-address\)\s*\{\s*grid-column:\s*1\s*\/\s*-1/);
  assert.match(designSystem, /\.histogram-legend > span > i\s*\{[^}]*background-color:\s*var\(--hist-sev/);

  const usability = fs.readFileSync(path.join(srcDir, "console-usability.css"), "utf8");
  assert.match(usability, /\.app-shell\s*\{\s*--target-size:\s*36px;\s*--control-height:\s*36px;/);
  assert.match(usability, /@media\s*\(max-width:\s*960px\),\s*\(pointer:\s*coarse\)/);
});

test("modular shell decomposition, metric-explorer stylesheet extraction, and duplicate-free design-system rules", async () => {
  const postcss = (await import("../node_modules/postcss/lib/postcss.mjs")).default;
  const appSource = fs.readFileSync(path.join(srcDir, "App.tsx"), "utf8");
  const consoleCss = fs.readFileSync(path.join(srcDir, "console.css"), "utf8");
  const metricExplorerCss = fs.readFileSync(path.join(srcDir, "metric-explorer.css"), "utf8");
  const designSystem = fs.readFileSync(path.join(srcDir, "design-system.css"), "utf8");

  assert.ok(
    appSource.split("\n").length <= 1900,
    `App.tsx should remain decomposed below 1,900 lines (found ${appSource.split("\n").length})`,
  );
  assert.ok(fs.existsSync(path.join(srcDir, "ResourceTable.tsx")), "ResourceTable.tsx module exists");
  assert.ok(fs.existsSync(path.join(srcDir, "InvestigationDetail.tsx")), "InvestigationDetail.tsx module exists");
  assert.match(appSource, /export\s*\{\s*Empty,\s*QueueDeadline,\s*ResourceTable\s*\}/);

  assert.match(consoleCss, /@import url\("\.\/metric-explorer\.css"\)\s*layer\(components\);/);
  for (const selector of [
    ".metrics-page",
    ".metric-explorer",
    ".metric-chart",
    ".metric-overlay.series-0",
    ".metric-zoom-controls",
  ]) {
    assert.ok(metricExplorerCss.includes(selector), `metric-explorer.css defines ${selector}`);
  }

  for (const selector of [
    ".priority-matrix",
    ".service-dimensions",
    ".coverage-total",
    ".coverage-history-entry",
    ".inventory-batch",
    ".inventory-batch-picker",
    ".shared-view-history",
    ".runbook-content",
  ]) {
    assert.ok(designSystem.includes(selector), `design-system.css defines ${selector}`);
  }

  const root = postcss.parse(designSystem);
  const counts = new Map();
  for (const node of root.nodes) {
    if (node.type !== "rule") continue;
    const selector = node.selector.replace(/\s+/g, " ").trim();
    counts.set(selector, (counts.get(selector) || 0) + 1);
  }
  const duplicates = [...counts.entries()].filter(([, count]) => count > 1);
  assert.deepEqual(duplicates, [], "design-system.css must have zero duplicate top-level selectors");
});


