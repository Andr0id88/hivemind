<script lang="ts">
 import Sidebar from '../../src/lib/Sidebar.svelte';
 import {settings} from '../../src/lib/settings.svelte';
 import {nav} from '../../src/lib/nav.svelte';
 import {inbox} from '../../src/lib/inbox.svelte';
 import {keys} from '../../src/lib/keys/keys.svelte';
 import {onMount} from 'svelte';
 import {startAppearance} from '../../src/lib/appearance.svelte';
 import type {Status} from '../../src/lib/api/overview';
 import hub from '../../src/assets/hive/hub.webp';
 const at=new Date().toISOString();
 const status:Status={generatedAt:at,lastScan:at,tapEnabled:false,daily:[],recent:[],agents:['claude','codex','copilot'].map((id,i)=>({id,name:['Claude','Codex','Copilot'][i],found:true,probed:true,binary:id,version:'preview',plan:'',quotaFrom:'fixture',skipped:0,today:{tokens:0,cacheReadPct:0,sessions:1},windows:[{name:'5h',label:'5h',state:'live',usedPct:[28,42,16][i],observedAt:at,resetsAt:new Date(Date.now()+7200000).toISOString(),pace:0,unlimited:false,used:0,limit:0,forecast:{enough:true,perHour:0,beforeReset:false}}]}))};
 const concepts=[{"id":"wall","name":"Hive Wall","eyebrow":"YOUR CURRENT THEME","description":"The familiar dark hive wall. A reference for colour, density and everyday readability."},{"id":"living","name":"Living Spine","eyebrow":"STUDY 01 / ORGANIC","description":"Sculpted dark ribs. A fine cyan signal reaches toward the menu item you hover or focus; a quiet pulse marks your selected view."},{"id":"iris","name":"Obsidian Iris","eyebrow":"STUDY 02 / FACETED","description":"Folded obsidian armour. Cold inset light and a precise selection socket give the menu a place within the structure."},{"id":"vault","name":"Hive Vault","eyebrow":"STUDY 03 / ARCHITECTURAL","description":"Deep hexagonal recesses and graphite vault ribs. A precise angular light path connects your menu to the hive structure."},{"id":"tidal","name":"Tidal Glass","eyebrow":"STUDY 04 / FLUID","description":"Smoke-black glass with soft blue caustics. A curved light path and slower pulse give the sidebar a quieter, fluid rhythm."},{"id":"scale","name":"Night Scale","eyebrow":"STUDY 05 / LAYERED","description":"Overlapping titanium plates with light tucked beneath their edges. A stepped signal follows the menu through the dark armour."}];
 const theme=$derived(settings.get('sidebar.theme','living'));
 const concept=$derived(concepts.find(c=>c.id===theme)??concepts[1]);
 const playing=$derived(settings.get('ui.workspace_background','live')==='live');
 const width=$derived(settings.get('sidebar.width',180));
 let compact=$state(false);
 onMount(()=>{
  nav.view='terminals';keys.modal=true;startAppearance();
  const change=()=>compact=window.innerWidth<650;change();window.addEventListener('resize',change);
  inbox.all=[];inbox.loaded=true;
  return()=>window.removeEventListener('resize',change);
 });
 function setTheme(value:string){void settings.set('sidebar.theme',value);}
 function attention(){inbox.all=inbox.all.length?[]:[{agent:'claude',session:'preview',project:'/fixture/hivemind',title:'Review ready',pid:1,state:'permission',since:at,exact:true,why:'Demonstration only'}];}
</script>
<div class="study" class:compact>
 <div class="app-preview" data-preview>
  <Sidebar {status} now={Date.now()}/>
  <div class="workspace">
   <img src={hub} alt="" class="hub"/>
   <div class="terminal" aria-label="Example terminal">
    <div class="terminal-heading"><span class="prompt">›</span> Refine the workspace sidebar</div>
    <p class="terminal-muted">A quieter surface. A little more life.</p>
    <p><span class="success">✓</span> Keep the menu centred<br><span class="success">✓</span> Preserve familiar icons and shortcuts<br><span class="success">✓</span> Let the light follow your intent</p>
    <div class="terminal-note">Selected view <strong>{nav.preview?'Previews':nav.picker==='working'?'Needs you':nav.view==='hive'?'Work':nav.view==='brain'?'Knowledge':nav.view}</strong></div>
    <div class="cursor" aria-hidden="true"></div>
   </div>
   <div class="demo-label">SIDEBAR PREVIEW <span>Sample agent data</span></div>
  </div>
 </div>
 <section class="review" aria-label="Preview controls">
  <div class="intro"><span class="overline">HIVEMIND / MATERIAL STUDIES</span><h1>Quiet surface.<br>Living detail.</h1><p>Built around your menu, at your everyday width.</p></div>
  <div class="choices" role="group" aria-label="Theme concepts">
   {#each concepts as c}<button class="choice" aria-pressed={theme===c.id} onclick={()=>setTheme(c.id)}><span>{c.eyebrow}</span><strong>{c.name}</strong></button>{/each}
  </div>
  <div class="description"><span class="overline">{concept.eyebrow}</span><h2>{concept.name}</h2><p>{concept.description}</p></div>
  <div class="options">
   <button class="control" aria-pressed={playing} onclick={()=>settings.set('ui.workspace_background',playing?'still':'live')}>{playing?'Pause motion':'Play motion'}<span>{playing?'Live':'Still'}</span></button>
   <label class="control">Sidebar width<select aria-label="Sidebar width" value={String(width)} onchange={e=>settings.set('sidebar.width',Number(e.currentTarget.value))}><option value="180">180 px · current</option><option value="230">230 px</option><option value="280">280 px</option></select></label>
   <button class="control" aria-pressed={inbox.all.length>0} onclick={attention}>Preview attention state<span>{inbox.all.length?'On':'Off'}</span></button>
  </div>
  <p class="hint">Try the menu with your mouse or Tab and Enter. The new themes respond to hover, focus and selection. Motion respects your system preference.</p>
  <p class="footnote">Local concept preview · no live sessions or saved settings</p>
 </section>
</div>
<style>
 :global(body){margin:0}
 .study{display:grid;grid-template-columns:minmax(0,1fr) 320px;min-height:100dvh;background:var(--bg);color:var(--text)}
 .app-preview{display:flex;height:100dvh;min-height:640px;position:relative;overflow:hidden}
 .workspace{position:relative;flex:1;min-width:0;overflow:hidden;background:var(--bg)}
 .terminal{position:relative;padding:70px 36px;font:13px/2 var(--mono);color:var(--text-dim);z-index:1}
 .terminal-heading{color:var(--text);font-size:14px}.prompt{color:var(--accent);margin-right:12px}.terminal-muted{margin:18px 0 32px}.success{color:var(--accent);margin-right:10px}
 .terminal-note{margin-top:35px;color:var(--text-dim);font-size:11px}.terminal-note strong{font-weight:400;color:var(--accent);margin-left:12px;text-transform:capitalize}
 .cursor{width:7px;height:15px;background:var(--accent);opacity:.65;margin-top:24px}
 .hub{position:absolute;width:min(90%,640px);left:50%;top:52%;transform:translate(-50%,-25%);opacity:.16}
 .demo-label{position:absolute;bottom:24px;left:36px;font:9px var(--mono);letter-spacing:.15em;color:var(--text-dim)}.demo-label span{display:block;font-size:10px;margin-top:8px;letter-spacing:0;opacity:.7}
 .review{max-height:100dvh;overflow-y:auto;box-sizing:border-box;padding:30px 26px;background:var(--bg-panel);border-left:1px solid var(--border-soft);display:flex;flex-direction:column;gap:26px}
 .overline{font:9px/1.5 var(--mono);letter-spacing:.15em;color:var(--accent)}
 h1{font-size:31px;line-height:1.15;letter-spacing:-.04em;font-weight:500;margin:16px 0}
 p{font-size:12px;line-height:1.8;color:var(--text-dim);margin:0}
 .choices{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.choice{min-width:0;border:1px solid var(--border-soft);background:var(--bg);text-align:left;padding:14px;color:var(--text);border-radius:6px;cursor:pointer}
 .choice span{display:block;font:8px/1.5 var(--mono);letter-spacing:.1em;color:var(--text-dim)}.choice strong{display:block;overflow-wrap:anywhere;font-size:13px;font-weight:500;margin-top:6px}
 .choice[aria-pressed=true]{border-color:var(--accent);background:var(--accent-soft)}.choice[aria-pressed=true] span{color:var(--accent)}
 h2{font-size:20px;font-weight:500;letter-spacing:-.02em;margin:10px 0}
 .options{display:grid;gap:10px}.control{font:11px var(--font);display:flex;align-items:center;justify-content:space-between;gap:10px;color:var(--text);padding:12px 0;background:none;border:0;border-bottom:1px solid var(--border-soft)}
 button.control{cursor:pointer}.control span{font:10px var(--mono);color:var(--accent)}select{max-width:135px;background:var(--bg);color:var(--text);border:1px solid var(--border);padding:6px;border-radius:4px;font:10px var(--mono)}
 button:hover{border-color:var(--accent)}button:focus-visible,select:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
 .hint{font-size:11px}.footnote{font-size:10px;margin-top:auto}
 @media(max-width:900px){.study{grid-template-columns:minmax(0,1fr) 265px}.review{padding:30px 18px}.terminal{padding:70px 20px}}
 @media(max-width:650px){.study{display:flex;flex-direction:column}.app-preview{height:780px;min-height:640px}.review{max-height:none;overflow:visible;border-left:0;border-top:1px solid var(--border-soft)}.terminal{padding:40px 14px;font-size:10px}.terminal-heading{font-size:11px}.choices{grid-template-columns:repeat(2,1fr)}.choice{padding:10px}.choice strong{font-size:11px}.choice span{font-size:7px}.demo-label{left:14px;font-size:8px}.hub{width:200%}}
</style>
