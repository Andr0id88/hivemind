import {selectOption, selectValue} from './select-driver.mjs';
// Fixture-only UI acceptance test. Run after npm run build, with Playwright
// available (or PLAYWRIGHT_MODULE pointing at its index.mjs). No backend or
// connected agent is launched; all RPC calls use the in-memory fixtures below.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = fileURLToPath(new URL('../dist/', import.meta.url));
const server = http.createServer(async (req, res) => {
  const file = path.join(dist, req.url === '/' ? 'index.html' : req.url.split('?')[0]);
  if (!file.startsWith(dist)) { res.writeHead(403).end(); return; }
  try {
    res.setHeader('Content-Type', file.endsWith('.js') ? 'text/javascript' : file.endsWith('.css') ? 'text/css' : file.endsWith('.png') ? 'image/png' : 'text/html');
    res.end(await fs.readFile(file));
  } catch { res.writeHead(404).end(); }
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' });
const errors = []; page.on('pageerror', e => errors.push(e.message));
const root = '/fixture', source = root + '/instructions/global.md', skill = root + '/.agents/skills/review-code/SKILL.md';
const files = new Map([[source, '# Shared instructions\n\nExplain the result first.\n'], [skill, '---\nname: review-code\ndescription: Review code changes.\n---\n\nRead the changes.\n']]);
const entries = [
  { path: source, name: 'Shared instructions', kind: 'instructions', agents: [], shared: true, exists: true },
  { path: skill, name: 'review-code', kind: 'skills', agents: ['codex','copilot'], skillDir: path.dirname(skill), exists: true },
];
let calls = [], seq = 0, jobs = new Map(), failure = false, stale = false, autoComplete = true, cancelled = 0;
const document = p => ({ path: p, resolved: p, text: files.get(p) || '', revision: files.has(p) ? files.get(p) : '' });
const fail = (route, message) => route.fulfill({ status: 500, contentType: 'text/plain', body: message });
await page.route('**/wails/runtime', async route => {
  const body = route.request().postDataJSON(), method = (body.args?.methodName || '').replace('github.com/Andr0id88/hivemind/internal/services.', ''), args = body.args?.args || [];
  calls.push(method); let result = null;
  switch (method) {
    case 'RecoveryService.State': result = { revision:'fixture', saved:'', ui:{project:'',active:'',tabs:[]}, items:[], problem:'', decided:true, invalid:false }; break;
    case 'RecoveryService.Current': result = { tabs:[], ui:{project:'',active:'',tabs:[]} }; break;
    case 'DeveloperService.Status': result = {directory:'/fixture/hivemind',phase:'ready',canRestart:true,binary:'/fixture/build/hivemind'}; break;
    case 'DeveloperService.Source': result = {saved:'',detected:'/fixture/hivemind',resolved:'/fixture/hivemind',executable:'/fixture/bin/hivemind',problem:''}; break;
    case 'SettingsService.All': result = { values: { 'startup.view': { value: 'config', source: 'ui' }, 'sidebar.mode': { value: 'pinned', source: 'ui' }, 'workspace.background': { value: 'none', source: 'ui' } }, problems: [], path: '' }; break;
    case 'SettingsService.Schema': result = []; break;
    case 'UserConfigService.Get': result = { path: '', keys: {} }; break;
    case 'OverviewService.Get': result = { generatedAt: new Date().toISOString(), agents: [], daily: [], recent: [], tapEnabled: false }; break;
    case 'SessionsService.Directories': result = ['/fixture/project']; break;
    case 'SessionsService.ProjectFavourites': case 'TerminalService.List': case 'InboxService.Get': case 'ConflictService.Find': result = []; break;
    case 'KnowledgeService.List': result = { entries, warnings: [], source: { name: args[0], source, sourceExists: true, targets: [{ name: 'Claude', path: '/fixture/.claude/CLAUDE.md', readBy: ['claude'], state: 'unmanaged' }] }, vault: '/fixture/memory' }; break;
    case 'KnowledgeService.Open': result = document(args[1]); break;
    case 'KnowledgeService.Save': files.set(args[1].path, args[2]); result = document(args[1].path); break;
    case 'KnowledgeService.SyncStatus': result = { scopes: [], checked: '', errors: [] }; break;
    case 'HiveService.Route': result = { agent: 'codex', why: 'fixture', candidates: [{ agent: 'codex', name: 'Codex', tierName: 'room', note: 'quota available' }, { agent: 'claude', name: 'Claude', tierName: 'room', note: 'quota available' }] }; break;
    case 'ModelService.Choices': result = { current: { model: 'fixture-model', source: '' }, models: [{ name: 'fixture-model', recent: true }] }; break;
    case 'KnowledgeService.StartProposal': {
      const r = args[0], p = r.path || '/fixture/.agents/skills/' + r.name + '/SKILL.md';
      const j = { id: String(++seq), status: 'running', agent: r.agent, model: r.model, scope: r.scope, kind: r.kind, base: document(p), text: r.draft ?? (files.get(p) || ''), notes: ['Consolidate repeated communication rules into the shared source. Agent copies still require review.'], context: [source, skill], affected: [p, '/fixture/.claude/CLAUDE.md (reviewed sync target)'], agents: ['claude', 'codex', 'copilot'], started: new Date().toISOString() };
      jobs.set(j.id, j); result = { ...j };
      if (autoComplete) setTimeout(() => { if (j.status === 'running') { j.status = failure ? 'failed' : 'ready'; j.error = failure ? 'Malformed agent output' : ''; j.text = failure ? j.text : r.kind === 'skill' ? `---\nname: ${r.name || 'review-code'}\ndescription: Review changes for correctness.\n---\n\nRead the diff and explain findings.\n` : '# Shared instructions\n\nExplain the result first.\nUse plain language and state assumptions.\n'; } }, 250);
      break;
    }
    case 'KnowledgeService.Proposal': result = jobs.get(args[0]); break;
    case 'KnowledgeService.CancelProposal': cancelled++; jobs.get(args[0]).status = 'cancelled'; break;
    case 'KnowledgeService.ForgetProposal': jobs.delete(args[0]); break;
    case 'KnowledgeService.ReviewProposal': {
      if (stale) return fail(route, 'The file changed since generation. Keep this draft and reopen the file.');
      const j = jobs.get(args[0]); const review = { token: String(++seq), text: args[1], diff: { lines: [...j.base.text.trim().split('\n').map(text => ({ op: '-', text })), ...args[1].trim().split('\n').map(text => ({ op: '+', text }))], added: 3, removed: 2, same: false, tooLong: false }, errors: [], warnings: ['Repeated rule in an agent copy. Consolidate into the shared source, then review adoption.'] };
      j.review = review; result = review; break;
    }
    case 'KnowledgeService.ApplyProposal': {
      if (stale) return fail(route, 'The file changed since generation. Keep this draft and reopen the file.');
      const j = jobs.get(args[0]); assert.equal(args[1], j.review.token); files.set(j.base.path, j.review.text); result = document(j.base.path); break;
    }
  }
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(result) });
});
const wait = text => page.getByText(text, { exact: true }).waitFor();
const btn = name => page.getByRole('button', { name, exact: true });
const proposal = page.getByRole('region', { name: 'AI proposal', exact: true });
async function chooseAndGenerate() {
  await selectOption(page.getByLabel('Connected agent', { exact: true }), 'codex');
  await page.getByLabel('What should change?', { exact: true }).fill('Explain the result first, remove duplicates, and make the rules clearer.');
  await page.getByLabel('Model', { exact: true }).fill('fixture-model');
  await btn('Generate proposal').focus(); await page.keyboard.press('Enter');
}
async function discardProposal() {
  await btn('Discard proposal').click(); await btn('Discard proposal permanently').click();
}
async function screenshot(name, width, height, large = false) {
  await page.setViewportSize({ width, height });
  await page.evaluate(large => { document.documentElement.style.setProperty('--ui-scale', large ? '1.6' : '1'); }, large);
  if (width < 500) await page.keyboard.press('Control+Shift+b');
  await proposal.scrollIntoViewIfNeeded();
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth);
  assert.equal(overflow, false, `${name}: page overflow`);
  assert.equal(await proposal.evaluate(el => el.scrollWidth > el.clientWidth), false, `${name}: proposal overflow`);
  await page.getByRole('heading', { name: 'Draft, review, then apply' }).scrollIntoViewIfNeeded();
  await page.screenshot({ path: `/tmp/hivemind-64-${name}.png`, fullPage: true });
  await btn('Apply reviewed proposal').scrollIntoViewIfNeeded();
  await page.screenshot({ path: `/tmp/hivemind-64-${name}-diff.png`, fullPage: true });
  if (width < 500) await page.keyboard.press('Control+Shift+b');
}
try {
  await page.goto(`http://127.0.0.1:${server.address().port}/`);
  await page.getByRole('textbox', { name: 'File contents', exact: true }).waitFor();
  const editor = page.getByRole('textbox', { name: 'File contents', exact: true });
  await editor.fill(files.get(source) + '\nIndependent user draft.\n');
  await btn('AI proposal').focus(); await page.keyboard.press('Enter');
  await page.getByLabel('What should change?', { exact: true }).waitFor();
  assert.equal(calls.includes('KnowledgeService.StartProposal'), false, 'opening spends no quota');
  assert.equal(await page.getByLabel('What should change?', { exact: true }).evaluate(el => document.activeElement === el), true, 'focus enters form');
  await chooseAndGenerate();
  await page.getByText(/Ready for editing and review/).waitFor();
  const draft = page.getByRole('textbox', { name: 'Proposal draft', exact: true });
  await draft.fill((await draft.inputValue()) + '\nKeep this edited proposal.\n');
  const edited = await draft.inputValue();
  await draft.press('Control+s');
  await page.getByRole('heading', { name: 'Review before applying', exact: true }).waitFor();
  assert.equal(await page.getByRole('heading', { name: 'Review before applying', exact: true }).evaluate(el => el === document.activeElement), true);
  assert.equal(calls.includes('KnowledgeService.ApplyProposal'), false);
  assert.equal(calls.includes('KnowledgeService.Save'), false, 'proposal shortcut must not save file editor');
  await screenshot('normal', 1440, 1000);
  await screenshot('narrow', 375, 812);
  await screenshot('large-text', 1024, 1000, true);
  await page.evaluate(() => { document.documentElement.style.setProperty('--ui-scale', '1'); });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await draft.fill(edited + 'One more edit.\n');
  assert.equal(await btn('Apply reviewed proposal').count(), 0, 'editing invalidates review');
  await draft.press('Meta+s');
  await btn('Apply reviewed proposal').waitFor();
  stale = true; await btn('Apply reviewed proposal').click();
  await page.getByText(/The file changed since generation/).waitFor();
  assert.match(await draft.inputValue(), /One more edit/);
  stale = false; await draft.press('Control+s');
  await page.waitForFunction(() => document.activeElement?.textContent === 'Review before applying');
  await btn('Apply reviewed proposal').focus(); await page.keyboard.press('Enter');
  await page.getByText(/Applied with revision checks/).waitFor();
  assert.match(files.get(source), /One more edit/);
  assert.match(await editor.inputValue(), /Independent user draft/, 'separate draft preserved after apply');
  await discardProposal();
  // Improve the selected skill; background completion must preserve concurrent typing.
  await page.getByRole('button', { name: /review-code Codex/ }).click();
  await btn('AI proposal').click();
  assert.equal(await selectValue(page.getByLabel('Propose', { exact: true })), 'improve');
  autoComplete = false; await chooseAndGenerate();
  await draft.fill('typed while generating');
  const active = [...jobs.values()].at(-1); active.status = 'ready'; active.text = 'generated skill';
  await page.getByText(/A generated version is ready/).waitFor();
  assert.equal(await draft.inputValue(), 'typed while generating');
  await btn('Hide proposal').click();
  await btn('AI proposal · Draft').click();
  assert.equal(await draft.inputValue(), 'typed while generating');
  // Navigate away and back; proposal drafts stay in this window.
  await selectOption(page.getByRole('combobox', { name: 'Knowledge tools' }), 'instructions');
  await page.getByRole('tab', { name: 'Instructions', exact: true }).click();
  assert.equal(await draft.inputValue(), 'typed while generating');
  await btn('Generate again').click(); await btn('Cancel generation').click();
  await page.getByText(/Generation cancelled. Your draft is preserved./).waitFor();
  assert.equal(cancelled, 1); assert.equal(await draft.inputValue(), 'typed while generating');
  failure = true; autoComplete = true;
  await btn('Generate again').click();
  await page.getByText(/Malformed agent output/).waitFor();
  assert.equal(await draft.inputValue(), 'typed while generating');
  await selectOption(page.getByRole('combobox', { name: 'Library scope', exact: true }), '/fixture/project');
  assert.equal(await draft.count(), 0);
  await selectOption(page.getByRole('combobox', { name: 'Library scope', exact: true }), 'global');
  await draft.waitFor();
  assert.equal(await draft.inputValue(), 'typed while generating', 'draft survives scope changes');
  // Integration: the rebuild dialog must protect a hidden AI draft too.
  await btn('Hide proposal').click();
  await page.getByRole('button',{name:/Build and updates$/}).click();
  await btn('Rebuild & reload').click();
  await page.getByText(/Apply or discard your Library proposals\./).waitFor();
  assert.equal(await btn('Reload now').isDisabled(), true);
  assert.equal(calls.includes('DeveloperService.Build'), true, 'drafts do not block building');
  assert.equal(calls.includes('DeveloperService.Restart'), false);
  await page.keyboard.press('Escape');
  await btn('AI proposal · Draft').click();
  await discardProposal();
  // New skill operation with explicit request and affected path.
  await btn('AI proposal').click(); await selectOption(page.getByLabel('Propose', { exact: true }), 'new');
  await page.getByLabel('Skill name', { exact: true }).fill('release-notes');
  failure = false; await chooseAndGenerate();
  await page.getByText(/Ready for editing and review/).waitFor();
  assert.match(await draft.inputValue(), /name: release-notes/);
  await draft.press('Control+s'); await btn('Apply reviewed proposal').click();
  await page.getByText(/Applied with revision checks/).waitFor();
  assert.match(files.get('/fixture/.agents/skills/release-notes/SKILL.md'), /Read the diff/);
  assert.deepEqual(errors, []);
  console.log('PASS: keyboard generation/diff/apply, explicit quota, edit invalidation, stale apply, editor draft preservation, concurrent edits, hidden/view drafts, cancellation, malformed output, improve/new skill; normal/narrow/160% text screenshots.');
} catch (e) { await page.screenshot({path:"/tmp/hivemind-64-failure.png",fullPage:true}); console.error("Browser errors:",errors); throw e; } finally { await browser.close(); await new Promise(resolve => server.close(resolve)); }
