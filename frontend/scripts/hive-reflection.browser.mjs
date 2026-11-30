// Real Terminals/LiveHive/xterm with synthetic RPC; inspect composited pixels,
// not CSS declarations. Low-opacity near-black gradients must not form walls.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.HIVE_REVIEW_DIR||'/tmp/hivemind-reflection';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:2048,height:950},deviceScaleFactor:Number(process.env.HIVE_REVIEW_DPR||1),reducedMotion:'reduce'}),errors=[];page.on('pageerror',e=>errors.push(e.message));
const set=(key,value)=>page.evaluate(([k,v])=>window.wordmarkFixture.set(k,v),[key,value]);
async function pixels(png){return page.evaluate(async src=>{const img=new Image();img.src=src;await img.decode();const c=document.createElement('canvas');c.width=img.width;c.height=img.height;const ctx=c.getContext('2d');ctx.drawImage(img,0,0);const p=ctx.getImageData(0,0,c.width,c.height).data;const at=(x,y)=>p.slice((y*c.width+x)*4,(y*c.width+x)*4+3).join(',');let changes=0,transitions=0,max=0,quietPeak=0;const y=Math.floor(c.height*.84);for(let x=Math.floor(c.width*.51)+1;x<Math.floor(c.width*.69);x++){if(at(x,y)!==at(x-1,y))changes++;max=Math.max(max,...p.slice((y*c.width+x)*4,(y*c.width+x)*4+3));}for(let yy=Math.floor(c.height*.75);yy<Math.floor(c.height*.95);yy++)for(let x=10;x<c.width*.3;x++)quietPeak=Math.max(quietPeak,...p.slice((yy*c.width+x)*4,(yy*c.width+x)*4+3));return{changes,max,quietPeak,width:c.width,height:c.height};},'data:image/png;base64,'+png.toString('base64'));}
try{
 await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/scripts/fixtures/hive-wordmark.html`);await page.waitForFunction(()=>window.wordmarkFixture);await set('terminal.motion','off');await page.evaluate(()=>window.wordmarkFixture.output('sparse'));await page.waitForFunction(()=>document.querySelector('.backdrop canvas.scene')?.width>1000);await page.waitForTimeout(1000);
 const stage=page.locator('.terminal-surface');const png=await stage.screenshot({path:out+'/pulse-wide.png'}),result=await pixels(png);await fs.writeFile(out+'/result.json',JSON.stringify(result,null,2));
 assert(result.changes>80,`ambient transition is spatially feathered, not solid bands: ${JSON.stringify(result)}`);
 assert(result.quietPeak===0,'empty left reading column stays black');assert(result.max<14,'ambient texture stays below terminal text contrast');
 const scene=()=>page.locator('.backdrop canvas.scene').evaluate(c=>c.toDataURL());const stable=await scene();await page.waitForTimeout(300);assert((await scene())===stable,'reflection texture is static');
 await set('terminal.hive_wordmark','matrix');await page.waitForTimeout(300);assert((await scene())===stable,'pulse and Matrix share the same reflection');await stage.screenshot({path:out+'/matrix-wide.png'});
 await set('terminal.background_focus',true);await page.waitForTimeout(300);await stage.screenshot({path:out+'/focus-wide.png'});
 await set('terminal.background_focus',false);await set('terminal.hive_wordmark','current');await page.waitForTimeout(300);
 const current=await pixels(await stage.screenshot({path:out+'/current-wide.png'}));assert(current.quietPeak===0&&current.max<14,'below-hub option keeps the reading column quiet');
 const currentScene=await scene();await page.waitForTimeout(300);assert((await scene())===currentScene,'below-hub reflection also stays static');
 await set('terminal.hive_wordmark','pulse');
 await page.setViewportSize({width:800,height:900});await page.waitForTimeout(400);await stage.screenshot({path:out+'/narrow.png'});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1),'narrow surface fits');
 const timing=await page.evaluate(async()=>{const{paintReflection}=await import('/src/lib/hive/reflection.ts');const c=document.createElement('canvas');c.width=3411;c.height=1379;const started=performance.now();paintReflection(c.getContext('2d'),3411,1379,true,'#0b1116','#9cc6d5');return performance.now()-started;});await fs.writeFile(out+'/timing.json',JSON.stringify({nativeSizeCachedPaintMs:timing}));assert.deepEqual(errors,[]);console.log('PASS composited near-black feathering, quiet reading column, static cached texture, pulse/Matrix agreement, below-hub option, focus and narrow. '+out);
}finally{await browser.close();await server.close();}
