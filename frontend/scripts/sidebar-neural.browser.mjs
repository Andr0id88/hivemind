// Actual component, canvas pixels and lifecycle. No RPC, real home or terminal.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.SIDEBAR_REVIEW_DIR||'/tmp/hivemind-sidebar-neural';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:500,height:1100}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{
 const original=CanvasRenderingContext2D.prototype.clearRect,draw=CanvasRenderingContext2D.prototype.drawImage,text=CanvasRenderingContext2D.prototype.fillText;
 window.neuralStats={clears:0,staticDraws:0,wireClears:0,matrix:0};
 CanvasRenderingContext2D.prototype.fillText=function(...args){if(this.canvas.classList.contains('sidebar-matrix'))window.neuralStats.matrix++;return text.apply(this,args)};
 CanvasRenderingContext2D.prototype.clearRect=function(...args){if(this.canvas.classList.contains('neural-light'))window.neuralStats.clears++;if(this.canvas.classList.contains('neural-wire-light'))window.neuralStats.wireClears++;return original.apply(this,args);};
 CanvasRenderingContext2D.prototype.drawImage=function(...args){if(this.canvas.classList.contains('neural-base'))window.neuralStats.staticDraws++;return draw.apply(this,args);};
});
const stats=()=>page.evaluate(()=>({...window.neuralStats}));
const wait=ms=>page.waitForTimeout(ms);
async function stopped(label){await wait(180);const a=await stats();await wait(420);assert.deepEqual(await stats(),a,label);}
async function active(label){await wait(180);const a=await stats();await wait(1100);const b=await stats();assert(b.clears-a.clears>=14&&b.clears-a.clears<=28,label+': two canvases <=12fps each');assert.equal(b.staticDraws,a.staticDraws,label+': static raster is cached');return b.clears-a.clears;}
const pixels=()=>page.evaluate(()=>[...document.querySelectorAll('.neural-base')].map(c=>c.toDataURL()));
const clear=()=>page.evaluate(()=>[...document.querySelectorAll('.neural-light,.neural-wire-light')].every(c=>!c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(x=>x)));
try {
 await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/scripts/fixtures/sidebar-neural.html`);
 await page.waitForFunction(()=>document.querySelectorAll('.neural-scene[data-ready="true"]').length===2);
 await page.waitForFunction(()=>document.querySelector('[data-neural-wire="ready"]'));
 const wireBase=()=>page.locator('.neural-wire-base').evaluate(c=>c.toDataURL());
 const wireLight=()=>page.locator('.neural-wire-light').evaluate(c=>c.toDataURL());
 const wire=await wireBase();
 assert(await page.locator('.neural-wire-base').evaluate(c=>c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(x=>x)),'wire is painted between real leaf stems');
 await page.getByRole('button',{name:'Overview',exact:true}).focus();await page.keyboard.press('Enter');
 assert.equal(await page.getByRole('button',{name:'Overview',exact:true}).getAttribute('aria-current'),'page','keyboard navigation changes the route immediately');
 await wait(100);const traveling=await wireLight();await page.evaluate(()=>{document.documentElement.dataset.motion='full';delete document.documentElement.dataset.motion;});await wait(40);assert(await page.locator('.neural-wire-light').evaluate(c=>c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(v=>v)),'equivalent appearance refresh does not cancel a navigation signal');await wait(450);assert.notEqual(await wireLight(),traveling,'navigation pulse settles after the immediate route change');
 assert.equal(await wireBase(),wire,'navigation does not repaint or shift the static cable');
 assert.equal((await stats()).matrix,0,'Matrix stays off by default');
 await page.evaluate(()=>window.neuralFixture.effect('matrix'));await wait(320);await visibleMatrix('Choosing Matrix previews it immediately');await page.getByRole('button',{name:'Knowledge',exact:true}).click();await wait(100);
 await wait(150);
 async function visibleMatrix(label){
  const canvas=page.locator('.side > .sidebar-matrix');
  assert.equal(await canvas.count(),1,label+': rain floats on the sidebar, not inside a row');
  const coverage=await canvas.evaluate(c=>{const d=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let count=0,min=c.width,max=0,peak=0;for(let i=3;i<d.length;i+=4)if(d[i]>80){const x=((i-3)/4)%c.width;count++;min=Math.min(min,x);max=Math.max(max,x);peak=Math.max(peak,d[i]);}return{count,span:(max-min)/c.width,peak};});
  const outside=await canvas.evaluate(c=>{const box=c.getBoundingClientRect(),row=document.querySelector('button[aria-current="page"]').getBoundingClientRect(),ratio=c.height/box.height,d=c.getContext('2d').getImageData(0,0,c.width,c.height).data;let count=0;for(let i=3;i<d.length;i+=4){const y=Math.floor((i-3)/4/c.width)/ratio+box.top;if((y<row.top-3||y>row.bottom+3)&&d[i]>50)count++;}return count;});
  assert(outside>20,label+': characters drift outside the selected row');
  assert(coverage.count>80&&coverage.span>.6&&coverage.peak>110,label+': visible glyphs span the row, rather than a tiny faint patch: '+JSON.stringify(coverage));
 }
 await visibleMatrix('Matrix navigation');await page.locator('.side').screenshot({path:out+'/neural-matrix-selection.png'});await wait(1500);
 const settledMatrix=(await stats()).matrix;await wait(450);assert.equal((await stats()).matrix,settledMatrix,'Matrix ends after one navigation pulse');
 await page.getByRole('button',{name:'Overview',exact:true}).click();await wait(70);await page.getByRole('button',{name:'Sessions',exact:true}).click();await wait(250);await visibleMatrix('Rapid navigation retargets the current row');assert.equal(await page.locator('.sidebar-matrix').count(),1);
 await page.evaluate(()=>window.neuralFixture.effect('wire'));
 const counts={live:await active('Live')},base=await pixels();
 const mirror=await page.evaluate(()=>{
  const [a,b]=[...document.querySelectorAll('.neural-base')];
  if(a.width!==b.width||a.height!==b.height)return false;
  const x=a.getContext('2d').getImageData(0,0,a.width,a.height).data,y=b.getContext('2d').getImageData(0,0,b.width,b.height).data;
  let different=0;
  for(let row=0;row<a.height;row++)for(let col=0;col<a.width;col++)for(let channel=0;channel<4;channel++)if(Math.abs(x[(row*a.width+col)*4+channel]-y[((a.height-row-1)*a.width+col)*4+channel])>2)different++;
  return different/x.length<.005;
 });
 assert(mirror,'lower leaf is the same artwork mirrored vertically, not a second figure');

 assert(await page.evaluate(()=>[...document.querySelectorAll('.neural-base')].every(c=>c.getContext('2d').getImageData(0,0,c.width,c.height).data.some(x=>x))),'decoded artwork actually draws');
 await page.evaluate(()=>window.neuralFixture.set('still'));await stopped('Still schedules no animation');assert(await clear(),'Still clears traveling light');assert.deepEqual(await pixels(),base,'Still retains identical static glass');const stillWire=await wireLight();await page.getByRole('button',{name:'Sessions',exact:true}).click();await wait(400);assert.equal(await wireLight(),stillWire,'Still navigation adds no wire animation');assert.equal(await wireBase(),wire);
 await page.evaluate(()=>window.neuralFixture.set('live'));counts.resumed=await active('Live resumes');
 await page.evaluate(()=>document.documentElement.dataset.motion='reduce');await stopped('Reduce motion stops');assert(await clear());assert.deepEqual(await pixels(),base);const reducedWire=await wireLight();await page.getByRole('button',{name:'Knowledge',exact:true}).click();await wait(400);assert.equal(await wireLight(),reducedWire,'reduced-motion navigation remains static');
 await page.evaluate(()=>delete document.documentElement.dataset.motion);await active('Reduced motion reset');
 await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,value:true});document.dispatchEvent(new Event('visibilitychange'));});await stopped('Hidden document stops');
 await page.evaluate(()=>{delete document.hidden;document.dispatchEvent(new Event('visibilitychange'));});await active('Visible document resumes');
 await page.evaluate(()=>window.scrollTo(0,1500));await stopped('Offscreen scene stops');await page.evaluate(()=>window.scrollTo(0,0));await active('Onscreen resumes');
 await page.evaluate(()=>window.neuralFixture.set('off'));await stopped('Off unmount stops');assert.equal(await page.locator('.neural-scene').count(),0);assert.equal(await page.locator('.neural-wire-base,.neural-wire-light').count(),0,'Off removes the wire surfaces');assert.equal(await page.locator('nav button').count(),6,'Off preserves navigation');
 await page.evaluate(()=>window.neuralFixture.set('still'));await page.waitForFunction(()=>document.querySelectorAll('.neural-scene[data-ready="true"]').length===2);assert.deepEqual(await pixels(),base,'Returning from Off restores same artwork');
 await page.evaluate(()=>window.neuralFixture.resize(640));await wait(150);assert.equal(await page.locator('canvas').count(),0,'compact slots remove layers');await page.getByRole('button',{name:'Overview',exact:true}).focus();await stopped('collapsed interaction cannot restart');
 await page.evaluate(()=>{window.neuralFixture.set('live');window.neuralFixture.effect('matrix');});await page.keyboard.press('Enter');await wait(250);await visibleMatrix('Short window without artwork');
 await page.evaluate(()=>document.documentElement.dataset.motion='reduce');await wait(60);assert.equal(await page.locator('.sidebar-matrix').count(),0,'Reduce motion cancels selection immediately');
 await page.evaluate(()=>{delete document.documentElement.dataset.motion;window.neuralFixture.effect('wire');window.neuralFixture.set('still');});
 const collapsed=await page.locator('.figure-space').evaluateAll(ns=>ns.map(n=>({child:n.getBoundingClientRect().height,slot:n.parentElement.getBoundingClientRect().height})));
 assert(collapsed.every(x=>x.child===0&&x.slot===0),'child explicitly follows collapsed grid slot');
 await page.evaluate(()=>window.neuralFixture.resize(1000));await page.waitForFunction(()=>document.querySelectorAll('.neural-scene[data-ready="true"]').length===2);
 await page.locator('.side').screenshot({path:out+'/neural-still.png'});
 await page.evaluate(()=>{window.neuralFixture.set('live');window.neuralFixture.unmount();});await stopped('Unmount removes all animation');assert.equal(await page.locator('canvas').count(),0);
 // A supported action src update must also stop the old image before awaiting
 // a missing optional asset; a rejected asset must not block the surrounding UI.
 await page.evaluate(async()=>{
  const {neuralScene}=await import('/src/lib/sidebar-neural.ts');const src=(await import('/src/assets/sidebar/neural-upper.png')).default;
  const node=document.createElement('div');node.id='direct';node.style.cssText='position:fixed;left:0;top:0;width:160px;height:200px';document.body.append(node);
  const options={src,companion:false,width:160,height:200,scale:1,animated:true};const scene=neuralScene(node,options);window.directNeural={scene,node,options};
 });
 await page.waitForFunction(()=>document.querySelector('#direct')?.dataset.ready==='true');
 await page.evaluate(()=>window.directNeural.scene.update({...window.directNeural.options,width:0,height:0}));await stopped('Zero-size update stops safely');
 await page.evaluate(()=>window.directNeural.scene.update(window.directNeural.options));await wait(180);
 await page.route('**/missing-neural-asset.png',route=>route.abort());
 await page.evaluate(()=>window.directNeural.scene.update({...window.directNeural.options,src:'/missing-neural-asset.png'}));
 await page.waitForFunction(()=>document.querySelector('#direct')?.dataset.ready==='unavailable');await stopped('Missing replacement asset stops');assert(await clear());
 assert(await page.locator('nav button').first().isEnabled(),'navigation remains usable with unavailable artwork');
 await page.evaluate(()=>{window.directNeural.scene.destroy();window.directNeural.node.remove();});await stopped('Failed asset cleanup');assert.deepEqual(errors,[]);
 await fs.writeFile(out+'/neural-result.json',JSON.stringify({counts,collapsed,mirror,checks:['Live','Still','Off','Reduce','hidden','offscreen','unmount','asset failure','cached static canvas','parent collapse','connected wire','immediate keyboard navigation','settled selection pulse','Still/reduced navigation']},null,2));
 console.log('PASS actual neural glass: bounded animation, cached static raster, lifecycle, settings, missing assets and compact geometry. '+out);
}finally{await browser.close();await server.close();}
