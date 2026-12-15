import {selectOption, selectValue} from './select-driver.mjs';
// Combined app fixture: all backend operations are mocked; no real microphone,
// agent launch, build or restart occurs. Run against the integrated Vite preview.
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
const browser = await chromium.launch({executablePath:process.env.BROWSER_EXECUTABLE || '/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox','--use-fake-ui-for-media-stream','--use-fake-device-for-media-stream']});
const page=await browser.newPage({viewport:{width:1600,height:1100},deviceScaleFactor:1});
page.setDefaultTimeout(10000);
await page.emulateMedia({reducedMotion:'reduce'});
const errors=[];page.on('pageerror',e=>errors.push(e.message));
const base='/home/alex';const source=base+'/.config/hivemind/instructions/global.md';
const content=new Map([
 [source,'# How we work\n\nKeep instructions short, useful and shared across our agents.\n\n## Communication\n\n- Explain the result first.\n- Use plain language and concrete examples.\n- Ask when a decision changes the project’s direction.\n\n## Project work\n\nRead the project instructions before changing code. Keep project-specific facts in the memory vault.\n\n## Shared memory\n\nRead relevant notes in ~/agent-memory. Check that a note applies to the current project before using it.\n'],
 [base+'/.claude/CLAUDE.md','# Claude instructions\n\nKeep project rules in the shared source.\n'],
 [base+'/.agents/skills/review-changes/SKILL.md','---\nname: review-changes\ndescription: Review changes for correctness, clarity and test coverage.\n---\n\n# Review changes\n\n## Before reviewing\n\nRead the diff and identify the behavior that changed.\n\n## Report findings\n\n- Prioritize correctness and data loss.\n- Include a concrete reproduction when possible.\n- Explain the impact in plain language.\n'],
 [base+'/agent-memory/project-conventions.md','# Project conventions\n\n## Hivemind\n\nThe frontend uses Svelte and the backend uses Go. Theme tokens are defined centrally.\n\n## Testing\n\nRun the relevant Go tests and the frontend checks after a change.\n']
]);
let entries=[
 {path:source,name:'Shared instructions',kind:'instructions',description:'The source for this scope',agents:[],shared:true,exists:true},
 {path:base+'/.claude/CLAUDE.md',name:'~/.claude/CLAUDE.md',kind:'instructions',description:'Agent instructions',agents:['claude'],exists:true},
 {path:base+'/.agents/skills/review-changes/SKILL.md',name:'review-changes',kind:'skills',description:'Review code changes',agents:['claude','codex','copilot'],shared:true,exists:true,skillDir:base+'/.agents/skills/review-changes'},
 {path:base+'/agent-memory/project-conventions.md',name:'project-conventions.md',kind:'memories',description:'Shared vault',agents:[],shared:true,exists:true},
 ...['release-checklist','frontend-quality','debug-build'].map(name=>({path:base+'/.agents/skills/'+name+'/SKILL.md',name,kind:'skills',description:'Reusable workflow',agents:['codex','copilot'],shared:true,exists:true,skillDir:base+'/.agents/skills/'+name})),
 {path:base+'/.claude/plugins/cache/tools/docs/1.0/plugin.json',name:'docs · 1.0',kind:'plugins',description:'Installed package',agents:['claude'],exists:true,readOnly:true}
];
let enabled=true,stale=false,revision=1;
const targets=['claude','codex','copilot'].map((a,i)=>({name:a==='claude'?'~/.claude/CLAUDE.md':a==='codex'?'~/.codex/AGENTS.md':'~/.copilot/copilot-instructions.md',path:base+'/'+a+'/instructions.md',readBy:[a],state:i===2?'drifted':'in-sync'}));
const state=()=>({scopes:enabled?['global']:[],checked:new Date().toISOString(),worker:'app',updated:0,errors:[]});
let calls=[];
let build={directory:'/work/hivemind',executable:'/home/alex/.local/bin/hivemind',phase:'',log:'',error:'',binary:'/work/hivemind/bin/rebuild-example/hivemind',canRestart:true};
let statusReads=0;
let builds=0,restarts=0,restartBlocked=true;
let recoveryDecided=false;
const recoveryUI={project:'',active:'workspace',tabs:['workspace']};
const recoveryState=()=>({revision:'fixture',saved:'2026-11-02T10:30:00Z',ui:recoveryUI,items:recoveryDecided?[]:[{id:'live',kind:'codex',title:'Existing agent',dir:'/work/hivemind',conversation:'saved',pane:'%12',window:1,index:0,status:'Running in tmux · reattach',available:true}],problem:'',decided:recoveryDecided,invalid:false});
const voiceValues={};
let audio=null,seq=0,transcriptions=0,clears=0,pastes=[];
let microphoneFailure=false,pasteFailure=false;
await page.addInitScript(()=>{
 window.__testTracks=[];
 const real=navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
 navigator.mediaDevices.getUserMedia=async constraints=>{
  if(window.__denyMic) throw new DOMException('Denied','NotAllowedError');
  const stream=await real(constraints);window.__testTracks.push(...stream.getTracks());return stream;
 };
});
await page.route('**/wails/runtime',async route=>{
 const body=route.request().postDataJSON();const full=body.args?.methodName||'';const method=full.replace('github.com/Andr0id88/hivemind/internal/services.','');const args=body.args?.args||[];
 calls.push(method);
 let result=null;
 switch(method){
  case 'RecoveryService.State':result=recoveryState();break;
  case 'RecoveryService.Resume':recoveryDecided=true;result={state:recoveryState(),tabs:[{id:'tmux-1',title:'Workspace',dir:'/work/hivemind',kind:'workspace',savedTab:'workspace'}],ui:recoveryUI};break;
  case 'RecoveryService.Current':result={tabs:[],ui:{project:'',active:'',tabs:[]}};break;
  case 'VoiceService.Engine':result={ready:true,captureReady:true,binary:'/local/whisper-cli',model:'/local/multilingual.bin'};break;
  case 'VoiceService.Devices':result=[{id:'elgato',name:'Elgato Wave 3 Mono',available:true,muted:false},{id:'webcam',name:'Webcam microphone',available:true,muted:false},{id:'jack',name:'Unplugged input',available:false,muted:false}];break;
  case 'VoiceService.Start':
   if(microphoneFailure){await route.fulfill({status:500,contentType:'text/plain',body:'The selected microphone is unavailable.'});return;}
   audio={id:String(++seq),recording:true,transcribing:false,playing:false,seconds:1.2,level:38,peak:38,hasAudio:false,transcript:'',error:''};result=audio;break;
  case 'VoiceService.Status':result=audio;break;
  case 'VoiceService.Stop':audio={...audio,recording:false,playing:false,transcribing:false,hasAudio:true,level:0};result=audio;break;
  case 'VoiceService.Clear':clears++;audio=null;break;
  case 'VoiceService.Play':audio={...audio,playing:true};setTimeout(()=>{if(audio)audio={...audio,playing:false};},400);break;
  case 'VoiceService.Transcribe':transcriptions++;audio={...audio,transcribing:true};setTimeout(()=>{if(audio)audio={...audio,transcribing:false,transcript:args[1]==='no'?'Hei, jeg vil skrive på norsk.':'Please open the project and run the tests.'};},500);break;
  case 'TerminalService.OpenWorkspace':result={id:'tmux-1',title:'Workspace',dir:'/work/hivemind'};break;
  case 'TerminalService.WorkspacePanes':result=[{id:'%12',window:1,index:0,windowName:'Codex',active:true,windowActive:true,dir:'/work/hivemind',command:'codex',agent:'codex',session:'test-session'}];break;
  case 'TerminalService.Output':result={entries:[],after:0};break;
  case 'TerminalService.Paste':
   if(pasteFailure){await route.fulfill({status:500,contentType:'text/plain',body:"That agent's pane is gone"});return;}
   pastes.push(args);break;
  case 'ModelService.Reasoning':result={model:args[1],source:'Fixture reasoning cache',fetchedAt:'2026-11-04',clientVersion:'fixture',default:'medium',choices:[{effort:'medium',description:'Fixture medium effort'},{effort:'high',description:'Fixture high effort'}]};break;
 case 'ModelService.Choices':result={models:[],current:{model:'gpt-6-astra',source:'default'}};break;
  case 'SettingsService.All':result={values:{'startup.view':{value:'config',source:'ui'},'sidebar.mode':{value:'pinned',source:'ui'},'workspace.background':{value:'none',source:'ui'},...voiceValues},problems:[],path:base+'/.config/hivemind/config.toml'};break;
  case 'SettingsService.Schema':result=[{key:'voice.language',group:'Voice',label:'Spoken language',kind:'string',noRow:true,default:'en',pattern:'^(auto|[a-z]{2,3})$',choices:[{value:'auto',label:'Detect automatically'},{value:'en',label:'English'},{value:'no',label:'Norwegian'}]}];break;
  case 'SettingsService.Set':voiceValues[args[0]]={value:args[1],source:'ui'};break;
  case 'TerminalService.PermissionPreview':result={mode:'configured',source:'Fixture configured defaults',fields:[],warnings:[],error:'',capability:{supported:true,version:'fixture',problem:''}};break;
  case 'DeveloperService.Status':if(++statusReads===1)await new Promise(resolve=>setTimeout(resolve,400));result=build;break;
  case 'DeveloperService.Source':result={saved:'',detected:build.directory,resolved:build.directory,executable:'/fixture/hivemind',problem:''};break;
  case 'DeveloperService.Build':build={...build,phase:'building',error:'',log:'Compiling saved changes…'};builds++;setTimeout(()=>{build={...build,phase:builds===1?'failed':'ready',error:builds===1?'Example compiler error':'',log:builds===1?'Compiler: example failure':'Build complete'};},500);break;
  case 'DeveloperService.Restart':restarts++;if(!restartBlocked)break;await route.fulfill({status:500,contentType:'text/plain',body:'Close the separate terminal tab before restarting.'});return;
  case 'DeveloperService.Cancel':build={...build,phase:'failed',error:'Cancelled'};break;
  case 'UserConfigService.Get':result={path:'',keys:{}};break;
  case 'OverviewService.Get':result={generatedAt:new Date().toISOString(),agents:[],daily:[],recent:[],tapEnabled:false};break;
  case 'SessionsService.Directories':result=['/work/hivemind','/work/website'];break;
  case 'SessionsService.ProjectFavourites':case 'TerminalService.List':result=[];break;
  case 'InboxService.Get':case 'ConflictService.Find':result=[];break;
  case 'ConfigService.Instructions':result={scope:args[0],files:[],agents:[]};break;
  case 'KnowledgeService.List':result={entries,warnings:[],source:{name:args[0],source,sourceExists:true,targets},vault:base+'/agent-memory'};break;
  case 'KnowledgeService.SyncStatus':case 'KnowledgeService.SyncNow':result=state();break;
  case 'KnowledgeService.SetSync':enabled=args[1];break;
  case 'KnowledgeService.Open':result={path:args[1],resolved:args[1],text:content.get(args[1])||'# Reference\n\nReusable notes.\n',revision:String(revision)};break;
  case 'KnowledgeService.Save':
   if(stale){await route.fulfill({status:500,contentType:'text/plain',body:'The file changed since the preview; look again'});return;}
   revision++;content.set(args[1].path,args[2]);result={...args[1],text:args[2],revision:String(revision)};break;
  case 'KnowledgeService.ShareSkill':result=[];break;
  case 'KnowledgeService.Create':{
   const path=base+'/.agents/skills/'+args[2]+'/SKILL.md';content.set(path,args[3]);entries.push({path,name:args[2],kind:args[1],description:'New workflow',agents:['codex','copilot'],exists:true,shared:true,skillDir:path.replace('/SKILL.md','')});result={path,resolved:path,text:args[3],revision:'1'};break;
  }
  case 'SourceService.Preview':case 'SourceService.PreviewPull':result={target:args[1],text:content.get(source),before:'old',sourceHash:'source',diff:{lines:[{op:'-',text:'Agent-only rule'},{op:'+',text:'Shared rule'}],added:1,removed:1,same:false,tooLong:false},overwrites:true};break;
  case 'SourceService.Write':targets.find(t=>t.path===args[1].target).state='in-sync';break;
 }
 await route.fulfill({status:200,contentType:'application/json',body:JSON.stringify(result)});
});
try {
 await page.goto(process.env.INTEGRATION_URL || 'http://127.0.0.1:9270/');
 await page.getByRole('button',{name:'Resume last workspace',exact:true}).click();
 await page.getByRole('dialog',{name:'Resume last workspace',exact:true}).waitFor({state:'hidden'});
 assert.equal(calls.filter(x=>x==='TerminalService.OpenWorkspace').length,0,'recovery adopts the already-opened workspace');
 await page.getByRole('button',{name:'Knowledge',exact:true}).click();
 await page.getByRole('tab',{name:'Instructions',exact:true}).click();
 const editor=page.getByRole('textbox',{name:'File contents',exact:true});await editor.waitFor();
 const original=await editor.inputValue();
 await editor.focus();await editor.evaluate(el=>el.setSelectionRange(el.value.length,el.value.length));
 await page.keyboard.press('Control+Space');await page.keyboard.press('v');
 const dialog=page.getByRole('dialog',{name:'Voice typing',exact:true});await dialog.waitFor();
 await dialog.getByRole('button',{name:'Stop & transcribe'}).waitFor();
 await dialog.getByRole('checkbox',{name:'Review before inserting'}).check();
 await page.screenshot({path:'/tmp/hivemind-dictation-recording.png',fullPage:true});
 await page.keyboard.press('Control+Enter');
 await page.waitForFunction(()=>document.querySelector('textarea[placeholder="Your words will appear here…"]')?.value.includes('Please open'));
 await page.screenshot({path:'/tmp/hivemind-dictation-review.png',fullPage:true});
 await dialog.getByRole('button',{name:'Insert text',exact:true}).click();
 await dialog.waitFor({state:'hidden'});
 assert.equal(await editor.inputValue(),original+'Please open the project and run the tests.');
 assert.equal(pastes.length,0);assert.ok(clears>0);
 await page.getByRole('button',{name:'Save changes',exact:true}).click();
 await page.getByRole('button',{name:'Save changes',exact:true}).waitFor();
 await editor.focus();await page.keyboard.press('Control+Space');await page.keyboard.press('v');
 await dialog.getByRole('button',{name:'Stop & transcribe'}).click();
 await page.waitForFunction(()=>document.querySelector('textarea[placeholder="Your words will appear here…"]')?.value.includes('Please open'));
 await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});
 await page.getByRole('button',{name:/Build and updates$/}).click();
 await page.getByRole('button',{name:'Rebuild & reload',exact:true}).click();
 await page.getByRole('dialog',{name:'Rebuild & reload',exact:true}).getByText('/work/hivemind',{exact:true}).waitFor();
 assert.equal(await page.getByRole('textbox',{name:'Hivemind source folder',exact:true}).count(),0);
 await page.getByRole('button',{name:'Review voice transcript',exact:true}).waitFor();
 await page.getByRole('heading',{name:'Build failed',exact:true}).waitFor();
 assert.equal(await page.getByRole('button',{name:'Retry build',exact:true}).isEnabled(),true);
 assert.equal(builds,1,'a hidden transcript permits building');
 await page.getByRole('button',{name:'Retry build',exact:true}).click();
 await page.getByRole('heading',{name:'Restart paused',exact:true}).waitFor();
 assert.equal(await page.getByRole('button',{name:'Reload now',exact:true}).isDisabled(),true);
 assert.equal(restarts,0,'a retained transcript blocks restart after a successful retry');
 await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'Rebuild & reload',exact:true}).waitFor({state:'hidden'});
 await editor.focus();await page.keyboard.press('Control+Space');await page.keyboard.press('v');
 await dialog.getByRole('textbox',{name:'Review transcript'}).fill('');
 await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});
 await page.getByRole('button',{name:'Settings',exact:true}).click();
 await page.getByRole('button',{name:'Voice',exact:true}).click();
 await selectOption(page.getByRole('combobox',{name:'Microphone',exact:true}), 'elgato');
 await page.getByRole('combobox',{name:'Microphone',exact:true}).press('Enter');
 assert.equal(await page.getByRole('option').count(),4);await page.keyboard.press('Escape');
 await selectOption(page.getByRole('combobox',{name:'Spoken language',exact:true}), 'no');
 await page.getByRole('button',{name:'Test microphone',exact:true}).click();
 await page.getByRole('button',{name:'Stop test',exact:true}).click();
 await page.getByRole('button',{name:'Play recording',exact:true}).click();
 await page.getByText('Playing your recording through the system output…',{exact:true}).waitFor();
 await page.getByRole('button',{name:'Stop playback',exact:true}).click();
 await page.getByRole('button',{name:'Transcribe recording',exact:true}).click();
 await page.getByRole('textbox',{name:'Test transcript',exact:true}).waitFor();
 assert.match(await page.getByRole('textbox',{name:'Test transcript'}).inputValue(),/på norsk/);
 await page.screenshot({path:'/tmp/hivemind-voice-native-settings.png',fullPage:true});
 await page.getByRole('button',{name:'Discard recording',exact:true}).click();
 microphoneFailure=true;await page.getByRole('button',{name:'Test microphone',exact:true}).click();
 await page.getByText('The selected microphone is unavailable.',{exact:true}).waitFor();microphoneFailure=false;
 await page.getByRole('button',{name:'Terminals',exact:true}).click();
 await page.keyboard.press('Control+Space');await page.keyboard.press('n');
 await page.getByRole('dialog',{name:'New terminal',exact:true}).getByRole('radio',{name:/Codex/}).click();
 await page.getByRole('button',{name:'Open',exact:true}).click();
 await page.getByRole('dialog',{name:'New terminal',exact:true}).waitFor({state:'hidden'});
 await page.waitForTimeout(100);
 await page.locator('.xterm-helper-textarea').focus();
 await page.keyboard.press('Control+Space');await page.keyboard.press('v');
 await dialog.getByText('Insert into: codex · pane %12',{exact:true}).waitFor();
 assert.equal(await dialog.getAttribute('aria-modal'),'false','terminal recording starts compact');
 assert.equal(await page.locator('.xterm-helper-textarea').evaluate(el=>el===document.activeElement),true,'recording keeps terminal focus');
 await dialog.getByRole('button',{name:'Restore',exact:true}).click();
 await dialog.getByRole('button',{name:'Stop & transcribe'}).click();
 await page.waitForFunction(()=>document.querySelector('textarea[placeholder="Your words will appear here…"]')?.value.includes('på norsk'));
 pasteFailure=true;await dialog.getByRole('button',{name:'Insert text',exact:true}).click();
 await dialog.getByText("That agent's pane is gone",{exact:true}).waitFor();
 assert.match(await dialog.getByRole('textbox',{name:'Review transcript'}).inputValue(),/på norsk/);
 pasteFailure=false;
 await dialog.getByRole('textbox',{name:'Review transcript'}).fill('Hei, æ ø å.\nPlease run the tests.');
 await dialog.getByRole('button',{name:'Insert text',exact:true}).click();
 await dialog.waitFor({state:'hidden'});
 assert.deepEqual(pastes,[['%12','','Hei, æ ø å. Please run the tests.']]);
 assert.equal(calls.filter(x=>x==='TerminalService.Send').length,0);
 // The everyday terminal path inserts automatically while the compact panel
 // leaves focus in the terminal. Review is an explicit alternative.
 await page.locator('.xterm-helper-textarea').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('v');
 await dialog.getByRole('button',{name:'Restore',exact:true}).click();
 await dialog.getByRole('checkbox',{name:'Review before inserting'}).uncheck();
 await dialog.getByRole('button',{name:'Minimize',exact:true}).click();
 await page.waitForFunction(()=>document.activeElement?.classList.contains('xterm-helper-textarea'));
 await dialog.getByRole('button',{name:'Stop & transcribe'}).click();
 await dialog.waitFor({state:'hidden'});
 assert.deepEqual(pastes[1],['%12','','Hei, jeg vil skrive på norsk.']);
 assert.equal(calls.filter(x=>x==='TerminalService.Send').length,0,'automatic dictation never submits the prompt');
 await page.locator('.xterm-helper-textarea').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('v');
 await dialog.getByRole('button',{name:'Stop & transcribe'}).waitFor();
 await dialog.getByRole('button',{name:'Restore',exact:true}).click();
 await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});await page.waitForTimeout(200);assert.equal(audio,null);
 for(const [width,height] of [[375,812],[812,375],[1280,900]]){
  await page.setViewportSize({width,height});await page.locator('.xterm-helper-textarea').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('v');
  await dialog.waitFor();await dialog.getByRole('button',{name:'Stop & transcribe'}).waitFor();
  await dialog.getByRole('button',{name:'Restore',exact:true}).click();
  if(width===1280)await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
  await page.waitForTimeout(600);
  await page.screenshot({path:`/tmp/hivemind-dictation-${width}.png`,fullPage:true});
  assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth),width);
  await page.keyboard.press('Escape');await dialog.waitFor({state:'hidden'});await page.waitForTimeout(200);
 }
 await page.setViewportSize({width:1600,height:1100});
 await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
 // Reset the fake compiler sequence for the separate restart-guard scenario.
 builds=0;
 await page.getByRole('button',{name:/Build and updates$/}).click();
 await page.getByRole('button',{name:'Rebuild & reload',exact:true}).click();
 await page.getByRole('heading',{name:'Build failed',exact:true}).waitFor();
 assert.equal(restarts,0);
 await page.getByRole('button',{name:'Retry build',exact:true}).click();
 await page.getByText('Close the separate terminal tab before restarting.',{exact:true}).waitFor();
 assert.equal(restarts,1);
 await page.screenshot({path:'/tmp/hivemind-integrated-rebuild.png',fullPage:true});
 restartBlocked=false;await page.getByRole('button',{name:'Reload now',exact:true}).click();
 await page.getByRole('heading',{name:'Reloading Hivemind…',exact:true}).waitFor();assert.equal(restarts,2);
 assert.deepEqual(errors,[]);
 console.log(JSON.stringify({result:'PASS',transcriptions,clears,pastes,checks:['full app startup recovery adopts workspace','rebuild protects transcript','failed build never restarts','restart guard and retry','leader v from editor and xterm','English/Norwegian','real device choices','playback control','field insertion at cursor','terminal bracketed paste without Enter','missing target keeps transcript','escape cancels recording','responsive and large text'],errors}));
} catch(e) { console.log(JSON.stringify({audio,errors,calls:calls.slice(-25),html:await page.getByRole('dialog',{name:'Voice typing',exact:true}).innerText({timeout:1000}).catch(()=>'' )})); await page.screenshot({path:'/tmp/hivemind-dictation-failure.png'});throw e; } finally {await browser.close();}
