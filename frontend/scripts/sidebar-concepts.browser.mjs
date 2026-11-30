// Real Sidebar components, isolated fixture services, temporary browser home.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {execFileSync} from 'node:child_process';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.SIDEBAR_REVIEW_DIR||'/tmp/hivemind-living-sidebar';
await fs.mkdir(out,{recursive:true});
const temp=await fs.mkdtemp('/tmp/sidebar-concept-browser-');
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox'],env:{...process.env,HOME:temp,XDG_CONFIG_HOME:temp+'/config',XDG_CACHE_HOME:temp+'/cache'}});
const page=await browser.newPage({viewport:{width:1300,height:950}});
const errors=[];page.on('pageerror',e=>errors.push(e.message));
const url=process.env.CONCEPT_URL||'http://127.0.0.1:9258/scripts/fixtures/sidebar-concepts.html';
const scene=page.locator('[data-living-scene]');
const menu=name=>page.locator('aside nav').getByRole('button',{name,exact:false});
const checkTarget=async row=>{
 const g=await row.evaluate(n=>{const r=n.getBoundingClientRect(),s=document.querySelector('[data-living-scene]').getBoundingClientRect();return r.top-s.top+r.height/2});
 await page.waitForFunction(y=>Math.abs(Number(document.querySelector('[data-living-scene]')?.getAttribute('data-target'))-y)<1,g);
};
try{
 await page.goto(url);await page.waitForSelector('[data-living-scene][data-live="true"]');
 await page.waitForTimeout(400);
 assert.equal(await page.getByLabel('Sidebar width',{exact:true}).inputValue(),'180');
 assert(!/State stale/.test(await page.locator('aside').innerText()));
 await menu('Knowledge').focus();await checkTarget(menu('Knowledge'));await page.keyboard.press('Enter');
 assert.equal(await menu('Knowledge').getAttribute('aria-current'),'page','keyboard changes the actual selected view');
 await menu('Work').hover();await checkTarget(menu('Work'));
 assert.equal(await menu('Knowledge').getAttribute('aria-current'),'page','hover never changes route');
 await page.getByRole('button',{name:'Pause motion'}).click();assert.equal(await scene.getAttribute('data-live'),'false');assert.equal(await scene.locator('.travel,.breath').count(),0);
 await page.getByRole('button',{name:'Play motion'}).click();assert.equal(await scene.getAttribute('data-live'),'true');
 await page.emulateMedia({reducedMotion:'reduce'});await page.waitForFunction(()=>document.querySelector('[data-living-scene]')?.getAttribute('data-live')==='false');assert.equal(await scene.locator('.travel,.breath').count(),0);
 await page.emulateMedia({reducedMotion:'no-preference'});await page.waitForFunction(()=>document.querySelector('[data-living-scene]')?.getAttribute('data-live')==='true');
 await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,value:true});document.dispatchEvent(new Event('visibilitychange'))});
 await page.waitForFunction(()=>document.querySelector('[data-living-scene]')?.getAttribute('data-live')==='false');
 await page.evaluate(()=>{delete document.hidden;document.dispatchEvent(new Event('visibilitychange'))});
 await page.waitForFunction(()=>document.querySelector('[data-living-scene]')?.getAttribute('data-live')==='true');
 await page.getByRole('button',{name:'Preview attention state'}).click();
 assert.match(await page.locator('.sidebar-needs').innerText(),/1/);
 await page.getByRole('button',{name:'Preview attention state'}).click();
 await menu('Terminals').click();await page.mouse.move(650,800);
 const shots=[];
 for(const [id,label] of [['wall','Hive Wall'],['living','Living Spine'],['iris','Obsidian Iris'],['vault','Hive Vault'],['tidal','Tidal Glass'],['scale','Night Scale']]){
  await page.getByRole('button',{name:new RegExp(label)}).click();await page.mouse.move(650,800);await page.waitForTimeout(350);
  if(id!=='wall'){
   await menu('Knowledge').focus();await checkTarget(menu('Knowledge'));await page.keyboard.press('Enter');
   assert.equal(await menu('Knowledge').getAttribute('aria-current'),'page',id+' keyboard selection');
   await menu('Work').hover();await checkTarget(menu('Work'));
   await page.getByRole('button',{name:'Pause motion'}).click();
   assert.equal(await scene.locator('.travel,.breath').count(),0,id+' pause');
   await page.getByRole('button',{name:'Play motion'}).click();
   await page.emulateMedia({reducedMotion:'reduce'});
   await page.waitForFunction(()=>document.querySelector('[data-living-scene]')?.getAttribute('data-live')==='false');
   assert.equal(await scene.locator('.travel,.breath').count(),0,id+' reduced motion');
   await page.emulateMedia({reducedMotion:'no-preference'});
   await menu('Terminals').click();await page.mouse.move(650,800);await page.waitForTimeout(150);
  }
  await page.screenshot({path:out+'/'+id+'-workspace.png'});
  await page.locator('aside').screenshot({path:out+'/'+id+'-sidebar.png'});
  const geom=await page.locator('aside').evaluate(side=>{const stage=side.querySelector('.navigation-stage').getBoundingClientRect(),nav=side.querySelector('.views').getBoundingClientRect();return{upper:nav.top-stage.top,lower:stage.bottom-nav.bottom}});
  assert(Math.abs(geom.upper-geom.lower)<2,'menu remains centered: '+JSON.stringify(geom));
  shots.push({id,label,data:(await fs.readFile(out+'/'+id+'-sidebar.png')).toString('base64')});
 }
 await page.getByRole('button',{name:/Obsidian Iris/}).click();
 await page.getByLabel('Sidebar width',{exact:true}).selectOption('280');await menu('Work').focus();await checkTarget(menu('Work'));
 await page.setViewportSize({width:1000,height:650});await page.waitForTimeout(200);await menu('Knowledge').focus();await checkTarget(menu('Knowledge'));
 assert.equal(await page.locator('aside').evaluate(n=>n.scrollWidth<=n.clientWidth),true);
 await page.screenshot({path:out+'/iris-short-wide.png'});
 await page.getByLabel('Sidebar width',{exact:true}).selectOption('180');
 await page.setViewportSize({width:390,height:850});await page.waitForTimeout(200);
 assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),'narrow preview has no horizontal overflow');
 await page.screenshot({path:out+'/iris-narrow.png',fullPage:true});
 await page.setViewportSize({width:1300,height:950});await page.getByRole('button',{name:/Living Spine/}).click();await menu('Terminals').click();await page.mouse.move(650,800);await page.waitForTimeout(250);
 const frames=out+'/frames';await fs.mkdir(frames,{recursive:true});
 for(let i=0;i<42;i++){
  if(i===4)await menu('Knowledge').hover();
  if(i===15)await menu('Knowledge').click();
  if(i===24)await menu('Work').focus();
  if(i===33)await page.keyboard.press('Enter');
  await page.locator('aside').screenshot({path:frames+'/'+String(i).padStart(3,'0')+'.png'});
  await page.waitForTimeout(65);
 }
 execFileSync('ffmpeg',['-y','-loglevel','error','-framerate','9','-i',frames+'/%03d.png','-filter_complex','[0:v]split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer','-loop','0',out+'/living-spine-motion.gif']);
 const sheet=await browser.newPage({viewport:{width:1020,height:1260}});
 await sheet.setContent('<html><body style="margin:0;background:#080b0e;color:#d9e5eb;font-family:Arial;padding:42px"><div style="font:11px monospace;letter-spacing:3px;color:#93c8da">HIVEMIND / SIDEBAR MATERIAL STUDIES</div><h1 style="font-size:29px;font-weight:500;margin:14px 0 8px">Your menu. Three atmospheres.</h1><p style="color:#9cabb5;font-size:13px;margin-bottom:28px">Actual sidebar components · 180 px width · centred menu · sample agent data</p><div style="display:flex;gap:28px">'+shots.slice(0,3).map((s,i)=>'<div style="flex:1"><div style="font:10px monospace;color:#93c8da;margin-bottom:8px">'+['CURRENT / REFERENCE','01 / ORGANIC','02 / FACETED'][i]+'</div><h2 style="font-size:18px;font-weight:400;margin:0 0 18px">'+s.label+'</h2><div style="padding:0 34px;background:#030607;border:1px solid #1c252a;border-radius:8px;overflow:hidden"><img style="width:180px;height:950px;object-fit:contain;display:block;margin:auto" src="data:image/png;base64,'+s.data+'"></div></div>').join('')+'</div></body></html>');
 await sheet.screenshot({path:out+'/comparison.png'});
 await sheet.setContent('<html><body style="margin:0;background:#080b0e;color:#d9e5eb;font-family:Arial;padding:42px"><div style="font:11px monospace;letter-spacing:3px;color:#93c8da">HIVEMIND / SIDEBAR MATERIAL STUDIES</div><h1 style="font-size:29px;font-weight:500;margin:14px 0 8px">Three more ways to inhabit the hive.</h1><p style="color:#9cabb5;font-size:13px;margin-bottom:28px">Actual sidebar components · 180 px width · centred menu · sample agent data</p><div style="display:flex;gap:28px">'+shots.slice(3).map((s,i)=>'<div style="flex:1"><div style="font:10px monospace;color:#93c8da;margin-bottom:8px">'+['03 / ARCHITECTURAL','04 / FLUID','05 / LAYERED'][i]+'</div><h2 style="font-size:18px;font-weight:400;margin:0 0 18px">'+s.label+'</h2><div style="padding:0 34px;background:#030607;border:1px solid #1c252a;border-radius:8px;overflow:hidden"><img style="width:180px;height:950px;object-fit:contain;display:block;margin:auto" src="data:image/png;base64,'+s.data+'"></div></div>').join('')+'</div></body></html>');
 await sheet.screenshot({path:out+'/round-two-comparison.png'});
 assert.deepEqual(errors,[]);
 await fs.writeFile(out+'/checks.json',JSON.stringify({result:'pass',checks:['real Sidebar','keyboard selection','hover preserves route','hover/focus light alignment','pause/resume','OS reduced motion','hidden document pause','attention state','centered menu in all themes','180 and 280 px widths','650 px window','390 px responsive preview','no page errors'],url},null,2));
 console.log('PASS sidebar concept interaction and screenshots: '+out);
}finally{await browser.close()}
