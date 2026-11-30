// Rendered preview library using synthetic RPCs only. Run in the isolated
// browser harness: no backend, real publications, CLI processes or live files.
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import http from 'node:http';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || 'playwright');
const dist = path.resolve(fileURLToPath(new URL('../dist/', import.meta.url)));
const output = process.env.PREVIEW_REVIEW_DIR || '/tmp/hivemind-preview-library';
await fs.mkdir(output, { recursive: true });
const server = http.createServer(async (req, res) => {
  const file = path.resolve(dist, '.' + (req.url === '/' ? '/index.html' : req.url.split('?')[0]));
  if (!file.startsWith(dist + path.sep)) { res.writeHead(403).end(); return; }
  try {
    res.setHeader('Content-Type', file.endsWith('.js') ? 'text/javascript' : file.endsWith('.css') ? 'text/css' : file.endsWith('.png') ? 'image/png' : 'text/html');
    res.end(await fs.readFile(file));
  } catch { res.writeHead(404).end(); }
});
await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN || undefined, headless: true, args: ['--no-sandbox'] });
const page = await browser.newPage({ viewport: { width: 1440, height: 1000 }, reducedMotion: 'reduce' });
page.setDefaultTimeout(10000);
const errors = [], calls = [];
page.on('pageerror', error => errors.push(error.message));
const image = (name, title, source = '/work/demo-app') => ({ name, title, source: `${source}/${name}`, mime: 'image/png', kind: 'image' });
const doc = (name, title, source = '/work/demo-app') => ({ name, title, source: `${source}/${name}`, mime: 'text/markdown', kind: 'doc' });
const old = '2026-01-01T12:00:00Z';
const active = { id: 'review-a', title: 'Workspace design review', created: old, pick: true, items: [image('cover.png', 'Cover image'), doc('report.md', 'Design report', '/work/demo-app/design/reviews/long-source-folder-to-check-the-gallery-keeps-the-document-cover-readable/another-long-folder')] };
const incoming = { id: 'review-b', title: 'Terminal naming review', created: old, pick: true, items: [image('terminal.png', 'Terminal screenshot'), doc('terminal.md', 'Terminal notes')] };
const archived = { id: 'archive', title: 'Release notes and screenshots', created: old, pick: true, items: [doc('release.md', 'Release document', '/work/archive'), image('release.png', 'Release screenshot', '/work/archive')] };
const single = { id: 'single', title: 'Single report', created: old, pick: false, items: [doc('single.md', 'Single document')] };
const boundarySet={id:'zoom-boundaries',title:'Image zoom boundaries',created:old,pick:false,items:[image('large.svg','Large boundary image'),image('tiny.svg','Tiny boundary image')]};
const comparisonSet = {id:'compare-set',title:'Image comparison review',created:old,pick:true,items:[image('direction-a.png','Direction A'),image('direction-b.png','Direction B'),doc('context.md','Comparison notes')]};
const damaged = { id: 'damaged', title: 'Unavailable preview assets', created: old, pick: false, items: [image('missing.png', 'Unavailable image'), doc('missing.md', 'Unavailable document')] };
// Synthetic 640 x 360 workspace illustration, no user content.
const png='iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9Z7ZsAAAAASUVORK5CYII=';
const report = '<h1>Design rationale</h1>' + Array.from({ length: 70 }, (_, i) => `<h2>Section ${i + 1}</h2><p>Keep the current document and its reading position while another session publishes a preview.</p>`).join('');
let latest = null, sets = [], historyError = false, positionError = false, sidebarMode = 'pinned', clipboardError = false, folderError = false;
const positions = {}, picks = {}, closed = [];
const finished = new Set([archived.id]);
await page.route('**/wails/custom.js', route => route.fulfill({ status: 200, contentType: 'text/javascript', body: '' }));
await page.route('**/wails/runtime', async route => {
  const body = route.request().postDataJSON();
  const method = (body.args?.methodName || '').replace('github.com/Andr0id88/hivemind/internal/services.', '');
  const args = body.args?.args || []; calls.push({ method, args }); let result = null;
  const fail = async message => { await route.fulfill({ status: 500, body: message }); };
  switch (method) {
    case 'SettingsService.All': result = { values: Object.fromEntries(Object.entries({ 'startup.view': 'sessions', 'sidebar.mode': sidebarMode, 'sidebar.width': 230, 'ui.scale': 1, 'ui.motion': 'reduce', 'ui.workspace_background': 'off', 'terminal.background': 'none' }).map(([k, value]) => [k, { value, source: 'ui' }])), problems: [], path: '/fixture/config' }; break;
    case 'UserConfigService.Get': result = { path: '/fixture/config', keys: { 'preview.show': ['ctrl+alt+p'] } }; break;
    case 'SettingsService.Schema': case 'SessionsService.ProjectFavourites': case 'TerminalService.List': case 'InboxService.Get': case 'ConflictService.Find': case 'TaskService.List': case 'HiveService.List': case 'SessionsService.List': case 'SessionsService.ListProject': case 'SessionsService.Directories': result = []; break;
    case 'OverviewService.Get': case 'OverviewService.GetProject': result = { agents: [], recent: [], daily: [], generatedAt: new Date().toISOString() }; break;
    case 'BoardService.Get': result = { items: [], paused: true }; break;
    case 'RecoveryService.State': result = { revision: 'fixture', items: [], decided: true, invalid: false, problem: '', ui: { tabs: [] } }; break;
    case 'RecoveryService.Current': result = { tabs: [], ui: { tabs: [] } }; break;
    case 'PreviewService.Latest': result = latest?.id === args[0] ? null : latest; break;
    case 'PreviewService.History': if (historyError) return fail('Fixture preview history unavailable'); result = { sets, pendingReviews: sets.filter(s => s.pick && !finished.has(s.id)).map(s => s.id), problems: sets.some(s => s.id === damaged.id) ? ['Fixture malformed saved set was skipped'] : [] }; break;
    case 'PreviewService.Open': result = sets.find(s => s.id === args[0]); if (!result) return fail('Fixture preview set missing'); break;
    case 'PreviewService.Position': if (positionError) return fail('Fixture position unreadable'); result = positions[args[0]] || null; break;
    case 'PreviewService.Remember': positions[args[0]] = args[1]; break;
    case 'PreviewService.Picks': result = picks[args[0]] || []; break;
    case 'PreviewService.Pick': {
      const [id, index, on] = args; const selected = new Set(picks[id] || []); if (on) selected.add(index); else selected.delete(index); result = picks[id] = [...selected].sort(); break;
    }
    case 'PreviewService.Close': closed.push(args[0]); finished.add(args[0]); break;
    case 'PreviewService.Thumb': case 'PreviewService.Item': if(args[0]===boundarySet.id){const size=args[1]===0?8000:1;result={mime:'image/svg+xml',data:Buffer.from(`<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}"><rect width="${size}" height="${size}" fill="#173044"/></svg>`).toString('base64')};break;} if (args[0] === damaged.id) return fail('Fixture image unavailable'); result = { mime: 'image/png', data: png }; break;
    case 'PreviewService.Excerpt': if(args[0]===damaged.id)return fail('Snapshot cannot be read'); result=args[0]===single.id?'<img src=x onerror=window.previewInjected=true> Literal document text.':('Readable snapshot excerpt, not the original source. '+ 'A useful document preview keeps complete lines visible inside its fixed card. '.repeat(8)).slice(0,360); break;
    case 'PreviewService.Doc': if (args[0] === damaged.id) return fail('Fixture document unavailable'); result = args[0] === active.id ? report : `<h1>${args[0] === archived.id ? 'Release document' : args[0] === single.id ? 'Single document' : 'Terminal notes'}</h1><p>Fixture document body.</p>`; break;
    case 'PromptService.List': result = { dir: '/fixture/prompts', exists: false, prompts: [] }; break;
    case 'PreviewService.OpenFolder': if(folderError) return fail('Fixture source folder missing'); break;
    case 'PasteService.ToClipboard': if(clipboardError) return fail('Fixture clipboard unavailable'); break;
    case 'VoiceService.Devices': result = []; break;
    case 'VoiceService.Engine': result = { binary: '', model: '', ready: false, captureReady: false }; break;
    case 'VoiceService.Status': result = { available: false, problem: 'Fixture recording disabled' }; break;
  }
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(result) });
});
const dialog = () => page.getByRole('dialog', { name: 'Previews', exact: true });
const library = () => dialog().getByRole('navigation', { name: 'Saved preview sets' });
async function backToLibrary() {
  const back=dialog().getByRole('button',{name:'Back to previews',exact:true});
  if(await back.count()) await back.click();
  await library().waitFor();
}
async function resumeReview(title) {
  await backToLibrary();
  await dialog().getByRole('button',{name:`Resume review: ${title}`,exact:true}).click();
}
async function chooseSet(title) {
  await backToLibrary();
  const row = library().getByRole('button', { name: new RegExp(title) });
  const id = await row.getAttribute('data-set'); await row.click();
  await dialog().getByRole('heading', { name: title, exact: true }).waitFor();
  await page.waitForFunction(id => document.querySelector(`[data-set="${id}"]`)?.getAttribute('aria-busy') === 'false', id);
  assert(await library().isHidden(),'saved-set list must not split the content viewer');
}
const waitCalls = async (method, count = 1) => { for (let i = 0; i < 100; i++) { if (calls.filter(c => c.method === method).length >= count) return; await page.waitForTimeout(25); } assert.fail(`${method} not called ${count} times`); };
const screenshot = name => page.screenshot({ path: `${output}/${name}.png`, fullPage: true });
async function openLibrary() { await page.locator('main').focus(); await page.keyboard.press('Control+Alt+p'); await dialog().waitFor(); }
async function closeHistory() { await dialog().getByRole('button', { name: 'Close', exact: true }).click(); await dialog().waitFor({ state: 'hidden' }); }
try {
  sets=[active, archived, single, damaged];
  positions[active.id]={index:0,mode:'large'};
  await page.goto(`http://127.0.0.1:${server.address().port}/`);
  await page.getByRole('button',{name:'Browse previews',exact:true}).click();
  await library().getByRole('button',{name:new RegExp(active.title)}).waitFor();
  await library().getByRole('button',{name:'Markdown',exact:true}).click();
  const card=library().getByRole('button',{name:new RegExp(active.title)});
  await screenshot('markdown-filter');
  assert.equal(await card.locator('img').count(),0,'Markdown filter must not use an image cover for a mixed set');
  await card.getByText('Readable snapshot excerpt, not the original source.',{exact:false}).waitFor();
  await card.getByText('1 Markdown document',{exact:true}).waitFor();
  async function excerptGeometry(label) {
    const geometry=await card.locator('.excerpt').evaluate(el=>{
      const style=getComputedStyle(el);
      return {height:el.getBoundingClientRect().height,lineHeight:parseFloat(style.lineHeight),lines:Number(style.webkitLineClamp),coverHeight:el.closest('.cover').getBoundingClientRect().height};
    });
    await fs.writeFile(`${output}/excerpt-${label}.json`,JSON.stringify(geometry,null,2));
    assert.ok(geometry.height+1>=geometry.lineHeight*geometry.lines,`${label}: excerpt must fit whole clamped lines: ${JSON.stringify(geometry)}`);
  }
  await excerptGeometry('desktop');
  assert(await card.locator('.source').evaluate(el=>el.clientHeight <= parseFloat(getComputedStyle(el).lineHeight)*2+1),'long source metadata stays within two lines');
  const standalone=library().getByRole('button',{name:new RegExp(single.title)});
  await standalone.getByText('<img src=x onerror=window.previewInjected=true> Literal document text.',{exact:true}).waitFor();
  assert.equal(await standalone.locator('img').count(),0,'excerpt is escaped text, never injected HTML');
  assert.equal(await page.evaluate(()=>window.previewInjected),undefined);
  await library().getByRole('button',{name:new RegExp(damaged.title)}).getByText('Document preview unavailable',{exact:true}).waitFor();
  const reads=()=>calls.filter(c=>c.method==='PreviewService.Excerpt'&&c.args[0]===active.id).length;
  assert.equal(reads(),1);
  const search=library().getByRole('textbox',{name:'Find a preview',exact:true});
  await search.fill('Workspace');
  await library().getByRole('button',{name:'Reset filters',exact:true}).click();
  assert.equal(await search.inputValue(),'');
  assert(await search.evaluate(el=>el===document.activeElement),'Reset returns focus to search');
  assert.equal(await library().getByRole('button',{name:'All previews',exact:true}).getAttribute('aria-pressed'),'true');
  await library().getByRole('button',{name:'All previews',exact:true}).click();
  await library().getByRole('button',{name:'Markdown',exact:true}).click();
  await page.waitForTimeout(100);
  assert.equal(reads(),1,'query and filter changes reuse cached immutable excerpt');
  await page.setViewportSize({width:600,height:1000});
  await excerptGeometry('narrow');
  await screenshot('markdown-filter-narrow');
  const bounds=await library().evaluate(el=>({width:el.clientWidth,scroll:el.scrollWidth}));
  assert.ok(bounds.scroll<=bounds.width+1,'narrow library must not scroll horizontally');
  await page.setViewportSize({width:1440,height:1000});
  await screenshot('markdown-filter-loaded');
  await library().getByRole('textbox',{name:'Find a preview',exact:true}).fill('Workspace');
  await card.click();
  await dialog().getByRole('article',{name:'Document'}).waitFor();
  assert.match(await dialog().innerText(),/Item 2 of 2.*Markdown/);
  assert.equal(calls.filter(c=>c.method==='PreviewService.Doc').at(-1).args[1],1,'original immutable document index');
  await screenshot('markdown-open');
  await backToLibrary();
  assert.equal(await library().getByRole('button',{name:'Markdown',exact:true}).getAttribute('aria-pressed'),'true','Back retains active filter');
  assert.equal(await library().getByRole('textbox',{name:'Find a preview',exact:true}).inputValue(),'Workspace','Back retains query');
  await library().getByRole('textbox',{name:'Find a preview',exact:true}).fill('');
  await library().getByRole('button',{name:'Images',exact:true}).click();
  const imageCard=library().getByRole('button',{name:new RegExp(archived.title)});
  assert.equal(await imageCard.locator('img').count(),1);
  await imageCard.click();
  await dialog().getByRole('button',{name:'Actual size',exact:true}).waitFor();
  assert.match(await dialog().innerText(),/Item 2 of 2.*Image/);
  await screenshot('image-open');
  await backToLibrary();
  await library().getByRole('button',{name:'All previews',exact:true}).click();
  await library().getByRole('button',{name:new RegExp(active.title)}).click();
  await dialog().getByRole('article',{name:'Document'}).waitFor();
  assert.match(await dialog().innerText(),/Item 2 of 2.*Markdown/,'All restores last selected matching document');
  assert.equal(calls.some(c=>c.method==='PreviewService.Pick'||c.method==='PreviewService.Close'),false,'browsing never changes reviews');
  assert.deepEqual(errors,[]);
  console.log('PASS mixed-set type filter covers and immutable item selection');
} catch(error) { await screenshot('failure'); throw error; }
finally { await browser.close(); await new Promise(resolve=>server.close(resolve)); }
