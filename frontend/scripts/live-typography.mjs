// Read-only operator review. Run from the repository root against an existing
// console. No API fixtures, bootstrap, collector startup or operational writes.
import { readFile, mkdir, writeFile, stat } from 'node:fs/promises';
import { resolve } from 'node:path';
import { createHash } from 'node:crypto';
import { transform } from 'esbuild';
import { chromium, expect } from '@playwright/test';
import AxeBuilder from '@axe-core/playwright';

const origin = new URL(process.env.NOC_UI_BASE_URL || 'http://127.0.0.1:9258').origin;
const local = ['127.0.0.1', 'localhost'].includes(new URL(origin).hostname);
const session = process.env.NOC_TYPE_SESSION_FILE;
const metricWindow = process.env.NOC_TYPE_METRIC_WINDOW || '1h';
if (!['15m', '1h', '6h', '24h'].includes(metricWindow)) throw Error('Choose an existing supported metric window: 15m, 1h, 6h or 24h.');
const certificatePin = process.env.NOC_TYPE_CERTIFICATE_SPKI;
if (certificatePin && !/^[A-Za-z0-9+/]{43}=$/.test(certificatePin)) throw Error('Supply one SHA-256 certificate SPKI pin for the owned HTTPS lab.');
if (!local && !session) throw Error('A non-local console requires an existing NOC_TYPE_SESSION_FILE; no remote sign-in is automated.');
const artifactDir = resolve(process.env.NOC_TYPE_LIVE_ARTIFACTS || `artifacts/typography-live-${new Date().toISOString().replace(/[:.]/g, '-')}`);
// Exclusive evidence directory prevents accidental replacement of an earlier run.
await mkdir(artifactDir, { mode: 0o700 });
await mkdir(resolve(artifactDir, 'screens'), { mode: 0o700 });
const report = {
  at: new Date().toISOString(), origin, status: 'NOT_RUN', profile: 'existing console; authenticated HTTP reads, no fixtures',
  workspaces: [], observations: [], focus: [], accessibility: [], errors: [], apiFailures: [], blockedRequests: [], limitations: [],
  expectedAuthenticationReads: [], startup: [], captures: [], metricWindow,
};
const savedSources = JSON.parse(await readFile(process.env.NOC_TYPE_SOURCE_MANIFEST || 'artifacts/typography-20261116/source-final.json', 'utf8'));
report.inputs = savedSources.files;
async function sourceDrift() {
  const changed = [];
  for (const entry of savedSources.files) {
    const hash = createHash('sha256').update(await readFile(entry.file)).digest('hex');
    if (hash !== entry.sha256) changed.push(entry.file);
  }
  return changed;
}
report.sourceDriftAtStart = await sourceDrift();
const source = await readFile('frontend/src/navigation.ts', 'utf8');
const compiled = await transform(source, { loader: 'ts', format: 'esm' });
const { navigation } = await import(`data:text/javascript;base64,${Buffer.from(compiled.code).toString('base64')}`);
let browser;
try {
  const configResponse = await fetch(`${origin}/api/v1/auth/config`, { signal: AbortSignal.timeout(5000) });
  if (!configResponse.ok) throw Error(`Authentication configuration HTTP ${configResponse.status}`);
  report.auth = await configResponse.json();
  if (report.auth.training_data !== false) throw Error('This review requires an explicitly non-training installation.');
  if (!session && report.auth.mode !== 'local') throw Error('Provide an existing session for this authentication mode.');
  browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || '/usr/bin/google-chrome', ...(certificatePin ? { args: [`--ignore-certificate-errors-spki-list=${certificatePin}`] } : {}) });
  report.browser = browser.version();
  const context = await browser.newContext({ viewport: { width: 1366, height: 768 }, serviceWorkers: 'block', ...(session ? { storageState: session } : {}) });
  // Apply the guard to every page/request, including redirects. Never log query
  // parameters, request bodies, cookies, CSRF tokens or response telemetry.
  let loginAllowed = !session;
  await context.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url()), method = request.method();
    const login = loginAllowed && url.origin === origin && url.pathname === '/auth/login' && method === 'POST';
    const allowed = url.origin === origin && (['GET', 'HEAD'].includes(method) || login)
      && !/\/(original|export|download)(\/|$)/.test(url.pathname);
    if (login) loginAllowed = false;
    if (!allowed) {
      report.blockedRequests.push({ method, path: url.pathname });
      return route.abort('blockedbyclient');
    }
    return route.continue();
  });
  await context.addInitScript(() => {
    window.typographyCLS = 0;
    window.typographyShifts = [];
    new PerformanceObserver(list => list.getEntries().forEach(entry => {
      if (!entry.hadRecentInput) {
        window.typographyCLS += entry.value;
        window.typographyShifts.push({ at: entry.startTime, value: entry.value, sources: entry.sources.map(source => ({ tag: source.node?.tagName, class: source.node?.getAttribute?.('class'), previous: source.previousRect, current: source.currentRect })) });
      }
    })).observe({ type: 'layout-shift', buffered: true });
  });
  const page = await context.newPage();
  let authenticated = false;
  page.on('pageerror', error => report.errors.push({ view: new URL(page.url()).searchParams.get('view'), message: error.message }));
  page.on('console', message => { if (message.type() === 'error' && (authenticated || !/status of 401/.test(message.text()))) report.errors.push({ view: new URL(page.url()).searchParams.get('view'), console: message.text() }); });
  page.on('response', response => {
    const url = new URL(response.url());
    if (!authenticated && url.pathname === '/api/v1/me' && response.status() === 401) {
      report.expectedAuthenticationReads.push({ path: url.pathname, status: response.status() }); return;
    }
    if (!response.ok() && (url.pathname.startsWith('/api/') || url.pathname.includes('/fonts/')))
      report.apiFailures.push({ path: url.pathname, status: response.status() });
  });
  await page.goto(origin);
  if (!session) {
    const credentialFile = resolve(process.env.NOC_TYPE_CREDENTIAL_FILE || '.local/dev-credentials.json');
    if ((await stat(credentialFile)).mode & 0o077) throw Error('Local credential file must be private (0600).');
    const credentials = JSON.parse(await readFile(credentialFile, 'utf8'));
    await page.getByLabel('Local account').fill(credentials.username);
    await page.getByLabel('Password', { exact: true }).fill(credentials.password);
    await page.getByLabel('Password', { exact: true }).press('Enter');
  }
  await expect(page.locator('h1')).toContainText('Command center', { timeout: 30000 });
  authenticated = true;
  async function capture(name, logTable = false) {
    const dimensions = await page.evaluate(() => ({ width: innerWidth, height: document.documentElement.scrollHeight }));
    // Long actual log pages must not create unbounded compositor/raster buffers.
    // Keep all returned rows in the DOM and report the real document dimensions;
    // capture viewport and table endpoints when a full-page raster is too large.
    const fullPage = dimensions.height <= 8000 && dimensions.width * dimensions.height <= 16_000_000;
    await page.screenshot({ path: resolve(artifactDir, 'screens', `${name}.png`), fullPage, animations: 'disabled' });
    report.captures.push({ name, ...dimensions, mode: fullPage ? 'full-page' : 'viewport' });
    if (logTable && !fullPage) {
      const table = page.locator('.log-table-scroll').first();
      for (const [endpoint, row] of [['start', table.locator('tbody tr').first()], ['end', table.locator('tbody tr').last()]]) {
        await row.evaluate(node => node.scrollIntoView({ block: 'start', inline: 'nearest' }));
        await page.screenshot({ path: resolve(artifactDir, 'screens', `${name}-table-${endpoint}.png`), animations: 'disabled' });
        report.captures.push({ name: `${name}-table-${endpoint}`, ...dimensions, mode: 'viewport-table-endpoint' });
      }
      await page.evaluate(() => scrollTo(0, 0));
    }
  }
  async function read(path) {
    return page.evaluate(async path => {
      const response = await fetch(path);
      if (!response.ok) throw Error(`Read HTTP ${response.status}`);
      return response.json();
    }, path);
  }
  const me = await read('/api/v1/me');
  for (const ws of me.workspaces.filter(ws => ws.state === 'active')) {
    const snapshot = await read(`/api/v1/workspaces/${ws.id}/snapshot`);
    if (snapshot.training_data !== false) throw Error('Workspace snapshot contains training data.');
    report.workspaces.push({ id: ws.id, role: ws.role, sites: ws.sites, counts: snapshot.counts });
  }
  const ws = report.workspaces.find(ws => ws.id === process.env.NOC_TYPE_WORKSPACE)
    || [...report.workspaces].sort((a, b) => (b.counts.assets + b.counts.alerts + b.counts.connectors) - (a.counts.assets + a.counts.alerts + a.counts.connectors))[0];
  if (!ws) throw Error('No active authorized workspace.');
  report.workspace = ws.id;
  const base = `/api/v1/workspaces/${ws.id}`;
  const snapshot = await read(`${base}/snapshot`);
  const routes = navigation.filter(d => d.id !== 'retention' || (['admin', 'auditor'].includes(ws.role) && !ws.sites?.length));
  const screens = new Set(['overview', 'alerts', 'assets', 'infrastructure', 'metrics', 'logs']);
  const pendingEvidence = [];
  if (!ws.counts.alerts) pendingEvidence.push('Busy alert queue: no alerts in the authorized workspace.');
  if (!ws.counts.assets) pendingEvidence.push('Device details/populated inventory: no assets in the authorized workspace.');
  if (!ws.counts.connectors) pendingEvidence.push('Measured metrics: no collectors in the authorized workspace.');
  for (const destination of routes) {
    await page.goto(`${origin}/?${new URLSearchParams({ workspace: ws.id, view: destination.id })}`);
    await expect(page.locator('h1')).toContainText(destination.label, { timeout: 30000 });
    await expect(page.getByLabel('Loading operational state')).toHaveCount(0, { timeout: 30000 });
    if (destination.id === 'logs') {
      await page.getByRole('button', { name: 'Log explorer', exact: true }).click();
      await expect(page.getByRole('button', { name: 'Search stored logs' })).toBeVisible();
      const autoRefresh = page.getByLabel('Auto refresh · 10 seconds');
      if (await autoRefresh.isChecked()) await autoRefresh.uncheck();
    }
    if (destination.id === 'metrics' && ws.counts.connectors) {
      const collector = page.locator('.collector-quick-pivots button').first();
      if (await collector.isVisible().catch(() => false) || await collector.waitFor({ state: 'visible', timeout: 10000 }).then(() => true, () => false)) {
        await collector.click();
        const query = page.getByRole('button', { name: 'Run query', exact: true });
        await expect(query).toBeVisible();
        await page.locator('.metric-query select').first().selectOption(metricWindow);
        await query.click();
        await expect(query).toBeEnabled({ timeout: 30000 });
        const readings = page.locator('.metric-readings');
        if (await readings.waitFor({ state: 'visible', timeout: 30000 }).then(() => true, () => false)) {
          if (!(await readings.evaluate(node => node.open))) await readings.locator('summary').click();
          await expect(readings.locator('tbody tr').first()).toBeVisible();
        }
      }
    }
    // Give asynchronous metric/log readers time to resolve without requiring
    // populated data or hiding honest unavailable states.
    await page.waitForTimeout(800);
    report.startup.push({ view: destination.id, ...await page.evaluate(() => ({ cumulativeDisplacement: window.typographyCLS, shifts: window.typographyShifts, fontTiming: performance.getEntriesByType('resource').filter(r => r.name.includes('/fonts/')).map(r => ({ asset: r.name.split('/').at(-1), end: r.responseEnd, transferSize: r.transferSize })) })) });
    for (const theme of ['dark', 'light']) {
      if (!(await page.locator('.app-shell').getAttribute('class')).includes(`theme-${theme}`))
        await page.getByRole('button', { name: /Switch theme/ }).click();
      for (const scale of [1, 2]) {
        await page.evaluate(scale => document.documentElement.style.fontSize = `${16 * scale}px`, scale);
        for (const [width, height] of [[1366, 768], [1920, 1080], [2560, 1440]]) {
          await page.setViewportSize({ width, height });
          await page.evaluate(() => document.fonts.ready);
          // Screenshots fast-forward CSS animations, then restore them. Allow
          // the 140ms color transitions to settle before the next observation.
          await page.waitForTimeout(200);
          const observed = await page.evaluate(() => {
            const visible = node => node.getBoundingClientRect().width && node.getBoundingClientRect().height;
            const style = node => { const s = getComputedStyle(node); return { size: s.fontSize, weight: s.fontWeight, family: s.fontFamily, align: s.textAlign, numeric: s.fontVariantNumeric }; };
            const sidebar = document.querySelector('.sidebar'), bounds = sidebar.getBoundingClientRect();
            const brand = document.createRange(); brand.selectNodeContents(sidebar.querySelector('.brand-copy strong'));
            const text = brand.getBoundingClientRect();
            return {
              width: innerWidth, contentWidth: document.documentElement.scrollWidth, scale: parseFloat(getComputedStyle(document.documentElement).fontSize) / 16,
              sidebar: { brandContained: text.left >= bounds.left && text.right <= bounds.right, width: bounds.width, navigationHeight: sidebar.querySelector('nav').getBoundingClientRect().height, controlHeight: sidebar.querySelector('.nav-item').getBoundingClientRect().height },
              title: style(document.querySelector('h1')), cls: window.typographyCLS,
              tiny: [...document.querySelectorAll('main *')].filter(n => visible(n) && [...n.childNodes].some(c => c.nodeType === Node.TEXT_NODE && c.textContent.trim()) && parseFloat(getComputedStyle(n).fontSize) < 11 * parseFloat(getComputedStyle(document.documentElement).fontSize) / 16).map(n => ({ tag: n.tagName, class: n.className })),
              numericCells: [...document.querySelectorAll('td.numeric-value')].filter(visible).map(style),
              technicalValues: [...document.querySelectorAll('main .technical-value, main .log-message-button')].filter(visible).slice(0, 100).map(node => ({ ...style(node), nowrap: getComputedStyle(node).whiteSpace, rect: { width: node.getBoundingClientRect().width, height: node.getBoundingClientRect().height } })),
              logRows: document.querySelectorAll('.log-table-container tbody tr').length,
              resourceRows: document.querySelectorAll('.table-scroll tbody tr').length,
              metricSamples: document.querySelectorAll('.metric-readings tbody tr').length,
              fontFaces: [...document.fonts].filter(face => face.status === 'loaded').map(face => ({ family: face.family, status: face.status })),
              fontRequests: performance.getEntriesByType('resource').filter(r => r.name.includes('/fonts/')).map(r => ({ asset: r.name.split('/').at(-1), transferSize: r.transferSize })),
              disclosedErrors: [...document.querySelectorAll('main [role="alert"]')].map(n => n.textContent),
            };
          });
          report.observations.push({ view: destination.id, theme, ...observed });
          if (screens.has(destination.id) && (scale === 1 || width === 1366))
            await capture(`${destination.id}-${theme}-${width}-${scale * 100}`, destination.id === 'logs');
        }
      }
      await page.evaluate(() => document.documentElement.style.fontSize = '16px');
      await page.setViewportSize({ width: 1366, height: 768 });
      await page.waitForTimeout(250);
      const a11y = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze();
      report.accessibility.push({ view: destination.id, theme, violations: a11y.violations.map(v => ({ id: v.id, impact: v.impact, nodes: v.nodes.map(n => ({ target: n.target, summary: n.failureSummary })) })) });
    }
    if (screens.has(destination.id)) {
      await page.locator('#workspace-content').focus();
      for (let i = 0; i < 8; i++) {
        await page.keyboard.press('Tab');
        await page.waitForTimeout(180);
        report.focus.push({ view: destination.id, ...await page.evaluate(() => {
          const node = document.activeElement, s = getComputedStyle(node), r = node.getBoundingClientRect();
          return { tag: node.tagName, label: node.getAttribute('aria-label') || node.textContent?.slice(0, 100), outline: s.outline, shadow: s.boxShadow, visible: r.width > 0 && r.height > 0, inViewport: r.left >= 0 && r.right <= innerWidth && r.top >= 0 && r.bottom <= innerHeight };
        }) });
      }
    }
    await writeFile(resolve(artifactDir, 'result.json'), JSON.stringify(report, null, 2) + '\n', { mode: 0o600 });
    console.log(`Reviewed ${destination.id}: ${report.observations.length} size/theme/scale observations`);
  }
  async function reviewSupplement(view) {
    for (const theme of ['dark', 'light']) {
      if (!(await page.locator('.app-shell').getAttribute('class')).includes(`theme-${theme}`)) await page.getByRole('button', { name: /Switch theme/ }).click();
      for (const scale of [1, 2]) {
        await page.evaluate(scale => document.documentElement.style.fontSize = `${16 * scale}px`, scale);
        for (const [width, height] of [[1366, 768], [1920, 1080], [2560, 1440]]) {
          await page.setViewportSize({ width, height }); await page.evaluate(() => document.fonts.ready); await page.waitForTimeout(250);
          const observed = await page.evaluate(() => {
            const visible = node => node.getBoundingClientRect().width && node.getBoundingClientRect().height;
            const style = node => { const s = getComputedStyle(node); return { size: s.fontSize, weight: s.fontWeight, family: s.fontFamily, align: s.textAlign, numeric: s.fontVariantNumeric }; };
            const sidebar = document.querySelector('.sidebar'), bounds = sidebar.getBoundingClientRect();
            const brand = document.createRange(); brand.selectNodeContents(sidebar.querySelector('.brand-copy strong')); const text = brand.getBoundingClientRect();
            return {
              width: innerWidth, contentWidth: document.documentElement.scrollWidth, scale: parseFloat(getComputedStyle(document.documentElement).fontSize) / 16,
              sidebar: { brandContained: text.left >= bounds.left && text.right <= bounds.right, width: bounds.width, navigationHeight: sidebar.querySelector('nav').getBoundingClientRect().height, controlHeight: sidebar.querySelector('.nav-item').getBoundingClientRect().height },
              title: style(document.querySelector('h1')), cls: window.typographyCLS,
              tiny: [...document.querySelectorAll('main *')].filter(n => visible(n) && [...n.childNodes].some(c => c.nodeType === Node.TEXT_NODE && c.textContent.trim()) && parseFloat(getComputedStyle(n).fontSize) < 11 * parseFloat(getComputedStyle(document.documentElement).fontSize) / 16).map(n => ({ tag: n.tagName, class: n.className })),
              numericCells: [...document.querySelectorAll('td.numeric-value')].filter(visible).map(style),
              technicalValues: [...document.querySelectorAll('main .technical-value, main .log-message-button')].filter(visible).slice(0, 100).map(style),
              logRows: document.querySelectorAll('.log-table-container tbody tr').length,
              resourceRows: document.querySelectorAll('.table-scroll tbody tr').length,
              metricSamples: document.querySelectorAll('.metric-readings tbody tr').length,
              fontFaces: [...document.fonts].filter(face => face.status === 'loaded').map(face => ({ family: face.family, status: face.status })),
              disclosedErrors: [...document.querySelectorAll('main [role="alert"]')].map(n => n.textContent),
            };
          });
          report.observations.push({ view, theme, supplementary: true, ...observed });
          if (scale === 1 || width === 1366) await capture(`${view}-${theme}-${width}-${scale * 100}`);
        }
      }
      await page.evaluate(() => document.documentElement.style.fontSize = '16px'); await page.setViewportSize({ width: 1366, height: 768 }); await page.waitForTimeout(250);
      const a11y = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze();
      report.accessibility.push({ view, theme, violations: a11y.violations.map(v => ({ id: v.id, impact: v.impact, nodes: v.nodes.map(n => ({ target: n.target, summary: n.failureSummary })) })) });
    }
  }
  // Open actual permitted record controls without submitting any operations.
  if (snapshot.assets?.length) {
    await page.goto(`${origin}/?${new URLSearchParams({ workspace: ws.id, view: 'assets' })}`);
    const link = page.locator('.record-link').first();
    await expect(link).toBeVisible(); await link.focus(); await page.keyboard.press('Enter');
    await expect(page.locator('.detail-content')).toBeVisible();
    await reviewSupplement('device-detail');
    const close = page.getByRole('button', { name: 'Close investigation', exact: true });
    await close.focus(); await page.keyboard.press('Enter');
    await expect(page.locator('.detail-content')).toHaveCount(0);
    report.deviceDetail = { openedActualRecord: true, keyboardOpen: true };
  }
  if (ws.counts.connectors) {
    await page.goto(`${origin}/?${new URLSearchParams({ workspace: ws.id, view: 'infrastructure' })}`);
    const mode = page.getByLabel('Inventory view', { exact: true }); await expect(mode).toBeVisible();
    for (const [metric, presentation] of [['cpu', 'table'], ['memory', 'grid'], ['memory', 'table']]) {
      await page.getByLabel('Inventory metric', { exact: true }).selectOption(metric); await mode.selectOption(presentation);
      await expect(page.getByText('Reading scoped collectors and metric evidence…', { exact: true })).toHaveCount(0, { timeout: 30000 });
      await reviewSupplement(`infrastructure-${metric}-${presentation}`);
    }
  }
  if (report.observations.some(o => o.logRows > 0)) {
    await page.goto(`${origin}/?${new URLSearchParams({ workspace: ws.id, view: 'logs' })}`);
    await page.getByRole('button', { name: 'Log explorer', exact: true }).click();
    const event = page.locator('.log-message-button').first(); await expect(event).toBeVisible({ timeout: 30000 });
    await event.focus(); await page.keyboard.press('Enter');
    await expect(page.getByRole('complementary', { name: 'Log event details' })).toBeVisible();
    await reviewSupplement('log-event-detail');
    const close = page.getByRole('button', { name: 'Close event detail', exact: true }); await close.focus(); await page.keyboard.press('Enter');
    report.logDetail = { openedActualRecord: true, originalAccessAttempted: false, keyboardOpen: true };
  }
  if (!report.observations.some(o => o.view === 'alerts' && o.resourceRows >= 20)) pendingEvidence.push('Busy queue density: fewer than 20 actual permitted alerts; populated dense fixture verification retains separate scope.');
  if (!report.observations.some(o => o.logRows > 0)) pendingEvidence.push('Populated logs: no returned event rows in the live review.');
  if (!report.observations.some(o => o.metricSamples > 0)) pendingEvidence.push('Metric chart/exact readings: no measured samples in the live review.');
  report.limitations.push(...pendingEvidence, 'Development console is not production or independent human/operator qualification.', 'Automated axe/focus checks do not replace a manual screen-reader review.', 'Login/session audit and normal query/read bookkeeping may be recorded by the existing server.');
  report.sourceDriftAtEnd = await sourceDrift();
  report.typographyFindings = report.observations.filter(o => o.contentWidth > o.width + 1 || !o.sidebar.brandContained || o.sidebar.navigationHeight < o.sidebar.controlHeight + 24 || o.tiny.length || o.title.size !== `${24 * o.scale}px` || o.numericCells.some(c => !['end', 'right'].includes(c.align) || c.numeric !== 'tabular-nums')).map(o => ({ view: o.view, theme: o.theme, width: o.width, scale: o.scale, contentWidth: o.contentWidth, sidebar: o.sidebar, tiny: o.tiny, title: o.title, numericCells: o.numericCells }));
  report.focusFindings = report.focus.filter(f => ['BUTTON', 'A', 'INPUT', 'SELECT', 'TEXTAREA'].includes(f.tag) && (!f.visible || !f.inViewport || (f.outline.includes('none') && f.shadow === 'none')));
  report.status = report.typographyFindings.length || report.focusFindings.length || report.accessibility.some(a => a.violations.length) || report.blockedRequests.length ? 'FAILED' : pendingEvidence.length || report.apiFailures.length || report.errors.length || report.sourceDriftAtEnd.length ? 'PARTIAL' : 'PASSED';
  if (report.status === 'FAILED') process.exitCode = 1;
} catch (error) {
  report.status = 'FAILED'; report.failure = error.message;
  process.exitCode = 1;
} finally {
  report.sourceDriftAtEnd ||= await sourceDrift();
  await writeFile(resolve(artifactDir, 'result.json'), JSON.stringify(report, null, 2) + '\n', { mode: 0o600 });
  if (browser) await browser.close();
  console.log(JSON.stringify({ status: report.status, observations: report.observations.length, artifactDir, failure: report.failure }));
}
