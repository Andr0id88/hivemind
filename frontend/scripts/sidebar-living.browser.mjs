import assert from 'node:assert/strict';

// Compiled app and its real Settings UI; backend responses come from the
// existing sidebar fixture, never the installed application.
export async function reviewLivingSidebar({page,side,load,openOverlay,configure,getTheme,output}){
 const themes=[['living','Living Spine'],['iris','Obsidian Iris'],['vault','Hive Vault'],['tidal','Tidal Glass'],['scale','Night Scale']];
 const scene=()=>side().locator('[data-living-scene]');
 const row=name=>side().locator('.views').getByRole('button',{name:new RegExp(name)});
 const aligned=async target=>{
  const y=await target.evaluate(node=>{const row=node.getBoundingClientRect(),art=node.closest('.side').querySelector('[data-living-scene]').getBoundingClientRect();return row.top-art.top+row.height/2});
  try {
   await page.waitForFunction(y=>Math.abs(Number(document.querySelector('.side [data-living-scene]')?.dataset.target)-y)<1,y);
  } catch(error) {
   console.error('Alignment failure', {expected:y,actual:await page.evaluate(()=>({target:document.querySelector('.side [data-living-scene]')?.dataset.target,focus:document.activeElement?.textContent}))});
   await page.screenshot({path:output+'/alignment-failure.png'});throw error;
  }
 };
 const settings=async()=>{
  await side().getByRole('button',{name:'Settings',exact:true}).click();
  await page.getByRole('navigation',{name:'Setting groups'}).getByRole('button',{name:'Sidebar',exact:true}).click();
  await page.getByRole('group',{name:'Sidebar theme',exact:true}).waitFor();
 };
 await page.emulateMedia({reducedMotion:'no-preference'});
 for(const [theme,label] of themes){
  configure({theme,mode:'pinned',width:230,scale:1,atmosphere:'live',custom:false,accent:'theme',glow:'balanced',fail:false});
  await page.setViewportSize({width:1440,height:1000});await load();
  await page.waitForFunction(()=>document.querySelector('.side [data-living-scene]')?.dataset.live==='true');
  assert.equal(await scene().count(),1,label+' has one artwork surface');
  assert.equal(await scene().locator('.material image').evaluate(async node=>{const image=new Image();image.src=node.getAttribute('href');await image.decode();return image.naturalWidth}),1024,label+' production WebP decodes');
  await row('Work').hover();await aligned(row('Work'));
  await row('Knowledge').focus();await aligned(row('Knowledge'));
  await page.keyboard.press('Enter');
  assert.equal(await row('Knowledge').getAttribute('aria-current'),'page','keyboard selection works with pointer resting elsewhere');
  await page.mouse.move(900,900);
  await side().screenshot({path:output+'/living-'+theme+'.png'});

  await page.evaluate(()=>document.documentElement.dataset.motion='reduce');
  await page.waitForFunction(()=>document.querySelector('.side [data-living-scene]')?.dataset.live==='false');
  assert.equal(await scene().locator('.travel,.breath').count(),0);
  await page.evaluate(()=>delete document.documentElement.dataset.motion);
  await page.waitForFunction(()=>document.querySelector('.side [data-living-scene]')?.dataset.live==='true');
  await page.evaluate(()=>{Object.defineProperty(document,'hidden',{configurable:true,value:true});document.dispatchEvent(new Event('visibilitychange'))});
  await page.waitForFunction(()=>document.querySelector('.side [data-living-scene]')?.dataset.live==='false');
  await page.evaluate(()=>{delete document.hidden;document.dispatchEvent(new Event('visibilitychange'))});
  await page.waitForFunction(()=>document.querySelector('.side [data-living-scene]')?.dataset.live==='true');

  configure({atmosphere:'still'});await load();
  assert.equal(await scene().locator('.travel,.breath').count(),0);
  configure({atmosphere:'off'});await load();
  assert.equal(await scene().count(),0,'Off unmounts listeners and artwork');
  assert.equal(await side().locator('.views button').count(),6,'Off retains menu');
  configure({atmosphere:'live',custom:true,width:180,scale:1.6});
  await page.setViewportSize({width:900,height:740});await load();
  await row('Knowledge').focus();await aligned(row('Knowledge'));
  await page.keyboard.press('Enter');
  assert.equal(await side().evaluate(n=>n.scrollWidth>n.clientWidth+1),false);
  await side().screenshot({path:output+'/living-'+theme+'-compact.png'});

  configure({custom:false,scale:1,width:230,mode:'rail'});await load();
  assert.equal(await page.locator('.rail [data-living-scene]').count(),0,'collapsed rail keeps only navigation');
  await openOverlay();await page.waitForFunction(()=>document.querySelector('.side [data-living-scene]')?.dataset.live==='true');
  await row('Work').focus();await aligned(row('Work'));
  await page.keyboard.press('Control+Shift+b');await page.locator('.side.over').waitFor({state:'detached'});
  assert.equal(await page.locator('.side [data-living-scene]').count(),0,'closing overlay destroys animation');
  configure({mode:'autohide'});await load();await openOverlay();
  await row('Knowledge').focus();await aligned(row('Knowledge'));
 }
 configure({theme:'wall',mode:'pinned',width:230,scale:1,atmosphere:'live',custom:false});
 await page.setViewportSize({width:1440,height:1100});await load();await settings();
 const picker=page.getByRole('group',{name:'Sidebar theme',exact:true});
 for(const [theme,label] of themes){
  const option=picker.getByRole('button',{name:new RegExp(label)});
  await option.focus();await page.keyboard.press('Enter');
  await page.waitForFunction(theme=>document.querySelector('.side')?.dataset.sidebarTheme===theme,theme);
  assert.equal(getTheme(),theme,label+' persists through SettingsService.Set');
  assert.equal(await option.getAttribute('aria-pressed'),'true');
  assert.equal(await picker.locator('.living-scene .signals').count(),0,'all thumbnails are static without navigation listeners');
 }
 await page.screenshot({path:output+'/living-settings.png',fullPage:true});
 await load();assert.equal(await side().getAttribute('data-sidebar-theme'),'scale');
 await settings();configure({fail:true});
 await picker.getByRole('button',{name:/Living Spine/}).click();await page.getByText(/Not saved:/).waitFor();
 assert.equal(await side().getAttribute('data-sidebar-theme'),'scale','failed save rolls back to the previous theme');
 configure({fail:false});
 await picker.getByRole('button',{name:/Tidal Glass/}).click();
 await page.locator('#set-sidebar-accent').click();await page.getByRole('option',{name:'Green',exact:true}).click();
 await page.getByRole('group',{name:'Glow strength',exact:true}).getByRole('button',{name:'Subtle',exact:true}).click();
 await page.waitForTimeout(120);
 const colours=await scene().evaluate(node=>({signal:getComputedStyle(node.querySelector('.signals')).stroke,opacity:Number(getComputedStyle(node.querySelector('.material')).opacity)}));
 assert.equal(colours.signal,'rgb(140, 222, 177)','signal uses the chosen sidebar accent');
 assert(colours.opacity<.3,'subtle glow dims the material');
 await side().screenshot({path:output+'/living-green-subtle.png'});
 await page.getByRole('button',{name:'Reset Sidebar theme',exact:true}).click();
 await page.waitForFunction(()=>document.querySelector('.side')?.dataset.sidebarTheme==='leaves');
 assert.equal(await scene().count(),0,'reset removes living scene');
 console.log('PASS compiled living themes: decoding, keyboard/mouse alignment, lifecycle, modes, scale, reordering, Settings persistence/failure/reset, accent and glow.');
}
