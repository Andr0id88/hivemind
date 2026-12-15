// Mount the real comparison with two local synthetic images and no backend.
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import { chromium } from 'playwright';

const server = await createServer({
  root: fileURLToPath(new URL('../', import.meta.url)),
  logLevel: 'error', server: { host: '127.0.0.1', port: 0, strictPort: false, hmr: false },
});
await server.listen();
const base = `http://127.0.0.1:${server.httpServer.address().port}`;
const browser = await chromium.launch({ headless: true, executablePath: process.env.BROWSER_BIN || undefined });
try {
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(15000);
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  await page.route('**/wails/custom.js', route => route.fulfill({ contentType: 'text/javascript', body: '' }));
  await page.route(base + '/', route => route.fulfill({ contentType: 'text/html', body: `
    <!doctype html><div id="app" style="height:100dvh;display:flex"></div>
    <script type="module">
      import {mount} from '/node_modules/.vite/deps/svelte.js';
      import Comparison from '/src/lib/PreviewComparison.svelte';
      import {previews} from '/src/lib/previews.svelte.ts';
      import '/src/styles/tokens.css';
      import '/src/app.css';
      previews.set = { id:'demo', pick:true, items:['Before', 'After'].map(title => ({title, name:title, kind:'image'})) };
      previews.compare(1);
      previews.reviewing = true;
      previews.updateView = () => {};
      previews.full = async i => 'data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="1600" height="2400"><rect width="100%" height="100%" fill="'+(i?'teal':'slateblue')+'"/></svg>');
      window.view = mount(Comparison, {target:document.querySelector('#app')});
      window.addEventListener('keydown', e => window.view.key(e));
    </script>` }));
  await page.goto(base + '/');
  const a = page.locator('.image-canvas').first(), b = page.locator('.image-canvas').last();
  const button = name => page.getByRole('button', { name, exact: true });
  const action = name => page.evaluate(name => window.view.action(name), name);
  await a.locator('img').waitFor();
  await b.locator('img').waitFor();
  assert.equal(await button('Fit width').count(), 2);
  await action('paneB');
  assert(await b.evaluate(el => document.activeElement === el));
  await action('sync');
  await action('width');
  await page.waitForFunction(() => document.querySelectorAll('.image-canvas')[1].scrollHeight > 900);
  assert(await b.evaluate(el => el.scrollWidth === el.clientWidth && el.scrollTop === 0));
  assert(await a.evaluate(el => el.scrollHeight === el.clientHeight), 'unlinked A remains fitted');
  await action('zoomToggle');
  assert.equal(Math.round((await b.locator('img').boundingBox()).width), 1600);
  await action('zoomToggle');
  assert(await b.evaluate(el => el.scrollHeight === el.clientHeight));
  await action('sync');
  await action('paneA');
  assert(await a.evaluate(el => document.activeElement === el));
  await button('Before / after').click();
  const slider = page.getByRole('slider');
  assert(await slider.evaluate(el => document.activeElement === el));
  await page.keyboard.press('ArrowRight');
  assert.equal(await slider.getAttribute('aria-valuenow'), '51');
  await page.keyboard.press('Home');
  assert.equal(await slider.getAttribute('aria-valuenow'), '0');
  await page.keyboard.press('End');
  assert.equal(await slider.getAttribute('aria-valuenow'), '100');
  const box = await a.boundingBox();
  assert.deepEqual(await b.boundingBox(), box);
  const y = box.y + box.height / 2;
  await page.mouse.move(box.x + box.width - 3, y);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width * .4, y, { steps: 5 });
  await page.mouse.up();
  assert.equal(await slider.getAttribute('aria-valuenow'), '40');
  const hit = x => page.evaluate(({ x, y }) => document.elementFromPoint(x,y)?.closest('.image-canvas')?.querySelector('img')?.alt, { x, y });
  assert.equal(await hit(box.x + box.width * .35), 'Before');
  assert.equal(await hit(box.x + box.width * .45), 'After');
  await page.mouse.dblclick(box.x + box.width * .55, y);
  await page.waitForFunction(height => [...document.querySelectorAll('.image-canvas img')].every(img => img.height > height * 1.9), box.height);
  if (process.env.PREVIEW_REVIEW_DIR) await page.screenshot({ path: process.env.PREVIEW_REVIEW_DIR + '/wipe.png' });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate(() => document.documentElement.style.setProperty('--ui-scale','1.6'));
  assert(await a.evaluate(el => el.clientHeight > 120));
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1));
  if (process.env.PREVIEW_REVIEW_DIR) await page.screenshot({ path: process.env.PREVIEW_REVIEW_DIR + '/wipe-narrow.png' });
  await action('wipe');
  assert.equal(await slider.count(), 0);
  assert((await b.boundingBox()).y > (await a.boundingBox()).y);
  assert.deepEqual(errors, []);
  console.log('PASS image cameras, pane focus, linked zoom, slider keyboard, drag and narrow layouts');
} finally {
  await browser.close();
  await server.close();
}
