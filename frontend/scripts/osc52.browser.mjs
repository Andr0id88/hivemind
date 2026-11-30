// OSC 52 in real xterm terminals (fake backend): only the focused terminal
// writes the clipboard, each write shows "Copied to clipboard from <name>",
// and a write from an unfocused terminal is dropped with a note.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const base = process.env.OSC52_TEST_URL || 'http://127.0.0.1:19273';
const output = process.env.OSC52_REVIEW_DIR || '/tmp/hivemind-osc52';
await fs.mkdir(output, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || '/usr/bin/microsoft-edge-stable', headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ viewport: { width: 1100, height: 520 } }), errors = [];
page.setDefaultTimeout(10000);
page.on('pageerror', (e) => errors.push(e.message));
await page.addInitScript(() => { window.clipboard = []; window.outputs = {}; window.seq = 0; });
await page.route(base + '/', (r) => r.fulfill({ contentType: 'text/html', body: `<html><body><div id="app"></div><script type="module">import {mount} from '/node_modules/.vite/deps/svelte.js';import App from '/scripts/fixtures/osc52.svelte';import '/src/styles/tokens.css';import '/src/app.css';mount(App,{target:document.getElementById('app')});</script></body></html>` }));
await page.route('**/src/lib/api/rpc.ts', (r) => r.fulfill({ contentType: 'text/javascript', body: `
 export const errText=e=>e.message;
 let n=0;
 export const service=name=>async(method,...args)=>{
  if(name==='SettingsService'){if(method==='Schema')return [];if(method==='All')return {values:{},problems:[],path:'/fixture/config.toml'};}
  if(name==='PasteService'&&method==='ToClipboard'){window.clipboard.push(args[0]);return;}
  if(name==='TerminalService'){
   if(method==='Open'){const id='t'+(++n);return {id,title:'Shell · '+args[0].name,dir:args[0].dir};}
   if(method==='Output'){const id=args[0];const pending=window.outputs[id]||[];window.outputs[id]=[];return {entries:pending.map(data=>({seq:++window.seq,data:btoa(data),done:false,error:''})),missed:false};}
   return null;
  }
  return null;
 };
` }));
const b64 = (s) => Buffer.from(s, 'utf8').toString('base64');
const emit = (index, text) => page.evaluate(([index, seq]) => { const id = window.osc.ids[index]; (window.outputs[id] ||= []).push(seq); window.osc.want(id); }, [index, `\x1b]52;c;${b64(text)}\x07`]);
try {
  await page.goto(base + '/');
  await page.waitForFunction(() => window.osc && document.querySelectorAll('.xterm').length === 2);
  // Give alpha the keyboard, as a click in it does.
  await page.locator('.xterm').first().click();
  assert(await page.evaluate(() => document.activeElement?.classList.contains('xterm-helper-textarea')), 'alpha has the keyboard');
  await emit(0, 'copied from alpha');
  await page.getByRole('status').filter({ hasText: 'Copied to clipboard from Shell · alpha' }).waitFor();
  assert.deepEqual(await page.evaluate(() => window.clipboard), ['copied from alpha']);
  await page.screenshot({ path: `${output}/osc52-copied.png` });
  // beta, without the keyboard, tries to replace the clipboard.
  await emit(1, 'sneaky from beta');
  await page.getByRole('status').filter({ hasText: 'Ignored a clipboard copy from Shell · beta' }).waitFor();
  assert.deepEqual(await page.evaluate(() => window.clipboard), ['copied from alpha'], 'an unfocused terminal never writes the clipboard');
  await page.screenshot({ path: `${output}/osc52-ignored.png` });
  // With nothing focused (keyboard moved out of every terminal), alpha is refused too.
  await page.evaluate(() => document.activeElement.blur());
  await emit(0, 'after blur');
  await page.getByRole('status').filter({ hasText: 'Ignored a clipboard copy from Shell · alpha' }).waitFor();
  assert.deepEqual(await page.evaluate(() => window.clipboard), ['copied from alpha']);
  // Focus by keyboard path: focusActive puts the keyboard in the active terminal (beta, opened last).
  assert(await page.evaluate(() => window.osc.terminals.focusActive()));
  await emit(1, 'beta now focused');
  await page.getByRole('status').filter({ hasText: 'Copied to clipboard from Shell · beta' }).waitFor();
  assert.deepEqual(await page.evaluate(() => window.clipboard), ['copied from alpha', 'beta now focused']);
  assert.deepEqual(errors, []);
  console.log('OSC 52 focus and notice browser checks passed');
} finally { await browser.close(); }
