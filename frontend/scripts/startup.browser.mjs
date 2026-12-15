// A recovered terminal in the production build. The in-memory RPC route never starts a shell.
import { restoredTerminal } from './fixtures/restored-terminal.mjs';
import assert from 'node:assert/strict';
import { preview } from 'vite';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const server = await preview({ logLevel: 'error', preview: { host: '127.0.0.1', port: 0 } });
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined });
const base = 'http://127.0.0.1:' + server.httpServer.address().port;
async function measure(twoTabs = false) {
  const page = await browser.newPage({ viewport: { width: 1440, height: 940 }, reducedMotion: 'reduce' });
  page.setDefaultTimeout(7000);
  const fixture = await restoredTerminal(page, { twoTabs });
  const { errors, sent, loaded, failures, sizes, tab } = fixture;
  await page.goto(base);
  const terminal = page.locator('.xterm-helper-textarea:focus');
  await terminal.waitFor({ state: 'attached' });
  const ready = await page.evaluate(() => Math.round(performance.now()));
  const original = await terminal.elementHandle();
  if (twoTabs) {
    failures.add('TerminalService.Busy');
    await closeTab();
    await page.getByRole('alertdialog').waitFor();
    await page.waitForFunction(() => document.activeElement?.textContent.trim() === 'Cancel');
    await page.keyboard.press('g');
    await page.keyboard.press(']');
    await terminal.waitFor({ state: 'attached' });
    assert.equal(await original.evaluate(el => el.isConnected), false, 'the keyboard moved to another tab');
    assert.equal(await page.getByRole('alertdialog').count(), 0, 'the previous tab must lose its close confirmation');
    assert.equal(fixture.closes, 0);
    assert.deepEqual(errors, []);
    await page.close();
    return;
  }
  const send = page.waitForResponse((r) => r.request().postData()?.includes('TerminalService.Send'));
  await page.keyboard.press('x');
  await send;
  assert(sent.some(([id, data]) => id === tab.id && Buffer.from(data, 'base64').toString() === 'x'));
  const initial = [...loaded];
  const start = await page.evaluate(() => performance.now());
  await page
    .getByRole('button', { name: /^Knowledge/ })
    .first()
    .click();
  await page.getByRole('tablist', { name: 'Knowledge sections' }).waitFor();
  const firstView = await page.evaluate((t) => Math.round(performance.now() - t), start);
  assert(
    [...loaded].some((x) => x.includes('/Knowledge-') && !initial.includes(x)),
    'Knowledge should load on first visit, outside the terminal startup path',
  );
  async function backToTerminal() {
    await page.locator('main').focus();
    await page.keyboard.press('g');
    await page.keyboard.press('t');
    await terminal.waitFor({ state: 'attached' });
  }
  await backToTerminal();

  // A slow view must not take focus back after the user has left it.
  let release;
  const held = new Promise((resolve) => {
    release = resolve;
  });
  await page.route(
    '**/assets/Sessions-*.js',
    async (route) => {
      await held;
      await route.continue();
    },
    { times: 1 },
  );
  const sessions = page.getByRole('button', { name: /^Sessions/ }).first();
  await sessions.click();
  await page.getByText('Opening Sessions…', { exact: true }).waitFor();
  await backToTerminal();
  const arrived = page.waitForResponse((r) => r.url().includes('/Sessions-') && r.url().endsWith('.js'));
  release();
  await (await arrived).finished();
  assert.equal(await terminal.count(), 1);
  await sessions.click();
  await page.getByRole('tablist', { name: 'Sessions sections' }).waitFor();

  // Browsers cache failed module imports. An explicit retry must fetch again.
  await page.route('**/assets/Settings-*.js', (r) => r.abort(), { times: 1 });
  await page.locator('main').focus();
  await page.keyboard.press('Control+,');
  const retry = page.getByRole('button', { name: 'Retry Settings', exact: true });
  await retry.waitFor();
  await retry.press('Enter');
  await page.getByLabel('Find a setting', { exact: true }).waitFor();
  await backToTerminal();
  assert(
    await original.evaluate((el) => el === document.activeElement),
    'the restored xterm must survive navigation',
  );
  assert.deepEqual(errors, []);
  async function closeTab() {
    const main = page.locator('main');
    await main.press('g');
    await main.press('q');
  }
  failures.add('TerminalService.Busy');
  await closeTab();
  await page.getByText(/Could not check running work/).waitFor();
  const cancel = page.getByRole('alertdialog').getByRole('button', { name: 'Cancel' });
  await page.waitForFunction(() => document.activeElement?.textContent.trim() === 'Cancel');
  await cancel.press('Enter');
  await terminal.waitFor({ state: 'attached' });
  assert.equal(fixture.closes, 0, 'never hang up on an unchecked process');

  failures.add('TerminalService.Close');
  await closeTab();
  await page.getByText(/Could not close terminal/).waitFor();
  assert.equal(fixture.closes, 1);
  assert(await original.evaluate((el) => el.isConnected), 'failed close must preserve the tab');

  failures.add('TerminalService.Send');
  await original.focus();
  await page.keyboard.press('k');
  const resume = page.getByRole('button', { name: 'Resume input' });
  await resume.waitFor();
  await resume.press('Enter');
  await terminal.waitFor({ state: 'attached' });
  const next = page.waitForResponse((r) => r.request().postData()?.includes('TerminalService.Send'));
  await page.keyboard.press('z');
  await next;
  assert.deepEqual(
    sent.map(([, data]) => Buffer.from(data, 'base64').toString()),
    ['x', 'z'],
  );

  const chips = page.getByLabel('Images pasted into this prompt');
  await page.keyboard.press('Alt+v');
  await chips.getByText('image-1.png').waitFor();
  await page.waitForFunction(() => document.activeElement?.classList.contains('xterm-helper-textarea'));
  const allowEnter = Promise.withResolvers();
  const isEnter = (request) => {
    if (!request.url().endsWith('/wails/runtime')) return false;
    const { methodName = '', args = [] } = request.postDataJSON()?.args || {};
    return methodName.endsWith('TerminalService.Send') && args[1] === Buffer.from('\r').toString('base64');
  };
  await page.route('**/wails/runtime', async (route) => {
    if (isEnter(route.request())) await allowEnter.promise;
    await route.fallback();
  });
  try {
    const entered = page.waitForRequest(isEnter);
    await page.keyboard.press('Enter');
    await entered;
    await page.keyboard.press('Alt+v');
    await chips.getByText('image-2.png').waitFor();
    assert.equal(await chips.getByText('image-1.png').count(), 1, 'keep chips until Enter is acknowledged');
  } finally {
    allowEnter.resolve();
  }
  await chips.getByText('image-1.png').waitFor({ state: 'hidden' });
  assert.equal(await chips.getByText('image-2.png').count(), 1, 'a late Enter must preserve the next paste');
  // A slow native clipboard read must keep its place ahead of later keystrokes.
  async function holdClipboard(reply) {
    const clipboard = Promise.withResolvers();
    const reading = Promise.withResolvers();
    const hold = async (route) => {
      if (!route.request().postData()?.includes('PasteService.FromClipboard')) return route.fallback();
      reading.resolve();
      await clipboard.promise;
      await route.fulfill(reply);
    };
    await page.route('**/wails/runtime', hold);
    await page.keyboard.press('Alt+v');
    await reading.promise;
    return async () => {
      clipboard.resolve();
      await page.unroute('**/wails/runtime', hold);
    };
  }
  const startPaste = sent.length;
  const pasteText = await holdClipboard({ json: { text: 'pasted', read: true } });
  const entered = page.waitForResponse((r) => isEnter(r.request()));
  const pastedText = page.waitForResponse((r) => r.request().postData()?.includes(Buffer.from('pasted').toString('base64')));
  await page.keyboard.press('x');
  await page.keyboard.press('Enter');
  await pasteText();
  await Promise.all([entered, pastedText]);
  assert.deepEqual(
    sent.slice(startPaste).map(([, data]) => Buffer.from(data, 'base64').toString()),
    ['pasted', 'x', '\r'],
    'typing and Enter must stay behind a slow paste',
  );
  const pasteImage = await holdClipboard({ json: { path: '/fixture/late.png' } });
  await page.keyboard.press('Control+Shift+f');
  const filter = page.getByRole('dialog', { name: 'Commands' }).locator('input:focus');
  await filter.waitFor();
  await pasteImage();
  await chips.getByText('late.png').waitFor();
  assert.equal(await filter.count(), 1, 'a late paste must not steal focus from Commands');
  await page.keyboard.press('Escape');
  await terminal.waitFor({ state: 'attached' });
  const badPaste = await holdClipboard({ status: 500, body: 'clipboard unavailable' });
  const beforeFailure = sent.length;
  await page.keyboard.press('Enter');
  await badPaste();
  await page.getByText(/clipboard unavailable/).waitFor();
  await resume.waitFor();
  assert.equal(sent.length, beforeFailure, 'a failed clipboard read must discard queued Enter');
  await resume.press('Enter');
  await terminal.waitFor({ state: 'attached' });
  // Resuming input removes a banner and can trigger a height-only fit.
  // First confirm a distinct width, with a gesture during the two-frame fit.
  const columns = Number(sizes.at(-1).split('x')[0]);
  const narrower = page.waitForResponse((response) => {
    if (!response.url().endsWith('/wails/runtime')) return false;
    const { methodName = '', args = [] } = response.request().postDataJSON()?.args || {};
    return methodName.endsWith('TerminalService.Resize') && args[1] < columns && response.ok();
  });
  await page.locator('.terminal-surface .host').evaluate((host) => {
    const width = host.clientWidth;
    const observer = new ResizeObserver(() => {
      if (host.clientWidth >= width) return;
      observer.disconnect();
      host.querySelector('.xterm').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true }));
    });
    observer.observe(host);
  });
  await page.setViewportSize({ width: 1200, height: 820 });
  await narrower;
  failures.add('TerminalService.Resize');
  await page.setViewportSize({ width: 980, height: 740 });
  await page.getByText(/Could not resize terminal/).waitFor();
  const count = sizes.length;
  const resized = page.waitForResponse((r) => r.request().postData()?.includes('TerminalService.Resize'));
  await page.setViewportSize({ width: 1440, height: 940 });
  await resized;
  assert.equal(sizes.length, count + 1);
  assert.equal(await chips.getByText('late.png').count(), 1, 'closing a tab with an unsent image');
  await closeTab();
  await chips.waitFor({ state: 'hidden' });
  await page.getByText('Your workspace is ready', { exact: true }).waitFor();
  assert.equal(fixture.closes, 2);
  assert.deepEqual(errors, []);
  console.log(JSON.stringify({ ready, firstView, initial }));
  await page.close();
}
async function keyboardRetry() {
  const page = await browser.newPage({ viewport: { width: 390, height: 780 } });
  page.setDefaultTimeout(4000);
  const { failures, errors } = await restoredTerminal(page, { keys: { 'keys.hints': ['ctrl+space', 'alt+j'] } });
  failures.add('UserConfigService.Get');
  await page.goto(base);
  const retry = page.getByRole('button', { name: 'Retry keyboard configuration' });
  await retry.waitFor();
  await retry.press('Enter');
  await retry.waitFor({ state: 'hidden' });
  await page.locator('.xterm-helper-textarea').focus();
  await page.keyboard.press('Alt+j');
  await page.keyboard.press('Space');
  await page.getByRole('dialog', { name: 'Commands' }).waitFor();
  await page.keyboard.press('Escape');
  assert.deepEqual(errors, []);
  await page.close();
}

async function cursorMotion() {
  const page = await browser.newPage({ reducedMotion: 'reduce' });
  page.setDefaultTimeout(4000);
  // The fallback renders the cursor as a DOM cell that we can inspect.
  await page.addInitScript(() => {
    const get = HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.getContext = function (type, ...args) {
      return type.startsWith('webgl') ? null : get.call(this, type, ...args);
    };
  });
  const { errors } = await restoredTerminal(page);
  await page.goto(base);
  const cursor = page.locator('.xterm-cursor');
  await cursor.waitFor({ state: 'attached' });
  const blinking = page.locator('.xterm-cursor-blink');
  assert.equal(await blinking.count(), 0, 'Reduce motion must keep the cursor steady');
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  await blinking.waitFor({ state: 'attached' });
  await page.emulateMedia({ reducedMotion: 'reduce' });
  await blinking.waitFor({ state: 'detached' });
  assert.deepEqual(errors, []);
  await page.close();
}

try {
  await keyboardRetry();
  await cursorMotion();
  await measure(true);
  await measure();
  console.log(
    'PASS terminal input, close protection, pasted images, resize, deferred views and keyboard retry',
  );
} finally {
  await browser.close();
  await server.close();
}
