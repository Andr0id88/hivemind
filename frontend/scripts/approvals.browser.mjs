import {selectOption, selectValue} from './select-driver.mjs';
// Run against this worktree's Vite server. All RPCs use synthetic data; no agent
// configs, tmux sessions or user data are accessed. See docs/agent-development.md.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const output = process.env.APPROVALS_REVIEW_DIR || '/tmp/hivemind-62-review';
await fs.mkdir(output, { recursive: true });
const browser = await chromium.launch({
  ...(process.env.BROWSER_EXECUTABLE ? { executablePath: process.env.BROWSER_EXECUTABLE } : {}),
  headless: true, args: ['--no-sandbox'],
});
const page = await browser.newPage({ viewport: { width: 1440, height: 1100 }, reducedMotion: 'reduce' });
const errors = [], calls = [];
page.on('pageerror', e => errors.push(e.message));
page.on('console', msg => { if (msg.type() === 'error') console.error(msg.text()); });
page.on('requestfailed', req => { if (!req.url().endsWith('/wails/custom.js')) console.error(req.url(), req.failure()); });
const project = '/work/projects/a-project-with-a-long-name/checkout';
const source = '/home/example/.codex/rules/default.rules';
const revision = 'a'.repeat(64);
const rule = (pattern, decision, locator, extra = {}) => ({ pattern, decision, locator, nativeDecision: decision, explanation: 'Matches the leading command arguments. Additional arguments may follow. Managed policy still applies.', ...extra });
const entry = (path, agent, scope, rules, extra = {}) => ({ path, agent, scope, rules, context: [], revision, format: agent, status: 'readable', message: 'Configured rules only. The agent evaluates matches and policy.', reload: 'New session needed to load changes.', text: '# Exact source snapshot\nprefix_rule(pattern=["git", "status"], decision="allow")\n', ...extra });
let responseMode = 'normal', releaseSlow;
function inventory(scope) {
  const sources = [
    entry(source, 'codex', 'global', [rule('["git", "status"]', 'allow', 'line 2'), rule('["npm", "run", ["build", "check"]]', 'ask', 'line 3', { nativeDecision: 'prompt' })]),
    entry(project + '/.claude/settings.local.json', 'claude', 'project', [rule('Bash(git push *)', 'deny', 'permissions.deny[0]')], { reload: 'Permission edits normally reload; confirm with /permissions.' }),
    entry('/home/example/.copilot/permissions-config.json', 'copilot', 'project locations', [rule('go test:*', 'allow', 'locations["' + project + '"].tool_approvals[0].commandIdentifiers[0]', { project })]),
    entry('/home/example/.codex/rules/future.rules', 'codex', 'global', [], { status: 'unsupported', message: 'Unsupported or malformed syntax. No decisions were inferred.', text: 'future_policy(command="git status", mode="unknown")' }),
    entry(project + '/.codex/config.toml', 'codex', 'project', [], { status: 'empty', text: '', message: 'The file is empty; no rules were inferred.' }),
    entry(project + '/.claude/settings.json', 'claude', 'project', [], { status: 'unreadable', text: '', revision: '', message: 'Permission denied. No rules were inferred.' }),
    entry('/home/example/.copilot/settings.json', 'copilot', 'global', [], { status: 'missing', text: '', revision: '', message: 'No file exists at this path.' }),
    entry('/etc/claude-code/managed-settings.json', 'claude', 'managed', [rule('Bash(rm *)', 'deny', 'permissions.deny[0]')]),
    entry('/home/example/.config/opencode/opencode.json','opencode','global',[rule('edit','deny','agent.review.permission.edit')]),
    entry('/home/example/.gemini/antigravity-cli/settings.json', 'gemini', 'global', [rule('command(gh pr list)', 'allow', 'permissions.allow[0]')], { message: 'Only permissions.allow, permissions.ask and permissions.deny are interpreted. Hivemind does not edit them; change them in agy with /permissions.' }),
  ];
  return { scope, checked: '2026-11-02T12:00:00Z', sources, limitations: ['Read-only inspection. Ancestor/team layers, remote policy and session flags are not fully inspected.', 'Builds and tests execute repository code.'] };
}
await page.route('**/wails/custom.js', route => route.fulfill({ status: 200, contentType: 'text/javascript', body: '' }));
await page.route('**/wails/runtime', async route => {
  const body = route.request().postDataJSON();
  const method = (body.args?.methodName || '').replace('github.com/Andr0id88/hivemind/internal/services.', '');
  const args = body.args?.args || [];
  calls.push({ method, args });
  let result = null;
  switch (method) {
    case 'RecoveryService.State': result = { revision:'fixture', saved:'', ui:{project:'',active:'',tabs:[]}, items:[], problem:'', decided:true, invalid:false }; break;
    case 'RecoveryService.Current': result = { tabs:[], ui:{project:'',active:'',tabs:[]} }; break;
    case 'SettingsService.All': result = { values: {
      'startup.view': { value: 'config', source: 'ui' },
      'sidebar.hidden': { value: true, source: 'ui' },
      'ui.workspace_background': { value: 'none', source: 'ui' },
    }, problems: [], path: '/home/example/.config/hivemind/config.toml' }; break;
    case 'SettingsService.Schema': result = [
      { key: 'ui.scale', group: 'Appearance', label: 'UI scale', kind: 'float', default: 1 },
      { key: 'pair.opens', group: 'Agents', label: 'Partner opens', kind: 'enum', default: 'right', choices: [{ value: 'right', label: 'On the right' }] },
    ]; break;
    case 'OverviewService.Get': result = { generatedAt: new Date().toISOString(), agents: [], daily: [], recent: [], tapEnabled: false }; break;
    case 'UserConfigService.Get': result = { path: '', keys: {} }; break;
    case 'SessionsService.Directories': result = [project, '/work/second-project']; break;
    case 'SessionsService.ProjectFavourites': case 'TerminalService.List': case 'InboxService.Get': case 'ConflictService.Find': result = []; break;
    case 'ConfigService.Instructions': result = { scope: args[0], files: [], agents: [] }; break;
    case 'KnowledgeService.List': result = { entries: [{ path: '/fixture/instructions.md', name: 'Shared instructions', kind: 'instructions', agents: [], exists: true }], warnings: [], source: { source: '/fixture/instructions.md', sourceExists: true, targets: [] }, vault: '' }; break;
    case 'KnowledgeService.SyncStatus': result = { scopes: [], errors: [] }; break;
    case 'KnowledgeService.Open': result = { path: '/fixture/instructions.md', text: '# Instructions\n', revision: '1' }; break;
    case 'ApprovalsService.Inspect':
      if (responseMode === 'error') { await route.fulfill({ status: 500, contentType: 'text/plain', body: 'Cannot inspect this project directory' }); return; }
      if (args[0] === '/work/slow') await new Promise(resolve => { releaseSlow = resolve; });
      result = inventory(args[0]);
      if (args[0] === '/work/slow') result.sources[0].path = '/stale-response-must-not-appear';
      break;
  }
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(result) });
});
try {
  await page.goto(process.env.APPROVALS_URL || 'http://127.0.0.1:9262/');
  await page.getByRole('heading', { name: 'Knowledge', exact: true }).waitFor();
  await selectOption(page.getByRole('combobox', { name: 'Library scope' }), project);
  const editor = page.getByRole('textbox', { name: 'File contents', exact: true });
  await editor.fill('# Instructions\nAn unsaved draft.\n');
  const shortcut = page.getByRole('button', { name: 'Command approvals', exact: true });
  await shortcut.focus(); await page.keyboard.press('Enter');
  await page.getByRole('heading', { name: 'Approvals', exact: true }).waitFor();
  await page.getByText('7 listed rules in 10 sources', { exact: false }).waitFor();
  assert.equal(await selectValue(page.getByLabel('Configuration scope', { exact: true })), project);
  assert.equal(await page.getByRole('button', { name: 'Command approvals', exact: true }).getAttribute('aria-current'), 'page');
  assert.ok(calls.some(c => c.method === 'ApprovalsService.Inspect' && c.args[0] === project));
  assert.equal(await page.getByText('Configured rules ≠ effective permissions', { exact: true }).count(), 1);
  assert.equal(await page.getByText('["git", "status"]', { exact: true }).count(), 1);
  assert.equal(await page.getByText('Bash(git push *)', { exact: true }).count(), 1);
  assert.equal(await page.getByText('go test:*', { exact: true }).count(), 1);
  const first = page.getByRole('article', { name: 'Codex ' + source, exact: true });
  const disclosure = first.locator('summary');
  await disclosure.focus(); await page.keyboard.press('Enter');
  await first.getByLabel('Source contents: ' + source, { exact: true }).waitFor();
  await page.keyboard.press('Tab');
  assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('aria-label')), 'Source contents: ' + source);
  assert.match(await first.locator('pre').textContent(), /prefix_rule/);
  const bounds = async () => page.evaluate(() => {
    const root = document.querySelector('.settings-view');
    return { width: root.clientWidth, scroll: root.scrollWidth, document: document.documentElement.scrollWidth, viewport: innerWidth,
      cards: [...document.querySelectorAll('.approvals article')].filter(e => e.scrollWidth > e.clientWidth + 1).map(e => e.getAttribute('aria-label')) };
  });
  for (const [width, scale, name] of [[1440, 1, 'normal'], [768, 1, 'medium'], [375, 1, 'narrow'], [375, 1.6, 'large-text'], [812, 1, 'landscape']]) {
    await page.setViewportSize({ width, height: width === 812 ? 600 : 1100 });
    await page.evaluate(s => document.documentElement.style.setProperty('--ui-scale', String(s)), scale);
    await page.getByRole('heading', { name: 'Approvals', exact: true }).scrollIntoViewIfNeeded();
    await page.screenshot({ path: `${output}/${name}.png` });
    const b = await bounds(); assert.ok(b.scroll <= b.width + 1 && b.document <= b.viewport + 1 && b.cards.length === 0, JSON.stringify({ name, ...b }));
    const boxes = await page.locator('.approvals .controls select, .approvals .controls button').evaluateAll(els => els.map(el => { const r = el.getBoundingClientRect(); return { x: r.x, y: r.y, right: r.right, bottom: r.bottom, width: r.width }; }));
    assert.ok(boxes.slice(0, 2).every(b => b.width > 100), `${name}: selectors compressed`);
    for (let i = 0; i < boxes.length; i++) for (let j = i + 1; j < boxes.length; j++) {
      const a = boxes[i], b = boxes[j];
      assert.ok(a.right <= b.x || b.right <= a.x || a.bottom <= b.y || b.bottom <= a.y, `${name}: controls overlap`);
    }
    await first.evaluate(el => { const scroller = el.closest('.settings-page'); scroller.scrollTop += el.getBoundingClientRect().top - scroller.getBoundingClientRect().top - 8; });
    await page.screenshot({ path: `${output}/${name}-source.png` });
  }
  await page.setViewportSize({ width: 1440, height: 1100 });
  await page.evaluate(() => document.documentElement.style.setProperty('--ui-scale', '1'));
  // Gemini's rules are shown, never edited: no Edit on its source, no new
  // rule source, and the view says where they are changed.
  await selectOption(page.getByLabel('Agent', { exact: true }), 'gemini');
  await page.getByText('command(gh pr list)', { exact: true }).waitFor();
  await page.getByText("Gemini's permissions are changed in agy with /permissions.", { exact: false }).waitFor();
  assert.equal(await page.getByRole('button', { name: 'New rule source', exact: true }).isDisabled(), true);
  const gemini = page.getByRole('article', { name: 'Gemini /home/example/.gemini/antigravity-cli/settings.json', exact: true });
  assert.equal(await gemini.getByRole('button', { name: /edit/i }).count(), 0);
  for (const width of [1440, 375]) {
    await page.setViewportSize({ width, height: 1100 });
    await page.screenshot({ path: `${output}/gemini-${width}.png` });
    const b = await bounds(); assert.ok(b.scroll <= b.width + 1 && b.document <= b.viewport + 1 && b.cards.length === 0, JSON.stringify({ name: 'gemini', ...b }));
  }
  await page.setViewportSize({ width: 1440, height: 1100 });
  await selectOption(page.getByLabel('Agent', { exact: true }), 'opencode');
  await page.getByText('OpenCode permissions are read-only here.', {exact:false}).waitFor();
  assert(await page.getByRole('button',{name:'New rule source',exact:true}).isDisabled());
  const oc=page.getByRole('article',{name:/opencode .*opencode.json/});
  await oc.waitFor();assert.equal(await oc.getByRole('button',{name:/edit/i}).count(),0);
  await selectOption(page.getByLabel('Agent', { exact: true }), 'claude');
  assert.equal(await page.getByText('["git", "status"]', { exact: true }).count(), 0);
  await page.getByLabel('Filter rules and source files').fill('does-not-exist');
  await page.getByText('No sources match these filters.', { exact: true }).waitFor();
  await page.getByRole('button', { name: 'Clear filters', exact: true }).click();
  await page.getByText('Missing configuration files (1)', { exact: true }).focus(); await page.keyboard.press('Space');
  await page.getByText('/home/example/.copilot/settings.json', { exact: true }).waitFor();
  await page.getByText('Source only', { exact: true }).waitFor();
  await page.getByText('Cannot read', { exact: true }).waitFor();
  await page.getByText('Empty', { exact: true }).waitFor();
  await page.getByRole('heading', { name: 'Host & administrator sources', exact: true }).waitFor();
  await page.getByText('Choose a project folder', { exact: true }).click();
  await page.getByLabel('Absolute project directory').fill('/work/slow');
  await page.getByRole('button', { name: 'Inspect folder', exact: true }).click();
  await page.getByText('Reading approval sources…', { exact: true }).waitFor();
  await selectOption(page.getByLabel('Configuration scope', { exact: true }), '/work/second-project');
  await page.getByText('7 listed rules in 10 sources', { exact: false }).waitFor();
  assert.ok(releaseSlow); releaseSlow();
  await page.waitForTimeout(150);
  assert.equal(await page.getByText('/stale-response-must-not-appear', { exact: true }).count(), 0);
  assert.equal(await selectValue(page.getByLabel('Configuration scope', { exact: true })), '/work/second-project');
  responseMode = 'error';
  await page.getByRole('button', { name: 'Refresh', exact: true }).click();
  await page.getByRole('alert').filter({ hasText: 'Cannot inspect' }).waitFor();
  assert.equal(await page.getByRole('article').count(), 0, 'old approvals must not remain after a failed refresh');
  responseMode = 'normal'; await page.getByRole('button', { name: 'Try again', exact: true }).click();
  await page.getByText('7 listed rules in 10 sources', { exact: false }).waitFor();
  // The settings search discovers the view without relying on the shortcut.
  await page.getByRole('button', { name: 'Appearance', exact: true }).click();
  await page.getByRole('textbox', { name: 'Find a setting', exact: true }).fill('approvals');
  await page.getByRole('button', { name: 'Open Command approvals', exact: true }).click();
  await page.getByRole('heading', { name: 'Approvals', exact: true }).waitFor();
  assert.equal(await page.getByText('No matching settings', { exact: true }).count(), 0);
  // Returning to Knowledge restores the draft retained by its shortcut.
  await page.evaluate(async () => { const { nav } = await import('/src/lib/nav.svelte.ts'); nav.view = 'config'; });
  await page.getByRole('heading', { name: 'Knowledge', exact: true }).waitFor();
  await selectOption(page.getByRole('combobox', { name: 'Library scope' }), project);
  await page.waitForFunction(() => document.querySelector('textarea')?.value.includes('An unsaved draft.'));
  assert.deepEqual(errors, []);
  assert.ok(!calls.some(c => /ApprovalsService\.(?!Inspect)|KnowledgeService\.(Save|SetSync)|TerminalService\.Open/.test(c.method)), 'inspection must not mutate files or run commands');
  console.log('Approvals browser checks passed: shortcut, draft retention, source/decision labels, keyboard disclosure, filters, request races, error recovery, search, and 10 responsive screenshots.');
} catch (e) {
  await page.screenshot({ path: `${output}/failure.png` });
  console.error({ errors, calls: calls.slice(0, 15), body: (await page.locator('body').innerText()).slice(0, 2000) });
  throw e;
} finally { await browser.close(); }
