// Actual update/sidebar/dictation components. Fake release data; never downloads or restarts.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const base=process.env.UPDATES_TEST_URL||'http://127.0.0.1:19273';
const output=process.env.UPDATE_REVIEW_DIR||'/tmp/hivemind-updates';await fs.mkdir(output,{recursive:true});
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1280,height:1000}}),errors=[];page.setDefaultTimeout(10000);page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{
 window.calls=[];window.forgotten=[];window.terminals=[{id:"term-2",title:"Shell · fixture",dir:"/home/alex/projects",pid:4042,started:"2026-11-05T12:00:00Z"}];window.failClose=false;window.failTerminals=false;window.lateDraft=false;
 window.update={version:'v0.13.1',revision:'35d53ef',latest:'v0.14.0',url:'https://example.test/release',newer:true,dev:false,installed:'',pendingRestart:false,phase:'idle',received:0,total:0,checkedAt:Date.now(),error:'',canRestart:true,canCancel:false,targets:['hive','hivemind'],replaced:[]};
 window.failCheck=false;window.failCopy=false;window.failRestart=false;window.failStart=false;window.failStatus=false;window.holdStart=false;window.holdRestart=false;window.holdStatus=false;
});
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/updates.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/keys/global.ts',r=>r.fulfill({contentType:'text/javascript',body:'export const go=view=>{window.destination=view;};'}));
await page.route('**/src/lib/terminals.svelte.ts',r=>r.fulfill({contentType:'text/javascript',body:'export const terminals={context:async()=>null,focusActive:()=>true,forgetClosed:id=>window.forgotten.push(id)};'}));
await page.route('**/src/lib/api/rpc.ts',r=>r.fulfill({contentType:'text/javascript',body:`
 export const errText=e=>e.message;
 export const service=name=>async(method,...args)=>{
  window.calls.push({name,method,args});
  if(name==='SettingsService'){if(method==='Schema')return [];if(method==='All')return {values:{},problems:[],path:'/fixture/config'};}
  if(name==='VoiceService'){if(method==='Devices')return [];if(method==='Engine')return {ready:true,captureReady:true};throw Error('Unexpected audio operation');}
  if(name==='PasteService'){if(window.failCopy)throw Error('Clipboard failed');return;}
  if(name==='DeveloperService'&&method==='Source')return window.releaseInstall?{saved:'',detected:'',resolved:'',executable:'/home/alex/.local/bin/hivemind',problem:'No Hivemind source checkout was found. Choose a source folder in Development settings.'}:{saved:'',detected:'/home/alex/projects/hivemind',resolved:'/home/alex/projects/hivemind',executable:'/home/alex/.local/bin/hivemind',branch:'main',head:'32a0b1b98aa53df7593f989fe614f2b83df22145',dirty:true,problem:''};
  if(name==='TerminalService'){if(method==='RestartTerminals'){if(window.failTerminals)throw Error('Terminal list unavailable');return [...window.terminals];}if(method==='CloseRestartTerminals'){if(window.failClose)throw Error('The open terminals changed; refresh the terminal list.');window.terminals=[];if(window.lateDraft)window.updateFixture.drafts.set('global/late',{doc:{},text:'New draft'});return;}}
  if(name!=='UpdateService')return;
  if(method==='Status'){if(window.failStatus)throw Error('Status unavailable');const value={...window.update};if(window.holdStatus){window.holdStatus=false;await new Promise(resolve=>window.releaseStatus=resolve);}return value;}
  if(method==='CheckBackground')return;
  if(method==='Check'){if(window.failCheck)throw Error('Network unavailable');return;}
  if(method==='StartUpdate'||method==='StartReleaseUpdate'){if(window.holdStart)await new Promise(resolve=>window.releaseStart=resolve);if(window.failStart)throw Error('Download failed');window.update.phase='downloading';window.update.received=46*1048576;window.update.total=74*1048576;window.update.canCancel=true;return;}
  if(method==='Cancel'){window.update.phase='idle';window.update.canCancel=false;return;}
  if(method==='Restart'){if(window.holdRestart)await new Promise(resolve=>window.releaseRestart=resolve);if(window.failRestart)throw Error('Installed executable cannot restart');window.update.phase='restarting';return;}
 };
`}));
const click=name=>page.getByRole('main').getByRole('button',{name,exact:true}).click();
const refresh=()=>page.evaluate(()=>window.updateFixture.updates.refresh());
const callCount=method=>page.evaluate(method=>window.calls.filter(c=>c.name==='UpdateService'&&c.method===method).length,method);
try{
 await page.goto(base+'/');await page.getByRole('heading',{name:'A new version is available'}).waitFor();
 await page.getByText('Running v0.13.1',{exact:true}).waitFor();
 assert.equal(await callCount('StartUpdate'),0,'browsing never installs');assert.equal(await callCount('Restart'),0);
 await page.screenshot({path:output+'/available.png',fullPage:true});
 // One footer opens both local rebuild and release update actions, including by keyboard.
 const footer=page.locator('.update-footer .version');const buildDialog=page.getByRole('dialog',{name:'Build & updates',exact:true});
 assert.doesNotMatch(await footer.innerText(),/Build & updates/,'footer shows the running version without a second label');
 await footer.focus();await page.keyboard.press('Enter');await buildDialog.waitFor();assert(await page.locator('[data-build-updates]').evaluate(el=>el.matches(':popover-open')));
 await buildDialog.getByRole('button',{name:'Rebuild & reload',exact:true}).waitFor();await buildDialog.getByRole('button',{name:'Update & restart',exact:true}).waitFor();
 await page.keyboard.press('Tab');assert(await buildDialog.evaluate(el=>el.contains(document.activeElement)),'footer dialog receives keyboard focus');await page.screenshot({path:output+'/build-updates-dialog.png',fullPage:true});
 assert.equal(await buildDialog.getByRole('tablist').count(),0,'maintenance actions share one view');assert.equal(await buildDialog.getByRole('button',{name:'Rebuild & reload',exact:true}).count(),1,'one local rebuild action');assert.equal(await buildDialog.getByRole('button',{name:'Update & restart',exact:true}).count(),1,'one release update action alongside rebuild');
 await page.setViewportSize({width:1680,height:1000});await page.screenshot({path:output+'/build-updates-wide.png',fullPage:true});assert.equal(await buildDialog.evaluate(el=>getComputedStyle(el).backgroundColor),'rgb(0, 0, 0)','workspace dialog is opaque');await page.setViewportSize({width:1280,height:1000});
 await page.keyboard.press('Escape');await buildDialog.waitFor({state:'hidden'});await page.waitForFunction(()=>document.activeElement?.matches('.update-footer .version'));
 const checks=await callCount('Check');await page.locator('.update-footer .check').click();await buildDialog.waitFor();await idleFooter();assert.equal(await callCount('Check'),checks+1,'adjacent footer check checks once and opens details');
 await buildDialog.getByRole('button',{name:'Rebuild & reload',exact:true}).click();await buildDialog.waitFor({state:'hidden'});assert.equal(await page.evaluate(()=>window.updateFixture.nav.rebuild),true,'local rebuild opens existing review flow');assert.equal(await page.evaluate(()=>window.calls.some(c=>c.name==='DeveloperService'&&c.method==='Build')),false,'footer rebuild never bypasses review');await page.evaluate(()=>window.updateFixture.nav.rebuild=false);
 await page.setViewportSize({width:390,height:844});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await footer.click();await buildDialog.waitFor();assert(await buildDialog.evaluate(el=>el.getBoundingClientRect().left>=0&&el.getBoundingClientRect().right<=innerWidth+1&&el.scrollWidth<=el.clientWidth+1),'build/update dialog fits narrow160 viewport');await page.screenshot({path:output+'/build-updates-narrow160.png'});await page.keyboard.press('Escape');await buildDialog.waitFor({state:'hidden'});await page.setViewportSize({width:1280,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
 async function idleFooter(){await page.waitForFunction(()=>!window.updateFixture.updates.request);}
 // A release install (no checkout detected, no source saved) sees version and
 // update controls only: no source build card and no "no checkout" message.
 await page.evaluate(()=>window.releaseInstall=true);await footer.click();await buildDialog.waitFor();await buildDialog.getByRole('button',{name:'Update & restart',exact:true}).waitFor();await page.waitForFunction(()=>window.calls.filter(c=>c.name==='DeveloperService'&&c.method==='Source').length>0);await page.waitForTimeout(200);
 assert.equal(await buildDialog.getByRole('button',{name:'Rebuild & reload',exact:true}).count(),0,'release install has no local rebuild');assert.equal(await buildDialog.getByText(/checkout was found|No checkout found|Source & branch options/).count(),0,'release install sees no source tools');
 await page.screenshot({path:output+'/build-updates-release-install.png',fullPage:true});await page.keyboard.press('Escape');await buildDialog.waitFor({state:'hidden'});await page.evaluate(()=>window.releaseInstall=false);

 await click('Download & install v0.14.0');await page.getByRole('heading',{name:'Downloading v0.14.0'}).waitFor();
 assert.equal(await callCount('StartUpdate'),1);await page.getByText(/46.0 MB of 74.0 MB/).waitFor();
 await click('Cancel update');await page.getByRole('heading',{name:'A new version is available'}).waitFor();
 await click('Download & install v0.14.0');await page.evaluate(()=>Object.assign(window.update,{phase:'ready',pendingRestart:true,installed:'v0.14.0',canCancel:false,replaced:['hive','hivemind']}));await refresh();
 await page.getByRole('heading',{name:'Installed. Ready when you are.'}).waitFor();await page.getByText('Running v0.13.1',{exact:true}).waitFor();
 await click('Later');await page.getByText('You can keep working. Restart remains available in the sidebar.').waitFor();assert.equal(await callCount('Restart'),0);
 await click('Check for updates');await page.getByRole('heading',{name:'Installed. Ready when you are.'}).waitFor();assert.equal(await callCount('StartUpdate'),2,'repeat check does not redownload');
 // A partial later installation must not claim the old pending install is ready.
 await page.evaluate(()=>Object.assign(window.update,{partial:true,phase:'failed',canRestart:false,error:'Partial installation. Restore the reported backup files.'}));await refresh();
 await page.getByRole('heading',{name:'Installation needs recovery'}).waitFor();
 assert.equal(await page.getByRole('button',{name:'Restart now',exact:true}).count(),0);
 await page.getByRole('button',{name:'Retry installation',exact:true}).waitFor();
 assert.equal(await page.getByRole('heading',{name:'Installed. Ready when you are.'}).count(),0);
 await click('Retry installation');await page.getByLabel('Download progress').waitFor();await click('Cancel update');
 await page.evaluate(()=>Object.assign(window.update,{partial:false,phase:'ready',canRestart:true,error:''}));await refresh();
 // Retained text blocks replacement, not the download/install flow.
 await page.evaluate(()=>window.updateFixture.dictation.text='Keep this transcript');assert(await page.getByRole('button',{name:'Restart now',exact:true}).isDisabled());
 await click('Review voice transcript');const voice=page.getByRole('dialog',{name:'Voice typing'});await voice.waitFor();assert.equal(await page.getByLabel('Review transcript').inputValue(),'Keep this transcript');
 await voice.getByRole('button',{name:'Discard transcript',exact:true}).click();await voice.getByRole('button',{name:'Close',exact:true}).click();
 assert(await page.getByRole('button',{name:'Restart now',exact:true}).isEnabled());
 await page.evaluate(()=>window.updateFixture.drafts.set('global\0/fixture/x',{doc:{},text:'late draft'}));assert(await page.getByRole('button',{name:'Restart now',exact:true}).isDisabled());await page.evaluate(()=>window.updateFixture.drafts.clear());
 await page.setViewportSize({width:390,height:844});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 assert.equal(await page.locator('.update-panel').evaluate(el=>el.scrollWidth>el.clientWidth+1),false);await page.screenshot({path:output+'/restart-narrow.png',fullPage:true});
 await page.setViewportSize({width:1280,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
 await page.evaluate(()=>{window.updateFixture.compact(true)});const rail=page.locator('.update-footer.compact .version');await rail.focus();await page.locator('.rail-label').waitFor({state:'visible'});assert.match(await page.locator('.rail-label').innerText(),/Running v0.13.1/);await page.screenshot({path:output+'/rail-focused.png',fullPage:true});
 await page.evaluate(()=>{window.failRestart=true});await click('Restart now');await page.getByRole('alert').filter({hasText:'Installed executable cannot restart'}).waitFor();assert.equal(await callCount('Restart'),1);
 await page.evaluate(()=>{window.failRestart=false});await click('Restart now');await page.getByRole('heading',{name:'Restarting Hivemind…'}).waitFor();
 assert.equal(await page.evaluate(()=>window.calls.some(c=>c.name==='DeveloperService'&&c.method==='Build')),false,'installed update restart never rebuilds source');
 await page.evaluate(()=>Object.assign(window.update,{version:'v0.14.0',newer:false,pendingRestart:false,installed:'v0.14.0',phase:'idle'}));await refresh();await page.getByRole('heading',{name:'You’re up to date'}).waitFor();
 // An external install/rebuild can leave an older receipt. Both consumers
 // must drop the restart offer when the service reconciles the running image.
 await page.evaluate(()=>Object.assign(window.update,{version:'v0.17.0',latest:'v0.17.0',installed:'v0.16.0',phase:'ready',pendingRestart:true}));await refresh();
 await page.getByRole('heading',{name:'Installed. Ready when you are.'}).waitFor();assert.match(await page.locator('.update-footer .version').getAttribute('aria-label'),/Restart to finish update/);
 const restartCalls=await callCount('Restart');
 await page.evaluate(()=>Object.assign(window.update,{installed:'v0.17.0',pendingRestart:false,phase:'idle',replaced:[]}));await refresh();
 await page.getByRole('heading',{name:'You’re up to date'}).waitFor();assert.equal(await page.getByRole('button',{name:'Restart now',exact:true}).count(),0);assert.doesNotMatch(await page.locator('.update-footer .version').getAttribute('aria-label'),/Restart to finish update/);assert.match(await page.locator('.update-footer .version').getAttribute('aria-label'),/Running v0.17.0/);assert.equal(await callCount('Restart'),restartCalls,'receipt reconciliation never requests a restart');await page.screenshot({path:output+'/reconciled-install.png',fullPage:true});
 await page.evaluate(()=>{window.failCheck=true});await click('Check for updates');await page.getByRole('alert').filter({hasText:'Network unavailable'}).waitFor();assert.equal(await page.getByRole('heading',{name:'You’re up to date'}).count(),0,'failed check cannot claim current');
 await page.evaluate(()=>{window.failCheck=false});await click('Check for updates');await page.getByRole('heading',{name:'You’re up to date'}).waitFor();
 await page.evaluate(()=>Object.assign(window.update,{dev:true,version:'dev',revision:'a123456789',newer:false}));await refresh();await page.getByRole('heading',{name:'You’re running a local build'}).waitFor();assert.equal(await page.getByRole('button',{name:/Download & install/}).count(),0);
 // Explicit combined action keeps intent in the shared store when its UI closes.
 async function resetCombined(){
  await page.evaluate(()=>{window.failStart=false;window.failStatus=false;window.failRestart=false;window.holdStart=false;window.holdRestart=false;window.holdStatus=false;window.updateFixture.updates.keepOpen();window.updateFixture.drafts.clear();window.updateFixture.dictation.text='';Object.assign(window.update,{version:'v0.13.1',latest:'v0.14.0',dev:false,newer:true,installed:'',pendingRestart:false,phase:'idle',partial:false,error:'',canRestart:true,canCancel:false,replaced:[]});});
  await refresh();
 }
 const combined=()=>page.evaluate(()=>window.updateFixture.updates.startAndRestart());
 const ready=async(overrides={})=>{await page.evaluate(overrides=>Object.assign(window.update,{phase:'ready',pendingRestart:true,installed:'v0.14.0',canCancel:false,replaced:['hive','hivemind']},overrides),overrides);await refresh();};
 const idleRequest=()=>page.waitForFunction(()=>!window.updateFixture.updates.request);
 await resetCombined();
 const combinedStarts=await callCount('StartUpdate'),combinedRestarts=await callCount('Restart');
 await page.evaluate(()=>{window.holdStart=true;window.firstCombined=window.updateFixture.updates.startAndRestart();});
 await page.waitForFunction(()=>typeof window.releaseStart==='function');
 assert.equal(await combined(),false,'rapid second activation cannot start another installation');assert.equal(await callCount('StartUpdate'),combinedStarts+1);
 await page.evaluate(()=>window.releaseStart());assert.equal(await page.evaluate(()=>window.firstCombined),true);
 await footer.click();await buildDialog.waitFor();await page.waitForFunction(()=>document.querySelector('[data-build-updates] [role=dialog]')?.contains(document.activeElement));await page.keyboard.press('Escape');await buildDialog.waitFor({state:'hidden'});await page.evaluate(()=>window.updateFixture.showAbout(false));await page.getByRole('heading',{name:/Downloading v/}).waitFor({state:'hidden'});
 assert.equal(await page.evaluate(()=>window.updateFixture.updates.restartAfterUpdate),true,'closing update UI retains explicit restart intent');
 for(const state of [{phase:'downloading',pendingRestart:true},{phase:'installing',pendingRestart:true},{phase:'ready',pendingRestart:false}]){
  await page.evaluate(state=>Object.assign(window.update,state),state);await refresh();assert.equal(await callCount('Restart'),combinedRestarts,'only ready AND pending can restart');
 }
 await page.evaluate(()=>window.holdRestart=true);await ready();await page.waitForFunction(()=>typeof window.releaseRestart==='function');
 await page.evaluate(()=>Promise.all(Array.from({length:5},()=>window.updateFixture.updates.refresh())));
 assert.equal(await callCount('Restart'),combinedRestarts+1,'repeated polls cannot duplicate a pending restart');
 await page.evaluate(()=>window.releaseRestart());await idleRequest();await refresh();assert.equal(await callCount('Restart'),combinedRestarts+1,'completed restart consumes explicit intent');
 await page.evaluate(()=>window.updateFixture.showAbout(true));
 // A ready response started before StartUpdate must not confirm the new installation.
 await resetCombined();const beforeStale=await callCount('Restart');
 await page.evaluate(()=>{Object.assign(window.update,{phase:'ready',pendingRestart:true,installed:'v0.14.0'});window.holdStatus=true;window.staleRead=window.updateFixture.updates.refresh();});
 await page.waitForFunction(()=>typeof window.releaseStatus==='function');
 await page.evaluate(()=>{window.newInstall=window.updateFixture.updates.startAndRestart();});
 await page.waitForFunction(()=>window.update.phase==='downloading');
 await page.evaluate(()=>window.releaseStatus());await page.evaluate(()=>Promise.all([window.staleRead,window.newInstall]));
 assert.equal(await page.evaluate(()=>window.updateFixture.updates.status.phase),'downloading','post-command read supersedes stale ready response');assert.equal(await callCount('Restart'),beforeStale,'pre-command ready result cannot restart new installation');
 await ready();await idleRequest();assert.equal(await callCount('Restart'),beforeStale+1,'fresh ready result completes explicit restart');
 // A new draft appearing after consent must block replacement and consume intent.
 await resetCombined();await combined();const beforeDraft=await callCount('Restart');
 await page.evaluate(()=>window.updateFixture.drafts.set('global\0/fixture/late',{doc:{},text:'Created while downloading'}));await ready();await idleRequest();
 assert.equal(await callCount('Restart'),beforeDraft);assert.match(await page.evaluate(()=>window.updateFixture.updates.restartNote),/unsaved work/);
 await page.evaluate(()=>window.updateFixture.drafts.clear());await refresh();assert.equal(await callCount('Restart'),beforeDraft,'clearing draft does not silently re-arm restart');
 await resetCombined();await page.evaluate(()=>window.updateFixture.drafts.set('global\0/fixture/early',{doc:{},text:'Existing draft'}));const beforeBlocked=await callCount('StartUpdate');assert.equal(await combined(),false);assert.equal(await callCount('StartUpdate'),beforeBlocked,'existing draft blocks combined action before download');
 // Recording/transcription may have no transcript yet. Its open workflow still blocks restart.
 await resetCombined();await combined();const beforeVoice=await callCount('Restart');
 await page.evaluate(()=>window.updateFixture.showDictation(false));await page.evaluate(()=>{window.updateFixture.dictation.text='';window.updateFixture.dictation.open=true;});await ready();await idleRequest();
 assert.equal(await callCount('Restart'),beforeVoice,'active voice workflow blocks restart even with empty transcript');assert.equal(await page.evaluate(()=>window.updateFixture.updates.restartAfterUpdate),false);assert.match(await page.evaluate(()=>window.updateFixture.updates.restartNote),/unsaved work/);await page.getByRole('button',{name:'Review voice typing',exact:true}).waitFor();assert(await page.getByRole('button',{name:'Restart now',exact:true}).isDisabled());
 await page.evaluate(()=>window.updateFixture.dictation.open=false);await refresh();assert.equal(await callCount('Restart'),beforeVoice,'closing voice workflow never re-arms automatic restart');assert(await page.getByRole('button',{name:'Restart now',exact:true}).isEnabled());await page.evaluate(()=>window.updateFixture.showDictation(true));
 // Cancellation and choosing to keep working revoke intent even if ready arrives later.
 for(const method of ['Cancel','keepOpen']){
  await resetCombined();await combined();const before=await callCount('Restart');await page.evaluate(method=>method==='keepOpen'?window.updateFixture.updates.keepOpen():window.updateFixture.updates.act(method),method);await ready();await idleRequest();assert.equal(await callCount('Restart'),before,method+' revokes automatic restart');
 }
 // Failed/partial/status-unavailable installations never restart or regain intent.
 for(const scenario of ['start','failed','partial','status','unsupported','restart']){
  await resetCombined();const before=await callCount('Restart');
  if(scenario==='start')await page.evaluate(()=>window.failStart=true);
  assert.equal(await combined(),scenario!=='start');
  if(scenario==='failed')await ready({phase:'failed',error:'Verification failed'});
  if(scenario==='partial')await ready({partial:true});
  if(scenario==='status'){await page.evaluate(()=>window.failStatus=true);await refresh();}
  if(scenario==='unsupported')await ready({canRestart:false,restartReason:'Use launcher'});
  if(scenario==='restart'){await page.evaluate(()=>window.failRestart=true);await ready();}
  await idleRequest();assert.equal(await page.evaluate(()=>window.updateFixture.updates.restartAfterUpdate),false,scenario+' clears restart intent');
  assert.equal(await callCount('Restart'),before+(scenario==='restart'?1:0),scenario+' only permits the explicitly attempted restart');
  if(scenario==='restart')assert.match(await page.evaluate(()=>window.updateFixture.updates.error),/cannot restart/);
  await page.evaluate(()=>{window.failStart=false;window.failStatus=false;window.failRestart=false;Object.assign(window.update,{error:'',partial:false,canRestart:true});});await ready();await idleRequest();assert.equal(await callCount('Restart'),before+(scenario==='restart'?1:0),scenario+' recovery never silently re-arms restart');
 }
 await resetCombined();const uiStarts=await callCount('StartUpdate'),uiRestarts=await callCount('Restart');await footer.click();await buildDialog.waitFor();await buildDialog.getByRole('button',{name:'Update & restart',exact:true}).click();await buildDialog.getByRole('button',{name:'Keep app open after update',exact:true}).waitFor();assert.equal(await callCount('StartUpdate'),uiStarts+1);await buildDialog.getByRole('button',{name:'Keep app open after update',exact:true}).click();await ready();await idleRequest();assert.equal(await callCount('Restart'),uiRestarts,'visible keep-open control revokes combined action');await page.keyboard.press('Escape');await buildDialog.waitFor({state:'hidden'});
 assert.equal(await page.evaluate(()=>window.calls.some(c=>c.name==='VoiceService'&&c.method==='Start')),false,'review never records audio');
 // Local builds can explicitly switch to stable releases without a source build.
 await resetCombined();await page.evaluate(()=>Object.assign(window.update,{dev:true,version:'dev',newer:false}));await refresh();
 const devInstalls=await callCount('StartReleaseUpdate'),devRestarts=await callCount('Restart');
 await page.screenshot({path:output+'/local-to-release.png',fullPage:true});
 await click('Install release only');assert.equal(await callCount('StartReleaseUpdate'),devInstalls+1);await ready();await idleRequest();assert.equal(await callCount('Restart'),devRestarts,'install-only remains manual');
 await resetCombined();await page.evaluate(()=>Object.assign(window.update,{dev:true,version:'dev',newer:false}));await refresh();await click('Install v0.14.0 & restart');await ready();await idleRequest();assert.equal(await callCount('Restart'),devRestarts+1);
 const localCalls=await page.evaluate(()=>window.calls.filter(c=>c.method==='StartReleaseUpdate'));assert(localCalls.every(c=>c.args[0]===true),'local replacement sends explicit consent');
 // Force restart requires a current terminal review and never bypasses drafts.
 await resetCombined();await ready();
 const terminalCalls=method=>page.evaluate(method=>window.calls.filter(c=>c.name==='TerminalService'&&c.method===method).length,method);
 const force=()=>click('Force restart…');
 await force();await page.getByRole('region',{name:'Force restart confirmation'}).waitFor();
 await page.getByText('Shell · fixture',{exact:true}).waitFor();assert.equal(await terminalCalls('CloseRestartTerminals'),0,'review alone cannot close a terminal');
 await page.screenshot({path:output+'/force-restart-review.png',fullPage:true});
 await click('Cancel force restart');assert.equal(await terminalCalls('CloseRestartTerminals'),0);
 assert.equal(await page.getByRole('main').getByRole('button',{name:'Force restart…',exact:true}).evaluate(el=>el===document.activeElement),true,'cancel restores focus');
 await page.evaluate(()=>window.failTerminals=true);await force();await page.getByRole('alert').filter({hasText:'Terminal list unavailable'}).waitFor();assert.equal(await page.getByRole('button',{name:'Close 1 terminal & restart',exact:true}).count(),0);
 await page.evaluate(()=>{window.failTerminals=false;window.failClose=true;});await click('Refresh terminal list');
 const beforeForce=await callCount('Restart');await click('Close 1 terminal & restart');await page.getByRole('alert').filter({hasText:'open terminals changed'}).waitFor();assert.equal(await callCount('Restart'),beforeForce);assert.deepEqual(await page.evaluate(()=>window.forgotten),[]);
 await page.evaluate(()=>window.failClose=false);await click('Refresh terminal list');await page.evaluate(()=>window.updateFixture.drafts.set('global/force',{doc:{},text:'Draft during review'}));assert(await page.getByRole('button',{name:'Close 1 terminal & restart',exact:true}).isDisabled());
 await page.evaluate(()=>{window.updateFixture.drafts.clear();window.lateDraft=true;});await click('Close 1 terminal & restart');await page.getByRole('alert').filter({hasText:'New unsaved work needs review'}).waitFor();assert.equal(await callCount('Restart'),beforeForce);assert.deepEqual(await page.evaluate(()=>window.forgotten),['term-2']);
 await click('Cancel force restart');await page.evaluate(()=>{window.updateFixture.drafts.clear();window.lateDraft=false;window.terminals=[{id:'term-3',title:'Shell · reviewed',dir:'/home/alex',pid:4043,started:'2026-11-05T12:01:00Z'}];});
 await force();await click('Close 1 terminal & restart');await page.getByRole('heading',{name:'Restarting Hivemind…'}).waitFor();assert.equal(await callCount('Restart'),beforeForce+1);assert.deepEqual(await page.evaluate(()=>window.forgotten),['term-2','term-3']);
 assert.deepEqual(errors,[]);console.log('PASS: update phases, cancel/retry, pending restart, unsaved guards, manual and explicit combined restart, duplicate polls, late drafts/active voice, cancel/keep-open, closed UI, failures/partial/status guards, running version, dev, rail keyboard, narrow160. '+output);
}finally{await browser.close()}
