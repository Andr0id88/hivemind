// Build first. Serves only this worktree's dist; all RPCs are fixtures.
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
// Keep rendered theme choices in sync with the actual backend schema.
const themeDefinition = ['SIDEBAR_THEME_REVIEW','SIDEBAR_LIVING_REVIEW','SIDEBAR_SETTINGS_REVIEW'].some(k=>process.env[k]==='1')
  ? JSON.parse(execFileSync('go',['run',fileURLToPath(new URL('./testdata/settings-schema.go',import.meta.url))],{encoding:'utf8'})).find(d=>d.key==='sidebar.theme')
  : undefined;
const dist = path.resolve(fileURLToPath(new URL('../dist/',import.meta.url)));
const output = process.env.SIDEBAR_REVIEW_DIR || '/tmp/hivemind-sidebar-app';
await fs.mkdir(output,{recursive:true});
const server = http.createServer(async (req,res) => {
  const file=path.resolve(dist, '.'+(req.url==='/'?'/index.html':req.url.split('?')[0]));
  if (!file.startsWith(dist+path.sep)) { res.writeHead(403).end(); return; }
  try { res.setHeader('Content-Type',file.endsWith('.js')?'text/javascript':file.endsWith('.css')?'text/css':file.endsWith('.webp')?'image/webp':file.endsWith('.webm')?'video/webm':file.endsWith('.png')?'image/png':file.endsWith('.svg')?'image/svg+xml':'text/html'); res.end(await fs.readFile(file)); }
  catch { res.writeHead(404).end(); }
});
await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
const browserHome=await fs.mkdtemp('/tmp/sidebar-app-browser-');
const browser = await chromium.launch({ executablePath:process.env.BROWSER_BIN||undefined,headless:true,args:['--no-sandbox'],env:{...process.env,HOME:browserHome,XDG_CONFIG_HOME:browserHome+'/config',XDG_CACHE_HOME:browserHome+'/cache'} });
const page = await browser.newPage({viewport:{width:1440,height:1100},reducedMotion:'reduce'});
await page.addInitScript(()=>{const request=window.requestAnimationFrame.bind(window);window.requestAnimationFrame=callback=>request(time=>callback(window.wireTestTime??time));});
const errors=[], calls=[];
page.on('pageerror',e=>errors.push(e.message));
const project='/work/platform/developer-experience-and-automation';
let atmosphere='live',selectionEffect='wire',sidebarTheme='leaves',sidebarAccent='theme',sidebarGlow='balanced',failSetting=false;
// Settings review: values and their sources beyond the base map, and every Set/Reset the app sent.
let settingsOverrides={},settingsCalls=[];
if(process.env.SIDEBAR_SETTINGS_REVIEW==='1')settingsOverrides={'ui.density':{value:'compact',source:'ui'},'defaults.agent':{value:'codex',source:'ui'},'terminal.font_size':{value:13,source:'ui'},'terminal.motion':{value:'off',source:'toml'}};
const settingsDefaultSource=k=>process.env.SIDEBAR_SETTINGS_REVIEW==='1'&&!k.startsWith('sidebar.')?'default':'ui';
let mode='pinned',scale=1,width=230,custom=false,missing=false,failInbox=false;
let providerScenario='',noLive=false;
let unlinkedOverview=false;
let inboxGate=null,releaseInbox=null,showFailedWork=false,failBoard=false,failTasks=false;
const now=new Date().toISOString(),reset=new Date(Date.now()+2*3600000).toISOString();
const agents=['claude','codex','copilot'].map((id,i)=>({id,name:['Claude','Codex','Copilot'][i],found:true,probed:true,binary:id,version:'fixture',plan:'',quotaFrom:'fixture',today:{tokens:100,cacheReadPct:0,sessions:1},skipped:0,
  windows:[{name:i===2?'premium':'5h',label:i===2?'premium':'5h',state:'live',usedPct:[42,28,71][i],used:0,limit:0,unlimited:false,observedAt:now,resetsAt:reset,pace:-1,forecast:{enough:false,perHour:0}}]}));
// Gemini review: a fourth agent with no limits to read, only today's turns.
if(process.env.SIDEBAR_GEMINI_REVIEW==='1')agents.push({id:'gemini',name:'Gemini',found:true,probed:true,binary:'agy',version:'fixture',plan:'',quotaFrom:'not available',quotaReason:'Gemini does not report limits locally',today:{tokens:100,cacheReadPct:0,sessions:1,turns:Number(process.env.SIDEBAR_GEMINI_TURNS||3)},skipped:0,windows:[]});
if(process.env.SIDEBAR_GEMINI_REVIEW==='1')agents.push({...agents[3],id:'opencode',name:'opencode',binary:'opencode',quotaReason:'opencode does not report limits locally'});
function providerAgents() {
  if (!providerScenario) return missing ? agents.map((a,i)=>({...a,windows:i===0?[{...a.windows[0],state:'reset'}]:i===1?null:a.windows,error:i===2?'Could not read provider':undefined})) : agents;
  return agents.map((agent,index)=>{
    const period=['5h','7d','premium'][index];
    const window={...agent.windows[0],name:period,label:period,usedPct:48,resetsAt:new Date(Date.now()+(6*24+8)*3600000).toISOString()};
    if(providerScenario==='quiet') window.state=index===1?'live':'reset';
    if(providerScenario==='stale') {window.state='stale';window.observedAt=new Date(Date.now()-90*60000).toISOString();}
    if(providerScenario==='unknown') {window.state='unknown';window.usedPct=-1;}
    if(providerScenario==='unlimited') {window.unlimited=true;window.state='reset';window.resetsAt=new Date(Date.now()-3*24*3600000).toISOString();}
    return {...agent,windows:[window],error:providerScenario==='error'?'Fixture provider read failed':undefined};
  });
}
const waiting=[{agent:'claude',session:'s1',project,title:'Review sidebar permission request',pid:1,state:'permission',since:now,exact:true,why:'Permission requested for a network check'},
  {agent:'codex',session:'s2',project,title:'Review completed project selector',pid:2,state:'idle',since:now,exact:true,why:'Turn completed'}];
if(process.env.SIDEBAR_OVERVIEW_REVIEW==='1'){
 waiting.forEach((item,i)=>Object.assign(item,{state:'working',exact:true,title:['Review session navigation','Verify terminal previews'][i],why:'Active process observed',pane:{id:`%${i+1}`,socket:'fixture',session:'fixture',window:`@${i+1}`}}));
 waiting.push({agent:'copilot',session:'s3',project:'/work/hivemind',title:'Check workspace layout',pid:3,state:'working',since:now,exact:true,why:'Active process observed',pane:{id:'%3',socket:'fixture',session:'fixture',window:'@3'}});
}
await page.route('**/wails/custom.js',route=>route.fulfill({status:200,contentType:'text/javascript',body:''}));
await page.route('**/wails/runtime',async route=>{
  const body=route.request().postDataJSON();
  const method=(body.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');
  calls.push(method); let result=null;
  switch(method) {
    case 'SessionsService.TerminalSnapshot': {const session=body.args.args[1];result={text:`${session==='s1'?'› Review the navigation changes':session==='s2'?'› Verify the terminal previews':'› Check narrow and wide layouts'}\n\n${Array.from({length:10},(_,i)=>`  ${i+1}  ${['Checking keyboard navigation','Checking preview selection','Checking responsive layout'][i%3]}`).join('\n')}\n\n✓ Checks passed\nReady for review`,columns:100,rows:24,capturedAt:now};break;}
    case 'SettingsService.All': result={values:Object.fromEntries(Object.entries({ 'startup.view':'terminals','sidebar.mode':mode,'sidebar.width':width,'ui.scale':scale,'ui.workspace_background':atmosphere,'sidebar.selection_effect':selectionEffect,'sidebar.theme':sidebarTheme,'sidebar.accent':sidebarAccent,'sidebar.glow':sidebarGlow,'terminal.background':'none','ui.motion':'reduce','views.order':custom?['brain','terminals','hive']:[],'views.hidden':custom?['analytics']:[] }).map(([k,value])=>[k,{value,source:settingsDefaultSource(k)}]).concat(Object.entries(settingsOverrides))),problems:[],path:'/fixture/config.toml'};break;
    case 'BoardService.Get':
      if(failBoard){await route.fulfill({status:500,body:'Fixture failed-work read error'});return;}
      result={started:false,concurrency:2,items:showFailedWork?[{id:'failed-record',prompt:'Recorded check failure',repo:project,agent:'codex',pinned:true,state:'failed',note:'Verification exited 1',created:now,updated:now}]:[]};break;
    case 'UpdateService.Status':result={version:'v0.19.0',phase:'idle',newer:false,dev:false,canRestart:true,pendingRestart:false,targets:[],replaced:[]};break;
    case 'SessionsService.LiveDiscovery':result={error:'',observedAt:now,stale:false,limited:unlinkedOverview};break;
    case 'SessionsService.UnlinkedTerminals':result=unlinkedOverview?[{id:'codex-pane-nine',agent:'codex',project,pane:{id:'%9',socket:'fixture',session:'fixture',window:'@9'}}]:[];break;
    case 'SessionsService.UnlinkedTerminalSnapshot':result={text:'› Verify terminal previews\n\nChecking the exact Codex pane\nConversation identity is independent of terminal identity.\n\n✓ Readable terminal capture\nReady for review',columns:100,rows:24,capturedAt:now};break;
    case 'SettingsService.Schema': result=process.env.SIDEBAR_LIVING_REVIEW==='1'||process.env.SIDEBAR_THEME_REVIEW==='1'||process.env.SIDEBAR_SETTINGS_REVIEW==='1'?[
      ...(process.env.SIDEBAR_SETTINGS_REVIEW==='1'?[
        {key:'startup.view',group:'Views',label:'Open at start',kind:'enum',default:'overview',choices:[{value:'overview',label:'Overview'},{value:'last',label:'Last view'}]},
        {key:'startup.recovery',group:'Startup',label:'Workspace recovery at startup',kind:'enum',default:'ask',choices:[{value:'ask',label:'Ask at startup'},{value:'automatic',label:'Resume automatically'},{value:'fresh',label:'Start fresh'}]},
        {key:'defaults.agent',group:'Agents',label:'Default agent',kind:'enum',default:'claude',choices:[{value:'claude',label:'Claude'},{value:'codex',label:'Codex'}]},
        {key:'ui.scale',group:'Appearance',label:'UI scale',help:'Text and controls throughout the app.',kind:'float',default:1,min:.8,max:1.6,step:.1},
        {key:'ui.density',group:'Appearance',label:'Density',help:'Spacing, apart from text size.',kind:'enum',default:'comfortable',choices:[{value:'compact',label:'Compact'},{value:'comfortable',label:'Comfortable'},{value:'roomy',label:'Roomy'}]},
        {key:'ui.reduce_motion',group:'Appearance',label:'Reduce motion',help:'No sliding or fading.',kind:'enum',default:'follow-os',choices:[{value:'follow-os',label:'Follow desktop'},{value:'on',label:'On'},{value:'off',label:'Off'}]},
        {key:'notify.waiting',group:'Notifications',label:'An agent waits for me',help:'Notify when an agent needs your attention.',kind:'bool',default:false},
        {key:'notify.task_done',group:'Notifications',label:'A headless run ended',kind:'bool',default:false},
        {key:'notify.when_focused',group:'Notifications',label:'Also while Hivemind has focus',kind:'bool',default:true},
        {key:'terminal.confirm_close',group:'Terminals',label:'Confirm before closing',kind:'enum',default:'running',choices:[{value:'running',label:'When busy'},{value:'always',label:'Always'},{value:'never',label:'Never'}]},
        {key:'terminal.font_size',group:'Terminals',label:'Font size',kind:'float',default:12,min:6,max:48,step:1},
        {key:'terminal.scrollback',group:'Terminals',label:'Scrollback',help:'Lines.',kind:'int',default:10000,min:0,max:1000000,step:1000},
        {key:'terminal.wallpaper_opacity',group:'Terminals',label:'Background opacity',kind:'float',default:.35,min:0,max:.8,step:.05},
        {key:'terminal.line_background_opacity',group:'Terminals',label:'Coloured line opacity',kind:'float',default:.45,min:.1,max:1,step:.05},
        {key:'terminal.motion',group:'Terminals',label:'Background animation',kind:'enum',default:'calm',choices:[{value:'calm',label:'Calm'},{value:'still',label:'Still'},{value:'off',label:'Off'}]},
        {key:'terminal.hive_logo',group:'Terminals',label:'Hivemind logo',kind:'bool',default:true},
        {key:'views.order',group:'Views',label:'Views',help:'Order and visibility.',kind:'list',default:[],choices:[{value:'board',label:'Board'},{value:'brain',label:'Knowledge'}]},
        {key:'views.hidden',group:'Views',label:'',kind:'list',default:[],noRow:true}
      ]:[]),
      themeDefinition,
      {key:'sidebar.accent',group:'Sidebar',label:'Accent colour',kind:'enum',default:'theme',choices:['theme','ice','cyan','gold','violet','green'].map(value=>({value,label:value==='theme'?'Theme default':value[0].toUpperCase()+value.slice(1)}))},
      {key:'sidebar.glow',group:'Sidebar',label:'Glow strength',kind:'enum',default:'balanced',choices:['subtle','balanced','vivid'].map(value=>({value,label:value[0].toUpperCase()+value.slice(1)}))}
    ]:[];break;
    case 'SettingsService.Set': {
      if(failSetting){await route.fulfill({status:500,body:'Fixture preference save failed'});return;}
      const [key,value]=body.args.args;settingsCalls.push(['Set',key,value]);settingsOverrides[key]={value,source:'ui'};if(key==='sidebar.theme')sidebarTheme=value;if(key==='sidebar.accent')sidebarAccent=value;if(key==='sidebar.glow')sidebarGlow=value;break;
    }
    case 'SettingsService.Reset': {const [key]=body.args.args;settingsCalls.push(['Reset',key]);settingsOverrides[key]={value:null,source:'default'};if(key==='sidebar.theme')sidebarTheme='leaves';if(key==='sidebar.accent')sidebarAccent='theme';if(key==='sidebar.glow')sidebarGlow='balanced';break;}

    case 'UserConfigService.Get': result={path:'/fixture/config.toml',keys:{'go.hive':['g z']}};break;
    case 'OverviewService.Get': case 'OverviewService.GetProject': result={generatedAt:now,lastScan:now,agents:providerAgents(),daily:[],recent:[],tapEnabled:true};break;
    case 'InboxService.Get':
      if(inboxGate) await inboxGate;
      if(failInbox){await route.fulfill({status:500,body:'Fixture read failure'});return;}
      result=noLive?[]:waiting;break;
    case 'SessionsService.Directories': result=[project,'/work/hivemind'];break;
    case 'TaskService.List':if(failTasks){await route.fulfill({status:500,body:'Fixture task read failure'});return;}result=[];break;
    case 'SessionsService.ProjectFavourites':case 'TerminalService.List':case 'ConflictService.Find':case 'HiveService.List':result=[];break;
    case 'TeamService.History':result={teams:[],warnings:[]};break;
    case 'RecoveryService.State':result={revision:'fixture',saved:'',ui:{project:'',active:'',tabs:[]},items:[],problem:'',decided:true,invalid:false};break;
    case 'RecoveryService.Current':result={tabs:[],ui:{project:'',active:'',tabs:[]}};break;
    case 'HiveService.Route':result={agent:'codex',why:'Fixture',candidates:[]};break;
  }
  await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
const base=`http://127.0.0.1:${server.address().port}/`;
const side=()=>page.getByRole('complementary',{name:mode==='pinned'?'Sidebar':'Expanded sidebar',exact:true});
async function load(){await page.goto(base);await page.getByRole('button',{name:/New terminal/}).first().waitFor();}
async function openOverlay(){
  await page.keyboard.press('Control+Shift+b');
  await page.getByRole('complementary',{name:'Expanded sidebar',exact:true}).waitFor();
  // Keyboard opening restores focus asynchronously. Wait for it before a
  // test moves focus elsewhere, otherwise the pending restoration wins.
  await page.waitForFunction(()=>document.activeElement===document.querySelector('.side.over .views [aria-current="page"]'));
}
async function check(name){
  const s=side();await s.waitFor();
  assert.equal(await page.evaluate(()=>Number(document.documentElement.style.getPropertyValue('--ui-scale'))),scale,'configured UI scale applied');
  assert.equal(await s.evaluate(el=>el.scrollWidth>el.clientWidth+1),false,`${name}: sidebar overflow`);
  const clipped=await s.locator('button').evaluateAll(els=>els.filter(el=>el.getClientRects().length&&el.scrollWidth>el.clientWidth+1).map(el=>el.textContent));
  assert.deepEqual(clipped,[],`${name}: clipped controls`);
  await page.screenshot({path:`${output}/${name}.png`,fullPage:true});
}
async function checkComposition(name, expectFigures = false) {
  const s=side();
  await s.locator('.navigation-stage').waitFor();
  await page.waitForTimeout(80);
  const geometry=await s.evaluate(el=>{
    const box=selector=>{const r=el.querySelector(selector).getBoundingClientRect();return {top:r.top,bottom:r.bottom,height:r.height,center:(r.top+r.bottom)/2};};
    return {stage:box('.navigation-stage'),nav:box('.views'),providers:box('.provider-section'),needs:box('.sidebar-needs'),
      figures:[...el.querySelectorAll('.figure-space')].map(n=>({visible:n.dataset.visible==='true',rendered:!!n.querySelector('canvas'),height:n.getBoundingClientRect().height,slotHeight:n.parentElement.getBoundingClientRect().height,hidden:n.getAttribute('aria-hidden'),focusables:n.querySelectorAll('button,a,input,[tabindex]').length})),
      routeOrder:[...el.querySelectorAll('.views .nm')].map(n=>n.textContent),
      overflow:el.querySelector('.views').scrollHeight>el.querySelector('.views').clientHeight+1};
  });
  assert.ok(Math.abs(geometry.stage.center-geometry.nav.center)<=1,`${name}: entire navigation centered together`);
  assert.ok(geometry.providers.bottom<=geometry.nav.top+1&&geometry.needs.top>=geometry.nav.bottom-1,`${name}: providers/routes/utilities retain logical order`);
  assert.equal(geometry.overflow,false,`${name}: routes do not disappear in an inner scroll region`);
  assert.equal(geometry.figures.length,2);
  assert.ok(geometry.figures.every(f=>f.hidden==='true'&&f.focusables===0),`${name}: decoration has no input or accessibility semantics`);
  assert.ok(geometry.figures.every(f=>f.rendered===f.visible),`${name}: collapsed artwork removes canvas layers from the DOM`);
  assert.ok(geometry.figures.every(f=>Math.abs(f.height-f.slotHeight)<=1),`${name}: artwork follows its actual grid slot height`);
  if(expectFigures)assert.ok(geometry.figures.every(f=>f.visible),`${name}: neural glass visible with room`);
  for(const [index,f] of geometry.figures.entries())if(f.height<64*scale)assert.equal(f.visible,false,`${name}: figure yields when its space is needed`);
  await fs.writeFile(`${output}/${name}-composition.json`,JSON.stringify(geometry,null,2));
  const marker=await s.locator('.views').evaluate(nav=>{
    const selected=nav.querySelector('[aria-current="page"]')?.getBoundingClientRect(),light=nav.querySelector('.sidebar-indicator')?.getBoundingClientRect();
    return selected&&light?Math.abs((selected.top+selected.bottom)/2-(light.top+light.bottom)/2):null;
  });
  assert.ok(marker!==null&&marker<=1,`${name}: selection marker stays attached to its actual row`);
}
// Each provider is one row shaped like a view entry: framed mark, name and
// state on one line, the value at the right edge, a hairline meter under the
// text. Period, reset and activity detail stay in the accessible name.
async function providerGeometry() {
  return side().locator('.provider').evaluateAll(rows=>rows.map(row=>{
    const box=element=>{if(!element)return null;const r=element.getBoundingClientRect();return {x:r.x,y:r.y,width:r.width,height:r.height,right:r.right,bottom:r.bottom};};
    const lines=element=>{if(!element)return null;const walker=document.createTreeWalker(element,NodeFilter.SHOW_TEXT);const rows=[];let text;while(text=walker.nextNode()){if(!text.textContent.trim())continue;const range=document.createRange();range.selectNodeContents(text);for(const r of range.getClientRects())if(r.width>0)rows.push(Math.round(r.y*2)/2);}return new Set(rows).size;};
    const name=row.querySelector('strong'),value=row.querySelector('.quota-value'),icon=row.querySelector('.agent-icon');
    return {label:row.getAttribute('aria-label'),text:row.textContent.replace(/\s+/g,' ').trim(),box:box(row),name:box(name),nameLines:lines(name),value:box(value),valueLines:lines(value),icon:box(icon),iconAgent:icon?.getAttribute('data-agent'),svgPaths:icon?.querySelectorAll('svg path,svg polygon,svg circle').length??0,framed:!!icon?.querySelector('.casing'),bar:box(row.querySelector('.quota-bar')),activity:row.querySelector('.provider-activity')?.textContent||''};
  }));
}
const rowHeight=()=>side().locator('.views .item').first().evaluate(el=>el.getBoundingClientRect().height);
async function checkProviderCards(name,baseline=false) {
  await side().locator('.provider').nth(2).waitFor();
  await side().getByRole('button',{name:/Codex: No live session/}).waitFor();
  await side().locator('.provider').first().scrollIntoViewIfNeeded();
  const geometry=await providerGeometry();
  await fs.writeFile(`${output}/${name}.json`,JSON.stringify(geometry,null,2));
  await check(name);
  if(baseline)return;
  const viewRow=await rowHeight();
  assert.equal(geometry.length,3,`${name}: all providers rendered`);
  const mid=b=>b.y+b.height/2;
  for(const [index,row] of geometry.entries()) {
    assert(row.box.height<=viewRow+2,`${name}: ${row.label} is one row like a view entry (${row.box.height} vs ${viewRow})`);
    assert.equal(row.nameLines,1,`${name}: one-line provider name`);
    assert.equal(row.valueLines,1,`${name}: one-line value`);
    assert(Math.abs(mid(row.name)-mid(row.value))<=2,`${name}: name and value share one text line`);
    assert(row.value.x>row.name.right&&row.value.right<=row.box.right+1,`${name}: value sits at the right edge`);
    assert(!/used|Resets|Last seen|Awaiting|account-wide/.test(row.text),`${name}: period and reset detail live in the label, not the row: ${row.text}`);
    assert.equal(row.iconAgent,['claude','codex','copilot'][index],`${name}: official mark for correct provider`);
    assert(row.icon&&Math.abs(row.icon.width-row.icon.height)<1&&row.icon.width>=16,`${name}: visible square icon area`);
    assert(row.svgPaths>0,`${name}: bundled official SVG shape rendered`);
    assert(row.framed,`${name}: provider mark sits in the same frame as the view icons`);
    assert.equal(row.activity,'',`${name}: quiet rows omit a state`);
    if(row.bar) {
      assert(row.bar.height<=3,`${name}: hairline meter`);
      assert(row.bar.x>=row.name.x-1,`${name}: meter starts at the text column, not under the mark`);
      assert(row.bar.y>=row.name.bottom-2&&row.bar.bottom<=row.box.bottom+1,`${name}: meter sits under the text inside the row`);
    }
  }
  const heights=geometry.map(row=>row.box.height);
  assert(Math.max(...heights)-Math.min(...heights)<=2,`${name}: mixed reset/live rows stay the same height: ${heights}`);
  assert.equal(geometry.filter(row=>row.bar).length,1,`${name}: only live numeric reading draws a meter`);
  assert.match(geometry[0].label,/5h.*reset/i);assert.match(geometry[1].label,/7d.*48% used.*6d 8h/i);assert.match(geometry[2].label,/premium.*reset/i);
}
async function checkProviderScenarios(baseline=false) {
  providerScenario='quiet';noLive=true;
  for(const [name,w,s,viewport] of [['providers-180',180,1,1440],['providers-230',230,1,1440],['providers-180-160',180,1.6,600],['providers-230-160',230,1.6,1280]]) {
    width=w;scale=s;await page.setViewportSize({width:viewport,height:1100});await load();await checkProviderCards(name,baseline);
  }
  if(!baseline) {
    width=230;scale=1;await page.setViewportSize({width:1440,height:1100});
    for(const state of ['stale','unknown','unlimited','error']) {
      providerScenario=state;await load();await side().locator('.provider').nth(2).waitFor();
      const cards=side().locator('.provider');const labels=await cards.evaluateAll(els=>els.map(el=>el.getAttribute('aria-label')));
      assert(labels.every(label=>state==='stale'?/last seen/i.test(label):state==='unknown'?/usage unknown/i.test(label):state==='unlimited'?/unlimited/i.test(label):/Usage unavailable/.test(label)),`${state}: meaning retained in accessible card`);
      assert.equal(await side().locator('.quota-bar:not(.unlimited)').count(),state==='stale'?3:0,`${state}: only numeric known quota draws a filling meter`);
      if(state==='unlimited') {
        assert.equal(await side().locator('.quota-bar.unlimited').count(),3,'unlimited rows keep a bar, drawn as a dotted hairline');
        assert.deepEqual(await side().locator('.quota-value').allTextContents(),['∞','∞','∞'],'a passed reset date does not turn unlimited into Reset');
        assert(labels.every(label=>!/reset/i.test(label)),'unlimited labels do not claim a reset');
      }
      if(state==='stale') {
        assert.equal(await side().locator('.quota-bar.stale').count(),3,'stale meters remain visibly labelled');
        assert.equal(await side().locator('.quota-bar i').evaluateAll(els=>new Set(els.map(el=>getComputedStyle(el).backgroundColor)).size),1,'usage meters use the same theme accent across providers');
      }
      await check(`providers-${state}`);
      if(state==='unlimited') {
        mode='rail';await load();await page.locator('.rail .ra').nth(2).waitFor();
        assert.equal(await page.locator('.rail .vbar.unlimited').count(),3,'the rail shows the same unlimited hairline');
        await openOverlay();await check('rail-unlimited');await page.keyboard.press('Escape');mode='pinned';
      }
    }
  }
  providerScenario='';noLive=false;width=230;scale=1;await page.setViewportSize({width:1440,height:1100});
}
async function checkAttentionPopup(name){
  const popup=page.getByRole('menu');
  const bounds=await popup.boundingBox(),viewport=page.viewportSize();
  assert(bounds.x>=0&&bounds.x+bounds.width<=viewport.width+1,`${name}: attention popup fits viewport`);
  assert.equal(await popup.evaluate(el=>el.scrollWidth>el.clientWidth+1),false,`${name}: attention text wraps without horizontal overflow`);
  await page.screenshot({path:`${output}/${name}.png`,fullPage:true});
}
try {
  if(process.env.SIDEBAR_SETTINGS_REVIEW==='1'){
    sidebarTheme='orion';await page.setViewportSize({width:1920,height:1200});await load();await side().getByRole('button',{name:'Settings',exact:true}).click();
    await page.getByRole('region',{name:'Startup settings',exact:true}).waitFor();
    const groups=page.getByRole('navigation',{name:'Setting groups'});
    const rail=name=>groups.getByRole('button',{name,exact:true});
    await page.screenshot({path:`${output}/settings-general.png`,fullPage:true});
    // Rail: changed counts per category and a lock where config.toml pins a value.
    assert.match(await rail('Terminals').innerText(),/1/,'Terminals rail shows one changed setting');
    assert.match(await rail('Appearance').innerText(),/1/,'Appearance rail shows one changed setting');
    assert.equal(await rail('Terminals').locator('.lock').count(),1,'Terminals rail is marked as pinned by config.toml');
    assert.equal(await rail('Notifications').locator('.n').count(),0,'unchanged category shows no count');
    assert.equal(await rail('Terminals').getAttribute('aria-describedby')&&await page.locator('#'+await rail('Terminals').getAttribute('aria-describedby')).textContent(),'1 changed, set in config.toml','rail count and lock are announced');
    // General: Changed from default, no duplicate routes.
    const changedCard=page.getByRole('region',{name:'Changed from default settings',exact:true});
    for(const t of ['Density','Comfortable','Compact','Default agent','Font size'])await changedCard.getByText(t,{exact:true}).first().waitFor();
    assert.equal(await page.getByRole('button',{name:/Copy preferences/}).count(),0,'Copy preferences duplicate is gone');
    assert.equal(await page.getByRole('region',{name:'Workspace settings',exact:true}).count(),0,'link-only Workspace card is gone');
    await changedCard.getByRole('button',{name:'Reset Density',exact:true}).click();
    await page.waitForFunction(()=>![...document.querySelectorAll('[aria-label="Changed from default settings"] *')].some(e=>e.textContent==='Density'));
    assert(settingsCalls.some(c=>c[0]==='Reset'&&c[1]==='ui.density'),'Changed card resets the real setting');
    const toggle=page.getByRole('switch',{name:'An agent waits for me',exact:true});await toggle.focus();await page.keyboard.press('Space');assert.equal(await toggle.isChecked(),true,'keyboard changes the real boolean setting');
    const search=page.getByRole('textbox',{name:'Find a setting'});await search.fill('nonexistent setting fixture');await page.getByText('No matching settings',{exact:true}).waitFor();await search.fill('sidebar');await page.getByRole('group',{name:'Sidebar theme',exact:true}).waitFor();
    assert.equal(await page.getByRole('region',{name:'Startup settings',exact:true}).count(),0,'search replaces the landing cards');
    await rail('Sidebar').click();await page.getByRole('group',{name:'Sidebar theme',exact:true}).waitFor();await page.screenshot({path:`${output}/settings-sidebar.png`,fullPage:true});
    // Search: grouped results, literal highlights, arrow keys between rows, Enter opens the row in its category, Esc clears.
    assert.match(await search.getAttribute('placeholder'),/TOML keys/,'search mentions TOML keys');
    await search.fill('');await page.locator('.search-box kbd').getByText('/',{exact:true}).waitFor();
    await search.fill('opacity');await page.getByText('2 settings in 1 category',{exact:true}).waitFor();
    assert(await page.locator('.rows mark').filter({hasText:/^opacity$/}).count()>=2,'matches are highlighted');
    await page.getByRole('region',{name:'Terminals, Background settings',exact:true}).waitFor();
    await page.screenshot({path:`${output}/settings-search.png`});
    await search.focus();await page.keyboard.press('ArrowDown');
    await page.waitForFunction(()=>document.activeElement?.dataset?.setting==='terminal.wallpaper_opacity');
    await page.keyboard.press('ArrowDown');await page.waitForFunction(()=>document.activeElement?.dataset?.setting==='terminal.line_background_opacity');
    await page.keyboard.press('ArrowUp');await page.keyboard.press('ArrowUp');await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Find a setting');
    await page.keyboard.press('ArrowDown');await page.keyboard.press('ArrowDown');await page.keyboard.press('Enter');
    await page.waitForFunction(()=>document.activeElement?.dataset?.setting==='terminal.line_background_opacity');
    assert.equal(await search.inputValue(),'','Enter clears the search');
    assert.equal(await rail('Terminals').getAttribute('aria-current'),'page','Enter opens the row in its category');
    await search.fill('opacity');await search.focus();await page.keyboard.press('ArrowDown');await page.waitForFunction(()=>!!document.activeElement?.dataset?.setting);await page.keyboard.press('Escape');
    assert.equal(await search.inputValue(),'','Esc on a result row clears the search');
    assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Find a setting','Esc on a result row returns to the search');
    await search.fill('font');await search.focus();await page.keyboard.press('Escape');
    assert.equal(await search.inputValue(),'','Esc clears the search');
    assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Find a setting','Esc keeps focus in the search');
    await search.fill('<b>(');await page.getByText('No matching settings',{exact:true}).waitFor();
    assert.equal(await page.locator('.rows b').count(),0,'a search never injects markup');
    await search.fill('');await page.locator('main').focus();await page.keyboard.press('/');
    assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Find a setting','/ focuses the settings search');
    await search.fill('');
    // Undo: a toast after each saved change, Undo button and u; never after a failed save; refuses rows now pinned by config.toml.
    await rail('General').click();
    const toast=page.locator('.undo-toast');
    const density=page.getByRole('group',{name:'Density',exact:true});
    await density.getByRole('button',{name:'Roomy',exact:true}).focus();await page.keyboard.press('Enter');
    await toast.getByText('Density set to Roomy.',{exact:true}).waitFor();
    assert.equal(await toast.getAttribute('role'),'status','the toast is announced');
    await toast.getByRole('button',{name:'Undo',exact:true}).waitFor();
    await page.keyboard.press('Escape');
    let before=settingsCalls.length;await page.keyboard.press('u');
    await toast.getByText('Undid Density.',{exact:true}).waitFor();
    assert.deepEqual(settingsCalls.slice(before),[['Reset','ui.density']],'u takes the change back to the former default');
    await toast.waitFor({state:'detached',timeout:7000});
    await density.getByRole('button',{name:'Compact',exact:true}).click();await toast.getByText('Density set to Compact.',{exact:true}).waitFor();
    before=settingsCalls.length;await toast.getByRole('button',{name:'Undo',exact:true}).click();await toast.getByText('Undid Density.',{exact:true}).waitFor();
    assert.deepEqual(settingsCalls.slice(before),[['Reset','ui.density']],'the Undo button does the same');
    await toast.waitFor({state:'detached',timeout:7000});
    failSetting=true;await density.getByRole('button',{name:'Roomy',exact:true}).click();await page.getByText(/Not saved:/).first().waitFor();failSetting=false;
    await page.waitForTimeout(300);assert.equal(await toast.count(),0,'a failed save offers no undo');
    await density.getByRole('button',{name:'Compact',exact:true}).click();await toast.getByText('Density set to Compact.',{exact:true}).waitFor();
    settingsOverrides['ui.density']={value:'compact',source:'toml'};await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    await page.locator('[data-setting="ui.density"]').getByText('Set in config.toml',{exact:true}).waitFor();
    before=settingsCalls.length;await page.locator('main').focus();await page.keyboard.press('u');
    await toast.getByText('Cannot undo: Density is set in config.toml.',{exact:true}).waitFor();
    assert.equal(settingsCalls.length,before,'undo never writes a value config.toml now sets');
    settingsOverrides['ui.density']={value:'compact',source:'ui'};await page.evaluate(()=>window.dispatchEvent(new Event('focus')));
    await search.focus();before=settingsCalls.length;await page.keyboard.type('u');
    assert.equal(await search.inputValue(),'u','u types into the search field');assert.equal(settingsCalls.length,before,'u in a text field does not undo');
    await search.fill('');await page.screenshot({path:`${output}/settings-undo.png`});
    await rail('General').click();await page.getByRole('button',{name:/Saved workspace/}).click();await page.getByRole('dialog',{name:'Workspace recovery',exact:true}).waitFor();await page.waitForFunction(()=>document.querySelector('[role=dialog]')?.contains(document.activeElement));await page.keyboard.press('Escape');await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'Workspace recovery',exact:true}).waitFor({state:'detached'});
    await page.getByRole('button',{name:/All appearance settings/}).focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='Appearance');
    // Category page: section chips, Reset Terminals… confirmation, pinned row.
    await page.setViewportSize({width:1920,height:640});await rail('Terminals').click();
    const chips=page.getByRole('navigation',{name:'Sections',exact:true});
    for(const t of ['Text and history','Background','Coloured lines','Hive art'])await chips.getByRole('button',{name:t,exact:true}).waitFor();
    await chips.getByRole('button',{name:'Hive art',exact:true}).click();
    // The chip brings its card to the top, or as far as the page scrolls with the card in view.
    await page.waitForFunction(()=>{const c=document.querySelector('[aria-label="Hive art settings"]'),p=document.querySelector('.settings-page');if(!c||!p)return false;const r=c.getBoundingClientRect(),q=p.getBoundingClientRect(),d=r.top-q.top,end=p.scrollTop+p.clientHeight>=p.scrollHeight-1;return (d>=0&&d<=200)||(end&&p.scrollTop>0&&r.top>=q.top&&r.top<q.bottom);});
    await page.screenshot({path:`${output}/settings-terminal.png`});
    const resets=settingsCalls.filter(c=>c[0]==='Reset').length;
    await page.getByRole('button',{name:'Reset Terminals…',exact:true}).click();await page.getByRole('dialog').waitFor();
    await page.waitForFunction(()=>document.activeElement?.textContent?.trim()==='Cancel');
    await page.keyboard.press('Escape');await page.getByRole('dialog').waitFor({state:'detached'});
    assert.equal(settingsCalls.filter(c=>c[0]==='Reset').length,resets,'cancelled group reset writes nothing');
    const pinnedRow=page.locator('[data-setting="terminal.motion"]');
    await pinnedRow.getByText('Set in config.toml',{exact:true}).waitFor();await pinnedRow.getByRole('button',{name:'Open config.toml',exact:true}).waitFor();
    assert(await pinnedRow.locator('[disabled]').count()>0,'pinned row control is disabled');
    // Sticky footer never covers the last row.
    await page.setViewportSize({width:1920,height:1000});
    await page.evaluate(()=>{const p=document.querySelector('.settings-page');p.scrollTop=p.scrollHeight;});
    const lastBottom=await page.locator('[data-setting]').last().evaluate(e=>e.getBoundingClientRect().bottom),footTop=await page.locator('footer.toml').evaluate(e=>e.getBoundingClientRect().top);
    assert(lastBottom<=footTop,`last row (${lastBottom}) clears the sticky footer (${footTop})`);
    // Only changed: an unchanged category explains itself and offers the way back.
    await rail('Views').click();await page.getByRole('switch',{name:'Only changed',exact:true}).click();
    await page.getByText('No changed settings',{exact:true}).waitFor();await page.getByRole('button',{name:'Show all settings',exact:true}).click();
    assert.equal(await page.getByRole('switch',{name:'Only changed',exact:true}).isChecked(),false,'Show all settings turns the filter off');
    // Finding 1: Only changed on General lists the changes instead of claiming there are none.
    await page.setViewportSize({width:1920,height:1200});await rail('General').click();
    await page.getByRole('switch',{name:'Only changed',exact:true}).click();
    await page.locator('[data-setting="defaults.agent"]').waitFor();
    assert.equal(await page.getByText('No changed settings',{exact:true}).count(),0,'General with Only changed shows the changes');
    await page.getByRole('switch',{name:'Only changed',exact:true}).click();
    // Finding 4: a hidden-view change counts on the rail and has a readable toast; Finding 6: reset keeps focus on the row.
    await rail('Views').click();
    await page.locator('[data-setting="views.order"]').getByRole('checkbox',{name:'Board'}).uncheck();
    await page.locator('.undo-toast').getByText('Views changed.',{exact:true}).waitFor();
    await page.waitForFunction(()=>document.getElementById('rail-about-Views')?.textContent==='1 changed');
    await page.getByRole('button',{name:'Reset Views',exact:true}).click();
    await page.waitForFunction(()=>document.activeElement?.dataset?.setting==='views.order');
    await page.locator('.undo-toast').waitFor({state:'detached',timeout:7000});
    // Finding 3: the toast never covers the row just changed at the end of a category.
    await page.setViewportSize({width:1920,height:1000});await rail('Terminals').click();
    await page.evaluate(()=>{const p=document.querySelector('.settings-page');p.scrollTop=p.scrollHeight;});
    await page.locator('[data-setting="terminal.confirm_close"]').getByRole('button',{name:'Always',exact:true}).click();
    await page.locator('.undo-toast').waitFor();
    await page.evaluate(()=>{const p=document.querySelector('.settings-page');p.scrollTop=p.scrollHeight;});
    const lastRow=await page.locator('[data-setting]').last().evaluate(e=>e.getBoundingClientRect().bottom),toastTop=await page.locator('.undo-toast').evaluate(e=>e.getBoundingClientRect().top);
    assert(lastRow<=toastTop,`last row (${lastRow}) clears the undo toast (${toastTop})`);
    // Finding 2: leaving Settings ends the undo window; u later does nothing.
    await side().getByRole('button',{name:/Overview/}).first().click();await page.waitForTimeout(6500);
    await side().getByRole('button',{name:'Settings',exact:true}).click();await rail('General').waitFor();
    let stale=settingsCalls.length;await page.locator('main').focus();await page.keyboard.press('u');await page.waitForTimeout(300);
    assert.equal(settingsCalls.length,stale,'u after leaving Settings does not undo an old change');
    await page.setViewportSize({width:1920,height:1200});await rail('General').click();
    for(const w of [1100,390]){await page.setViewportSize({width:w,height:1000});if(w===390){mode='rail';scale=1.6;await load();await openOverlay();await side().getByRole('button',{name:'Settings',exact:true}).click();}await page.screenshot({path:`${output}/settings-${w}.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'settings fits narrow and scaled layouts');}
    assert.deepEqual(errors,[]);console.log('PASS Settings General/cards, rail counts, changed card, chips, group reset, pinned row, footer, only changed, search, keyboard save, recovery action and responsive layouts. '+output);
  }else if(process.env.SIDEBAR_OVERVIEW_REVIEW==='1'){
    sidebarTheme='orion';await page.setViewportSize({width:1920,height:1200});await load();
    await side().getByRole('button',{name:/Overview/}).first().click();
    const cards=page.locator('.grid.list>li');
    await cards.first().locator('.screen pre').waitFor();
    assert.equal(await cards.count(),3);
    await page.mouse.move(1200,10);
    for(const [width,height] of [[3408,1380],[1920,1080],[1440,900]]){
      await page.setViewportSize({width,height});
      await cards.nth(1).locator('.screen pre').waitFor();
      const rows=await cards.evaluateAll(nodes=>nodes.map(node=>{
        const row=node.getBoundingClientRect(),identity=node.querySelector('.identity');
        return {x:row.x,y:row.y,bottom:row.bottom,preview:node.querySelector('.screen').getBoundingClientRect().height,
          overflow:identity.scrollWidth-identity.clientWidth};
      }));
      assert(rows[0].preview<=height/3,'a single preview should leave room for other sessions at '+width);
      assert(rows[1].y+60<=height,'the next session is identifiable without scrolling at '+width);
      assert(rows.every(row=>row.overflow<=1),'long project names stay within the summary at '+width);
      if(width===3408){
        assert(rows[1].x>rows[0].x && rows[1].y===rows[0].y,'wide lists show sessions side by side');
        assert(rows[2].bottom<=height,'both rows fit on the wide display');
      }
      await page.screenshot({path:`${output}/overview-${width}.png`});
    }
    await page.setViewportSize({width:1920,height:1200});
    await page.getByRole('button',{name:'Focus',exact:true}).click();
    await page.locator('.inspector .screen pre').waitFor();
    assert((await page.locator('.inspector .screen').boundingBox()).height>400,'Focus still offers a larger preview');
    await page.getByRole('button',{name:'List',exact:true}).click();
    await cards.first().locator('.screen pre').waitFor();
    await page.screenshot({path:`${output}/overview-with-orion.png`,fullPage:true});
    const summary=await cards.first().locator('.session-summary').boundingBox();
    const capture=await cards.first().locator('.session-capture').boundingBox();
    assert(capture.x>summary.x+summary.width,'compiled app shows summary beside capture');
    settingsOverrides['ui.density']={value:'roomy',source:'ui'};
    scale=1.6;await load();await side().getByRole('button',{name:/Overview/}).first().click();
    await cards.first().locator('.screen pre').waitFor();
    for(const width of [3408,1200,390]){
      await page.setViewportSize({width,height:1380});
      // At 390px the pinned sidebar becomes a rail on the resize event.
      // Measuring before that transition gives the session cards zero width.
      if(width===390) await page.locator('aside.rail').waitFor();
      assert(await cards.locator('.identity').evaluateAll(nodes=>nodes.every(node=>node.scrollWidth<=node.clientWidth+1)),
        'session labels fit at 160% UI scale and width '+width);
      const actions=page.locator('.quick-actions');
      assert(await actions.evaluate(el=>el.scrollWidth<=el.clientWidth+1&&[...el.children].every(b=>b.scrollWidth<=b.clientWidth+1)),
        'workspace actions fit at 160% UI scale and width '+width);
      if(width===3408){
        const last=await cards.last().boundingBox(),footer=await page.locator('footer.status').boundingBox();
        assert(last.y+last.height<=footer.y,'Roomy at 160% keeps both rows above the status bar');
      }
      await page.screenshot({path:`${output}/overview-scaled-${width}.png`});
    }
    await page.setViewportSize({width:1920,height:1200});
    delete settingsOverrides['ui.density'];
    scale=1;sidebarTheme='circuit';await load();await side().getByRole('button',{name:/Overview/}).first().click();await page.locator('.grid.list .screen pre').first().waitFor();await page.screenshot({path:`${output}/overview-with-circuit.png`,fullPage:true});
    await page.locator('.heading').getByRole('button',{name:'New terminal',exact:true}).click();await page.getByRole('dialog').waitFor();assert(!calls.some(m=>/Launch|OpenWorkspace|Execute/.test(m)),'opening the quick action does not launch anything');
    unlinkedOverview=true;delete waiting[1].pane;waiting[1].discovery='codex-daemon';await load();await side().getByRole('button',{name:/Overview/}).first().click();
    const physical=page.getByRole('region',{name:'Terminals without a conversation link'}),conversation=page.getByRole('region',{name:'Conversations without a terminal link'});
    await physical.locator('.screen pre').waitFor();await conversation.getByRole('button',{name:'Open session',exact:true}).waitFor();
    assert.equal(await cards.count(),2,'unmapped conversation leaves the terminal card list');
    assert.equal(await conversation.locator('[data-terminal-thumbnail]').count(),0,'no invented terminal mapping');
    assert((await conversation.boundingBox()).height<180,'unmapped conversation is compact');
    const physicalHeight=(await physical.locator('.screen').boundingBox()).height;
    assert(physicalHeight>=250 && physicalHeight<=400,'unlinked terminals use the same compact preview size');
    await conversation.getByText('Activity details',{exact:true}).click();await conversation.getByText('Active process observed',{exact:true}).waitFor();await conversation.getByText('Activity details',{exact:true}).click();
    await page.screenshot({path:`${output}/overview-unlinked-codex.png`,fullPage:true});
    await page.setViewportSize({width:390,height:844});await page.locator('aside.rail').waitFor();await page.screenshot({path:`${output}/overview-narrow.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'Overview fits a narrow window');
    await page.setViewportSize({width:3408,height:1380});
    unlinkedOverview=false;
    sidebarTheme='tidal';width=180;settingsOverrides['ui.density']={value:'roomy',source:'ui'};
    waiting[0].state='permission';waiting[0].why='Review the requested operation';
    await load();await side().getByRole('button',{name:/Overview/}).first().click();
    const request=page.locator('.next-action'),first=cards.first();
    await first.locator('.screen pre').waitFor();
    const actionBox=await request.getByRole('button',{name:'Open terminal',exact:true}).boundingBox();
    const textBox=await request.locator('.task-name').evaluate(node=>{
      const range=document.createRange();range.selectNodeContents(node);return range.getBoundingClientRect().right;
    });
    assert(actionBox.x-textBox<120,'the action stays next to its request on a wide display');
    const task=await first.locator('h4').boundingBox(),projectBox=await first.locator('.project').boundingBox();
    assert(task.y<projectBox.y,'the session title leads the project');
    assert(await first.evaluate(el=>parseFloat(getComputedStyle(el.querySelector('h4')).fontSize)>parseFloat(getComputedStyle(el.querySelector('strong')).fontSize)),'task title stands out from agent name');
    await page.screenshot({path:output+'/overview-request.png'});
    const oc={...agents[2],id:'opencode',name:'OpenCode',windows:[],quotaReason:'opencode does not report limits locally',today:{turns:24}};
    agents.push(oc);
    const provider=side().getByRole('button',{name:/^opencode:/});
    for(const [status,props] of [['24×',{}],['Checking…',{probed:false}],['Unavailable',{probed:true,error:'Read failed'}]]){
      Object.assign(oc,props);await load();
      await provider.getByText(status,{exact:true}).waitFor();
      const fits=await provider.evaluate(row=>{
        const name=row.querySelector('strong').getBoundingClientRect(),value=row.querySelector('.quota-value').getBoundingClientRect();
        return {clipped:name.right>row.querySelector('.nm').getBoundingClientRect().right+1,stacked:value.top>=name.bottom,
          overflows:row.scrollWidth>row.clientWidth+1};
      });
      assert.deepEqual(fits,{clipped:false,stacked:status!=='24×',overflows:false},'narrow sidebar preserves name and '+status);
    }
    assert.match(await provider.getAttribute('aria-label'),/Usage unavailable/);
    await side().locator('.provider-section').screenshot({path:output+'/provider-error.png'});
    assert.deepEqual(errors,[]);console.log('PASS compiled Overview list, terminal snapshots, sidebar themes and quick action dialog. '+output);
  } else if(process.env.SIDEBAR_LIVING_REVIEW==='1') {
    noLive=true;
    const {reviewLivingSidebar}=await import('./sidebar-living.browser.mjs');
    await reviewLivingSidebar({page,side,load,openOverlay,output,getTheme:()=>sidebarTheme,configure:options=>{
      if('theme' in options)sidebarTheme=options.theme;if('mode' in options)mode=options.mode;
      if('width' in options)width=options.width;if('scale' in options)scale=options.scale;
      if('atmosphere' in options)atmosphere=options.atmosphere;if('custom' in options)custom=options.custom;
      if('accent' in options)sidebarAccent=options.accent;if('glow' in options)sidebarGlow=options.glow;
      if('fail' in options)failSetting=options.fail;
    }});
    assert.deepEqual(errors,[]);
  } else if(process.env.SIDEBAR_GEMINI_REVIEW==='1') {
    // Five agents at the narrowest and default widths, unscaled and at 160 %:
    // Gemini's row keeps its name and turn count on one line, at the right
    // edge. The count is compact, "3×" or "99+": "128 today" overlaps the
    // name at 180 px, so the words live in the title and the accessible name.
    for(const [name,w,s,viewport] of [['gemini-180',180,1,1440],['gemini-230',230,1,1440],['gemini-180-160',180,1.6,600],['gemini-230-160',230,1.6,1280]]) {
      width=w;scale=s;await page.setViewportSize({width:viewport,height:1100});await load();
      await side().locator('.provider').nth(3).waitFor();await side().getByRole('button',{name:/^Gemini: /}).waitFor();
      const geometry=await providerGeometry();
      await fs.writeFile(`${output}/${name}.json`,JSON.stringify(geometry,null,2));
      await check(name);await side().screenshot({path:`${output}/${name}-sidebar.png`});
      assert.deepEqual(geometry.map(r=>r.iconAgent),['claude','codex','copilot','gemini','opencode'],`${name}: all agents in order`);
      const oc=geometry[4];
      assert.equal(oc.bar,null);assert.match(oc.label,/opencode does not report limits locally/);
      assert(oc.value.x>oc.name.right&&oc.value.right<=oc.box.right+1,`${name}: OpenCode row fits`);
      const g=geometry[3],mid=b=>b.y+b.height/2;
      assert.equal(g.nameLines,1,`${name}: one-line Gemini name`);assert.equal(g.valueLines,1,`${name}: one-line Gemini value`);
      assert(Math.abs(mid(g.name)-mid(g.value))<=2,`${name}: name and value share one line`);
      assert(g.value.x>g.name.right&&g.value.right<=g.box.right+1,`${name}: value at the right edge, apart from the name`);
      assert.match(g.text,/^Gemini\s*(\d{1,2}×|99\+)$/,`${name}: the compact count: ${g.text}`);
      assert(g.svgPaths>0&&g.framed,`${name}: Gemini mark rendered in its frame`);
      assert.equal(g.bar,null,`${name}: no quota bar for Gemini`);
      assert.match(g.label,/Gemini does not report limits locally/,`${name}: the reason is in the accessible name`);
      assert.equal(await side().locator('.provider').nth(3).locator('.quota-value').getAttribute('title'),`${process.env.SIDEBAR_GEMINI_TURNS||3} turns today`.replace(/^1 turns/,'1 turn'),`${name}: the title says what it counts`);
    }
    assert.deepEqual(errors,[]);console.log('PASS sidebar with Gemini and OpenCode: five agents, one-line Gemini row with its turn count, no bar, at 180/230 px and 100/160 %.',output);
  } else if(process.env.SIDEBAR_THEME_REVIEW==='1') {
    noLive=true;
    const themes=themeDefinition.choices.map(c=>c.value);
    assert.deepEqual(themes,['leaves','orion','industrial','aurora','circuit','wall','living','iris','vault','tidal','scale']);
    for(const theme of themes){
      sidebarTheme=theme;await load();await page.waitForTimeout(160);
      assert.equal(await side().getAttribute('data-sidebar-theme'),theme);
      { const stage=await side().locator('.navigation-stage').boundingBox(),menu=await side().locator('.views').boundingBox();const above=menu.y-stage.y,below=stage.y+stage.height-menu.y-menu.height;
        assert(Math.abs(above-below)<=2,`${theme}: menu is centred between agents and utilities (${Math.round(above)} above, ${Math.round(below)} below)`); }
      assert.equal(await side().evaluate(el=>el.scrollWidth>el.clientWidth+1),false,theme+': no horizontal clipping');
      assert.equal(await side().locator('.views button').count(),6);
      assert.equal(await side().locator('[data-sidebar-art]').count(),theme==='leaves'?0:1);
      assert.equal(await side().locator('.neural-scene').count(),theme==='leaves'?2:0,'only the selected theme artwork is mounted');
      // Scene themes: one full-height picture behind the plain Glass Leaves styling, no wire, no seam line.
      const scene=['wall','living','iris','vault','tidal','scale'].includes(theme);
      assert.equal(await side().getAttribute('data-sidebar-material'),scene||theme==='leaves'?null:'',theme+': material marker only on material themes');
      if(scene){
        assert.equal(await side().locator('.neural-wire-base').count(),0,theme+': no neural wire behind the menu');
        assert.equal(await side().evaluate(el=>getComputedStyle(el).borderRightColor),'rgba(0, 0, 0, 0)',theme+': no seam line against the terminal');
        const art=await side().locator('[data-sidebar-art]').boundingBox(),box=await side().boundingBox();
        assert(Math.abs(art.y-box.y)<1&&Math.abs(art.height-box.height)<2,theme+': picture fills the whole sidebar height');
      }
      const screenshot=await side().screenshot({path:`${output}/theme-${theme}.png`});assert(screenshot.length>1000);
      if(theme!=='leaves') {
        const art=await side().locator('[data-sidebar-art]').boundingBox(), menu=await side().locator('.views').boundingBox();
        assert(art.y<=menu.y && art.y+art.height>menu.y+menu.height,theme+': artwork belongs to the navigation surface');
        width=280;await page.setViewportSize({width:1440,height:900});await load();await page.waitForTimeout(160);
        await side().screenshot({path:`${output}/reference-${theme}.png`});
        width=180;scale=1.6;await page.setViewportSize({width:900,height:740});await load();await check(theme+'-compact');
        if(theme==='industrial'){
          const frame=await side().locator('.material-frame').boundingBox(),footer=await side().locator('.update-footer').boundingBox();assert(frame.y+frame.height>=footer.y+footer.height,'material frame encloses the entire scroll content, never crossing menu items');
          assert.equal(await side().locator('.material-frame').evaluate(el=>getComputedStyle(el).pointerEvents),'none','material frame does not intercept controls');
        }
        assert.equal(await side().locator('.views').evaluate(el=>el.scrollHeight>el.clientHeight+1),false,theme+': compact navigation stays usable');
        width=230;scale=1;await page.setViewportSize({width:1440,height:1100});
      }
    }
    sidebarTheme='wall';atmosphere='off';await load();await page.waitForTimeout(160);
    assert.equal(await side().locator('[data-sidebar-art]').count(),0,'Workspace atmosphere Off hides scene art');atmosphere='live';
    sidebarTheme='circuit';custom=true;await load();await page.waitForTimeout(160);
    const customRows=await side().locator('.views button').evaluateAll(nodes=>nodes.map(n=>n.getAttribute('aria-label')||n.textContent.trim()));
    assert.match(customRows[0],/Knowledge/);
    assert.equal(customRows[customRows.findIndex(title=>title.includes('Terminals'))+1],'Browse previews');
    custom=false;
    sidebarTheme='circuit';width=180;scale=1.6;await page.setViewportSize({width:900,height:740});await load();await check('circuit-short-160');
    assert.equal(await side().locator('.views').evaluate(el=>el.scrollHeight>el.clientHeight+1),false,'themes spend decorative space before clipping navigation');
    mode='rail';await load();assert.equal(await page.locator('.rail').getAttribute('data-sidebar-theme'),'circuit');await openOverlay();await check('circuit-rail-expanded');
    mode='autohide';await load();await openOverlay();await check('circuit-autohide');
    mode='pinned';scale=1;width=230;await page.setViewportSize({width:1440,height:1100});await load();
    await side().getByRole('button',{name:'Settings',exact:true}).click();
    const picker=page.getByRole('group',{name:'Sidebar theme',exact:true});await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'Sidebar',exact:true}).click();await picker.waitFor();assert.equal(await picker.getByRole('button').count(),themes.length);
    assert.deepEqual(await picker.locator('strong').allTextContents(), themeDefinition.choices.map(c=>c.label));
    const orion=picker.getByRole('button',{name:/Orion Dark/});await orion.focus();await page.keyboard.press('Enter');
    await page.waitForFunction(()=>document.querySelector('.side')?.dataset.sidebarTheme==='orion');
    await page.waitForTimeout(100);assert.equal(sidebarTheme,'orion','theme saves through settings RPC');
    await page.screenshot({path:`${output}/theme-settings.png`,fullPage:true});
    await load();assert.equal(await side().getAttribute('data-sidebar-theme'),'orion','theme survives reload');
    await side().getByRole('button',{name:'Settings',exact:true}).click();await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'Sidebar',exact:true}).click();await picker.waitFor();
    failSetting=true;await picker.getByRole('button',{name:/Circuit Nexus/}).click();await page.getByText(/Not saved:/).waitFor();
    assert.equal(await side().getAttribute('data-sidebar-theme'),'orion','failed save restores prior preset');failSetting=false;
    await picker.getByRole('button',{name:/Circuit Nexus/}).click();await page.waitForTimeout(120);
    await page.getByRole('button',{name:'Reset Sidebar theme',exact:true}).click();await page.waitForFunction(()=>document.querySelector('.side')?.dataset.sidebarTheme==='leaves');
    await picker.getByRole('button',{name:/Circuit Nexus/}).click();
    await page.locator('#set-sidebar-accent').click();await page.getByRole('option',{name:'Green',exact:true}).click();
    await page.getByRole('group',{name:'Glow strength',exact:true}).getByRole('button',{name:'Subtle',exact:true}).click();
    await page.waitForFunction(()=>document.querySelector('.side')?.dataset.sidebarAccent==='green'&&document.querySelector('.side')?.dataset.sidebarGlow==='subtle');
    await page.waitForTimeout(100);assert.equal(sidebarAccent,'green');assert.equal(sidebarGlow,'subtle');await load();
    assert.equal(await side().evaluate(el=>getComputedStyle(el).getPropertyValue('--sidebar-tint').trim()),'#8cdeb1','accent override is scoped to the sidebar');
    assert.equal(await page.locator('main').evaluate(el=>getComputedStyle(el).getPropertyValue('--accent').trim()),await page.evaluate(()=>getComputedStyle(document.documentElement).getPropertyValue('--accent').trim()),'workspace accent remains unchanged');
    assert.equal(await side().evaluate(el=>getComputedStyle(el).getPropertyValue('--sidebar-art-opacity').trim()),'.34');
    await side().screenshot({path:`${output}/circuit-custom-green-subtle.png`});
    await page.emulateMedia({reducedMotion:'no-preference'});atmosphere='live';selectionEffect='matrix';await load();
    await side().locator('.views button').first().click();await page.waitForTimeout(250);assert.equal(await side().locator('.sidebar-matrix').count(),1,'free Matrix works with non-leaf themes');
    await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,value:true});document.dispatchEvent(new Event('visibilitychange'));});
    await page.waitForFunction(()=>!document.querySelector('.side [data-sidebar-art]')?.classList.contains('live'));
    assert(await side().locator('[data-sidebar-art] .material').evaluateAll(nodes=>nodes.every(n=>getComputedStyle(n).animationName==='none')),'hidden sidebar stops material animation');
    await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,value:false});document.dispatchEvent(new Event('visibilitychange'));});
    await page.emulateMedia({reducedMotion:'reduce'});await page.waitForTimeout(100);assert.equal(await side().locator('.sidebar-matrix').count(),0);
    assert(await side().locator('[data-sidebar-art] .material').evaluateAll(nodes=>nodes.every(n=>getComputedStyle(n).animationName==='none')),'Reduce motion freezes theme lighting');
    await page.setViewportSize({width:375,height:812});mode='rail';await load();await openOverlay();await side().getByRole('button',{name:'Settings',exact:true}).click();
    await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'Sidebar',exact:true}).click();await picker.waitFor();await page.screenshot({path:`${output}/theme-settings-narrow.png`,fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'theme picker fits narrow window');
    mode='pinned';await page.setViewportSize({width:1440,height:1100});atmosphere='off';await load();assert.equal(await side().locator('[data-sidebar-art]').count(),0,'Off removes decorative artwork');
    assert.deepEqual(errors,[]);console.log('PASS sidebar theme presets, settings picker, persistence/reset/failure, accent isolation, compact/rail/autohide and Off. '+output);
  } else if(process.env.SIDEBAR_ART_REVIEW==='1') {
    await page.emulateMedia({reducedMotion:'no-preference'});selectionEffect='matrix';noLive=true;
    const art='leaves';for(const [w,h,s] of [[230,1100,1],[180,900,1],[230,1600,1.6]]){
      width=w;scale=s;await page.setViewportSize({width:1440,height:h});await load();
      await page.waitForSelector('[data-neural-wire="ready"]');await page.waitForTimeout(120);
      const joins=await side().locator('.neural-wire-base').evaluate(c=>{
        const stage=c.parentElement,ratio=c.width/c.getBoundingClientRect().width,ctx=c.getContext('2d'),x=Number(stage.dataset.wireX),top=Number(stage.dataset.wireTop),bottom=Number(stage.dataset.wireBottom);let gaps=0;
        for(let y=Math.ceil((top-2)*ratio);y<=Math.floor((bottom+2)*ratio);y++){let light=0;const data=ctx.getImageData(Math.max(0,Math.floor((x-2)*ratio)),y,Math.ceil(5*ratio),1).data;for(let i=0;i<data.length;i+=4)light=Math.max(light,Math.max(data[i],data[i+1],data[i+2])*data[i+3]/255);if(light<15)gaps++;}return gaps;
      });assert.equal(joins,0,'continuous lit spine, including joins and divider, at each width and scale');
      await side().screenshot({path:`${output}/${art}-${w}-${s}.png`});
      const rows=side().locator('.views button');await rows.first().focus();await page.keyboard.press('Enter');await page.waitForTimeout(250);
      assert.equal(await side().locator(':scope > .sidebar-matrix').count(),1,'actual compiled Sidebar animates chosen row');
      await side().screenshot({path:`${output}/${art}-${w}-${s}-matrix.png`});
      if(w===230&&s===1){
        await rows.nth(1).click();
        for(let frame=0;frame<20;frame++){await side().screenshot({path:`${output}/motion-${String(frame).padStart(2,'0')}.png`});await page.waitForTimeout(55);}
        await page.waitForTimeout(1400);
        for(let frame=0;frame<24;frame++){await side().screenshot({path:`${output}/leaf-light-${String(frame).padStart(2,'0')}.png`});await page.waitForTimeout(250);}
      }
      await page.waitForTimeout(1550);assert.equal(await side().locator('.sidebar-matrix').count(),0,'selection rain finishes');
      assert.equal(await side().evaluate(el=>el.scrollWidth>el.clientWidth+1),false,'artwork does not widen navigation');
    }
    scale=1;width=230;await page.setViewportSize({width:900,height:640});await load();
    await side().locator('.views button').first().click();await page.waitForTimeout(250);
    assert.equal(await side().locator(':scope > .sidebar-matrix').count(),1,'Matrix works without decorative space');
    await side().screenshot({path:`${output}/short-matrix.png`});
    await page.emulateMedia({reducedMotion:'reduce'});await page.waitForTimeout(100);assert.equal(await side().locator('.sidebar-matrix').count(),0,'OS Reduce motion cancels Matrix');
    await page.emulateMedia({reducedMotion:'no-preference'});mode='rail';await load();
    await page.locator('.rviews button').first().focus();await page.keyboard.press('Enter');await page.waitForTimeout(250);
    assert.equal(await page.locator('.rail > .sidebar-matrix').count(),1,'icon rail has its own selection feedback');
    await page.locator('.rail').screenshot({path:`${output}/rail-matrix.png`});
    assert.deepEqual(errors,[]);console.log('PASS production sidebar: leaves and cable, widths/scales, Matrix, short windows, keyboard, rail and reduced motion. '+output);
  } else if(process.env.SIDEBAR_NEURAL_VISUAL==='1') {
    width=180;await page.setViewportSize({width:1440,height:1384});await page.emulateMedia({reducedMotion:'no-preference'});await load();
    await page.waitForFunction(()=>document.querySelectorAll('.neural-scene[data-ready="true"]').length===2);
    for(let phase=0;phase<6;phase++){await page.waitForTimeout(2000);await page.screenshot({path:`${output}/neural-live-${phase}.png`});}
    await page.emulateMedia({reducedMotion:'reduce'});await page.waitForTimeout(200);await page.screenshot({path:`${output}/neural-still-brighter.png`});
    console.log('Captured actual 180px app at six live phases and Still: '+output);
  } else {
  await checkProviderScenarios(process.env.PROVIDER_LAYOUT_BASELINE==='1');
  if(process.env.PROVIDER_LAYOUT_BASELINE==='1'){console.log('Captured screenshot-equivalent baseline geometry: '+output);process.exitCode=0;}
  else {
  await load();await side().locator('.provider').first().waitFor();
  assert.equal(await side().locator('.provider').count(),3);
  assert.equal(await side().getByText('Usage · account-wide',{exact:true}).count(),0,'scope note moved into the accessible name');
  assert.equal(await side().getByRole('button',{name:'Details',exact:true}).count(),0,'the row itself opens usage details');
  assert.equal(await side().locator('.views .item').count(),6,'the five hubs plus Previews');
  const viewNames=await side().locator('.views .item .nm').allTextContents();
  assert.equal(viewNames[0],'Overview','Overview precedes the Workspace group by default');
  assert.equal(viewNames[viewNames.indexOf('Terminals')+1],'Previews','Previews sits under Terminals in the Workspace group');
  assert.equal(await side().locator('.sidebar-utilities').getByRole('button',{name:'Browse previews'}).count(),0,'Previews left the utilities');
  assert.equal(await side().locator('.views').evaluate(el=>el.scrollHeight>el.clientHeight+1),false,'desktop: every view is visible without scrolling the navigation');
  await checkComposition('desktop',true);
  const needsHeight=()=>side().locator('.sidebar-needs').evaluate(el=>el.getBoundingClientRect().height);
  const busyNeeds=await needsHeight();
  assert.equal(await side().locator('.needs-list').count(),0,'waiting requests open the activity list instead of growing the sidebar');
  await side().getByRole('button',{name:/^Needs you: 2\./}).waitFor();
  assert.equal(await side().locator('.project-cell').count(),0,'project selection is not duplicated in the sidebar');
  const viewTop=()=>side().locator('.views .item').first().evaluate(el=>el.getBoundingClientRect().y);
  const topBefore=await viewTop();
  const order=await side().evaluate(el=>{const y=s=>el.querySelector(s)?.getBoundingClientRect();const views=[...el.querySelectorAll('.views .item')];return {lastView:views.at(-1).getBoundingClientRect().bottom,needs:y('.sidebar-needs'),utilities:y('.sidebar-utilities .item')};});
  assert(order.needs.y>=order.lastView-1&&order.needs.bottom<=order.utilities.y+1,`Needs you remains between navigation and utilities (${JSON.stringify(order)})`);
  assert.doesNotMatch(await side().locator('.views').innerText(),/Memory & setup|Workspace/i);
  assert.equal(await side().locator('.view-divider').count(),1,'one divider separates Overview from Work');
  assert.match(await side().locator('.views button').filter({hasText:'Work'}).innerText(),/z/i);
  await check('desktop');
  const routeRows=side().locator('.views [data-item]');
  await routeRows.first().focus();await page.keyboard.press('j');
  assert.equal(await routeRows.nth(1).evaluate(el=>el===document.activeElement),true,'j keeps logical route order through the centered wrapper');
  await page.keyboard.press('k');
  assert.equal(await routeRows.first().evaluate(el=>el===document.activeElement),true,'k returns to Overview');
  assert.equal(await routeRows.first().evaluate(el=>getComputedStyle(el).outlineStyle),'solid','route keyboard focus remains visible');
  await checkComposition('keyboard-focus',true);await check('keyboard-focus');
  await page.emulateMedia({reducedMotion:'no-preference'});
  await page.evaluate(()=>document.documentElement.dataset.motion='full');
  await page.waitForSelector('[data-neural-wire="ready"]');
  assert(await side().locator('[data-neural-stage]').evaluate(stage=>{const rect=stage.getBoundingClientRect(),marker=stage.querySelector('.sidebar-indicator').getBoundingClientRect();return Math.abs(marker.left+marker.width/2-(rect.left+Number(stage.dataset.wireX)))<.6;}),'selected marker shares the physical wire, rather than drawing a separate rail');
  const nextRoute=await routeRows.first().getAttribute('aria-current')==='page'?routeRows.nth(1):routeRows.first();await nextRoute.click();
  await page.waitForFunction(()=>{const c=document.querySelector('.neural-wire-light');return c&&c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(v=>v);});
  const rim=await side().locator('.neural-wire-base').evaluate(c=>{const data=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let min=c.width,max=-1;for(let y=0;y<c.height;y++)for(let x=0;x<c.width;x++)if(data[(y*c.width+x)*4+3]){min=Math.min(min,x);max=Math.max(max,x);}return{min,max};});
  assert.ok(rim.min>=0&&rim.max<10,'wire stays in the leaf stem gutter away from labels');
  await page.screenshot({path:`${output}/connected-wire-live.png`,fullPage:true});
  await page.waitForTimeout(650);
  await page.evaluate(()=>{const stage=document.querySelector('[data-neural-stage]'),y=stage.querySelector('.view-divider').getBoundingClientRect().top-stage.getBoundingClientRect().top;window.wireTestTime=8000+(y-Number(stage.dataset.wireTop))/(Number(stage.dataset.wireBottom)-Number(stage.dataset.wireTop))*2400+1;document.dispatchEvent(new Event('visibilitychange'));});
  await page.waitForTimeout(180);
  assert(await side().locator('[data-neural-stage]').evaluate(stage=>{const c=stage.querySelector('.neural-wire-light'),ratio=c.width/stage.getBoundingClientRect().width,x=Number(stage.dataset.wireX),y=stage.querySelector('.view-divider').getBoundingClientRect().top-stage.getBoundingClientRect().top;return c.getContext('2d').getImageData(Math.floor((x+9)*ratio),Math.floor((y-6)*ratio),Math.ceil(5*ratio),Math.ceil(12*ratio)).data.some(v=>v);}), 'a visible spark branches at the Overview crossing');
  await page.screenshot({path:`${output}/connected-wire-spark.png`,fullPage:true});
  await page.evaluate(()=>{delete window.wireTestTime;document.dispatchEvent(new Event('visibilitychange'));});
  await page.emulateMedia({reducedMotion:'reduce'});
  await page.evaluate(()=>document.documentElement.dataset.motion='reduce');
  await page.waitForFunction(()=>{const c=document.querySelector('.neural-wire-light');return c&&!c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(v=>v);});

  await page.setViewportSize({width:1440,height:640});await checkComposition('resized-short');
  assert.equal(await side().locator('.figure-space[data-visible="true"]').count(),0,'resizing the existing sidebar spends decoration before route space');
  await routeRows.first().click();await routeRows.nth(1).hover();await checkComposition('resized-short-navigation');
  assert.equal(await side().locator('.figure-space canvas').count(),0,'navigation and hover cannot resurrect collapsed image layers');
  await side().locator('.views .item').filter({hasText:'Terminals'}).click();
  await page.setViewportSize({width:1440,height:1100});await checkComposition('resized-roomy',true);
  const provider=side().locator('.provider').first();await provider.focus();await page.keyboard.press('Enter');
  await page.getByRole('dialog',{name:'Claude usage',exact:true}).waitFor();
  await page.screenshot({path:`${output}/usage-details.png`,fullPage:true});
  await page.keyboard.press('Escape');
  await page.waitForFunction(()=>document.activeElement?.classList.contains('provider'));
  const before=await side().locator('.provider-list').innerText();
  // The global main-menu action still works from the terminal view.
  await page.keyboard.press('Control+Space');await page.keyboard.press('d');
  await page.getByRole('dialog',{name:'Choose project',exact:true}).waitFor();
  await page.getByRole('option').filter({hasText:project}).click();
  await page.getByRole('dialog',{name:'Choose project',exact:true}).waitFor({state:'hidden'});
  assert.equal(await side().locator('.provider-list').innerText(),before,'project scope leaves quota unchanged');
  assert.equal(await viewTop(),topBefore,'project selection cannot move the views');
  await side().locator('.views .item').filter({hasText:'Overview'}).click();
  const scope=page.getByRole('button',{name:'Choose project scope: '+project,exact:true});await scope.waitFor();
  assert.equal(await scope.getAttribute('title'),project,'header retains full project path for ambiguous basenames');
  assert.match(await scope.innerText(),/Project scope/i);
  await scope.click();await page.getByRole('dialog',{name:'Choose project',exact:true}).waitFor();await page.keyboard.press('Escape');
  await page.waitForFunction(()=>document.activeElement?.matches('.control-header .scope'));
  assert.equal(await scope.evaluate(el=>el===document.activeElement),true,'project picker restores header focus');
  const settingsBox=await side().getByRole('button',{name:'Settings',exact:true}).boundingBox();assert(settingsBox.y+settingsBox.height<=1101,'Settings stays visible after project selection');
  await check('project-header');
  noLive=true;await load();await side().getByRole('button',{name:/^Needs you: 0\./}).waitFor();
  assert(Math.abs(await needsHeight()-busyNeeds)<=1,'Needs you keeps its height with nothing waiting');
  noLive=false;
  for (const [name,w,s,viewport,height] of [['tall-minimum',180,1,1440,1384],['minimum',180,1,1440,1100],['typical',190,1,1440,1000],['roomier',280,1,1440,1100],['large',230,1.6,1280,1100],['narrow',180,1.6,600,1100],['short',230,1,1280,720],['short-minimum',180,1,1280,640]]) {
    width=w;scale=s;await page.setViewportSize({width:viewport,height});await load();await checkComposition(name);await check(name);
    await side().getByRole('button',{name:'Settings',exact:true}).focus();
    const b=await side().getByRole('button',{name:'Settings',exact:true}).boundingBox();assert(b.y>=0&&b.y+b.height<=height+1,'Settings reachable');
    if(s>=1.6) await page.screenshot({path:`${output}/${name}-navigation.png`,fullPage:true});
  }
  width=230;scale=1;custom=true;await page.setViewportSize({width:1440,height:1100});await load();
  await checkComposition('custom-order',true);
  const names=await side().locator('.views .nm').allTextContents();
  assert.deepEqual(names.slice(0,4),['Knowledge','Terminals','Previews','Work'],'custom order keeps Previews under Terminals');assert(!names.includes('Analytics'));assert(names.includes('Overview'),'visible old Overview survives a hidden Analytics');
  assert.equal(await side().locator('.views .sh').count(),0,'custom order has no section labels');
  assert.equal(await side().locator('.view-divider').count(),0,'custom order does not add a misplaced divider');
  custom=false;atmosphere='off';await load();await checkComposition('atmosphere-off');
  assert.equal(await side().locator('.neural-scene').count(),0,'Off removes decorative canvas');
  assert.equal(await side().locator('.neural-wire-base,.neural-wire-light').count(),0,'Off removes connecting wire');
  atmosphere='live';missing=true;failInbox=true;await load();
  await side().getByRole('button',{name:/^Attention unavailable\./}).waitFor();
  assert(Math.abs(await needsHeight()-busyNeeds)<=1,'Needs you keeps its height when the read fails');
  assert.equal(await side().locator('.quota-bar').count(),0,'unknown, reset and failed readings have no bars');
  await check('unavailable');missing=false;failInbox=false;
  for (const m of ['rail','autohide']) {
    mode=m;await load();
    if(m==='rail'){const railNames=await page.locator('.rail .rviews .ri').evaluateAll(els=>els.map(el=>el.getAttribute('aria-label')));assert.equal(railNames[railNames.indexOf('Terminals')+1],'Browse previews','rail keeps Previews under Terminals');}
    await openOverlay();await checkComposition(m,true);await check(m);
    const p=side().locator('.provider').first();await p.focus();await page.keyboard.press('Enter');
    await page.getByRole('dialog',{name:'Claude usage',exact:true}).waitFor();await page.keyboard.press('Escape');
    await page.waitForFunction(()=>document.activeElement?.classList.contains('provider')).catch(async error=>{
      console.error(m,await page.evaluate(()=>({active:document.activeElement?.outerHTML,dialogs:[...document.querySelectorAll('[role="dialog"]')].map(e=>e.getAttribute('aria-label')),sidebars:[...document.querySelectorAll('aside')].map(e=>e.getAttribute('aria-label'))})));
      throw error;
    });
    await page.keyboard.press('Escape');await page.getByRole('complementary',{name:'Expanded sidebar',exact:true}).waitFor({state:'hidden'});
  }
  // The collapsed rail must distinguish a failed/pending read from no requests,
  // and preserve reachable last-known entries if a later refresh fails.
  mode='rail';scale=1.6;failInbox=true;await page.setViewportSize({width:375,height:812});await page.clock.install();await load();
  const bell=page.locator('.rail .needs .trigger');
  await page.getByRole('button',{name:'Attention unavailable',exact:true}).waitFor({timeout:5000});
  await bell.focus();await page.keyboard.press('Enter');
  await page.getByRole('menu').getByText('Attention unavailable',{exact:true}).waitFor();
  assert(!/Nobody (needs you|is waiting)/.test(await page.getByRole('menu').innerText()));
  await checkAttentionPopup('rail-attention-unavailable');
  await page.keyboard.press('Escape');
  assert.equal(await bell.evaluate(el=>el===document.activeElement),true,'empty error popup restores focus');

  failInbox=false;inboxGate=new Promise(resolve=>{releaseInbox=resolve;});await load();
  assert.equal(await bell.getAttribute('aria-label'),'Reading attention…');
  await bell.focus();await page.keyboard.press('Enter');
  await page.getByRole('menu').getByText('Reading attention…',{exact:true}).waitFor();
  releaseInbox();inboxGate=null;releaseInbox=null;
  await page.getByRole('button',{name:'Needs you: 2',exact:true}).waitFor();
  assert.equal(await page.getByRole('menuitem').count(),2,'successful read replaces loading state');
  await page.keyboard.press('ArrowDown');
  await page.waitForFunction(()=>document.activeElement?.getAttribute('role')==='menuitem');
  const retained=await page.getByRole('menuitem').allTextContents();
  failInbox=true;await page.clock.fastForward(30001);
  await page.getByRole('button',{name:'Needs you: 2. Last known state; could not refresh attention',exact:true}).waitFor();
  await page.getByRole('menu').getByText('Could not refresh attention. Showing last known state.',{exact:true}).waitFor();
  assert.deepEqual(await page.getByRole('menuitem').allTextContents(),retained,'failed refresh retains the last known requests');
  assert.equal(await page.getByRole('menuitem').first().evaluate(el=>el===document.activeElement),true,'failed refresh preserves focused request');
  await page.keyboard.press('ArrowDown');
  assert.equal(await page.getByRole('menuitem').nth(1).evaluate(el=>el===document.activeElement),true,'retained requests remain keyboard reachable');
  await checkAttentionPopup('rail-attention-stale');
  await page.keyboard.press('Escape');
  assert.equal(await bell.evaluate(el=>el===document.activeElement),true,'stale popup restores focus');
  // Failed work is an existing board record, not a guessed idle-session status.
  mode='pinned';scale=1;showFailedWork=true;failInbox=false;await page.setViewportSize({width:1440,height:1100});await load();
  const codexRow=side().getByRole('button',{name:/^Codex: Work failed\./});
  await codexRow.waitFor();assert.match(await codexRow.innerText(),/Failed/,'recorded failed work shows on its agent row');
  const needs=side().getByRole('button',{name:/^Needs you: 3\./});assert.equal(await needs.count(),1);
  assert(Math.abs(await needsHeight()-busyNeeds)<=1,'a third request does not grow the sidebar');
  await needs.focus();await page.keyboard.press('Enter');
  const failed=page.getByRole('dialog',{name:'Agent activity',exact:true}).getByRole('button',{name:/Recorded check failure/});
  await failed.waitFor();assert.match(await failed.innerText(),/failed/i);
  failTasks=true;await failed.focus();await page.keyboard.press('Enter');
  await page.getByText(/Fixture task read failure/).first().waitFor();
  assert.equal(await page.getByText('That work record is no longer available. Refresh the work list.',{exact:true}).count(),0,'failed read is not record absence');
  failTasks=false;await page.clock.fastForward(5001);
  const detail=page.getByRole('complementary',{name:'The selected work',exact:true});
  await detail.getByText('Verification exited 1',{exact:true}).waitFor();
  await detail.getByText('Failed', {exact:true}).waitFor();
  await page.waitForFunction(()=>document.activeElement?.getAttribute('aria-label')==='The selected work');
  await page.screenshot({path:`${output}/failed-work-inspector.png`,fullPage:true});
  // A subsequent source failure retains the record and labels it stale.
  failBoard=true;await page.clock.fastForward(30001);
  await side().getByRole('button',{name:'Needs you: 3. Last known state; could not refresh attention. Open agent activity',exact:true}).waitFor();
  assert(Math.abs(await needsHeight()-busyNeeds)<=1,'a stale read does not grow the sidebar');
  await side().locator('.sidebar-needs').focus();await page.keyboard.press('Enter');
  const picker=page.getByRole('dialog',{name:'Agent activity',exact:true});await picker.waitFor();
  assert.equal(await picker.getByRole('button',{name:/Recorded check failure/}).count(),1,'the stale record stays reachable from the row');
  await page.keyboard.press('Escape');await picker.waitFor({state:'hidden'});
  failBoard=false;
  assert.deepEqual(errors,[]);
  assert(!calls.some(m=>/\.(Start|Merge|Assign|Create|Discard|Send|Jump|OpenPane)$/.test(m)),'sidebar browsing must not launch or mutate work');
  console.log('PASS: centered complete navigation, integrated neural glass, space-aware collapse, short/large/custom/overlay composition; one-line provider rows with framed marks and hairline meters; scope in page headers and fixed-height Needs you row; every view visible without scrolling; live/reset/stale/unknown/unlimited/error meanings; application sidebar geometry; quota/detail and project picker; custom order, hidden views and key hint; missing readings; pinned/rail/auto-hide focus; rail attention loading, failure and retained requests. Screenshots: '+output);
}
}
}finally{releaseInbox?.();await browser.close();await new Promise(resolve=>server.close(resolve));}
