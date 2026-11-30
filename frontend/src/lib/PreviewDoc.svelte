<script lang="ts">
  // A markdown document, rendered by the backend without raw HTML (see
  // internal/preview/markdown.go). Links open in the browser, never here.
  import { Browser } from "@wailsio/runtime";
  import { previews } from "./previews.svelte";
  import { errText } from "./api/rpc";
  import {tick, untrack} from 'svelte';
  import Button from './ui/Button.svelte';
  import type {ItemView} from './preview-view';
  import {clamp} from './preview-view';
  import {documentHeadings, findDocumentMatches, clearDocumentMatches, type DocumentHeading} from './preview-document';
  let { index = 0, html, enhanced = false, initialView, onviewchange }: { index?: number; html?: string; enhanced?: boolean; initialView?: ItemView; onviewchange?: (view:ItemView)=>void } = $props();
  let article:HTMLElement|undefined=$state(), prose:HTMLElement|undefined=$state();
  let headings:DocumentHeading[]=$state([]), contentsOpen=$state(false), findOpen=$state(false), query=$state('');
  let readingScale=$state(untrack(()=>clamp(initialView?.readingScale??1,.8,1.6)));
  let matches:HTMLElement[]=$state([]), current=$state(-1), limited=$state(false), searching=$state(false), findInput:HTMLInputElement|undefined=$state();
  let readingMinutes=$state(0);
  let restored=false, searchTimer:ReturnType<typeof setTimeout>|undefined;
  function save(){if(enhanced&&restored&&article)onviewchange?.({scrollTop:article.scrollTop,readingScale});}
  function prepare(node:HTMLElement, _content:string){
    let alive=true;
    function reset(){
      prose=node;headings=documentHeadings(node);readingMinutes=Math.max(1,Math.ceil((node.textContent?.trim().split(/\s+/).filter(Boolean).length??0)/220));restored=false;
      void tick().then(()=>{if(!alive||!article)return;article.scrollTop=clamp(initialView?.scrollTop??0,0,1e8);restored=true;});
    }
    reset();
    return {update:reset,destroy(){alive=false;clearTimeout(searchTimer);}};
  }
  function scrollTo(node:HTMLElement){if(!article)return;article.scrollTop+=node.getBoundingClientRect().top-article.getBoundingClientRect().top;save();}
  function jumpHeading(heading:DocumentHeading){contentsOpen=false;void tick().then(()=>{scrollTo(heading.node);article?.focus({preventScroll:true});});}
  function step(direction:number){
    if(!matches.length)return;
    for(const mark of prose?.querySelectorAll('[data-preview-match]')??[])mark.removeAttribute('data-current');
    current=(current+direction+matches.length)%matches.length;
    const mark=matches[current];for(const part of prose?.querySelectorAll(`[data-preview-group="${current}"]`)??[])part.setAttribute('data-current','true');scrollTo(mark);
  }
  $effect(()=>{
    const text=query,root=prose,open=findOpen;
    clearTimeout(searchTimer);
    if(!root)return;
    if(!open){clearDocumentMatches(root);matches=[];current=-1;limited=false;searching=false;return;}
    searching=!!text;
    searchTimer=setTimeout(()=>{const found=findDocumentMatches(root,text);matches=found.marks;limited=found.limited;current=-1;searching=false;if(matches.length)step(1);},120);
    return()=>clearTimeout(searchTimer);
  });
  async function changeScale(delta:number){
    const position=article&&article.scrollHeight?article.scrollTop/article.scrollHeight:0;
    readingScale=Math.round(clamp(readingScale+delta,.8,1.6)*10)/10;
    await tick();if(article)article.scrollTop=position*article.scrollHeight;save();
  }
  function toggleFind(){findOpen=!findOpen;if(findOpen)void tick().then(()=>{findInput?.focus();findInput?.select();});else article?.focus({preventScroll:true});}
  export function key(e:KeyboardEvent):boolean {
    if(!enhanced||e.isComposing)return false;
    if((e.ctrlKey||e.metaKey)&&!e.altKey&&e.key.toLowerCase()==='f'){e.preventDefault();e.stopPropagation();if(!findOpen)findOpen=true;void tick().then(()=>{findInput?.focus();findInput?.select();});return true;}
    if(e.key==='Escape'&&findOpen){e.preventDefault();e.stopPropagation();findOpen=false;article?.focus({preventScroll:true});return true;}
    if(e.key==='Escape'&&contentsOpen){e.preventDefault();e.stopPropagation();contentsOpen=false;article?.focus({preventScroll:true});return true;}
    if(e.key==='Enter'&&findOpen&&e.target===findInput){e.preventDefault();e.stopPropagation();if(!searching)step(e.shiftKey?-1:1);return true;}
    return false;
  }

  const link = (e: Event) => (e.target as Element | null)?.closest?.("a") ?? null;
  // A click, or a middle click (auxclick), never follows a link in the
  // window: only http(s) links open, in the browser. Other buttons do nothing.
  function click(e: MouseEvent) {
    const a = link(e);
    if (!a) return;
    e.preventDefault();
    if (e.type === "auxclick" && e.button !== 1) return;
    const href = a.getAttribute("href") ?? "";
    if(href.startsWith('#')){try{const target=prose?.querySelector<HTMLElement>('#'+CSS.escape(decodeURIComponent(href.slice(1))));if(target)scrollTo(target);}catch{/* Invalid fragment is not a navigation destination. */}return;}
    if (/^https?:\/\//i.test(href)) Browser.OpenURL(href).catch(() => window.open(href, "_blank", "noopener"));
  }
  // A link dragged out could be dropped somewhere that follows it.
  function drag(e: DragEvent) { if (link(e)) e.preventDefault(); }
</script>

<div class="document-reader" class:enhanced>
 {#if enhanced}
  <div class="doc-toolbar" role="group" aria-label="Document controls">
   <Button size="sm" aria-expanded={contentsOpen} disabled={!headings.length} onclick={()=>contentsOpen=!contentsOpen}>Contents</Button>
   <Button size="sm" aria-expanded={findOpen} onclick={toggleFind}>Find in document</Button>
   {#if readingMinutes}<span class="reading-status">About {readingMinutes} min read</span>{/if}
   <div class="reading-controls"><Button size="sm" aria-label="Smaller document text" disabled={readingScale<=.8} onclick={()=>changeScale(-.1)}>A−</Button><Button size="sm" aria-label="Reset document text size" onclick={()=>changeScale(1-readingScale)}>{Math.round(readingScale*100)}%</Button><Button size="sm" aria-label="Larger document text" disabled={readingScale>=1.6} onclick={()=>changeScale(.1)}>A+</Button></div>
  </div>
  {#if findOpen}<div class="doc-find" role="search" aria-label="Find in document">
   <input bind:this={findInput} bind:value={query} aria-label="Find text in document" maxlength="256" placeholder="Find in document…" onkeydown={key}/>
   <span role="status">{searching?'Searching…':query?matches.length?`${current+1} of ${matches.length}${limited?'+':''}`:'No matches':'Enter text to find'}</span>
   <Button size="sm" disabled={searching||!matches.length} aria-label="Previous match" onclick={()=>step(-1)}>Previous</Button><Button size="sm" disabled={searching||!matches.length} aria-label="Next match" onclick={()=>step(1)}>Next</Button><Button size="sm" aria-label="Close document search" onclick={toggleFind}>Close search</Button>
  </div>{/if}
 {/if}
 <div class="doc-layout" class:with-contents={enhanced&&contentsOpen}>
  {#if enhanced&&contentsOpen}<nav class="doc-contents" aria-label="Document contents"><strong class="contents-title">In this document</strong>{#each headings as heading}<button type="button" class:subheading={heading.level>2} onclick={()=>jumpHeading(heading)}>{heading.label}</button>{/each}{#if headings.length===200}<p>Showing the first 200 headings.</p>{/if}</nav>{/if}
  {#await html === undefined ? previews.doc(index) : Promise.resolve(html)}
   <p class="faint" role="status">Loading document…</p>
  {:then content}
   <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
   <article bind:this={article} class="md" aria-label="Document" tabindex="0" style:--reading-scale={enhanced?readingScale:1} onclick={click} onauxclick={click} ondragstart={drag} onscroll={save}><div class="prose" use:prepare={content}>{@html content}</div></article>
  {:catch e}
   <p class="faint" role="alert">The document could not be shown: {errText(e)}</p>
  {/await}
 </div>
</div>

<style>
  .document-reader{display:flex;flex-direction:column;gap:var(--sp-3);min-width:0;min-height:0;width:100%}.document-reader.enhanced{flex:1;overflow:hidden}.doc-toolbar,.doc-find,.reading-controls{display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap;flex:none}.doc-toolbar{padding-bottom:var(--sp-3)}.reading-controls{margin-left:auto}.doc-find{font-size:var(--fs-xs);color:var(--text-dim);padding-bottom:var(--sp-3)}.doc-find input{min-width:0;flex:1;max-width:100%;font:var(--fs-sm) var(--font);padding:var(--sp-3) var(--sp-4)}.doc-layout{display:flex;min-width:0;min-height:0}.enhanced .doc-layout{flex:1;overflow:hidden}.enhanced .md{max-height:none;flex:1;min-width:0;font-size:calc(var(--fs-md) * var(--reading-scale));font-family:var(--font)}.doc-contents{flex:0 0 24%;max-width:calc(280px * var(--ui-scale));overflow:auto;padding:var(--sp-3);display:flex;flex-direction:column;gap:var(--sp-2);border-right:1px solid var(--border-soft)}.doc-contents button{text-align:left;font:var(--fs-sm) var(--font);color:var(--text-dim);background:transparent;border:0;padding:var(--sp-3);min-height:var(--control-h);overflow-wrap:anywhere;cursor:pointer}.doc-contents button:hover{background:var(--bg-hover);color:var(--text)}.doc-contents button:focus-visible{outline:2px solid var(--accent);outline-offset:-2px}.doc-contents .subheading{padding-left:var(--sp-6)}.md :global(mark[data-preview-match]){background:var(--warn-soft);color:var(--text);outline:1px solid var(--warn)}.md :global(mark[data-current]){background:var(--accent-soft);outline:2px solid var(--accent)}
  @media(max-width:700px){.with-contents{flex-direction:column}.doc-contents{flex:0 1 35%;max-width:none;border-right:0;border-bottom:1px solid var(--border-soft)}.reading-controls{margin-left:0}.doc-find input{flex-basis:100%}}

  .reading-status { color:var(--text-dim);font-size:var(--fs-xs); }
  .contents-title { color:var(--text);font:var(--fs-xs) var(--mono);padding:var(--sp-3); }
  .doc-toolbar { border-bottom:1px solid var(--border-soft); }
  @media(max-width:750px) { .reading-status { display:none; } }
  .md { --reading-scale:1; overflow-y: auto; min-height: 0; max-height: 60vh; width: 100%; overscroll-behavior: contain; padding: var(--sp-6) var(--sp-10); background: var(--bg); border: 1px solid var(--border-soft); border-radius: var(--r-lg);
    color: var(--text); font-size: var(--fs-md); line-height: 1.65; }
  .prose { max-width: calc(960px * var(--ui-scale)); margin-inline: auto; overflow-wrap: anywhere; }
  :global(.viewer.fullscreen) .md { max-height: none; flex: 1 1 0; }
  .md :global(h1), .md :global(h2), .md :global(h3) { line-height: 1.3; letter-spacing: -0.01em; margin: var(--doc-heading-margin); }
  .md :global(h1) { font-size: calc(var(--fs-xl) * var(--reading-scale)); margin-top: var(--doc-title-top); }
  .md :global(h2) { font-size: calc(var(--fs-lg) * var(--reading-scale)); border-bottom: 1px solid var(--border-soft); padding-bottom: var(--sp-2); }
  .md :global(h3) { font-size: calc(var(--fs-md) * var(--reading-scale)); }
  .md :global(code) { font: 0.9em var(--mono); background: var(--bg-raised); border-radius: var(--r-sm); padding: var(--doc-code-padding); }
  .md :global(pre) { background: var(--bg-raised); border-radius: var(--r-md); padding: var(--sp-5); overflow-x: auto; }
  .md :global(pre code) { background: none; padding: 0; }
  .md :global(table) { border-collapse: collapse; margin: var(--sp-5) 0; font-size: var(--fs-sm); display: block; overflow-x: auto; }
  .md :global(th), .md :global(td) { border: 1px solid var(--border-soft); padding: var(--sp-2) var(--sp-5); text-align: left; vertical-align: top; }
  .md :global(th) { background: var(--bg-raised); }
  .md :global(a) { color: var(--accent); }
  .md :global(.alt) { color: var(--text-faint); font-style: italic; }
  .faint { color: var(--text-faint); }
</style>
