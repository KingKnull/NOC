// Actual localhost integration: no API mocks. Adds one labeled dev marker.
import assert from 'node:assert/strict';
import { constants } from 'node:fs';
import { readFile, open, mkdir, writeFile } from 'node:fs/promises';
import { resolve } from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { chromium, expect } from '@playwright/test';

const root = resolve(import.meta.dirname, '../..');
const origin = process.env.NOC_HOST_LOG_BROWSER_ORIGIN || 'http://127.0.0.1:9258';
assert.ok(['http://127.0.0.1:9258', 'http://127.0.0.1:9260'].includes(origin));
const enrollment = JSON.parse(await readFile(resolve(root, '.local/sentinel-dev/enrollment.json'), 'utf8'));
const credentials = JSON.parse(await readFile(resolve(root, '.local/dev-credentials.json'), 'utf8'));
const browser = await chromium.launch({ executablePath: process.env.NOC_CHROME_BIN || '/usr/bin/google-chrome', headless: true });
try {
  const context = await browser.newContext();
  const login = await context.request.post('http://127.0.0.1:9258/auth/login', { headers: { Origin: 'http://127.0.0.1:9258' }, data: { username: credentials.username, password: credentials.password } });
  assert.equal(login.status(), 200);
  const page = await context.newPage();
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.goto(`${origin}/?workspace=${enrollment.workspace_id}&view=logs`);
  await page.getByRole('button', { name: 'Log explorer', exact: true }).click();
  const marker = `AETHER_HOST_HOT_LOG_${randomUUID()}`;
  await page.getByLabel('AETHER query', { exact: true }).fill(marker);
  await page.getByRole('button', { name: 'Search stored logs', exact: true }).click();
  await expect(page.getByText('No stored events match this query and interval.')).toBeVisible({ timeout: 20000 });
  let navigations = 0;
  page.on('framenavigated', frame => { if (frame === page.mainFrame()) navigations++; });
  const line = JSON.stringify({ timestamp: new Date().toISOString(), application: 'aether-atlas-api', severity: 'info', message: `Development verification only: ${marker}` }) + '\n';
  const file = await open(resolve(root, '.local/sentinel-dev/api.log'), constants.O_WRONLY | constants.O_APPEND | constants.O_NOFOLLOW);
  try { await file.write(line); await file.sync(); } finally { await file.close(); }
  const started = Date.now();
  await expect(page.getByRole('button', { name: `Development verification only: ${marker}`, exact: true })).toBeVisible({ timeout: 300000 });
  assert.equal(navigations, 0);
  assert.deepEqual(errors, []);
  const base = `${origin}/api/v1/workspaces/${enrollment.workspace_id}/logs`;
  const reply = await context.request.get(`${base}/search?q=${encodeURIComponent(marker)}`);
  assert.equal(reply.status(), 200);
  const result = await reply.json();
  assert.equal(result.count, 1);
  const event = result.events[0];
  const originalReply = await context.request.get(`${base}/events/${event.event_id}/original`);
  assert.equal(originalReply.status(), 200);
  const original = await originalReply.json();
  assert.equal(Buffer.from(original.raw_base64, 'base64').toString(), line);
  assert.equal(original.raw_sha256, createHash('sha256').update(line).digest('hex'));
  const evidence = { captured_at: new Date().toISOString(), api_mocks: false, marker, event_id: event.event_id,
    frontend_origin: origin, appeared_without_manual_refresh: true, page_navigations_after_append: navigations,
    original_exact: true, arrival_ms: Date.now() - started, production_qualified: false };
  const directory = resolve(root, 'artifacts/verification');
  await mkdir(directory, { recursive: true });
  await writeFile(resolve(directory, 'local-host-hot-logs.json'), JSON.stringify(evidence, null, 2) + '\n');
  console.log(JSON.stringify(evidence));
  await context.close();
} finally { await browser.close(); }
