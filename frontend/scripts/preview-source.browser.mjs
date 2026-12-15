// Render the actual document reader against a synthetic Doc response.
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const server = await createServer({
  root:fileURLToPath(new URL('../',import.meta.url)), logLevel:'error',
  server:{host:'127.0.0.1', port:0},
});
await server.listen();
const base='http://127.0.0.1:'+server.httpServer.address().port;
const browser=await chromium.launch({executablePath:process.env.BROWSER_BIN || undefined,headless:true});
const page=await browser.newPage({viewport:{width:1050,height:660},reducedMotion:'reduce'});
const errors=[];
page.on('pageerror',e=>errors.push(e.message));
page.setDefaultTimeout(5000);
await page.route(base+'/',route=>route.fulfill({contentType:'text/html',body:`
<!DOCTYPE html><div id="app" style="height:100dvh;display:flex"></div>
<script type="module">
  import { mount } from '/node_modules/.vite/deps/svelte.js';
  import Reader from '/src/lib/PreviewDoc.svelte';
  import '/src/styles/tokens.css';
  import '/src/app.css';
  const snippet='<span class="tok-key">const</span> a = <span class="tok-str">&quot;[x].* &lt;img&gt;&quot;</span>';
  const html='<pre class="preview-source"><code>'+snippet+'\\n'+'// text\\n'.repeat(3000)+' '.repeat(200)+snippet+'</code></pre>';
  window.reader=mount(Reader,{target:document.getElementById('app'),props:{enhanced:true,html}});
  document.addEventListener('keydown',e=>window.reader.key(e));
</script>`}));
await page.route('**/wails/custom.js',r=>r.fulfill({contentType:'text/javascript',body:''}));
try {
  await page.goto(base+'/');
  const article=page.getByRole('article');
  await article.waitFor();
  const lines=page.getByRole('button',{name:'Line numbers'});
  assert.equal(await lines.count(),1,'source reader offers line numbers');
  const run=name=>page.evaluate(name=>window.reader.action(name),name);
  await lines.click();
  const gutter=article.locator('[aria-hidden=true]');
  assert.match(await gutter.textContent(),/^1\n2\n3\n/);
  assert.equal(await article.locator('img').count(),0);
  await article.focus();
  await page.keyboard.press('Shift+ArrowRight');
  assert(await article.evaluate(el=>el.scrollLeft>0),'pan across long lines');
  await page.keyboard.press('Shift+ArrowLeft');
  assert.equal(await article.evaluate(el=>el.scrollLeft),0);
  assert(await run('find'));
  const find=page.getByRole('textbox',{name:'Find text in document'});
  await find.fill('const a = "[x].*');
  await page.getByRole('status').filter({hasText:'1 of 2'}).waitFor();
  await find.press('Shift+ArrowLeft');
  assert(await find.evaluate(el=>el.selectionEnd-el.selectionStart===1),'Shift+arrows still select search text');
  await find.press('Escape');
  assert.equal(await article.locator('mark').count(),0);
  assert(await run('nextMatch'));
  await page.waitForFunction(()=>document.querySelector('article').scrollTop>20000);
  assert(await article.evaluate(el=>el.scrollLeft>0),'long-line matches scroll into view');
  await page.waitForFunction(()=>document.querySelector('article [aria-hidden=true]').textContent.endsWith('3002'));
  const gutterEnd=await article.evaluate(el=>{
    const number=el.querySelector('[aria-hidden=true] span').firstChild;
    const range=document.createRange();
    range.setStart(number,number.length-4);
    range.setEnd(number,number.length);
    const {left,top}=range.getBoundingClientRect();
    return {left:left-el.getBoundingClientRect().left,dy:top-el.querySelector('[data-current]').getBoundingClientRect().top};
  });
  if(process.env.DOCUMENT_REVIEW_DIR)await page.screenshot({path:process.env.DOCUMENT_REVIEW_DIR+'/source-end.png'});
  assert(gutterEnd.left>0&&Math.abs(gutterEnd.dy)<2,'last number visible and aligned after scrolling both axes');
  assert(await run('prevMatch'));
  await page.waitForFunction(()=>document.querySelector('article').scrollTop<100);
  await page.waitForFunction(()=>document.querySelector('article [aria-hidden=true]').textContent.startsWith('1\n'));
  if(process.env.DOCUMENT_REVIEW_DIR)await page.screenshot({path:process.env.DOCUMENT_REVIEW_DIR+'/source-desktop.png'});
  assert(await run('textLarger'));
  await page.getByRole('button',{name:'Reset document text size'}).filter({hasText:'110%'}).waitFor();
  const zoom=page.getByRole('button',{name:'Reset document text size'});
  await run('textSmaller');
  assert.equal(await zoom.innerText(),'100%');
  await run('textSmaller');
  assert.equal(await zoom.innerText(),'90%');
  await run('textReset');
  assert.equal(await zoom.innerText(),'100%');
  await run('last');
  assert(await article.evaluate(el=>el.scrollTop+el.clientHeight>=el.scrollHeight-1));
  await run('first');
  assert.equal(await article.evaluate(el=>el.scrollTop),0);
  await run('halfDown');
  assert(await article.evaluate(el=>Math.abs(el.scrollTop-el.clientHeight/2)<1));
  await run('halfUp');
  assert(await article.evaluate(el=>el.scrollTop<1));
  await run('lines');
  assert.equal(await gutter.count(),0);
  await page.setViewportSize({width:390,height:430});
  await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
  await run('find');
  await find.waitFor();
  assert((await article.boundingBox()).height>100,'room to read on a short screen');
  assert(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+1));
  if(process.env.DOCUMENT_REVIEW_DIR)await page.screenshot({path:process.env.DOCUMENT_REVIEW_DIR+'/source-narrow.png'});
  assert.deepEqual(errors,[]);
  console.log('PASS source gutter, literal find across syntax, next/previous after Escape, zoom and narrow reader');
} finally {
  await browser.close();
  await server.close();
}
