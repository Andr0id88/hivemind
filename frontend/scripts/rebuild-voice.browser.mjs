// Real rebuild, dictation and recorder components, fake RPCs only. Never records audio or restarts an app.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const base=process.env.REBUILD_TEST_URL||'http://127.0.0.1:19273';
const output=process.env.REBUILD_REVIEW_DIR||'/tmp/hivemind-rebuild-voice';await fs.mkdir(output,{recursive:true});
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1280,height:1000}}),errors=[];page.setDefaultTimeout(10000);page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{window.calls=[];window.build={directory:'/fixture/source',phase:'',log:'',error:'',canRestart:true};window.copyFails=true;window.insertFails=true;});
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/rebuild-voice.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>`}));
await page.route('**/src/lib/keys/global.ts',r=>r.fulfill({contentType:'text/javascript',body:'export const go=view=>{window.destination=view;};'}));
await page.route('**/src/lib/terminals.svelte.ts',r=>r.fulfill({contentType:'text/javascript',body:'export const terminals={context:async()=>null,focusActive:()=>true};'}));
await page.route('**/src/lib/api/rpc.ts',r=>r.fulfill({contentType:'text/javascript',body:`
export const errText=e=>e.message;
export const service=name=>async(method,...args)=>{
 window.calls.push({name,method,args});
 if(name==='SettingsService'){if(method==='Schema')return [];if(method==='All')return {values:{},problems:[],path:'/fixture/config.toml'};}
 if(name==='VoiceService'){if(method==='Devices')return [];if(method==='Engine')return {ready:true,captureReady:true};throw Error('Unexpected audio operation '+method);}
 if(name==='PasteService'){if(window.copyFails)throw Error('Clipboard fixture failure');return;}
 if(name==='TerminalService'&&method==='Paste'){if(window.insertFails)throw Error('Insert fixture failure');return;}
 if(name!=='DeveloperService')return;
 if(method==='Status')return {...window.build};
 if(method==='Source')return {saved:'',detected:'/fixture/source',resolved:'/fixture/source',executable:'/fixture/app',problem:''};
 if(method==='Build'){window.build={...window.build,phase:'building',log:'Fixture compiler output'};return;}
 if(method==='Restart'){window.build.phase='restarting';return;}
};`}));
const calls=method=>page.evaluate(method=>window.calls.filter(c=>c.name==='DeveloperService'&&c.method===method),method);
const click=(name,scope=page)=>scope.getByRole('button',{name,exact:true}).click();
async function complete(){await page.evaluate(()=>window.build={...window.build,phase:'ready',log:'Fixture build complete'});}
async function openVoice(){await click('Review voice transcript');await page.getByRole('dialog',{name:'Voice typing'}).waitFor();}
async function closeVoice(){await click('Close',page.getByRole('dialog',{name:'Voice typing'}));await page.getByRole('dialog',{name:'Rebuild & reload'}).waitFor();}
async function fits(){assert.equal(await page.getByRole('dialog').evaluate(el=>el.scrollWidth<=el.clientWidth+1),true,'dialog content fits narrow viewport');}
try{
 await page.goto(base+'/');await click('Rebuild & reload');await page.getByRole('heading',{name:'Building your changes',exact:true}).waitFor();
 assert.equal((await calls('Build')).length,1,'retained transcript allows compilation');
 const blockers=page.getByRole('region',{name:'Before restarting'}),consoleBox=page.getByRole('region',{name:'Build output'});
 assert((await blockers.boundingBox()).y<(await consoleBox.boundingBox()).y,'specific blocker is above compiler output');
 await complete();await page.getByRole('heading',{name:'Restart paused',exact:true}).waitFor();await page.waitForTimeout(4500);assert.equal((await calls('Restart')).length,0);
 await page.screenshot({path:output+'/restart-blocker-desktop.png'});
 await openVoice();assert.equal(await page.getByLabel('Review transcript').inputValue(),'Retained fixture transcript');
 await click('Copy text');await page.getByRole('alert').filter({hasText:'Clipboard fixture failure'}).waitFor();assert.equal(await page.getByLabel('Review transcript').inputValue(),'Retained fixture transcript');
 await click('Insert text');await page.getByRole('alert').filter({hasText:'Insert fixture failure'}).waitFor();assert.equal(await page.getByLabel('Review transcript').inputValue(),'Retained fixture transcript');
 await page.evaluate(()=>window.copyFails=false);await click('Copy text');await page.getByRole('button',{name:'Copied',exact:true}).waitFor();
 await closeVoice();assert.equal(await page.getByRole('button',{name:'Reload now',exact:true}).isDisabled(),true,'copy and closing keep the transcript');assert.equal((await calls('Build')).length,1,'review returns to existing artifact');
 await page.waitForFunction(()=>document.activeElement?.textContent==='Review voice transcript');
 await page.setViewportSize({width:390,height:844});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
 await blockers.scrollIntoViewIfNeeded();await fits();await page.screenshot({path:output+'/restart-blocker-large.png'});
 await openVoice();await page.getByLabel('Review transcript').scrollIntoViewIfNeeded();await fits();await page.screenshot({path:output+'/transcript-review-large.png'});
 await page.getByRole('button',{name:'Discard transcript',exact:true}).focus();await page.keyboard.press('Enter');assert.equal(await page.getByLabel('Review transcript').inputValue(),'');
 await closeVoice();await page.waitForFunction(()=>document.activeElement?.textContent==='Reload now');assert.equal(await page.getByRole('button',{name:'Reload now',exact:true}).isEnabled(),true);
 assert.equal(await page.evaluate(()=>window.calls.filter(c=>c.name==='VoiceService'&&c.method==='Start').length),0,'review/discard never starts microphone');
 // An unsaved item created after the successful build still blocks replacement.
 await page.evaluate(()=>window.rebuildVoiceFixture.drafts.set('global\0/fixture/note.md',{doc:{},text:'new draft'}));assert.equal(await page.getByRole('button',{name:'Reload now',exact:true}).isDisabled(),true);
 await page.evaluate(()=>window.rebuildVoiceFixture.drafts.clear());
 await page.evaluate(()=>{const f=window.rebuildVoiceFixture;const p=new f.ProposalDraft(null,null,'');p.brief='Keep this proposal';f.proposalDrafts.set('global',p);});assert.equal(await page.getByRole('button',{name:'Reload now',exact:true}).isDisabled(),true);
 await page.evaluate(()=>window.rebuildVoiceFixture.proposalDrafts.clear());await click('Reload now');await page.getByRole('heading',{name:'Reloading Hivemind…',exact:true}).waitFor();assert.equal((await calls('Restart')).length,1);
 // A transcript retained during compilation cancels the automatic restart, even
 // if later resolved. Failed builds can also be retried while text is retained.
 await page.reload();await page.evaluate(()=>window.rebuildVoiceFixture.dictation.text='');await click('Rebuild & reload');await page.getByRole('heading',{name:'Building your changes',exact:true}).waitFor();
 await page.evaluate(()=>window.rebuildVoiceFixture.dictation.text='Created during compilation');await page.getByRole('region',{name:'Before restarting'}).waitFor();
 await page.evaluate(()=>window.build={...window.build,phase:'failed',error:'Fixture compiler failure'});await page.getByRole('heading',{name:'Build failed',exact:true}).waitFor();await click('Retry build');await page.getByRole('heading',{name:'Building your changes',exact:true}).waitFor();assert.equal((await calls('Build')).length,2,'retry works with retained text');
 await complete();await page.getByRole('heading',{name:'Restart paused',exact:true}).waitFor();
 await openVoice();await page.evaluate(()=>window.insertFails=false);await click('Insert text');await page.getByRole('dialog',{name:'Rebuild & reload'}).waitFor();assert.equal(await page.evaluate(()=>window.rebuildVoiceFixture.dictation.text),'','successful insertion resolves transcript');
 await page.waitForTimeout(4500);assert.equal((await calls('Restart')).length,0,'resolving a blocker does not re-enable automatic restart');
 assert.deepEqual(errors,[]);console.log('PASS: compile with retained text, restart-only guards, direct voice review, copy/insert failure retention, explicit discard, focus return and narrow160%.');
}finally{await browser.close();}
