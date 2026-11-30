// Capture the three new materials with real keyboard/mouse interaction.
import fs from 'node:fs/promises';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.SIDEBAR_REVIEW_DIR||'/tmp/hivemind-sidebar-round-two';
await fs.mkdir(out,{recursive:true});
const home=await fs.mkdtemp('/tmp/sidebar-motion-browser-');
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox'],env:{...process.env,HOME:home,XDG_CONFIG_HOME:home+'/config',XDG_CACHE_HOME:home+'/cache'}});
const page=await browser.newPage({viewport:{width:1300,height:950}});
const errors=[];page.on('pageerror',e=>errors.push(e.message));
const menu=name=>page.locator('aside nav').getByRole('button',{name});
try{
 await page.goto(process.env.CONCEPT_URL||'http://127.0.0.1:9258/scripts/fixtures/sidebar-concepts.html');
 for(const [id,label] of [['vault','Hive Vault'],['tidal','Tidal Glass'],['scale','Night Scale']]){
  await page.getByRole('button',{name:new RegExp(label)}).click();
  await menu('Terminals').click();await page.mouse.move(650,800);
  await page.waitForSelector('[data-live="true"]');
  const frames=out+'/'+id+'-frames';await fs.mkdir(frames,{recursive:true});
  for(let i=0;i<30;i++){
   if(i===3)await menu('Knowledge').hover();
   if(i===12)await menu('Knowledge').click();
   if(i===19){await page.mouse.move(650,800);await menu('Work').focus();}
   if(i===24)await page.keyboard.press('Enter');
   await page.locator('aside').screenshot({path:frames+'/'+String(i).padStart(3,'0')+'.png'});
   await page.waitForTimeout(75);
  }
  execFileSync('ffmpeg',['-y','-loglevel','error','-framerate','8','-i',frames+'/%03d.png','-filter_complex','[0:v]split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer','-loop','0',out+'/'+id+'-motion.gif']);
  await page.setViewportSize({width:1000,height:650});
  await page.getByLabel('Sidebar width',{exact:true}).selectOption('280');
  await menu('Terminals').click();await page.mouse.move(650,400);await page.waitForTimeout(100);
  assert(await page.locator('aside').evaluate(n=>n.scrollWidth<=n.clientWidth),id+' short layout');
  await page.screenshot({path:out+'/'+id+'-short.png'});
  await page.getByLabel('Sidebar width',{exact:true}).selectOption('180');
  await page.setViewportSize({width:390,height:850});await page.waitForTimeout(100);
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth),id+' narrow overflow');
  await page.screenshot({path:out+'/'+id+'-narrow.png',fullPage:true});
  await page.setViewportSize({width:1300,height:950});
 }
 assert.deepEqual(errors,[]);
 console.log('PASS new-material recordings, short and narrow layouts: '+out);
}finally{await browser.close()}
