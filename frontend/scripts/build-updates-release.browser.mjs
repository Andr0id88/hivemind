// Build first. Settings → Build & updates on a release install: no checkout
// detected and no source saved. Version and update controls show; the
// source and branch build tools, and any "no checkout" message, do not.
// Notifications that are on without notify-send say so on their card.
// Serves only this worktree's dist; all RPCs are fixtures.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = path.resolve(fileURLToPath(new URL('../dist/', import.meta.url)));
const output = process.env.BUILD_RELEASE_REVIEW_DIR || '/tmp/hivemind-build-release';
await fs.mkdir(output, { recursive: true });
const server = http.createServer(async (req, res) => {
  const file = path.resolve(dist, '.' + (req.url === '/' ? '/index.html' : req.url.split('?')[0]));
  if (!file.startsWith(dist + path.sep)) { res.writeHead(403).end(); return; }
  try { res.setHeader('Content-Type', file.endsWith('.js') ? 'text/javascript' : file.endsWith('.css') ? 'text/css' : file.endsWith('.png') ? 'image/png' : 'text/html'); res.end(await fs.readFile(file)); }
  catch { res.writeHead(404).end(); }
});
await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' });
page.setDefaultTimeout(10000);
const errors = [], calls = [];
page.on('pageerror', (e) => errors.push(e.message));
const now = new Date().toISOString();
const update = { version: 'v1.0.0', revision: 'abc1234', latest: 'v1.0.0', url: 'https://example.test/release', newer: false, dev: false, installed: '', pendingRestart: false, phase: 'idle', received: 0, total: 0, checkedAt: Date.now(), error: '', canRestart: true, canCancel: false, targets: ['hive', 'hivemind'], replaced: [] };
const values = { 'startup.view': 'settings', 'sidebar.mode': 'rail', 'ui.motion': 'reduce', 'notify.waiting': true };
const schema = [{ key: 'notify.waiting', group: 'Notifications', label: 'Agent waiting', kind: 'bool', default: true, toml: 'notify.waiting' }];
await page.route('**/wails/custom.js', (route) => route.fulfill({ status: 200, contentType: 'text/javascript', body: '' }));
await page.route('**/wails/runtime', async (route) => {
  const body = route.request().postDataJSON(); const method = (body.args?.methodName || '').replace('github.com/Andr0id88/hivemind/internal/services.', '');
  calls.push(method); let result = null;
  switch (method) {
    case 'SettingsService.All': result = { values: Object.fromEntries(Object.entries(values).map(([k, value]) => [k, { value, source: 'ui' }])), problems: [], path: '/fixture/config.toml' }; break;
    case 'SettingsService.Schema': result = schema; break;
    case 'DeveloperService.Source': result = { saved: '', detected: '', resolved: '', executable: '/fixture/.local/bin/hivemind', problem: 'No Hivemind source checkout was found. Choose a source folder in Development settings.' }; break;
    case 'DeveloperService.Status': result = { directory: '', executable: '/fixture/.local/bin/hivemind', sourceError: 'No Hivemind source checkout was found.', phase: '', log: '', error: '', canRestart: false }; break;
    case 'UpdateService.Status': result = update; break;
    case 'NotifyService.Problem': result = 'notifications are on, but notify-send is not installed'; break;
    case 'PromptService.List': result = { prompts: [], exists: true, dir: '/fixture/prompts' }; break;
    case 'UserConfigService.Get': result = { path: '/fixture/config.toml', keys: {} }; break;
    case 'OverviewService.Get': case 'OverviewService.GetProject': result = { generatedAt: now, agents: [], daily: [], recent: [], tapEnabled: false }; break;
    case 'BoardService.Get': result = { items: [], started: false, concurrency: 2 }; break;
    case 'InboxService.Get': case 'SessionsService.Directories': case 'SessionsService.ProjectFavourites': case 'TerminalService.List': case 'TaskService.List': case 'ConflictService.Find': case 'HiveService.List': result = []; break;
    case 'RecoveryService.State': result = { revision: 'fixture', saved: '', ui: { project: '', active: '', tabs: [] }, items: [], problem: '', decided: true, invalid: false }; break;
    case 'RecoveryService.Current': result = { tabs: [], ui: { project: '', active: '', tabs: [] } }; break;
  }
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(result) });
});
const base = `http://127.0.0.1:${server.address().port}/`;
const groupButton = (name) => page.getByRole('navigation', { name: 'Setting groups' }).getByRole('button', { name, exact: true });
try {
  await page.goto(base);
  await groupButton('Build & updates').click();
  await page.getByRole('region', { name: 'Application updates' }).waitFor();
  await page.getByRole('button', { name: 'Check for updates', exact: true }).waitFor();
  await page.waitForTimeout(300); // the source read has answered
  assert(calls.includes('DeveloperService.Source'), 'the source was read');
  for (const hidden of ['No checkout found', 'source checkout was found', 'Source-folder override', 'Where your changes are built', 'Rebuild & reload']) {
    assert.equal(await page.getByText(hidden, { exact: false }).count(), 0, `release install hides "${hidden}"`);
  }
  await page.screenshot({ path: `${output}/build-updates-release.png`, fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: `${output}/build-updates-release-narrow.png`, fullPage: true });
  assert(await page.evaluate(() => document.scrollingElement.scrollWidth <= innerWidth + 1), 'no horizontal scroll at phone width');
  await page.setViewportSize({ width: 1440, height: 1000 });
  // notify-send missing while a notification is on: the card says so.
  await groupButton('Notifications').click();
  await page.getByRole('status').filter({ hasText: 'notify-send is not installed' }).waitFor();
  await page.screenshot({ path: `${output}/notifications-missing-notify-send.png`, fullPage: true });
  assert.deepEqual(errors, []);
  console.log('Release-install Build & updates and notify-send browser checks passed');
} finally { await browser.close(); server.close(); }
