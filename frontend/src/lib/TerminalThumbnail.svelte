<script lang="ts">
 import {tick} from 'svelte';
 import {settings} from './settings.svelte';
 import Icon from './ui/Icon.svelte';
 import {terminalSnapshot,unlinkedTerminalSnapshot,type TerminalSnapshot} from './api/terminal-thumbnail';
 import {terminalLines,terminalExcerpt,terminalOutputEnd,requestSnapshot} from './terminal-thumbnail';
 import {errText} from './api/rpc';
 import Button from './ui/Button.svelte';
 import Dialog from './ui/Dialog.svelte';
 let {agent,session='',target='',identity='',paused=false,enabled=true,onopen,title='this session',readOnly=false,large=false,presentation='standard'}:{agent:string;session?:string;target?:string;identity?:string;paused?:boolean;enabled?:boolean;onopen?:()=>void;title?:string;readOnly?:boolean;large?:boolean;presentation?:'standard'|'overview'}=$props();
 let host:HTMLDivElement|undefined=$state(),snapshot:TerminalSnapshot|null=$state(null),error=$state(''),loading=$state(false),retry=$state(0),lastKey='';
 let screenBox:HTMLDivElement|undefined=$state(),sheet:HTMLPreElement|undefined=$state(),fit=$state(1),follow=$state(true);
 const pollMs=5000, busyRetryMs=1000, maxBusyAgeMs=15000;
 let lastGoodAt=-Infinity,waiting=$state(false);
 const whole=$derived(settings.get<string>('terminal.preview_mode','whole')!=='readable');
 let expanded=$state(false),expandedFrame:HTMLDivElement|undefined=$state(),expandedBox:HTMLDivElement|undefined=$state(),expandedSheet:HTMLPreElement|undefined=$state(),expandedFit=$state(1),expandedFollow=$state(true);
 const columns=$derived.by(()=>Math.max(1,Math.min(2000,snapshot?.columns||80)));
 const rows=$derived.by(()=>Math.max(1,Math.min(500,snapshot?.rows||24)));
 const lines=$derived.by(()=>terminalLines(snapshot?.text??'',rows));
 const excerpt=$derived(terminalExcerpt(lines));
 const shown=$derived(whole?lines:excerpt);
 const outputEnd=$derived(terminalOutputEnd(excerpt,agent));
 const available=$derived.by(()=>!!snapshot&&!snapshot.unavailable);
 const time=$derived.by(()=>snapshot?.capturedAt&&!snapshot.capturedAt.startsWith('0001-')?new Date(snapshot.capturedAt).toLocaleTimeString([], {hour:'2-digit',minute:'2-digit',second:'2-digit'}):'');
 const caption=$derived.by(()=>(paused||(!enabled&&available)?'Updates paused · ':'')+(snapshot?.unavailable?'Preview unavailable':error||waiting?(snapshot?'Last snapshot':'Preview unavailable'):snapshot?'Snapshot':loading?'Reading…':paused?'Preview paused':'Preview unavailable')+(time&&!snapshot?.unavailable?` · ${time}`:''));
 function fitting(box:HTMLDivElement|undefined,text:HTMLPreElement|undefined,save:(value:number)=>void){
  if(!box||!text||!whole)return;
  const measure=()=>{const style=getComputedStyle(box),width=box.clientWidth-parseFloat(style.paddingLeft)-parseFloat(style.paddingRight),height=box.clientHeight-parseFloat(style.paddingTop)-parseFloat(style.paddingBottom);save(Math.max(0.01,Math.min(1.5,width/Math.max(1,text.offsetWidth),height/Math.max(1,text.offsetHeight))));};
  const observer=new ResizeObserver(measure);observer.observe(box);observer.observe(text);measure();return()=>observer.disconnect();
 }
 $effect(()=>{void columns;void rows;return fitting(screenBox,sheet,value=>fit=value)});
 $effect(()=>{void columns;void rows;return fitting(expandedBox,expandedSheet,value=>expandedFit=value)});
 $effect(()=>{void whole;follow=true;expandedFollow=true;});
 $effect(()=>{
  void excerpt;void outputEnd;const box=screenBox;void whole;void follow;let active=true;
  void tick().then(()=>{if(active&&box&&!whole&&follow)box.scrollTop=outputScroll(box,sheet)});
  return()=>{active=false};
 });
 $effect(()=>{
  void excerpt;void outputEnd;const box=expandedBox;void whole;void expandedFollow;let active=true;
  void tick().then(()=>{if(active&&box&&!whole&&expandedFollow)box.scrollTop=outputScroll(box,expandedSheet)});
  return()=>{active=false};
 });
 function outputScroll(box:HTMLDivElement,text:HTMLPreElement|undefined){
  const bottom=Math.max(0,box.scrollHeight-box.clientHeight);
  if(outputEnd===excerpt.length||!text)return bottom;
  return Math.max(0,Math.min(bottom,outputEnd*parseFloat(getComputedStyle(text).lineHeight)+parseFloat(getComputedStyle(box).paddingTop)-box.clientHeight));
 }
 async function expand(){expandedFollow=true;expanded=true;await tick();if(expanded&&expandedFrame?.isConnected)expandedFrame.showPopover();}
 function openTerminal(){expanded=false;onopen?.();}
 const clickable=$derived(!!onopen&&!readOnly&&enabled);
 let press:{x:number;y:number;left:number;top:number}|null=null;
 function screenPress(e:PointerEvent){
  const box=e.currentTarget as HTMLDivElement,r=box.getBoundingClientRect();
  press=e.button===0&&e.clientX-r.left<box.clientWidth&&e.clientY-r.top<box.clientHeight?{x:e.clientX,y:e.clientY,left:box.scrollLeft,top:box.scrollTop}:null;
 }
 function screenClick(e:MouseEvent){
  const box=e.currentTarget as HTMLDivElement,down=press;press=null;
  if(!clickable||!down||Math.hypot(e.clientX-down.x,e.clientY-down.y)>5||box.scrollLeft!==down.left||box.scrollTop!==down.top)return;
  const selection=window.getSelection();
  if(selection&&!selection.isCollapsed&&selection.containsNode(box,true))return;
  openTerminal();
 }
 function screenKey(e:KeyboardEvent){if((e.key==='Enter'||e.key===' ')&&clickable){e.preventDefault();e.stopPropagation();openTerminal();}}
 $effect(()=>{
  const node=host,key=JSON.stringify([agent,session,target,identity]),a=agent,s=session,t=target,refresh=retry,allowed=enabled&&!paused;
  void refresh;
  if(key!==lastKey){lastKey=key;snapshot=null;lastGoodAt=-Infinity;waiting=false;error='';follow=true;expandedFollow=true;expanded=false;}
  if(!node)return;
  let alive=true,visible=false,busy=false,retried=false,timer:ReturnType<typeof setTimeout>|undefined;
  const active=()=>alive&&visible&&allowed&&!document.hidden;
  const clear=()=>{if(timer!==undefined){clearTimeout(timer);timer=undefined;}};
  async function read(){
   clear();if(!active()||busy)return;busy=true;loading=true;
   let delay=pollMs;
   try{
    const value=await requestSnapshot(()=>t?unlinkedTerminalSnapshot(t):terminalSnapshot(a,s),active);
    if(!active()||!value)return;
    // A writer briefly owns the map. Retry once, then use the normal cadence.
    // Only a verified capture for this identity can bridge that gap.
    if(value.busy){
     const first=!retried;
     retried=true;
     if(first)delay=busyRetryMs;
     const remaining=maxBusyAgeMs-(performance.now()-lastGoodAt);
     if(remaining>0){waiting=true;delay=Math.min(delay,remaining);return;}
     if(first&&!snapshot)return;
    }else retried=false;
    snapshot=value;waiting=false;error='';
    lastGoodAt=value.unavailable||value.busy?-Infinity:performance.now();
   }catch(e){if(active())error=errText(e);}
   finally{busy=false;if(alive){loading=false;if(active())timer=setTimeout(read,delay);}}
  }
  function wake(){clear();if(active())void read();}
  const observer=new IntersectionObserver(entries=>{visible=entries.some(e=>e.isIntersecting);wake();});observer.observe(node);
  document.addEventListener('visibilitychange',wake);
  return()=>{alive=false;clear();observer.disconnect();document.removeEventListener('visibilitychange',wake);loading=false;};
 });
</script>

{#snippet text()}
 {#each shown as row,index}{#each row as span}<span style:color={span.color||undefined} class:bold={span.bold}>{span.text}</span>{/each}{index<shown.length-1?'\n':''}{/each}
{/snippet}
{#snippet empty()}
 <span class="empty">{snapshot?.unavailable||error||(paused?'Previews paused':enabled?'Reading terminal…':'Terminal preview unavailable')}</span>
{/snippet}
{#snippet captureStatus()}
 {#if paused||error||(!enabled&&available)}<div class="caption"><span>{caption}</span>{#if error&&!readOnly}<Button size="sm" variant="ghost" onclick={()=>retry++}>Retry preview</Button>{/if}</div>{/if}
 {#if error}<p class="error">{error}{#if available}{' · Showing the last captured screen.'}{/if}</p>{/if}
{/snippet}
<div class="thumbnail" class:overview={presentation==='overview'} class:large bind:this={host} data-terminal-thumbnail title={caption}>
 <div class="preview-frame">
 {#if !readOnly}<button class="expand" onclick={expand} aria-label={`Expand terminal preview for ${title}`} title="Expand terminal preview"><Icon name="expand"/></button>{/if}
 <!-- A plain click opens this exact target; scrolling and selecting output remain inspection gestures. -->
 <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
 <div class="screen" class:whole class:unavailable={!available} style:aspect-ratio={whole&&available?`${columns} / ${rows*2.5}`:undefined} class:clickable bind:this={screenBox} role={clickable?'button':'region'} tabindex={readOnly?-1:0} aria-label={`${clickable?'Open terminal preview':'Terminal '+(whole?'pane':'excerpt')} for ${title}`} onpointerdown={screenPress} onclick={screenClick} onkeydown={screenKey} onscroll={()=>{if(!whole&&screenBox)follow=Math.abs(outputScroll(screenBox,sheet)-screenBox.scrollTop)<24}}>
  {#if available}<pre bind:this={sheet} style:width={whole?`${columns}ch`:undefined} style:height={whole?`${rows*1.5}em`:undefined} style:transform={whole?`translate(-50%,-50%) scale(${fit})`:undefined}>{@render text()}</pre>{:else}{@render empty()}{/if}
 </div>
 </div>
 {@render captureStatus()}
</div>

{#if expanded}
 <!-- Top layer keeps this existing dialog above an enclosing sidebar preview. -->
 <div class="expanded-layer" popover="manual" bind:this={expandedFrame} data-terminal-expanded>
  <Dialog title={`Terminal preview: ${title}`} wide centered height="min(85dvh, 900px)" onclose={()=>expanded=false}>
   <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
   <div class="screen expanded-screen" class:whole bind:this={expandedBox} role="region" tabindex="0" aria-label={`Expanded terminal ${whole?'pane':'excerpt'} for ${title}`} onkeydown={screenKey} onscroll={()=>{if(!whole&&expandedBox)expandedFollow=Math.abs(outputScroll(expandedBox,expandedSheet)-expandedBox.scrollTop)<24}}>
    {#if available}<pre bind:this={expandedSheet} style:width={whole?`${columns}ch`:undefined} style:height={whole?`${rows*1.5}em`:undefined} style:transform={whole?`translate(-50%,-50%) scale(${expandedFit})`:undefined}>{@render text()}</pre>{:else}{@render empty()}{/if}
   </div>
   {@render captureStatus()}
   <div class="expanded-actions">{#if onopen}<Button onclick={openTerminal}>Open terminal</Button>{/if}<Button onclick={()=>expanded=false}>Close preview</Button></div>
  </Dialog>
 </div>
{/if}
<style>
 /* Keep multiple sessions visible in List and Grid. Focus can use more height. */
 .overview .screen{
  height:calc(270px * var(--ui-scale));
  min-height:min(calc(180px * var(--ui-scale)),24dvh);
  max-height:clamp(160px,30dvh,400px);
  border-color:var(--control-border);border-radius:var(--r-lg);padding:var(--sp-4)
 }
 .overview .screen.whole{height:auto}
 .overview.large .screen.whole:not(.unavailable){min-height:calc(220px * var(--ui-scale));max-height:60dvh}
 .overview .screen.unavailable{height:calc(90px * var(--ui-scale));min-height:calc(70px * var(--ui-scale));aspect-ratio:auto}
 .overview pre{font-size:var(--fs-prose)}
 .thumbnail{min-width:0}.preview-frame{position:relative}.expand{position:absolute;right:var(--sp-3);top:var(--sp-3);z-index:1;display:flex;align-items:center;justify-content:center;width:var(--control-h);height:var(--control-h);padding:0;border:1px solid var(--border);border-radius:var(--r-md);background:var(--bg-raised);color:var(--text);cursor:pointer;opacity:0;transition:opacity .15s}.preview-frame:hover .expand,.preview-frame:focus-within .expand{opacity:1}.expand:focus-visible{outline:2px solid var(--accent);outline-offset:2px}@media(hover:none){.expand{opacity:1}}@media(prefers-reduced-motion:reduce){.expand{transition:none}}
 .screen{position:relative;display:block;width:100%;height:calc(200px * var(--ui-scale));overflow:auto;padding:var(--sp-4);background:var(--term-bg);border:1px solid var(--border-soft);border-radius:var(--r-sm);box-sizing:border-box;text-align:left;color:var(--term-fg);min-width:0;overscroll-behavior:contain;scrollbar-gutter:stable}
 .large .screen{height:calc(400px * var(--ui-scale));max-height:60dvh}.screen:focus-visible{outline:2px solid var(--accent);outline-offset:2px}pre{width:max-content;min-width:100%;font-family:var(--mono);font-size:var(--fs-sm);line-height:1.5;white-space:pre;margin:0;tab-size:8;box-sizing:border-box}
 .whole{overflow:hidden;scrollbar-gutter:auto}.whole pre{position:absolute;left:50%;top:50%;min-width:0;transform-origin:center;overflow:hidden}.bold{font-weight:650}.empty{display:block;font-size:var(--fs-xs);color:var(--text-dim);line-height:1.6;white-space:normal}
 .screen.clickable{cursor:pointer}.screen.clickable:hover{border-color:var(--accent)}
 .caption{display:flex;justify-content:space-between;align-items:center;gap:var(--sp-2);font-size:var(--fs-xs);color:var(--text-faint);margin-top:var(--sp-2);min-height:var(--sp-5);flex-wrap:wrap}.caption{font-size:var(--fs-2xs)}.error{font-size:var(--fs-xs);color:var(--warn);margin:var(--sp-2) 0 0;overflow-wrap:anywhere}
 .expanded-layer{inset:0;margin:0;padding:0;width:100vw;height:100dvh;max-width:none;max-height:none;background:transparent;border:0;color:inherit;overflow:visible}.expanded-screen{flex:1;min-height:160px;height:auto}.expanded-actions{display:flex;justify-content:flex-end;gap:var(--sp-3);margin-top:var(--sp-4)}
 @media(max-width:600px){.large .screen{height:300px;max-height:55dvh}.expanded-screen{min-height:100px}}
</style>
