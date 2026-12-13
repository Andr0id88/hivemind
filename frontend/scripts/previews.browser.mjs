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
const active = { id: 'review-a', title: 'Workspace design review', created: old, pick: true, items: [image('cover.png', 'Cover image'), doc('report.md', 'Design report')] };
const incoming = { id: 'review-b', title: 'Terminal naming review', created: old, pick: true, items: [image('terminal.png', 'Terminal screenshot'), doc('terminal.md', 'Terminal notes')] };
const archived = { id: 'archive', title: 'Release notes and screenshots', created: old, pick: true, items: [doc('release.md', 'Release document', '/work/archive'), image('release.png', 'Release screenshot', '/work/archive')] };
const single = { id: 'single', title: 'Single report', created: old, pick: false, items: [doc('single.md', 'Single document')] };
const boundarySet={id:'zoom-boundaries',title:'Image zoom boundaries',created:old,pick:false,items:[image('large.svg','Large boundary image'),image('tiny.svg','Tiny boundary image')]};
const comparisonSet = {id:'compare-set',title:'Image comparison review',created:old,pick:true,items:[image('direction-a.png','Direction A'),image('direction-b.png','Direction B'),doc('context.md','Comparison notes')]};
const damaged = { id: 'damaged', title: 'Unavailable preview assets', created: old, pick: false, items: [image('missing.png', 'Unavailable image'), doc('missing.md', 'Unavailable document')] };
// Synthetic 640 x 360 workspace illustration, no user content.
const png = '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gE8TYIAWAT5NgAFaBPg0AQZoEeDTBBigZWuAqRNggAkBJiTAABMCTEiAASYEmJAAA0wIMCEBBpgQYEICDDAhwIQEGGBCgAkJMMCEABMSYIAJASYkwAATAkxIgAEmBJiQAANMCDAhAQaYEGBCAgwwIcCEBBhgQoAJCTDAhAATEmCACQEmJMAAEwJMSIABJgSYkAADTAgwIQEGmBBgQgIMMCHAhAQYYEKACQkwwIQAExJggAkBJiTAABMCTEiAASYEmJAAA0wIMCEBBpgQYEICDDAhwIQEGGBCgAkJMMCEABMSYIAJASYkwAATAkyoNR0AJgR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAgACvV98QAAEBXq++IQACArxefUMABAR4vfqGAAgI8Hr1DQEQEOD16hsCICDA69U3BEBAgNerbwiAwO/9xtFGic/G3AAAAABJRU5ErkJggg==';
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
    case 'PreviewService.Excerpt': if (args[0] === damaged.id) return fail('Fixture document unavailable'); result = 'A saved document excerpt for gallery browsing.'; break;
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
  await page.goto(`http://127.0.0.1:${server.address().port}/`);
  await page.getByRole('button', { name: 'Browse previews', exact: true }).waitFor();
  // Empty library, keyboard override and focus return to its sidebar opener.
  const opener = page.getByRole('button', { name: 'Browse previews', exact: true });
  await opener.click(); await dialog().waitFor(); await dialog().getByText(/No saved previews yet/).waitFor();
  await screenshot('empty'); await closeHistory();
  await page.waitForFunction(() => document.activeElement?.getAttribute('aria-label') === 'Browse previews');
  await openLibrary(); await closeHistory();
  await page.keyboard.press('Control+k');
  await page.getByRole('textbox', { name: 'Find a command', exact: true }).fill('Browse previews');
  await page.getByRole('dialog', { name: 'Commands', exact: true }).getByRole('button', { name: /^Browse previews/ }).waitFor(); await page.keyboard.press('Enter');
  await dialog().waitFor(); await closeHistory();

  // A new publication opens its mixed set. Read the document well below the top.
  sets = [active, archived]; latest = { ...active, created: new Date(Date.now() + 1000).toISOString() }; sets[0] = latest;
  await dialog().waitFor();
  const documentTile=dialog().getByRole('button', { name: 'Design report', exact: true });
  await documentTile.getByText('A saved document excerpt for gallery browsing.',{exact:true}).waitFor();
  assert.equal(await dialog().getByRole('button',{name:'Cover image',exact:true}).locator('img').evaluate(el=>getComputedStyle(el).objectFit),'contain','grid preserves the whole screenshot');
  await screenshot('mixed-item-grid');
  await documentTile.click();
  const document = dialog().getByRole('article', { name: 'Document' }); await document.waitFor();
  // Fullscreen must fill the window even when the normal frame has a fixed height.
  await dialog().getByRole('button', { name: 'Fullscreen', exact: true }).click();
  const fullscreenGeometry = [];
  for (const size of [{width:1600,height:1000},{width:2560,height:1440},{width:3840,height:1600}]) {
    await page.setViewportSize(size);
    const geometry = await dialog().evaluate(el => {
      const box=el.getBoundingClientRect(), article=el.querySelector('.md')?.getBoundingClientRect();
      return {x:box.x,y:box.y,width:box.width,height:box.height,readerHeight:article?.height};
    });
    await screenshot(`fullscreen-${size.width}x${size.height}`);
    fullscreenGeometry.push({size,geometry});
  }
  await fs.writeFile(`${output}/fullscreen-geometry.json`,JSON.stringify(fullscreenGeometry,null,2));
  for (const {size,geometry} of fullscreenGeometry) {
    assert.equal(geometry.height,size.height,`fullscreen height at ${size.width}: ${JSON.stringify(geometry)}`);
    assert.equal(geometry.width,size.width,'fullscreen width');
    assert(geometry.readerHeight > size.height * .65,'document should own most of fullscreen height');
  }
  await dialog().getByRole('button', { name: 'Exit fullscreen', exact: true }).click();
  await page.setViewportSize({width:1440,height:1000});
  await document.evaluate(el => { el.scrollTop = 640; el.dataset.fixtureIdentity = 'unchanged'; });
  const scrollBefore = await document.evaluate(el => el.scrollTop); assert(scrollBefore > 0);
  await document.focus();
  latest = { ...incoming, created: new Date(Date.now() + 1000).toISOString() }; sets = [latest, ...sets];
  await dialog().getByRole('button', { name: 'View new set', exact: true }).waitFor();
  assert.equal(await document.evaluate(el => el.dataset.fixtureIdentity), 'unchanged');
  assert.equal(await document.evaluate(el => el.scrollTop), scrollBefore, 'incoming publication moved document scroll');
  assert.deepEqual(closed, [], 'incoming publication completed an existing review');
  await screenshot('incoming-document');
  await dialog().getByRole('button', { name: 'View new set', exact: true }).click();
  await dialog().getByRole('button', { name: 'Terminal screenshot', exact: true }).waitFor();
  assert.deepEqual(closed, []);

  // Resume the first active review, pick an image, then browse history safely.
  await resumeReview(active.title);
  await document.waitFor();
  await page.waitForFunction(expected => Math.abs(document.querySelector('[role=dialog][aria-label=Previews] .md').scrollTop-expected)<2,scrollBefore);
  await dialog().getByRole('button', { name: 'All items', exact: true }).click();
  await dialog().getByRole('button', { name: 'Cover image', exact: true }).click();
  await dialog().getByRole('button', { name: /^Pick image/ }).click();
  await dialog().getByRole('button', { name: /^Unpick image/ }).waitFor();
  assert.deepEqual(picks[active.id], [0]);
  await chooseSet(archived.title); await dialog().getByText(/^Browsing saved preview/).waitFor();
  assert.equal(await dialog().getByRole('button', { name: /^(?:Unpick|Pick) image/ }).count(), 0);
  await dialog().getByRole('button', { name: 'Release screenshot', exact: true }).click();
  const pickCount = calls.filter(c => c.method === 'PreviewService.Pick').length;
  await page.keyboard.press('p'); assert.equal(calls.filter(c => c.method === 'PreviewService.Pick').length, pickCount);
  await closeHistory(); assert.deepEqual(closed, [], 'history Close completed an active review');
  assert.deepEqual(positions[archived.id], { index: 1, mode: 'large' });
  await openLibrary(); await resumeReview(active.title);
  await dialog().getByRole('button', { name: /^Unpick image/ }).waitFor();
  // A shortcut may arrive outside the dialog if another view moved focus.
  await page.locator('main').focus();
  await page.keyboard.press('Escape');
  await dialog().waitFor({ state: 'hidden' });
  await waitCalls('PreviewService.Close'); assert.deepEqual(closed, [active.id], 'finished a different review');

  // Simulate app restart, with the same persisted service history and position.
  latest = { ...incoming, created: old }; sets = sets.map(s => ({ ...s, created: old }));
  await page.reload(); await page.getByRole('button', { name: 'Browse previews', exact: true }).waitFor();
  await openLibrary(); await chooseSet(archived.title);
  await dialog().getByRole('img', { name: 'Release screenshot', exact: true }).waitFor();
  assert.equal(await dialog().getByRole('button', { name: 'All items', exact: true }).count(), 1);
  await dialog().getByRole('button',{name:'Fullscreen',exact:true}).click();
  await page.setViewportSize({width:2560,height:1440});
  const shownImage=dialog().getByRole('img',{name:'Release screenshot',exact:true});
  const canvas=dialog().getByRole('region',{name:'Image canvas',exact:true});
  const imageFrame=await canvas.evaluate(el=>({width:el.clientWidth,height:el.clientHeight}));
  assert(imageFrame.width>2400 && imageFrame.height>1000,'image viewer should use the window independently of library');
  await page.waitForFunction(()=>document.querySelector('.image-tools .dimensions')?.textContent.includes('640'));
  const fitted=await shownImage.boundingBox();
  assert(fitted.width<=imageFrame.width+1 && fitted.height<=imageFrame.height+1,'Fit must keep the whole image visible');
  assert(Math.abs(fitted.width/fitted.height-640/360)<.01,'Fit must preserve image aspect ratio');
  await screenshot('image-fullscreen');
  await dialog().getByRole('button',{name:'Actual size',exact:true}).click();
  assert.equal(Math.round((await shownImage.boundingBox()).width),640,'actual size uses one CSS pixel per image pixel');
  assert.equal(Math.round((await shownImage.boundingBox()).height),360);
  await dialog().getByRole('button',{name:'Zoom in',exact:true}).click();
  assert.equal(Math.round((await shownImage.boundingBox()).width),800);
  await canvas.focus();
  for(let i=0;i<7;i++) await page.keyboard.press('=');
  await page.waitForFunction(()=>{const c=document.querySelector('.image-canvas');return c.scrollWidth>c.clientWidth+300 && c.scrollHeight>c.clientHeight+100;});
  const beforePan=await canvas.evaluate(el=>({x:el.scrollLeft,y:el.scrollTop}));
  const box=await canvas.boundingBox();
  await page.mouse.move(box.x+box.width/2,box.y+box.height/2);await page.mouse.down();
  await page.mouse.move(box.x+box.width/2-100,box.y+box.height/2-60,{steps:5});await page.mouse.up();
  const afterPan=await canvas.evaluate(el=>({x:el.scrollLeft,y:el.scrollTop}));
  assert(afterPan.x>beforePan.x+70 && afterPan.y>beforePan.y+35,'drag should pan enlarged image');
  await page.keyboard.press('Shift+ArrowRight');
  assert((await canvas.evaluate(el=>el.scrollLeft))>afterPan.x,'keyboard pan should move image without changing item');
  await shownImage.waitFor();await screenshot('image-zoom-pan');
  await page.keyboard.press('0');
  assert.equal(await dialog().getByRole('button',{name:'Fit',exact:true}).getAttribute('aria-pressed'),'true');
  assert.deepEqual(await canvas.evaluate(el=>({x:el.scrollLeft,y:el.scrollTop})),{x:0,y:0},'Fit resets image pan');
  await page.keyboard.press('1');
  assert.equal(Math.round((await shownImage.boundingBox()).width),640);
  await page.keyboard.press('-');assert(Math.round((await shownImage.boundingBox()).width)<640,'keyboard zoom out');
  await page.keyboard.press('ArrowRight');await document.waitFor();
  await page.keyboard.press('ArrowLeft');await shownImage.waitFor();
  await page.waitForFunction(()=>Math.round(document.querySelector('[role=dialog][aria-label=Previews] .image-canvas img').getBoundingClientRect().width)===512);
  assert.equal(Math.round((await shownImage.boundingBox()).width),512,'reopening this immutable image restores its own80% zoom');
  await dialog().getByRole('button',{name:'Open source folder',exact:true}).click();
  await waitCalls('PreviewService.OpenFolder');
  assert.deepEqual(calls.filter(c=>c.method==='PreviewService.OpenFolder').at(-1).args,[archived.id,1]);
  folderError=true;await dialog().getByRole('button',{name:'Open source folder',exact:true}).click();
  await dialog().getByText(/Could not open source folder: Fixture source folder missing/).waitFor();
  folderError=false;await dialog().getByRole('button',{name:'Open source folder',exact:true}).click();
  await dialog().getByText(/Could not open source folder:/).waitFor({state:'hidden'});
  await dialog().getByRole('button',{name:'Copy path',exact:true}).click();
  await dialog().getByRole('button',{name:'Path copied',exact:true}).waitFor();
  assert.equal(calls.filter(c=>c.method==='PasteService.ToClipboard').at(-1).args[0],'/work/archive/release.png');
  clipboardError=true;await dialog().getByRole('button',{name:'Path copied',exact:true}).click();
  await dialog().getByText(/Could not copy path: Fixture clipboard unavailable/).waitFor();
  clipboardError=false;await dialog().getByRole('button',{name:'Copy path',exact:true}).click();
  await dialog().getByRole('button',{name:'Path copied',exact:true}).waitFor();
  await dialog().getByRole('button',{name:'Exit fullscreen',exact:true}).click();
  await page.setViewportSize({width:1440,height:1000});

  assert.deepEqual(closed, [active.id]);
  await backToLibrary();
  assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('data-set')),archived.id,'Back should focus the selected saved set');
  await library().locator('[data-set]').first().focus(); await page.keyboard.press('ArrowDown');
  assert.equal(await page.evaluate(() => document.activeElement?.getAttribute('data-set')), active.id, 'set navigation moved item cursor instead');
  await page.keyboard.press('Enter'); await dialog().getByRole('heading', { name: active.title, exact: true }).waitFor();
  await chooseSet(archived.title);
  await backToLibrary();
  const find = dialog().getByRole('textbox', { name: 'Find a preview', exact: true });
  const pickedBeforeTyping = calls.filter(c => c.method === 'PreviewService.Pick').length;
  await find.fill('qfphjkl'); await dialog().getByText(/No matching previews/).waitFor();
  assert.equal(await dialog().getAttribute('class').then(c => c.split(' ').includes('fullscreen')), false, 'typing triggered fullscreen');
  assert.equal(calls.filter(c => c.method === 'PreviewService.Pick').length, pickedBeforeTyping, 'typing triggered picks');
  await dialog().getByText('Ctrl Alt P', { exact: true }).waitFor();
  assert.doesNotMatch(await dialog().locator('footer').innerText(), /Leader\s+v.*reopen/i);
  await find.fill('/work/demo-app'); assert.equal(await library().getByRole('button', { name: new RegExp(archived.title) }).count(), 0);
  assert(await library().getByRole('button', { name: new RegExp(active.title) }).count());
  await find.fill('no fixture matches'); await dialog().getByText(/No matching previews/).waitFor();
  await find.fill('');
  await dialog().getByRole('button',{name:'Images',exact:true}).click();
  assert.equal(await library().getByRole('button',{name:/Single report/}).count(),0);
  await dialog().getByRole('button',{name:'Markdown',exact:true}).click();
  assert(await library().getByRole('button',{name:new RegExp(active.title)}).count());
  await dialog().getByRole('button',{name:'All previews',exact:true}).click();
  await screenshot('history-restored');
  await dialog().getByRole('button', { name: 'Fullscreen', exact: true }).click();
  await chooseSet(active.title);
  assert(await dialog().evaluate(el => el.classList.contains('fullscreen')), 'switching saved sets exited fullscreen');
  await dialog().getByRole('region', { name: 'Preview items', exact: true }).focus(); await page.keyboard.press('ArrowRight');
  await document.waitFor(); await page.keyboard.press('Escape');
  await dialog().getByRole('button', { name: 'Design report', exact: true }).waitFor();
  await dialog().getByRole('button', { name: 'Exit fullscreen', exact: true }).click();

  await resumeReview(incoming.title);
  await dialog().getByRole('button', { name: 'Terminal screenshot', exact: true }).click();
  await dialog().getByRole('button', { name: /^Pick image/ }).click();
  await dialog().getByRole('button', { name: /^Unpick image/ }).waitFor();
  await dialog().getByRole('button', { name: 'Finish review', exact: true }).click();
  await waitCalls('PreviewService.Close', 2); assert.deepEqual(closed, [active.id, incoming.id]);
  await openLibrary(); await chooseSet(archived.title);


  // Failed history/individual assets remain visible errors, never empty success.
  await closeHistory(); historyError = true; await openLibrary();
  await dialog().getByText(/Fixture preview history unavailable/).waitFor();
  await closeHistory(); historyError = false; sets = [damaged, single, ...sets]; await openLibrary();
  await dialog().getByText(/Fixture malformed saved set was skipped/).waitFor();
  await chooseSet(damaged.title); await dialog().getByRole('button', { name: 'Unavailable image', exact: true }).click();
  await dialog().getByText(/image is unavailable or could not be displayed/).waitFor();
  await dialog().getByRole('button', { name: 'Next item', exact: true }).click();
  await dialog().getByText(/Fixture document unavailable/).waitFor();
  await screenshot('asset-error');
  await chooseSet(single.title); await document.getByRole('heading', { name: 'Single document', exact: true }).waitFor();
  assert.equal(await dialog().getByRole('button', { name: 'Previous item', exact: true }).count(),0,'single document needs no item-navigation chrome');
  assert.equal(await dialog().getByRole('button', { name: 'Next item', exact: true }).count(),0,'single document needs no item-navigation chrome');
  assert.equal(await dialog().getByRole('button', { name: 'All items', exact: true }).count(),0,'single document needs no item-navigation chrome');

  positionError = true; await chooseSet(archived.title); await dialog().getByText(/Fixture position unreadable/).waitFor(); positionError = false;
  sets = sets.filter(s => s.id !== damaged.id); await closeHistory(); await openLibrary();
  await chooseSet(active.title);
  await backToLibrary();
  await screenshot('library-desktop');
  await page.setViewportSize({ width: 600, height: 1000 });
  await page.evaluate(() => document.documentElement.style.setProperty('--ui-scale', '1.6'));
  await screenshot('library-narrow');
  assert(await library().evaluate(el => {
    const panel = el.getBoundingClientRect();
    return [...el.querySelectorAll('[data-set]')].some(row => {
      const rect = row.getBoundingClientRect();
      return rect.top >= panel.top && rect.bottom <= panel.bottom + 1;
    });
  }), 'narrow library should initially show a complete saved-set row');
  assert(await dialog().evaluate(el => el.scrollWidth <= el.clientWidth + 1), 'preview library overflows at 600px/160%');
  await page.keyboard.press('Tab'); assert(await dialog().evaluate(el => el.contains(document.activeElement)), 'focus escaped the library');
  await chooseSet(single.title);await document.waitFor();
  assert(await document.evaluate(el=>el.clientHeight>200),'narrow single-document reader should retain useful reading height');
  assert(await dialog().evaluate(el=>el.scrollWidth<=el.clientWidth+1),'narrow document viewer overflows horizontally');
  await screenshot('document-narrow');
  await document.focus();await page.keyboard.press('Escape');await library().waitFor();
  assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('data-set')),single.id,'Escape from a single document returns to its saved set');
  await chooseSet(archived.title);
  if(await dialog().getByRole('button',{name:'Release screenshot',exact:true}).count())await dialog().getByRole('button',{name:'Release screenshot',exact:true}).click();
  await dialog().getByRole('button',{name:'Actual size',exact:true}).waitFor();
  const narrowCanvas=dialog().getByRole('region',{name:'Image canvas',exact:true});
  assert(await narrowCanvas.evaluate(el=>el.clientHeight>120),'narrow image controls must leave a useful canvas');
  assert(await dialog().evaluate(el=>el.scrollWidth<=el.clientWidth+1),'narrow image tools overflow horizontally');
  await screenshot('image-narrow');
  await closeHistory();
  // Comparison is an explicit, reversible image-only mode with independent or linked cameras.
  await page.setViewportSize({width:1600,height:1000});
  await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
  sets=[comparisonSet,...sets];await openLibrary();await resumeReview(comparisonSet.title);
  await dialog().getByRole('button',{name:'Direction A',exact:true}).click();
  await dialog().getByRole('button',{name:'Thumbnails',exact:true}).click();
  const strip=dialog().getByRole('list',{name:'Preview thumbnails',exact:true});await strip.waitFor();
  await strip.getByRole('button',{name:'Open item 2: Direction B',exact:true}).focus();
  await page.keyboard.press('ArrowRight');
  assert.equal(await page.evaluate(()=>document.activeElement?.getAttribute('aria-label')),'Open item 3: Comparison notes');
  await page.keyboard.press('Enter');await document.waitFor();
  await document.focus();await page.keyboard.press('Control+f');
  const docFind=dialog().getByRole('textbox',{name:'Find text in document',exact:true});await docFind.waitFor();
  await docFind.fill('Fixture');await dialog().getByRole('status').filter({hasText:'1 of 1'}).waitFor();
  await page.keyboard.press('Escape');assert(await docFind.isHidden(),'Escape should close search before leaving reader');
  await dialog().getByRole('button',{name:'Larger document text',exact:true}).click();
  await dialog().getByRole('button',{name:'Reset document text size',exact:true}).filter({hasText:'110%'}).waitFor();
  await strip.getByRole('button',{name:'Open item 1: Direction A',exact:true}).click();
  await dialog().getByRole('button',{name:'Compare images',exact:true}).click();
  await dialog().getByRole('combobox',{name:'Choose second image',exact:true}).click();
  await page.getByRole('option',{name:'Direction B',exact:true}).click();
  await dialog().getByRole('button',{name:'Open comparison',exact:true}).click();
  const paneA=dialog().getByRole('region',{name:'First comparison image',exact:true});
  const paneB=dialog().getByRole('region',{name:'Second comparison image',exact:true});
  await paneA.getByRole('img',{name:'Direction A',exact:true}).waitFor();await paneB.getByRole('img',{name:'Direction B',exact:true}).waitFor();
  await dialog().getByText('Keyboard: A',{exact:true}).waitFor();
  await screenshot('comparison-fit');
  await paneA.getByRole('button',{name:'Actual size',exact:true}).click();
  await page.waitForFunction(()=>[...document.querySelectorAll('.comparison .zoom')].every(el=>el.textContent==='100%'));
  await paneA.getByRole('region',{name:'Image canvas',exact:true}).focus();
  for(let i=0;i<6;i++)await page.keyboard.press('=');
  await page.waitForFunction(()=>{const c=[...document.querySelectorAll('.comparison .image-canvas')];return c.length===2&&c[0].scrollWidth>c[0].clientWidth&&Math.abs(c[0].scrollWidth-c[1].scrollWidth)<2;});
  const beforeLinked=await paneB.getByRole('region',{name:'Image canvas',exact:true}).evaluate(el=>el.scrollLeft);
  await page.keyboard.press('Shift+ArrowRight');
  await page.waitForFunction(before=>document.querySelectorAll('.comparison .image-canvas')[1].scrollLeft>before,beforeLinked);
  await screenshot('comparison-linked');
  await page.setViewportSize({width:600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1.6'));
  assert(await paneA.getByRole('region',{name:'Image canvas',exact:true}).evaluate(el=>el.clientHeight>120),'narrow comparison keeps first image useful');
  assert(await paneB.getByRole('region',{name:'Image canvas',exact:true}).evaluate(el=>el.clientHeight>120),'narrow comparison keeps second image useful');
  assert(await dialog().evaluate(el=>el.scrollWidth<=el.clientWidth+1),'narrow comparison overflows');
  await screenshot('comparison-narrow');
  await page.setViewportSize({width:1600,height:1000});await page.evaluate(()=>document.documentElement.style.setProperty('--ui-scale','1'));
  await dialog().getByRole('button',{name:'Unlink pan & zoom',exact:true}).click();
  const beforeIndependent=await paneB.getByRole('img',{name:'Direction B',exact:true}).boundingBox();
  await paneA.getByRole('button',{name:'Zoom out',exact:true}).click();
  assert.equal(Math.round((await paneB.getByRole('img',{name:'Direction B',exact:true}).boundingBox()).width),Math.round(beforeIndependent.width),'unlinked zoom leaves other image unchanged');
  await paneB.getByRole('region',{name:'Image canvas',exact:true}).focus();
  await dialog().getByText('Keyboard: B',{exact:true}).waitFor();
  assert(await paneB.evaluate(el=>el.classList.contains('active')),'focused comparison pane has a visible active indicator');
  await page.keyboard.press('p');
  await paneB.getByRole('button',{name:'Unpick B',exact:true}).waitFor();assert.deepEqual(picks[comparisonSet.id],[1]);
  await page.keyboard.press('Escape');await dialog().getByRole('button',{name:'Compare images',exact:true}).waitFor();
  assert.deepEqual(closed,[active.id,incoming.id],'leaving comparison must not submit review');
  await backToLibrary();await closeHistory();
  await page.reload();await page.getByRole('button',{name:'Browse previews',exact:true}).waitFor();await openLibrary();await chooseSet(comparisonSet.title);
  await strip.waitFor();await strip.getByRole('button',{name:'Open item 3: Comparison notes',exact:true}).click();
  await dialog().getByRole('button',{name:'Reset document text size',exact:true}).filter({hasText:'110%'}).waitFor();
  await strip.getByRole('button',{name:'Open item 1: Direction A',exact:true}).click();
  assert.equal(await dialog().getByRole('button',{name:'Fit',exact:true}).getAttribute('aria-pressed'),'false','image zoom persists across page restart');
  await screenshot('gallery-reopened-view');await closeHistory();
  // Actual component boundary regression: Fit may be below5% or above3200%.
  const previousSets=sets;sets=[boundarySet];await openLibrary();
  await dialog().getByRole('button',{name:'Markdown',exact:true}).click();
  await dialog().getByText('No Markdown previews match this filter.',{exact:true}).waitFor();
  await dialog().getByRole('button',{name:'All previews',exact:true}).click();
  await chooseSet(boundarySet.title);await dialog().getByRole('button',{name:'Large boundary image',exact:true}).click();
  await page.setViewportSize({width:390,height:844});
  const boundaryCanvas=dialog().getByRole('region',{name:'Image canvas',exact:true});
  await page.waitForFunction(()=>document.querySelector('[role=dialog][aria-label=Previews] .dimensions')?.textContent.includes('8000'));
  await dialog().getByRole('button',{name:'Fit',exact:true}).click();await boundaryCanvas.focus();
  const beforeMinus=await dialog().getByRole('status',{name:'Image zoom',exact:true}).innerText();
  assert(await dialog().getByRole('button',{name:'Zoom out',exact:true}).isDisabled());
  await page.keyboard.press('-');
  assert.equal(await dialog().getByRole('status',{name:'Image zoom',exact:true}).innerText(),beforeMinus,'minus must not zoom IN from Fit below5%');
  await page.keyboard.press('ArrowRight');
  await page.waitForFunction(()=>document.querySelector('[role=dialog][aria-label=Previews] .dimensions')?.textContent.trim()==='1 × 1');
  const beforePlus=await dialog().getByRole('status',{name:'Image zoom',exact:true}).innerText();
  assert(await dialog().getByRole('button',{name:'Zoom in',exact:true}).isDisabled());
  await boundaryCanvas.focus();await page.keyboard.press('=');
  assert.equal(await dialog().getByRole('status',{name:'Image zoom',exact:true}).innerText(),beforePlus,'plus must not zoom OUT from Fit above3200%');
  await closeHistory();sets=previousSets;
  // The expanded rail remains available as the focus-return target.
  sidebarMode = 'rail'; await page.setViewportSize({ width: 1440, height: 1000 }); await page.reload();
  await page.getByRole('complementary', { name: 'Sidebar', exact: true }).waitFor();
  await page.locator('main').focus(); await page.keyboard.press('Control+Shift+b');
  const expanded = page.getByRole('complementary', { name: 'Expanded sidebar', exact: true }); await expanded.waitFor();
  const railOpener = expanded.getByRole('button', { name: 'Browse previews', exact: true });
  await railOpener.click(); await dialog().waitFor(); await chooseSet(archived.title); await closeHistory();
  await page.waitForFunction(() => document.activeElement?.getAttribute('aria-label') === 'Browse previews' && !!document.activeElement.closest('[aria-label="Expanded sidebar"]'));
  await screenshot('expanded-rail-focus'); await page.keyboard.press('Escape');
  // The preview override did not steal the existing Voice leader binding.
  await page.locator('main').focus(); await page.keyboard.press('Control+Space'); await page.keyboard.press('v');
  await page.getByRole('dialog', { name: /Voice typing/ }).waitFor();
  assert.equal(await dialog().count(), 0, 'voice shortcut opened previews');
  assert.equal(calls.some(c => c.method === 'VoiceService.Start'), false, 'fixture must never start audio capture');
  assert.deepEqual(closed, [active.id, incoming.id], "only explicitly finished reviews completed");
  assert.deepEqual(calls.filter(c => c.method === "PreviewService.Pick").map(c => c.args[0]), [active.id, incoming.id, comparisonSet.id]);
  assert.deepEqual(errors, []);
  console.log(`PASS: fullscreen geometry, separate library/readers, image zoom/pan/Fit/actual-size/reset/keyboard, clipboard/folder success+error, thumbnails, linked+independent comparison and picks, persisted image+reader state across restart, preview publication stability, explicit incoming choice, active review/pick isolation, history restart/position, source search, errors/empty, custom shortcut and voice, focus, narrow 160%. ${output}`);
} catch (error) {
  await fs.writeFile(`${output}/failure-state.json`,JSON.stringify({positions,rememberCalls:calls.filter(c=>c.method==='PreviewService.Remember'),reader:await page.locator('.md').evaluateAll(items=>items.map(el=>({top:el.scrollTop,height:el.clientHeight})))},null,2));
  await screenshot('failure'); console.error('PAGE ERRORS', errors); console.error('LAST RPC', calls.slice(-15)); throw error;
} finally { await browser.close(); await new Promise(resolve => server.close(resolve)); }
