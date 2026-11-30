// Actual raster/renderer regression. No live app, RPC or terminal sessions.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.HIVE_REVIEW_DIR||'/tmp/hivemind-wordmark-depth';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1440,height:1000}}),errors=[];page.on('pageerror',e=>errors.push(e.message));
try {
 await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/scripts/fixtures/hive-wordmark.html`);
 await page.waitForFunction(()=>window.wordmarkFixture);await page.evaluate(()=>window.wordmarkFixture.unmount());
 const result=await page.evaluate(async()=>{
  const [{GlassWordmark},{HiveRenderer},{Hive},{HUB_CROP}]=await Promise.all([import('/src/lib/hive/wordmark.ts'),import('/src/lib/hive/render.ts'),import('/src/lib/hive/sim.ts'),import('/src/lib/hive/layout.ts')]);
  const load=name=>new Promise((resolve,reject)=>{const i=new Image();i.onload=()=>resolve(i);i.onerror=reject;i.src='/src/assets/hive/'+name;});
  const [hub,node,logo,connectorLeft,connectorRight,word]=await Promise.all(['hub-v2.png','worker-v2.png','wordmark-hub.png','connector-left.png','connector-right.png','wordmark.svg'].map(load));
  const surface=()=>{const c=document.createElement('canvas');c.width=760;c.height=590;return c;};
  const colours={text:'#c9d4e2',etch:'#9cc6d5',led:'#7fb2ff',rain:'#559e8c',rainHead:'#b0d8ce'},mark=new GlassWordmark(word,hub,colours),canvas=surface(),C=canvas.getContext('2d');
  const frame=(style,time,moving=true)=>{C.clearRect(0,0,760,590);mark.light(C,{k:2,cx:380,cy:340},style,time,moving);return C.getImageData(0,0,760,590).data;};
  const alpha=p=>p.reduce((n,v,i)=>n+(i%4===3?v:0),0),results={dark:[],lit:[],occluded:0,leaked:0,visible:0};
  for(const style of ['pulse','matrix']) {
   for(const time of [0,7800,8999,9000,16800])results.dark.push({style,time,alpha:alpha(frame(style,time))});
   results.lit.push({style,alpha:alpha(frame(style,3400))});
   const still=frame(style,0,false),later=frame(style,99999,false);results[style+'Still']=still.every((v,i)=>v===later[i]);
  }
  // Independently locate original bright thread pixels crossing the SVG's
  // real letter strokes. Those crossings must block the emitted letter.
  const source=surface(),S=source.getContext('2d');S.drawImage(hub,...HUB_CROP,0,0,760,590);const src=S.getImageData(0,0,760,590).data;
  const unmasked=surface(),U=unmasked.getContext('2d');U.setTransform(2,0,0,2,380,340);
  for(let row=0;row<128;row++){const v=row/128,left=-91-3*v,right=89+4*v;U.drawImage(word,0,18+row*.25,256,.25,left,-94+32*v,right-left,.28);}
  const letters=U.getImageData(0,0,760,590).data,pulse=frame('pulse',3400),peak=(x,y)=>Math.max(...src.slice((y*760+x)*4,(y*760+x)*4+3));
  for(let y=140;y<220;y++)for(let x=185;x<575;x++) {
   const j=(y*760+x)*4;
   if(pulse[j+3]>40)results.visible++;
   if(letters[j+3]<100 || peak(x,y)<110)continue;
   let local=0;for(let yy=y-3;yy<=y+3;yy++)for(let xx=x-3;xx<=x+3;xx++)local+=peak(xx,yy);
   if(peak(x,y)-local/49<25)continue;
   results.occluded++;if(pulse[j+3]>2)results.leaked++;
  }
  const centre=p=>{let sum=0,weight=0;for(let y=0;y<590;y++)for(let x=0;x<760;x++){const a=p[(y*760+x)*4+3];sum+=y*a;weight+=a;}return sum/weight;};
  results.rainCentres=[centre(frame('matrix',1400)),centre(frame('matrix',1800))];
  const hv=new Hive(()=>.5);hv.level='off';hv.sync([{session:'example',agent:'codex',project:'fixture',state:'idle'}]);hv.step(0);hv.level='normal';hv.heartbeat=true;
  const scene=surface(),light=surface();scene.id='depth-scene';light.id='depth-light';
  document.body.append(scene,light);
  const renderer=new HiveRenderer(scene,light,{hub,node,logo,connectorLeft,connectorRight,word});renderer.resize(1200,760,1);
  const fit={k:1.8,cx:600,cy:560},look={names:false,logo:true,wordmark:'pulse'};
  document.body.innerHTML='';document.body.style.cssText='margin:0;background:#000';
  const stage=document.createElement('div');stage.style.cssText='position:relative;width:1200px;height:760px;background:#000';document.body.append(stage);
  for(const c of [scene,light]){c.style.cssText='position:absolute;inset:0;width:1200px;height:760px';stage.append(c);}
  window.depthFrame=(style,time)=>{const l={...look,wordmark:style};renderer.drawScene(hv,fit,l);renderer.drawLight(hv,fit,l,time);};
  window.depthFrame('pulse',3400);const a=scene.toDataURL();window.depthFrame('matrix',3400);results.sharedScene=a===scene.toDataURL();
  // Wordmark darkness must not extinguish the original hub's digital rain.
  const pixels=()=>light.getContext('2d').getImageData(0,0,light.width,light.height).data;
  renderer.drawLight(hv,fit,{names:false,logo:false,wordmark:'current'},7800);const original=pixels();
  results.coreRestored={};results.coreMoving={};results.combinedStill={};
  for(const style of ['pulse','matrix']){
   window.depthFrame(style,7800);const dark=pixels();
   results.coreRestored[style]=dark.every((v,i)=>v===original[i]);
   window.depthFrame(style,8200);const next=pixels();results.coreMoving[style]=dark.some((v,i)=>v!==next[i]);
   hv.level='off';window.depthFrame(style,1200);const still=pixels();window.depthFrame(style,9800);results.combinedStill[style]=(()=>{const next=pixels();return still.every((v,i)=>v===next[i]);})();hv.level='normal';
  }

  return results;
 });
 assert(Object.values(result.coreRestored).every(Boolean),'original hub rain survives both under-thread wordmark modes');assert(Object.values(result.coreMoving).every(Boolean),'original hub keeps moving while wordmark is dark');assert(Object.values(result.combinedStill).every(Boolean),'combined hub and lettering respect Still');
 assert(result.dark.every(x=>x.alpha===0),'no permanent emission during dark intervals');assert(result.lit.every(x=>x.alpha>10000),'both effects illuminate');
 assert(result.pulseStill&&result.matrixStill,'Still uses one fixed frame');assert(result.occluded>30,'actual source has many foreground thread/letter crossings');assert.equal(result.leaked,0,'original bright threads fully occlude letters');assert(result.visible>100,'lettering remains visible between threads');
 assert(result.rainCentres[1]>result.rainCentres[0]+20,'rain moves downward through the image, not just changing glyphs');assert(result.sharedScene,'pulse and Matrix have the same original unlettered scene');
 for(const style of ['pulse','matrix'])for(const [phase,time]of[['dark',7800],['rain',1900],['lit',3400]]){await page.evaluate(([s,t])=>window.depthFrame(s,t),[style,time]);await page.locator('body > div').screenshot({path:out+'/'+style+'-'+phase+'.png'});}
 assert.deepEqual(errors,[]);await fs.writeFile(out+'/depth-result.json',JSON.stringify(result,null,2));console.log('PASS actual-asset dark intervals, foreground occlusion, falling Matrix geometry, cached static scene and Still. '+out);
} finally {await browser.close();await server.close();}
