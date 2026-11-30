// Actual TaskChecks and shared motion actions. All RPC is synthetic.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import {fileURLToPath} from 'node:url';
import {createServer} from 'vite';
const {chromium}=await import(process.env.PLAYWRIGHT_MODULE||'playwright');
const out=process.env.MOTION_REVIEW_DIR||'/tmp/hivemind-feedback-motion';await fs.mkdir(out,{recursive:true});
const server=await createServer({root:fileURLToPath(new URL('../',import.meta.url)),logLevel:'error',server:{host:'127.0.0.1',port:0}});await server.listen();
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN||'/usr/bin/microsoft-edge-stable',headless:true,args:['--no-sandbox']});
const page=await browser.newPage({viewport:{width:1100,height:1000}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
await page.addInitScript(()=>{window.motionStarts=[];const original=Element.prototype.animate;Element.prototype.animate=function(...args){const result=original.apply(this,args);queueMicrotask(()=>{if(result.id.startsWith('hivemind-feedback-'))window.motionStarts.push(result.id);});return result;};});
const starts=()=>page.evaluate(()=>window.motionStarts.length);
const running=()=>page.evaluate(()=>document.getAnimations().filter(a=>a.id.startsWith('hivemind-feedback-')).length);
try{
 await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/scripts/fixtures/feedback-motion.html`);await page.waitForFunction(()=>window.motionFixture);
 assert.equal(await starts(),0,'initial evidence does not animate');
 await page.getByRole('button',{name:'Run checks',exact:true}).focus();await page.keyboard.press('Enter');
 await page.waitForFunction(()=>document.querySelector('[data-feedback-edge]'));assert.equal(await starts(),1);
 assert.equal(await page.evaluate(()=>document.querySelector('[data-feedback-edge]').getAttribute('aria-hidden')),'true');
 await page.evaluate(()=>window.motionFixture.refresh());assert.equal(await starts(),1,'data refresh does not replay');
 await page.evaluate(()=>window.motionFixture.remount());await page.getByRole('button',{name:'Run checks',exact:true}).waitFor();assert.equal(await starts(),1,'remount does not replay');assert.equal(await running(),0);
 const summary=page.locator('summary');await summary.focus();await page.keyboard.press('Enter');await page.waitForFunction(()=>!document.querySelector('details').open);assert.equal(await starts(),1,'closing is immediate');
 await page.keyboard.press('Enter');await page.waitForFunction(()=>window.motionStarts.length===2);assert.equal(await summary.evaluate(e=>e===document.activeElement),true,'focus survives reveal');
 await page.waitForFunction(()=>document.getAnimations().filter(a=>a.id.startsWith('hivemind-feedback-')).length===0);
 await page.evaluate(()=>window.motionFixture.run());await page.waitForFunction(()=>document.querySelector('[data-feedback-edge]'));await page.evaluate(()=>window.motionFixture.motion('off'));assert.equal(await running(),0,'motion off cancels immediately');
 let before=await starts();await page.evaluate(()=>window.motionFixture.run());assert.equal(await starts(),before,'off suppresses new completion');
 await page.evaluate(()=>window.motionFixture.motion('calm'));await page.emulateMedia({reducedMotion:'reduce'});await page.evaluate(()=>window.motionFixture.run());assert.equal(await starts(),before,'OS reduction suppresses new completion');
 await page.emulateMedia({reducedMotion:'no-preference'});assert.equal(await starts(),before,'enabling motion does not replay');
 await page.evaluate(()=>window.motionFixture.run());await page.waitForFunction(()=>document.querySelector('[data-feedback-edge]'));await page.emulateMedia({reducedMotion:'reduce'});await page.waitForFunction(()=>!document.querySelector('[data-feedback-edge]'));
 await page.emulateMedia({reducedMotion:'no-preference'});await page.evaluate(()=>window.motionFixture.hide(true));before=await starts();await page.evaluate(()=>window.motionFixture.run());assert.equal(await starts(),before,'hidden panel suppresses completion');await page.evaluate(()=>window.motionFixture.hide(false));assert.equal(await starts(),before);
 await page.evaluate(()=>window.motionFixture.run());await page.waitForFunction(()=>document.querySelector('[data-feedback-edge]'));await page.evaluate(()=>window.motionFixture.hide(true));await page.waitForFunction(()=>!document.querySelector('[data-feedback-edge]'));await page.evaluate(()=>window.motionFixture.hide(false));
 await page.evaluate(()=>window.motionFixture.run());await page.waitForFunction(()=>document.querySelector('[data-feedback-edge]'));await page.evaluate(()=>window.scrollTo(0,document.body.scrollHeight));await page.waitForFunction(()=>!document.querySelector('[data-feedback-edge]'));
 await page.evaluate(()=>window.scrollTo(0,0));await page.setViewportSize({width:390,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));await page.screenshot({path:out+'/checks-narrow160.png',fullPage:true});assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
 assert.deepEqual(errors,[]);console.log('PASS explicit action, no refresh/remount replay, keyboard reveal/focus, cancellation, motion off, OS reduction, hidden/offscreen, narrow160: '+out);
}finally{await browser.close();await server.close();}
