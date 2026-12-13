// Exercise the built app. All services and model replies are synthetic.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { preview } from 'vite';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const out = process.env.HUNT_REVIEW_DIR || '/tmp/hivemind-bug-hunt';
await fs.mkdir(out, { recursive: true });
const server = await preview({ logLevel: 'error', preview: { host: '127.0.0.1', port: 0 } });
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ reducedMotion: 'reduce' });
page.setDefaultTimeout(7000);
const errors = [], requests = [], runs = [];
const repo = '/work/weather-service';
const models = ['goophy/coder', 'local/small'];
let reject = false, empty = false, settingsUnavailable = false;
let configError = '', invalidPreference = false, modelLists = 0;
let releaseHistory;
const firstHistory = new Promise(resolve => { releaseHistory = resolve; });
let holdHistory = true;
page.on('pageerror', e => errors.push(e.message));
await page.route('**/wails/custom.js', r => r.fulfill({ contentType: 'text/javascript', body: '' }));
await page.route('**/wails/runtime', async r => {
  const { methodName = '', args = [] } = r.request().postDataJSON().args || {};
  const method = methodName.replace('github.com/Andr0id88/hivemind/internal/services.', '');
  let result = null;
  switch (method) {
    case 'SettingsService.All': {
      if (settingsUnavailable) return r.fulfill({status:500,body:'Settings unavailable'});
      const values = { 'startup.view': 'sessions', 'ui.theme': 'obsidian', 'sidebar.mode': 'pinned', 'ui.scale': 1, 'terminal.background': 'none', 'bug_hunt.model': '' };
      result = { values: Object.fromEntries(Object.entries(values).map(([k, value]) => [k, { value, source: 'ui' }])),
        configError, problems: [configError || 'ui.scale: invalid scale'], path: '/fixture/settings' };
      if (invalidPreference) result.values['bug_hunt.model'] = {value:'',source:'default',invalid:true};
      break;
    }
    case 'UserConfigService.Get': result = { path: '/fixture/config', keys: {} }; break;
    case 'SettingsService.Schema': case 'SessionsService.ProjectFavourites': case 'TerminalService.List':
    case 'InboxService.Get': case 'ConflictService.Find': case 'TaskService.List': case 'SessionsService.List':
    case 'SessionsService.ListProject': result = []; break;
    case 'SessionsService.Directories': result = [repo]; break;
    case 'DirectoryService.Search': result = {root:'/work', dirs:[repo], total:1}; break;
    case 'OverviewService.Get': case 'OverviewService.GetProject': result = { agents: [], recent: [], daily: [], generatedAt: new Date().toISOString() }; break;
    case 'BoardService.Get': result = { items: [], started: false, concurrency: 2 }; break;
    case 'RecoveryService.State': result = { revision: 'fixture', items: [], decided: true, invalid: false, problem: '', ui: {tabs:[]} }; break;
    case 'RecoveryService.Current': result = { tabs: [], ui: {tabs:[]} }; break;
    case 'ModelService.GoophyHealth': result = 'ready'; break;
    case 'HiveService.BugHuntModels': modelLists++; result = empty ? [] : models; break;
    case 'HiveService.Route': result = { agent: '', why: 'No automatic choice', candidates: [] }; break;
    case 'HiveService.List':
      result = runs.slice();
      if (holdHistory && runs.length) {
        holdHistory = false;
        await firstHistory;
        return r.fulfill({contentType:'application/json',headers:{'x-test-history':'delayed'},body:JSON.stringify(result)});
      }
      break;
    case 'HiveService.StartBugHunt':
      requests.push(args);
      await new Promise(resolve => setTimeout(resolve, 120));
      if (reject) return r.fulfill({status:500, body:'Repository unavailable'});
      result = { id:'hunt'+requests.length, agent:'opencode', dir:repo, prompt:'Bug hunt', status:'done', output:'Fixture findings in cache.go', started:new Date().toISOString(), ended:new Date().toISOString() };
      runs.unshift(result);
      break;
    case 'HiveService.Start': case 'HiveService.StartAuto': errors.push('Unexpected agent fallback'); break;
  }
  await r.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
const leader = page.locator('.hints');
const hunt = page.getByRole('dialog', { name: 'Bug hunt', exact: true });
async function openLeader() {
  await page.locator('main').focus();
  await page.keyboard.press('Control+Space');
  await leader.waitFor();
}
try {
  await page.goto('http://127.0.0.1:' + server.httpServer.address().port);
  await page.getByRole('button', {name:'Browse previews',exact:true}).waitFor();
  for (const [width,height,scale] of [[3408,1380,1],[1920,1080,1],[1366,768,1],[390,780,1.6],[812,375,1]]) {
    await page.setViewportSize({width,height});
    await page.evaluate(s => document.documentElement.style.setProperty('--ui-scale', String(s)), scale);
    await openLeader();
    const box = await leader.boundingBox();
    console.log('Leader',width,height,scale,box);
    await leader.screenshot({path:out+'/leader-'+width+'.png'});
    if (width === 3408) await page.screenshot({path:out+'/desktop.png'});
    assert(box.x >= 0 && box.y >= 0 && box.x + box.width <= width + 1 && box.y + box.height <= height + 1);
    assert(await leader.evaluate(el => el.scrollWidth <= el.clientWidth + 1));
    if (width >= 1300) {
      assert(box.height < 320, 'compact desktop leader menu');
      const rows = await leader.locator('button').evaluateAll(buttons => buttons.map(b => b.getBoundingClientRect().top));
      assert.equal(new Set(rows).size, 5);
      assert(await leader.evaluate(el => el.scrollHeight <= el.clientHeight + 1));
    }
    assert.equal(await leader.getByRole('button').count(),15);
    await page.keyboard.press('b');
    await hunt.waitFor();
    await hunt.getByText(/Model list accessible/).waitFor();
    await hunt.getByLabel('Repository', {exact:true}).fill(repo);
    await hunt.screenshot({path:out+'/hunt-'+width+'.png'});
    assert(await hunt.evaluate(el => el.scrollWidth <= el.clientWidth + 1));
    await page.keyboard.press('Escape');
    await leader.waitFor({state:'hidden'});
    await hunt.waitFor({state:'hidden'});
  }
  assert.equal(requests.length,0);
  await page.setViewportSize({width:1440,height:900});
  await page.evaluate(() => document.documentElement.style.setProperty('--ui-scale','1'));
  // If preferences cannot be read, a cached default must not select a provider.
  settingsUnavailable = true;
  await openLeader();
  await page.keyboard.press('b');
  await hunt.getByLabel('Repository',{exact:true}).fill(repo);
  await hunt.getByText(/Could not read the saved Bug hunt model/).waitFor();
  assert(await hunt.getByRole('button',{name:/Start bug hunt/}).isDisabled());
  await page.keyboard.press('Control+Enter');
  assert.equal(requests.length,0);
  settingsUnavailable = false;
  // A failed TOML read still returns a successful Settings response with fallback values.
  const previousLists = modelLists;
  configError = 'Fixture configuration unreadable';
  await hunt.getByRole('button',{name:'Retry'}).click();
  await hunt.getByText(/Fixture configuration unreadable/).waitFor();
  assert.equal(modelLists, previousLists);
  assert(await hunt.getByRole('button',{name:/Start bug hunt/}).isDisabled());
  await page.keyboard.press('Control+Enter');
  assert.equal(requests.length,0);
  configError = '';
  invalidPreference = true;
  await hunt.getByRole('button',{name:'Retry'}).click();
  await hunt.getByText(/Choose a valid Bug hunt model in Settings/).waitFor();
  assert.equal(modelLists,previousLists);
  assert(await hunt.getByRole('button',{name:/Start bug hunt/}).isDisabled());
  invalidPreference = false;
  empty = true;
  await hunt.getByRole('button',{name:'Retry'}).click();
  await hunt.getByText(/Add an enabled model/).waitFor();
  await page.keyboard.press('Escape');
  await hunt.waitFor({state:'hidden'});
  await openLeader();
  await leader.getByRole('button',{name:/Bug hunt/}).click();
  await hunt.getByText(/Add an enabled model/).waitFor();
  assert(await hunt.getByRole('button',{name:/Start bug hunt/}).isDisabled());
  empty = false;
  await hunt.getByRole('button',{name:'Retry'}).click();
  await hunt.getByText(/Model list accessible/).waitFor();
  await hunt.getByRole('button',{name:'Browse'}).click();
  await page.getByRole('button',{name:/weather-service/}).first().click();
  assert.equal(await hunt.getByLabel('Repository',{exact:true}).inputValue(),repo);
  await hunt.getByLabel('Model',{exact:true}).click();
  await page.getByRole('option',{name:'local/small'}).click();
  await hunt.getByLabel('Focus (optional)').fill('Cache invalidation');
  reject = true;
  await page.keyboard.press('Control+Enter');
  await page.keyboard.press('Control+Enter');
  await hunt.getByText(/Repository unavailable/).waitFor();
  reject = false;
  await hunt.getByRole('button',{name:/Start bug hunt/}).click();
  await page.getByText('Fixture findings in cache.go',{exact:true}).waitFor();
  assert.deepEqual(requests,Array(2).fill([repo,'local/small','Cache invalidation']));
  await page.locator('#run-hunt2:focus').waitFor();
  // A second hunt while Tools is mounted must be visible immediately too.
  await openLeader();
  await page.keyboard.press('b');
  await hunt.getByText(/Model list accessible/).waitFor();
  await hunt.getByLabel('Repository',{exact:true}).fill(repo);
  await page.keyboard.press('Control+Enter');
  await page.locator('#run-hunt3:focus').waitFor();
  assert.equal(await page.locator('#run-hunt3').getAttribute('aria-expanded'), 'true');
  assert.deepEqual(requests[2],[repo,'goophy/coder','']);
  assert.equal(requests.length,3);
  // A list captured before the second run must not erase the new result
  // or stop polling for it after a slow response.
  assert(!holdHistory);
  const delayed = page.waitForResponse(r => r.headers()['x-test-history'] === 'delayed');
  releaseHistory();
  await (await delayed).finished();
  await page.evaluate(() => new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done))));
  assert(await page.locator('#run-hunt3').isVisible(), 'stale history hid the new run');
  assert.deepEqual(errors,[]);
  console.log('PASS Bug hunt, leader layout, cancel, folder, model, error, retry and result');
} catch (e) {
  await page.screenshot({path:out+'/failure.png'});
  console.error(errors, (await page.locator('body').innerText()).slice(-650));
  throw e;
} finally { releaseHistory(); await browser.close(); await server.close(); }
