import assert from'node:assert/strict';import fs from'node:fs/promises';import{fileURLToPath}from'node:url';import{createServer}from'vite';
const{chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');const out=process.env.NAVIGATION_REVIEW_DIR||'/tmp/hivemind-navigation-menu';await fs.mkdir(out,{recursive:true});const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();const base=`http://127.0.0.1:${server.httpServer.address().port}`,browser=await chromium.launch({executablePath:process.env.BROWSER_BIN,headless:true,args:['--no-sandbox']}),page=await browser.newPage({viewport:{width:1200,height:900}});page.setDefaultTimeout(12000);let errors=[],calls=[],overrides={};page.on('pageerror',e=>errors.push(e.message));
await page.route(base+'/',r=>r.fulfill({contentType:'text/html',body:`<html><body><div id="app"></div><script type="module">import{mount}from'/node_modules/.vite/deps/svelte.js';import Fixture from '/scripts/fixtures/navigation-menu.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(Fixture,{target:document.getElementById('app')});</script></body></html>`}));await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));await page.route('**/wails/runtime',async route=>{const b=route.request().postDataJSON(),m=(b.args?.methodName||'').replace('github.com/Andr0id88/hivemind/internal/services.','');calls.push(m);let result=null;switch(m){case'SettingsService.All':result={values:{'defaults.agent':{value:'claude',source:'ui'}},problems:[],path:'/fixture/config.toml'};break;case'SettingsService.Schema':result=[];break;case'UserConfigService.Get':result={keys:overrides,path:'/fixture/config.toml'};break;case'ModelService.Choices':result={models:[{name:'fixture-model'}],current:{model:'fixture-model',source:'fixture configuration'}};break;case'SessionsService.Directories':case'SessionsService.ProjectFavourites':case'TerminalService.WorkspacePanes':result=[];break;case'PreviewService.History':result={sets:[],problems:[]};break;case'PromptService.List':result={prompts:[],errors:[]};break;}await route.fulfill({contentType:'application/json',body:JSON.stringify(result)});});
const menu=()=>page.getByRole('dialog',{name:'Navigate Hivemind',exact:true});async function open(key='m'){await page.keyboard.press('Control+Space');await page.keyboard.press(key);await menu().waitFor();await page.waitForFunction(()=>document.activeElement?.closest('[role=dialog]')?.getAttribute('aria-label')==='Navigate Hivemind');}async function focusName(name){await page.waitForFunction(name=>document.activeElement?.getAttribute('aria-label')===name,name);}async function close(){await page.keyboard.press('Escape');await menu().waitFor({state:'hidden'});}
try{
 await page.goto(base+'/');await page.getByLabel('Fixture ready').filter({hasText:'true'}).waitFor();await page.getByLabel('Work draft').focus();
 // Open another menu before the view's deferred focus runs.
 const focused=await page.evaluate(async()=>{
  const {go}=await import('/src/lib/keys/global.ts');
  const {nav}=await import('/src/lib/nav.svelte.ts');
  go('hive');
  nav.navigationMenu=true;
  await new Promise(resolve=>setTimeout(resolve,0));
  return document.activeElement?.getAttribute('aria-label')??document.activeElement?.tagName;
 });
 assert.equal(focused,'Work','delayed view focus must not leave the newly opened menu');
 await close();await focusName('Work draft');
 await open();await focusName('Work');assert.equal(await menu().getByRole('button').count(),7);assert.equal(await page.getByRole('heading',{level:1}).innerText(),'Work');await page.keyboard.press('j');await focusName('Terminals');await page.keyboard.press('k');await focusName('Work');await page.keyboard.press('Tab');await focusName('Terminals');await page.keyboard.press('Shift+Tab');await focusName('Work');await page.keyboard.press('End');await focusName('Settings');await page.keyboard.press('Home');await focusName('Overview');await page.screenshot({path:out+'/navigation-normal.png'});
 const footerGap=await menu().evaluate(el=>el.getBoundingClientRect().bottom-el.querySelector('footer').getBoundingClientRect().bottom);
 assert(footerGap<=2,`empty space below navigation footer: ${footerGap}px`);
 await close();await focusName('Work draft');assert.equal(await page.getByLabel('Work draft').inputValue(),'Retained draft');
 await page.getByLabel('Terminal input fixture').focus();await open();await focusName('Work');await page.keyboard.press('j');await page.keyboard.press('l');await menu().waitFor({state:'hidden'});await page.getByRole('heading',{level:1,name:'Terminals',exact:true}).waitFor();assert.equal(await page.getByLabel('Terminal input fixture').inputValue(),'');await page.waitForFunction(()=>document.activeElement?.tagName==='MAIN');
 await open();await focusName('Terminals');await page.keyboard.press('End');await page.keyboard.press('Enter');await page.getByRole('heading',{level:1,name:'Settings',exact:true}).waitFor();await open();await focusName('Settings');await close();
 await page.locator('main').focus();await page.keyboard.press('g');await page.keyboard.press('m');await page.getByRole('heading',{level:1,name:'Knowledge',exact:true}).waitFor();await open();await focusName('Knowledge');await close();
 await page.getByRole('button',{name:'Fixture toggle failed destination'}).click();await open();await focusName('Knowledge');await page.keyboard.press('Enter');await menu().getByText('Fixture Knowledge destination unavailable',{exact:true}).waitFor();await focusName('Knowledge');await close();await page.getByRole('button',{name:'Fixture toggle failed destination'}).click();
 // A failed direct shortcut must show the error without an unhandled rejection.
 await page.getByRole('button',{name:'Fixture toggle failed destination'}).click();
 await page.locator('main').focus();
 await page.keyboard.press('g');
 await page.keyboard.press('m');
 await page.getByText('Could not run command: Fixture Knowledge destination unavailable',{exact:true}).waitFor({timeout:2500});
 await page.getByRole('button',{name:'Fixture toggle failed destination'}).click();
 const draft=page.getByLabel('Work draft');
 async function runFromDraft(title) {
   await draft.focus();
   await page.keyboard.press('Control+Space');
   await page.keyboard.press('Space');
   await page.getByLabel('Find a command').fill(title);
   await page.keyboard.press('Enter');
 }
 // A command that opens a second dialog must preserve the original typing target.
 await runFromDraft('Navigate Hivemind');
 await focusName('Knowledge');
 await close();
 await page.waitForFunction(()=>document.activeElement!==document.body);
 assert(await draft.evaluate(el=>el===document.activeElement),'Escape from Navigate should return to the draft');
 await runFromDraft('Search every prompt');
 const conversations=page.getByLabel('Search conversations and notes');
 await conversations.waitFor();
 assert.equal(await conversations.inputValue(),'','do not search for the command name');
 await page.keyboard.press('Escape');
 assert(await draft.evaluate(el=>el===document.activeElement),'Escape from Search should return to the draft');
 // A failed project read must never start a window in the default directory.
 await page.route('**/wails/runtime',route=>{
   const {methodName='',args=[]}=route.request().postDataJSON().args??{};
   if(methodName.endsWith('SessionsService.Directories')&&args[0]===1)
     return route.fulfill({status:500,body:'Project history unavailable'});
   return route.fallback();
 });
 await runFromDraft('Shell in a new window, latest project');
 await page.getByRole('status').filter({hasText:'Project history unavailable'}).waitFor();
 assert.equal(await page.getByRole('heading',{level:1}).innerText(),'Knowledge');
 assert(!calls.includes('TerminalService.OpenWorkspace'),'a failed directory read launched a workspace');
 assert(await draft.evaluate(el=>el===document.activeElement),'a failed command must leave the draft focused');
 overrides={'go.brain':['g m','leader m']};await page.reload();await page.getByLabel('Fixture ready').filter({hasText:'true'}).waitFor();await page.locator('main').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('m');await page.getByRole('heading',{level:1,name:'Knowledge',exact:true}).waitFor();assert.equal(await menu().count(),0,'explicit old Leader m assignment wins');
 // The leader shortcut has the same failure behavior.
 await page.getByRole('button',{name:'Fixture toggle failed destination'}).click();
 await page.locator('main').focus();
 await page.keyboard.press('Control+Space');
 await page.keyboard.press('m');
 await page.getByText('Could not run command: Fixture Knowledge destination unavailable',{exact:true}).waitFor({timeout:2500});
 overrides={'navigation.menu':['leader z']};await page.reload();await page.getByLabel('Fixture ready').filter({hasText:'true'}).waitFor();await open('z');await close();overrides={};await page.reload();await page.getByLabel('Fixture ready').filter({hasText:'true'}).waitFor();
 await page.locator('main').focus();await page.keyboard.press('g');await page.keyboard.press('m');await page.getByRole('heading',{level:1,name:'Knowledge',exact:true}).waitFor();
 // The Previews dialog should return to the field that opened Navigate.
 await draft.focus();
 await open();
 await page.keyboard.press('End');
 await page.keyboard.press('k');
 await focusName('Previews');
 await page.keyboard.press('Enter');
 const previews=page.getByRole('dialog',{name:'Previews',exact:true});
 await previews.waitFor();
 await page.waitForFunction(()=>document.activeElement?.closest('[role=dialog]')?.getAttribute('aria-label')==='Previews');
 assert.equal(await menu().count(),0);
 await page.keyboard.press('Escape');
 await previews.waitFor({state:'hidden'});
 await page.waitForFunction(()=>document.activeElement!==document.body);
 assert(await draft.evaluate(el=>el===document.activeElement),'Escape from Previews should return to the draft');
 await open();await focusName('Knowledge');await close();
 // Plain m still belongs to the existing model picker inside New terminal.
 await page.locator('main').focus();await page.keyboard.press('Control+Space');await page.keyboard.press('n');await page.getByRole('dialog',{name:'New terminal',exact:true}).waitFor();await page.getByRole('button',{name:'Model',exact:true}).focus();await page.keyboard.press('m');await page.getByRole('dialog',{name:'Choose Claude Code model',exact:true}).waitFor();assert.equal(await menu().count(),0);await page.keyboard.press('Escape');await page.getByRole('dialog',{name:'New terminal',exact:true}).waitFor();await page.keyboard.press('Escape');
 for(const [width,height,scale] of [[390,720,1.6],[812,375,1]]){await page.setViewportSize({width,height});await page.evaluate(scale=>document.documentElement.style.setProperty('--ui-scale',String(scale)),scale);await page.getByLabel('Work draft').focus();await open();await focusName('Knowledge');await page.keyboard.press('End');await focusName('Settings');const r=await menu().getByRole('button',{name:'Settings',exact:true}).boundingBox();assert(r&&r.y>=0&&r.y+r.height<=height,'last destination visible in scrolling menu');assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'menu fits viewport width');await page.screenshot({path:out+`/navigation-${width}x${height}.png`});await close();await focusName('Work draft');}
 await page.getByRole('button',{name:'Fixture toggle failed destination'}).click();await open();await focusName('Knowledge');await page.keyboard.press('Enter');const failure=menu().getByText('Fixture Knowledge destination unavailable',{exact:true});await failure.waitFor();await focusName('Knowledge');const failureRect=await failure.boundingBox();assert(failureRect&&failureRect.y>=0&&failureRect.y+failureRect.height<=375,'failure remains visible on short viewport');await close();
 assert(!calls.some(m=>/TerminalService\.(Open|Place|OpenWorkspace)|SettingsService.Set|IssueService\.(Start|Resume)/.test(m)),'navigation fixture never launches or changes config');assert.deepEqual(errors,[]);console.log('PASS Leader m navigation/current view, jk/Enter/l/Escape/focus, direct Memory, custom overrides, model picker m, palette and narrow/short layouts '+out);
}catch(e){await page.screenshot({path:out+'/failure.png',fullPage:true});await fs.writeFile(out+'/failure.txt',(await page.locator('body').innerText())+'\n'+JSON.stringify(errors));throw e;}finally{await browser.close();await server.close();}
