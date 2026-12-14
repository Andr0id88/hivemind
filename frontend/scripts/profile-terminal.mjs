// Local diagnostic using the same restored terminal as the keyboard tests.
// Browser timings vary with the renderer and machine. Only behavior is asserted.
import assert from 'node:assert/strict';
import { preview } from 'vite';
import { chromium } from 'playwright';
import { restoredTerminal } from './fixtures/restored-terminal.mjs';

function positive(name, fallback) {
  const n = Number(process.env[name] ?? fallback);
  if (!Number.isSafeInteger(n) || n <= 0) throw Error(name + ' must be a positive integer');
  return n;
}

const idleSeconds = positive('PROFILE_IDLE_SECONDS', 15);
const cycles = positive('PROFILE_CYCLES', 20);
const server = await preview({ logLevel: 'error', preview: { host: '127.0.0.1', port: 0 } });
let browser;
try {
  browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined });
  const page = await browser.newPage({ viewport: { width: 1440, height: 940 }, reducedMotion: 'reduce' });
  page.setDefaultTimeout(10000);
  const { errors, sizes } = await restoredTerminal(page, {
    output: 'Fixture build output 12345 in /repo/example\r\n'.repeat(5000),
  });
  await page.goto('http://127.0.0.1:' + server.httpServer.address().port);
  const terminal = page.locator('.xterm-helper-textarea:focus');
  await terminal.waitFor({ state: 'attached' });
  const original = await terminal.elementHandle();
  const session = await page.context().newCDPSession(page);
  await session.send('Performance.enable');
  async function metrics() {
    const { metrics } = await session.send('Performance.getMetrics');
    return Object.fromEntries(metrics.map(m => [m.name, m.value]));
  }
  async function snapshot() {
    await session.send('HeapProfiler.collectGarbage');
    const m = await metrics();
    // Chromium's Nodes also includes detached nodes. Count the live document
    // separately so a change there is easy to spot after closing a view.
    const connectedNodes = await page.evaluate(() => {
      const walker = document.createTreeWalker(document, NodeFilter.SHOW_ALL);
      let count = 0;
      while (walker.nextNode()) count++;
      return count;
    });
    return { heapBytes: m.JSHeapUsedSize, nodes: m.Nodes, connectedNodes, listeners: m.JSEventListeners, resizes: sizes.length };
  }
  const renderer = await page.locator('[data-renderer]').getAttribute('data-renderer');
  await page.waitForTimeout(2000);
  const start = await metrics();
  await page.waitForTimeout(idleSeconds * 1000);
  const end = await metrics();
  const idleTaskMs = Math.round((end.TaskDuration - start.TaskDuration) * 1000);
  const idle = await snapshot();
  const samples = [];
  for (let i = 0; i < cycles; i++) {
    const oldSize = sizes.at(-1);
    const resized = page.waitForResponse(r => r.request().postData()?.includes('TerminalService.Resize'));
    await page.setViewportSize(i % 2 ? { width: 1440, height: 940 } : { width: 1192, height: 840 });
    await resized;
    assert.notEqual(sizes.at(-1), oldSize);
    await page.getByRole('button', { name: /^Sessions/ }).first().click();
    await page.getByRole('tablist', { name: 'Sessions sections' }).waitFor();
    await page.locator('main').press('g');
    await page.locator('main').press('t');
    await terminal.waitFor({ state: 'attached' });
    assert(await original.evaluate(el => document.activeElement === el), 'terminal was recreated');
    if (i === 0 || (i + 1) % 50 === 0) samples.push({ cycle: i + 1, ...await snapshot() });
  }
  await page.waitForTimeout(1000);
  const final = await snapshot();
  assert.deepEqual(errors, []);
  console.log(JSON.stringify({ renderer, idleSeconds, idleTaskMs, cycles, idle, samples, final }, null, 2));
} finally {
  await browser?.close();
  await server.close();
}
