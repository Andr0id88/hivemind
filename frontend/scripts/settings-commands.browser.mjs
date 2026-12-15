// Exercise the built app. All services and model replies are synthetic.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs/promises';
import { preview } from 'vite';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const out = process.env.SETTINGS_REVIEW_DIR || '/tmp/hivemind-settings';
await fs.mkdir(out, { recursive: true });
const server = await preview({ logLevel: 'error', preview: { host: '127.0.0.1', port: 0 } });
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ reducedMotion: 'reduce' });
page.setDefaultTimeout(7000);
const errors = [], writes = [], calls = [];
const schema = JSON.parse(process.env.SETTINGS_SCHEMA ? await fs.readFile(process.env.SETTINGS_SCHEMA,'utf8') :
  execFileSync('go',['run','./scripts/testdata/settings-schema.go'], {encoding:'utf8'}));
const values = Object.fromEntries(schema.map(d => [d.key,{value:d.default,source:'default'}]));
for(const [key,value] of Object.entries({'startup.view':'sessions','sidebar.mode':'pinned','terminal.background':'none','terminal.font_size':14,'defaults.agent':'opencode','notify.task_done':true,'terminal.hive_logo':false})) {
  values[key] = { value, source:'ui' };
}
values['ui.density'] = {value:'compact',source:'toml'};
values['views.hidden'] = {value:['analytics'],source:'toml'};
let models = ['local/first','local/second'];
const hitAt = new Date().toISOString();
let rejectPrompt = true;
let pendingPrompt;
let delayRead = false, captured, release;
const reading = new Promise(resolve => { captured = resolve; });
const resume = new Promise(resolve => { release = resolve; });
let heldSave, rejectModel;
function pauseModelSave() {
  let acknowledge, release;
  const started = new Promise(resolve => { acknowledge = resolve; });
  const allowed = new Promise(resolve => { release = resolve; });
  heldSave = async () => { acknowledge(); await allowed; };
  return { started, release };
}
page.on('pageerror', e => errors.push(e.message));
await page.route('**/wails/custom.js', r => r.fulfill({ contentType: 'text/javascript', body: '' }));
await page.route('**/wails/runtime', async r => {
  const { methodName = '', args = [] } = r.request().postDataJSON().args || {};
  const method = methodName.replace('github.com/Andr0id88/hivemind/internal/services.', '');
  calls.push(method);
  let result = null;
  switch(method) {
    case 'SettingsService.All':
      result = {values: structuredClone(values),problems:[],path:'/fixture/config.toml'};
      if (delayRead) { delayRead = false; captured(r.request()); await resume; }
      break;
    case 'SettingsService.Schema': result = schema;break;
    case 'SettingsService.Set': case 'SettingsService.Reset':
      writes.push([method,...args]);
      if (args[0] === 'bug_hunt.model') {
        const pause = heldSave;
        heldSave = undefined;
        if (pause) await pause();
        if (rejectModel && args[1] === rejectModel) return r.fulfill({status:500,body:'Model save failed'});
      }
      values[args[0]] = method.endsWith('.Set') ? {value:args[1],source:'ui'} : {value:schema.find(d=>d.key===args[0]).default,source:'default'};
      break;
    case 'UserConfigService.Get': result = { path: '/fixture/config', keys: {} }; break;
    case 'SessionsService.ProjectFavourites': case 'TerminalService.List': case 'InboxService.Get':
    case 'ConflictService.Find': case 'TaskService.List': case 'SessionsService.List':
    case 'SessionsService.ListProject': case 'SessionsService.Directories': result = []; break;
    case 'ApprovalsService.Inspect': result={sources:[],scope:'',limitations:[]};break;
    case 'VoiceService.Devices': result=[];break;
    case 'VoiceService.Engine': result={binary:'',model:'',ready:false,captureReady:false};break;
    case 'PromptService.List': result={prompts:[{name:'Review my changes',id:'review',text:'Review the changes and suggest tests.'}]};break;
    case 'SessionsService.SearchContent': result=[{text:'Review these changes',title:'Test session',session:'1',agent:'codex',at:hitAt,project:'/work/test'}];break;
    case 'SessionsService.Get':
      if (rejectPrompt) return r.fulfill({status:500,body:'Fixture transcript unavailable'});
      if (pendingPrompt) await pendingPrompt.promise;
      result={promptList:[{at:hitAt,text:'Review these changes and identify missing regression tests.'}]};break;
    case 'BrainService.Search': return r.fulfill({status:500,body:'Fixture vault unavailable'});
    case 'HiveService.BugHuntModels': result=models;break;
    case 'OverviewService.Get': case 'OverviewService.GetProject': result = {
      agents: [], recent: [], daily: [], generatedAt: new Date().toISOString(),
      lastScan: new Date().toISOString(), notice: 'Notifications are unavailable in this workspace'
    }; break;
    case 'BoardService.Get': result = { items: [], started: false, concurrency: 2 }; break;
    case 'RecoveryService.State': result = { revision: 'fixture', items: [], decided: true, invalid: false, problem: '', ui: {tabs:[]} }; break;
    case 'RecoveryService.Current': result = { tabs: [], ui: {tabs:[]} }; break;
    case 'UpdateService.Status':result={version:'v0.25.0',phase:'idle',newer:false,dev:false,canRestart:true,targets:[],replaced:[]};break;
  }
  await r.fulfill({contentType:'application/json',body:JSON.stringify(result)});
});
const dial=page.getByRole('dialog',{name:'Commands',exact:true});
const input=page.getByLabel('Find a command',{exact:true});
const search=page.getByLabel('Find a setting',{exact:true});
const press=key=>page.keyboard.press(key);
const main=page.locator('main');
async function open() {
  await main.focus();await press('Control+Space');await press('Space');await input.waitFor();
}
try {
  await page.setViewportSize({width:3408,height:1380});
  await page.goto('http://127.0.0.1:' + server.httpServer.address().port);
  await page.getByRole('button',{name:'Browse previews',exact:true}).waitFor();
  await open();await dial.screenshot({path:out+'/commands.png'});
  await page.screenshot({path:out+'/commands-desktop.png'});
  await input.fill('terminal.font_size');await dial.screenshot({path:out+'/setting.png'});
  await press('Escape');
  await main.focus();await press('Control+,');await search.waitFor();
  const recovery = page.locator('[data-setting="startup.recovery"]');
  async function checkCopyAction() {
    const y = await recovery.evaluate(el => el.querySelector('.ctl').offsetTop);
    await recovery.hover();
    const copy = recovery.getByRole('button',{name:/^Copy .* as TOML$/});
    await copy.waitFor();
    assert(await copy.evaluate(el => el.parentElement.scrollWidth <= el.parentElement.clientWidth),
      'the TOML key, copy action and default must fit in the row');
    assert.equal(await recovery.evaluate(el => el.querySelector('.ctl').offsetTop), y);
  }
  await checkCopyAction();
  await page.screenshot({path:out+'/settings-desktop.png'});
  await page.setViewportSize({width:1536,height:940});
  await page.screenshot({path:out+'/settings.png'});

  // A pinned sidebar used to leave just 160px for the entire Settings page.
  const sidebar = page.getByRole('complementary',{name:'Sidebar', exact:true});
  const pinned = (await sidebar.boundingBox()).width;
  await page.setViewportSize({width:390,height:780});
  await page.waitForFunction(() => document.querySelector('main').clientWidth >= 300);
  await checkCopyAction();
  await page.screenshot({path:out+'/settings-narrow.png'});
  assert(await search.evaluate(el => el.clientWidth > 140), 'the search field must be usable');
  const footer = page.locator('footer.status');
  await footer.getByText(/Notifications are unavailable/).waitFor();
  assert(await footer.evaluate(el => el.scrollWidth <= el.clientWidth && el.scrollHeight <= el.clientHeight),
    'keep notices and the keyboard shortcut button visible in a narrow window');
  const groups = page.getByRole('navigation',{name:'Setting groups'});
  assert(await groups.evaluate(el => {
    const current = el.querySelector('[aria-current="page"]');
    return current && current.getBoundingClientRect().right <= el.getBoundingClientRect().right;
  }), 'show the current group alongside both filters');
  await main.focus();
  await press('Control+Shift+b');
  const expanded = page.getByRole('complementary',{name:'Expanded sidebar'});
  await page.waitForFunction(() => document.activeElement?.matches('.side.over .views [data-item]'));
  await press('Escape');
  await expanded.waitFor({state:'hidden'});
  await page.waitForFunction(() => document.activeElement === document.querySelector('main'));
  await page.setViewportSize({width:1536,height:940});
  await page.waitForFunction(width => document.querySelector('aside[aria-label="Sidebar"]')?.offsetWidth === width, pinned);
  assert(!writes.some(([,key])=>key.startsWith('sidebar.')), 'resizing must preserve the saved sidebar preference');

  {
    // Commands that inspect focus must see the original field, even before
    // their dialog mounts. Recording is disabled in this fixture.
    await search.focus();
    await press('Control+k');
    await input.fill('Voice typing');
    // Check where the very next keystroke will land, before the next browser task.
    await page.evaluate(()=>{
      window.voiceFocus = new Promise(resolve=>{
        const observer=new MutationObserver(()=>{
          const dialog=document.querySelector('[role="dialog"][aria-label="Voice typing"]');
          if(!dialog)return;
          observer.disconnect();
          queueMicrotask(()=>resolve(dialog.contains(document.activeElement)));
        });
        observer.observe(document.body,{subtree:true,childList:true});
      });
    });
    await press('Enter');
    const voice=page.getByRole('dialog',{name:'Voice typing',exact:true});
    await voice.waitFor();
    assert.match(await voice.innerText(),/Insert into: Find a setting/);
    assert(await page.evaluate(()=>window.voiceFocus),'Voice typing must take focus before the next keystroke');
    await press('Escape');
    await voice.waitFor({state:'hidden'});
    await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Find a setting');
    assert(!calls.includes('VoiceService.Start'));
    await search.fill('updates');
    await page.getByRole('button',{name:'Open About & updates',exact:true}).last().waitFor();
    await search.fill('approvals');
    assert(!calls.includes('ApprovalsService.Inspect'));
    await search.fill('');await page.getByRole('switch',{name:'Only changed'}).click();
    await open();await input.fill('terminal.font_size');await press('Enter');
    await page.locator('[data-setting="terminal.font_size"]:focus').waitFor();
    const actualWrites = () => writes.filter(([,key])=>key !== 'startup.last');
    assert.deepEqual(actualWrites(),[]);
    assert(!await page.getByRole('switch',{name:'Only changed'}).isChecked());
    await open();await input.fill('terminal.hive_logo');
    await dial.getByText(/Requires Background/).waitFor();await press('Enter');
    await page.locator('[data-setting="terminal.hive_logo"]:focus').waitFor();
    await page.getByRole('button',{name:'Open Background',exact:true}).click();
    await page.locator('[data-setting="terminal.background"]:focus').waitFor();
    await search.fill('Obsidian Iris');await press('Enter');
    await page.locator('[data-setting="sidebar.theme"]:focus').waitFor();
    const themePicker = page.getByRole('group',{name:'Sidebar theme',exact:true});
    assert.deepEqual(await themePicker.locator('strong').allTextContents(), [
      'Glass Leaves','Orion Dark','Industrial Stealth','Aurora Flow','Circuit Nexus',
      'Hive Wall','Living Spine','Obsidian Iris','Hive Vault','Tidal Glass','Night Scale',
    ]);
    const themeLayout = () => themePicker.locator('button').evaluateAll(cards => ({
      rows:new Set(cards.map(c=>Math.round(c.getBoundingClientRect().top))).size,
      clipped:cards.some(c=>c.querySelector('.mini-brand').getBoundingClientRect().right>c.querySelector('.sample').getBoundingClientRect().right),
      tops:cards.map(c=>Math.round(c.querySelector('.sample').getBoundingClientRect().top)),
    }));
    const medium = await themeLayout();
    assert(!medium.clipped && medium.rows===2,'labels fit in two rows on medium screens');
    const footer = await page.locator('.settings-page .toml').boundingBox();
    assert(await themePicker.evaluate((el, y) => el.getBoundingClientRect().bottom <= y, footer.y),
      'jumping to Sidebar theme leaves every button above the sticky footer');
    await themePicker.screenshot({path:out+'/themes.png'});
    await page.setViewportSize({width:3408,height:1380});
    const large = await themeLayout();
    assert(!large.clipped && large.rows===1 && new Set(large.tops).size===1,'aligned previews on ultrawide');
    await themePicker.screenshot({path:out+'/themes-large.png'});
    await page.screenshot({path:out+'/themes-desktop.png'});
    await page.setViewportSize({width:1536,height:940});
    await search.fill('views.hidden');
    await page.locator('[data-setting="views.order"] .lockchip').waitFor();
    await search.fill('');
    await open();await press('Alt+3');
    await dial.getByText('Common settings',{exact:true}).waitFor();
    await dial.screenshot({path:out+'/common.png'});
    await input.fill('font');
    assert.equal(await dial.locator('li[data-row]').count(),3);
    await dial.screenshot({path:out+'/fonts.png'});
    await press('Control+j');await press('Control+k');
    assert.equal(await dial.locator('li.on').getAttribute('data-row'),'0');
    await press('Alt+4');await input.fill('review');
    await dial.getByRole('button',{name:/Saved prompt: Review/}).waitFor();
    await input.fill('zzzz-no-matches');await dial.getByText(/No matches/).waitFor();
    await press('Tab');await page.getByLabel('Search conversations and notes').fill('review');
    const conversations=page.getByRole('dialog',{name:'Search conversations'});
    await conversations.getByRole('button',{name:/Review these changes/}).waitFor();
    await conversations.getByText(/Fixture vault unavailable/).waitFor();
    // Ctrl S needs the full prompt. A failed read must leave search available for retry.
    await press('Control+s');
    const editor=page.getByRole('dialog',{name:'Save as prompt'});
    const problem=conversations.getByRole('alert').filter({hasText:'Fixture transcript unavailable'});
    await problem.or(editor).first().waitFor();
    assert(await problem.isVisible(),'a failed read silently opened the editor with the truncated search hit');
    assert(await conversations.getByRole('textbox').evaluate(el=>el===document.activeElement));
    await conversations.screenshot({path:out+'/prompt-error.png'});
    await page.setViewportSize({width:390,height:780});
    await conversations.screenshot({path:out+'/prompt-error-narrow.png'});
    await page.setViewportSize({width:1536,height:940});
    rejectPrompt=false;
    await press('Control+s');
    await editor.waitFor();
    assert.equal(await editor.getByLabel('Saved prompt text').inputValue(),'Review these changes and identify missing regression tests.');
    await press('Escape');
    await page.locator('main:focus').waitFor();
    await press('Control+p');
    // A slow reply must not reopen the editor over a different search.
    await conversations.getByRole('textbox').fill('review');
    await conversations.getByRole('button',{name:/Review these changes/}).waitFor();
    pendingPrompt = Promise.withResolvers();
    const requested = page.waitForRequest(r=>r.postDataJSON()?.args?.methodName?.endsWith('SessionsService.Get'));
    await press('Control+s');
    const request = await requested;
    await press('Tab');
    await input.waitFor();
    pendingPrompt.resolve();
    await (await request.response()).finished();
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    assert(!await editor.isVisible(),'a late transcript replaced the new search');
    assert(await input.evaluate(el=>el===document.activeElement));
    await press('Tab');
    await conversations.getByRole('textbox').fill('new search');await press('Enter');
    await conversations.waitFor();
    await press('Escape');
    await page.locator('main:focus').waitFor();
    for(const [width,height,scale] of [[1920,1080,1],[1366,768,1],[390,780,1.6],[812,375,1]]) {
      await page.setViewportSize({width,height});
      await page.evaluate(s=>document.documentElement.style.setProperty('--ui-scale',String(s)),scale);
      await open();
      const box=await dial.boundingBox();
      assert(box.x>=0 && box.y>=0 && box.x+box.width<=width+1 && box.y+box.height<=height+1);
      assert(await dial.evaluate(el=>el.scrollWidth<=el.clientWidth+1));
      await dial.screenshot({path:out+'/commands-'+width+'.png'});
      if (width <= 820 || height <= 470) {
        // The preview action is hidden here. Reverse Tab must wrap to the input.
        await dial.getByRole('button',{name:'Commands',exact:true}).focus();
        await press('Shift+Tab');
        assert(await input.evaluate(el=>el===document.activeElement), 'focus wraps past hidden preview');
      }
      await press('PageDown');await press('PageDown');
      await dial.locator('li.on[data-row="12"]').waitFor();
      await press('Escape');
    }
    await page.setViewportSize({width:1536,height:940});
    await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
    await open();await input.fill('bug_hunt.model');await press('Enter');
    const selector=page.getByRole('combobox',{name:'Bug hunt model',exact:true});
    await selector.waitFor();
    await page.screenshot({path:out+'/agents.png'});
    assert.deepEqual(actualWrites(),[]);
    // A focus refresh that began before a confirmed change may return last.
    delayRead = true;
    await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    const oldRead = await reading;
    await selector.click();await page.getByRole('option',{name:'local/second'}).click();
    await page.locator('.undo-toast').waitFor();
    assert.deepEqual(actualWrites(),[['SettingsService.Set','bug_hunt.model','local/second']]);
    await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    await page.waitForFunction(()=>JSON.parse(localStorage.getItem('hivemind.settings'))?.['bug_hunt.model']?.value==='local/second');
    release();
    await (await oldRead.response()).finished();
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    assert.match(await selector.innerText(), /local\/second/, 'old refresh reverted the saved model');
    for(const missing of [false,true]){
      if(missing) models=['local/first'];
      await main.focus();await press('Control+Space');await press('b');
      const hunt=page.getByRole('dialog',{name:'Bug hunt'});
      if(missing){
        await hunt.getByText(/Saved model local\/second is unavailable/).waitFor();
        await hunt.getByLabel('Repository',{exact:true}).fill('/work/repo');
        assert(await hunt.getByRole('button',{name:/Start bug hunt/}).isDisabled());
      }else await hunt.getByRole('combobox',{name:'Model',exact:true}).filter({hasText:'local/second'}).waitFor();
      await press('Escape');
    }
    assert(!calls.includes('HiveService.StartBugHunt'));
    const rail=page.getByRole('navigation',{name:'Setting groups'});
    await rail.getByRole('button',{name:'General',exact:true}).click();
    await rail.getByRole('switch',{name:'Only config.toml'}).click();
    const view=page.locator('[data-setting="views.order"]');
    await view.waitFor();
    assert(await view.getByRole('checkbox').first().isDisabled());
    assert.equal(await page.locator('[data-setting]').count(),2);
    await rail.getByRole('switch',{name:'Only config.toml'}).click();
    await rail.getByRole('button',{name:'Views',exact:true}).click();
    // A reset of this compound row must leave a hidden list in config.toml alone.
    values['views.order']={value:['sessions','overview'],source:'ui'};
    await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    const reset=view.getByRole('button',{name:'Reset Views',exact:true});
    await reset.click();
    await page.locator('.undo-toast').getByText('Views reset to default.').waitFor();
    assert.deepEqual(actualWrites().slice(1),[['SettingsService.Reset','views.order']]);
    values['views.order']={value:['sessions','overview'],source:'ui'};
    values['views.hidden']={value:['analytics'],source:'ui'};
    await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    await reset.click();
    await reset.waitFor({state:'detached'});
    await page.getByRole('button',{name:'Undo',exact:true}).click();
    await page.locator('.undo-toast').getByText('Undid Views.').waitFor();
    assert.deepEqual(actualWrites().slice(-4),[
      ['SettingsService.Reset','views.order'],['SettingsService.Reset','views.hidden'],
      ['SettingsService.Set','views.order',['sessions','overview']],['SettingsService.Set','views.hidden',['analytics']],
    ]);
    // A second choice must survive a focus refresh while the first save is in flight.
    models=['local/first','local/second','local/third'];
    await open();await input.fill('bug_hunt.model');await press('Enter');
    const firstSave = pauseModelSave();
    await selector.click();await page.getByRole('option',{name:'local/first'}).click();
    await firstSave.started;
    await selector.click();await page.getByRole('option',{name:'local/third'}).click();
    const refresh = page.waitForResponse(r => r.request().postDataJSON()?.args?.methodName?.endsWith('SettingsService.All'));
    await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    await (await refresh).finished();
    await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))));
    assert.match(await selector.innerText(), /local\/third/);
    assert.equal(actualWrites().at(-1)[2], 'local/first', 'a later save overtook the first');
    const lastSave = page.waitForResponse(r => r.request().postDataJSON()?.args?.args?.[1] === 'local/third');
    firstSave.release();
    await (await lastSave).finished();
    assert.equal(values['bug_hunt.model'].value,'local/third');
    await page.getByRole('button',{name:'Undo',exact:true}).click();
    await page.locator('.undo-toast').getByText(/Undid Bug hunt model/).waitFor();
    assert.equal(values['bug_hunt.model'].value,'local/first');
    // A rejected intermediate choice is never the Undo target. Opening
    // Bug hunt while the write is outstanding must wait for the final save.
    const failedSave = pauseModelSave();
    rejectModel = 'local/second';
    await selector.click();await page.getByRole('option',{name:'local/second'}).click();
    await failedSave.started;
    await selector.click();await page.getByRole('option',{name:'local/third'}).click();
    await main.focus();await press('Control+Space');await press('b');
    const hunt=page.getByRole('dialog',{name:'Bug hunt'});
    await hunt.getByText(/Reading models/).waitFor();
    failedSave.release();
    await hunt.getByRole('combobox',{name:'Model',exact:true}).filter({hasText:'local/third'}).waitFor();
    await press('Escape');
    await page.getByRole('button',{name:'Undo',exact:true}).click();
    await page.locator('.undo-toast').getByText(/Undid Bug hunt model/).waitFor();
    assert.equal(values['bug_hunt.model'].value,'local/first');
    // A failed final choice must roll the control back to the saved value.
    await selector.click();await page.getByRole('option',{name:'local/second'}).click();
    await page.locator('[data-setting="bug_hunt.model"]').getByText(/Not saved/).waitFor();
    assert.match(await selector.innerText(), /local\/first/);
    rejectModel = undefined;
    // Corrupt preferences require an explicit choice, including when
    // confirming the automatic option already displayed on the row.
    values['bug_hunt.model']={value:'',source:'default',invalid:true};
    await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    const warning = page.getByText(/The saved model could not be read/);
    await warning.waitFor();
    await page.locator('[data-setting="bug_hunt.model"]').screenshot({path:out+'/invalid-model.png'});
    await selector.click();await page.getByRole('option',{name:'First available local model'}).click();
    await warning.waitFor({state:'detached'});
    await page.waitForFunction(()=>JSON.parse(localStorage.getItem('hivemind.settings'))?.['bug_hunt.model']?.source==='ui');
    assert.deepEqual(values['bug_hunt.model'],{value:'',source:'ui'});
    console.log('PASS Commands and Settings, direct navigation, search, prompts, keyboard, partial errors, preferred model, missing model and overlapping saves.');
  }
  assert.deepEqual(errors,[]);
} catch(e) {
  console.error(errors);await page.screenshot({path:out+'/failure.png'});throw e;
} finally {await browser.close();await server.close()}
