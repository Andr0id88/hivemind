<script lang="ts">
  import Select from '../lib/ui/Select.svelte';
  import ReadFailure from "../lib/ui/ReadFailure.svelte";
  let healthError = $state("");
  import { onMount, tick as domTick, untrack } from "svelte";
  import { brainGraph, brainHealth, getNote, type NoteDetail, type Problem } from "../lib/api/brain";
  import { errText } from "../lib/api/rpc";
  import { fresh } from "../lib/fresh.svelte";
  import { settings } from "../lib/settings.svelte";
  import { Sim, Walk, visible, indexEdges, fit, zoomAt, toWorld, toScreen, bounds, graphKey, type Graph, type Scope, type Cam } from "../lib/graph/model";
  import { readStyle, type GraphStyle } from "../lib/graph/style";
  import { drawGraph, noteRadius, coreRadius } from "../lib/graph/draw";
  import { MatrixArt } from "../lib/graph/art";
  import { graphAction, searchSwallows, flowAwake } from "../lib/graph/input";
  import { keys } from "../lib/keys/keys.svelte";
  import Notice from "../lib/ui/Notice.svelte";
  import BrainReader from "./BrainReader.svelte";

  let { onopen, preview = false, contained = false, active = true, focusPath = "", healthData, onescape }: { onopen: (path: string) => void; preview?: boolean; contained?: boolean; active?: boolean; focusPath?: string; healthData?: Problem[] | null; onescape?: () => void } = $props();
  let engaged = $state(false);
  let graph = $state<Graph | null>(null), health = $state<Problem[]>([]), error = $state("");
  let scopeKind = $state<"all" | "project" | "near">("all"), folder = $state("");
  let indexLinks = $state(true), problemsOnly = $state(false), motion = $state(true), reducedMotion = $state(false);
  let query = $state(""), matchCursor = $state(0), sel = $state(-1), cur = $state(0), reading = $state("");
  let detail = $state<NoteDetail | null>(null), detailError = $state("");
  let box: HTMLDivElement | undefined = $state(), canvas: HTMLCanvasElement | undefined = $state(), search: HTMLInputElement | undefined = $state();
  let sim: Sim | null = null, walk: Walk | null = null, art: MatrixArt | null = null;
  let cam: Cam = { k: 1, tx: 0, ty: 0 }, targetCam: Cam = { ...cam }, fitK = 1, fitted = false, userCam = false;
  let hover = -1, style: GraphStyle | null = null, emphasis = new Float32Array();
  let size = { w: 0, h: 0, dpr: 1 }, frame = 0, lastFrame = 0, animationTime = 1200;
  let timer: ReturnType<typeof setTimeout> | undefined, lastInput = performance.now(), alive = true, inView = true;
  const touched = () => { lastInput = performance.now(); kick(); };
  const folders = $derived(graph ? [...new Set(graph.nodes.map(n => n.folder))].sort() : []);
  const scope = $derived<Scope>(scopeKind === "project" ? { kind: "project", folder } : scopeKind === "near" && sel >= 0 && graph ? { kind: "near", path: graph.nodes[sel].path, depth: 2 } : { kind: "all" });
  const vis = $derived(graph ? visible(graph, scope, indexLinks) : null), edges = $derived(graph ? indexEdges(graph) : []);
  const matches = $derived(graph && query.trim() ? graph.nodes.map((n, i) => ({ n, i })).filter(({ n }) => `${n.name} ${n.title} ${n.folder}`.toLowerCase().includes(query.trim().toLowerCase())).slice(0, 8) : []);
  const steps = $derived.by(() => { void cur; void vis; void indexLinks; return graph && walk && sel >= 0 ? walk.list() : []; });
  const deg = $derived.by(() => { const d = new Int32Array(graph?.nodes.length ?? 0); if (vis) for (const k of vis.edges) { d[edges[k].a]++; d[edges[k].b]++; } return d; });
  const problem = $derived.by(() => {
    const p = new Uint8Array(graph?.nodes.length ?? 0), has = new Set([...health.map(x => x.path), ...(graph?.broken ?? []).map(b => b.from)]);
    graph?.nodes.forEach((n, i) => { if (has.has(n.path) || n.problems?.length) p[i] = 1; }); return p;
  });
  const problemsOf = $derived(health.filter(p => graph && sel >= 0 && p.path === graph.nodes[sel].path));
  $effect(() => { if (healthData !== undefined) { health = healthData ?? []; healthError = ""; } });
  let loadSeq = 0, detailSeq = 0, shownSig = "";
  async function load() {
    const mine = ++loadSeq;
    try {
      const raw = await brainGraph(); if (!alive || mine !== loadSeq) return;
      const g = { ...raw, nodes: raw.nodes ?? [], edges: raw.edges ?? [] }, k = graphKey(g);
      error = "";
      // Health and prose can change even when the topology does not.
      if (!preview && healthData === undefined) brainHealth().then(h => { if (alive && mine === loadSeq) {health = h ?? [];healthError="";} }, e => {if(alive && mine===loadSeq)healthError=errText(e);});
      if (graph && k === shownSig) { sync(true); return; }
      const prev = new Map<string, [number, number]>();
      if (graph && sim) graph.nodes.forEach((n, i) => prev.set(n.path, [sim!.pos[i * 2], sim!.pos[i * 2 + 1]]));
      sim = new Sim(g, 7, prev.size ? prev : undefined);
      walk = graph && walk ? Walk.carry(walk, graph, g) : new Walk(g);
      emphasis = new Float32Array(g.nodes.length).fill(1); graph = g; shownSig = k; hover = -1; drag = null;
      if (!folders.includes(folder)) folder = g.nodes[0]?.folder ?? "";
      sync(); kick();
    } catch (e) { if (alive && mine === loadSeq) error = errText(e); }
  }
  $effect(() => { void fresh.rev; if (active) untrack(() => void load()); });
  function sync(refresh = false) {
    sel = walk?.selected ?? -1; cur = walk?.cursor ?? 0;
    const path = sel >= 0 && graph ? graph.nodes[sel].path : "";
    if (!path) { detail = null; detailError = ""; detailSeq++; return; }
    if (refresh || detail?.path !== path) {
      const mine = ++detailSeq; detail = null; detailError = "";
      getNote(path).then(d => { if (alive && mine === detailSeq) detail = d; }, e => { if (alive && mine === detailSeq) detailError = errText(e); });
    }
  }
  function stop() { cancelDrag(); if (frame) cancelAnimationFrame(frame); clearTimeout(timer); timer = undefined; frame = 0; lastFrame = 0; }
  function kick() {
    if (!alive || !active || !inView || reading || keys.modal || document.hidden) return;
    clearTimeout(timer); timer = undefined;
    if (!frame) frame = requestAnimationFrame(render);
  }
  function render(now: number) {
    frame = 0;
    if (!alive || !active || !inView || reading || keys.modal || document.hidden || !graph || !sim || !canvas || !vis || !size.w) return;
    const delta = Math.min(50, lastFrame ? now - lastFrame : 33); lastFrame = now;
    let moving = false;
    if (!sim.settled()) { sim.step(); sim.step(); moving = true; }
    if (!userCam) fitView();
    const ease = reducedMotion ? 1 : 1 - Math.exp(-delta / 130);
    for (const p of ["k", "tx", "ty"] as const) {
      if (Math.abs(cam[p] - targetCam[p]) > (p === "k" ? .0001 : .05)) { cam[p] += (targetCam[p] - cam[p]) * ease; moving = true; }
      else cam[p] = targetCam[p];
    }
    style ??= readStyle(canvas);
    const reduced = !motion || !flowAwake(lastInput, now, document.hidden, reducedMotion);
    if (!reduced) animationTime += delta;
    const wants = drawGraph(canvas.getContext("2d")!, {
      g: graph, edges, pos: sim.pos, cam, zoom: cam.k / fitK, w: size.w, h: size.h, dpr: size.dpr,
      shown: vis.nodes, shownEdges: vis.edges, deg, clusters: sim.clusters, problem, selected: sel, hover,
      cursor: sel >= 0 ? steps[cur]?.node ?? -1 : -1, problemsOnly, reduced, delta, emphasis, core: scopeKind === "all", coreLabel: !preview, art,
    }, style, animationTime);
    // Thirty frames per second while active; no loop under hidden dialogs,
    // reduced motion, or after the twenty-second activity window has ended.
    if (moving || wants || drag) timer = setTimeout(() => { timer = undefined; kick(); }, Math.max(0, 33 - (performance.now() - now)));
  }
  function fitView() {
    if (!sim || !vis) return;
    const b = bounds(sim.pos, vis.nodes);
    for (const c of sim.clusters) if (c.nodes.some(i => vis!.nodes.has(i))) { b.y0 = Math.min(b.y0, c.y - c.radius - 35); }
    if (scopeKind === "all") {
      const x = Math.max(220, Math.abs(b.x0), Math.abs(b.x1)), y = Math.max(220, Math.abs(b.y0), Math.abs(b.y1));
      b.x0 = -x; b.x1 = x; b.y0 = -y; b.y1 = y;
    }
    targetCam = fit(b, size.w, size.h, preview ? 30 : 80); fitK = targetCam.k;
    if (!fitted) { cam = { ...targetCam }; fitted = true; }
  }
  $effect(() => { const v = vis, indexes = indexLinks; untrack(() => { if (v && walk) { walk.scope(v.nodes, indexes); if (walk.selected >= 0 && !v.nodes.has(walk.selected)) walk.clear(); sync(); } kick(); }); });
  $effect(() => { void sel; void cur; void problemsOnly; void motion; void reducedMotion; untrack(touched); });
  $effect(() => { const pause = !active || !!reading || keys.modal; untrack(() => { if (pause) stop(); else touched(); }); });
  $effect(() => { void query; matchCursor = 0; });
  $effect(() => { void cur; if (sel >= 0) void domTick().then(() => {
    const row = box?.parentElement?.querySelector<HTMLElement>('.steps .on'), list = row?.parentElement;
    if (!row || !list) return;
    const r = row.getBoundingClientRect(), b = list.getBoundingClientRect();
    if (r.top < b.top) list.scrollTop += r.top - b.top;
    else if (r.bottom > b.bottom) list.scrollTop += r.bottom - b.bottom;
  }); });
  onMount(() => {
    const ro = new ResizeObserver(() => {
      if (!canvas || !box) return;
      const r = box.getBoundingClientRect(), dpr = Math.min(2, devicePixelRatio || 1);
      size = { w: r.width, h: r.height, dpr }; canvas.width = Math.round(r.width * dpr); canvas.height = Math.round(r.height * dpr); kick();
    });
    if (box) ro.observe(box);
    const media = matchMedia("(prefers-reduced-motion: reduce)");
    const appearance = () => { reducedMotion = media.matches || document.documentElement.dataset.motion === "reduce" || ((preview || contained) && settings.get("ui.workspace_background", "live") !== "live"); style = null; kick(); };
    appearance(); media.addEventListener("change", appearance);
    const off = settings.onChange(appearance), mo = new MutationObserver(appearance);
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-motion", "data-theme"] });
    const seen = () => { if (document.hidden) stop(); else touched(); }; document.addEventListener("visibilitychange", seen);
    MatrixArt.load().then(a => { if (alive) { art = a; kick(); } }, () => {}); // vector fallback if artwork cannot load
    const visibility = new IntersectionObserver(entries => {
      inView = entries.some(entry => entry.isIntersecting);
      if (inView) touched(); else stop();
    });
    if (box) visibility.observe(box);
    if (!preview && !contained) box?.focus({ preventScroll: true });
    return () => { visibility.disconnect(); alive = false; loadSeq++; detailSeq++; ro.disconnect(); mo.disconnect(); stop(); off(); media.removeEventListener("change", appearance); document.removeEventListener("visibilitychange", seen); };
  });
  // A note opened from Notes or a health finding is selected in the same map.
  // Wait for graph data without reselecting on every camera update.
  let focusedPath = "";
  $effect(() => {
    const path = focusPath, g = graph;
    if (!path) { focusedPath = ""; return; }
    if (!active || !g || path === focusedPath) return;
    const index = g.nodes.findIndex(n => n.path === path);
    if (index >= 0) { focusedPath = path; untrack(() => choose(index)); }
  });
  function choose(i: number, centreView = true) {
    if (!graph) return;
    if (!vis?.nodes.has(i)) scopeKind = "all";
    walk?.select(i); sync(); if (centreView) centre(i); touched(); box?.focus({ preventScroll: true });
  }
  function centre(i: number) {
    if (!sim || i < 0) return;
    const [x,y] = toScreen(targetCam,sim.pos[i*2],sim.pos[i*2+1]);
    const centreX = size.w > 800 ? (size.w - 300) / 2 : size.w / 2;
    targetCam = { ...targetCam, tx: targetCam.tx + centreX - x, ty: targetCam.ty + size.h / 2 - y }; userCam = true;
  }
  function zoomBy(f: number, px = size.w / 2, py = size.h / 2) { targetCam = zoomAt(targetCam, f, px, py); userCam = true; touched(); }
  function home() { walk?.clear(); sync(); scopeKind = "all"; userCam = false; touched(); box?.focus(); }
  function openReader(path: string) { reading = path; }
  function closeReader() { reading = ""; void domTick().then(() => { box?.focus({ preventScroll: true }); touched(); }); }
  function hit(px: number, py: number): number {
    if (!sim || !vis || !graph) return -1;
    if (scopeKind === "all" && graph.nodes.length) { const [x,y] = toScreen(cam,0,0); if (Math.hypot(px-x,py-y)<coreRadius(cam.k/fitK))return -2; }
    let best=-1,distance=Infinity;
    for(const i of vis.nodes){const [x,y]=toScreen(cam,sim.pos[i*2],sim.pos[i*2+1]),d=Math.hypot(px-x,py-y);if(d<Math.max(12,noteRadius(graph.nodes[i].index,deg[i],cam.k/fitK)+3)&&d<distance){distance=d;best=i;}}
    return best;
  }
  let drag: { node: number; x: number; y: number; startX: number; startY: number; moved: boolean } | null = null;
  const at = (e: MouseEvent) => { const r = canvas!.getBoundingClientRect(); return [e.clientX-r.left,e.clientY-r.top] as const; };
  function down(e: PointerEvent) { if(e.button!==0)return; const [x,y]=at(e); drag={node:hit(x,y),x,y,startX:x,startY:y,moved:false};canvas?.setPointerCapture(e.pointerId);box?.focus();touched(); }
  function move(e: PointerEvent) {
    const [x,y]=at(e);touched();
    if(drag){if(Math.hypot(x-drag.startX,y-drag.startY)>3)drag.moved=true;if(!drag.moved)return;
      if(drag.node>=0&&sim){const [wx,wy]=toWorld(cam,x,y);sim.pin(drag.node,wx,wy);userCam=true;targetCam={...cam};}
      else{cam={...cam,tx:cam.tx+x-drag.x,ty:cam.ty+y-drag.y};targetCam={...cam};userCam=true;}drag.x=x;drag.y=y;return;}
    hover=hit(x,y);if(canvas)canvas.style.cursor=hover!==-1?"pointer":"grab";
  }
  function up(e: PointerEvent) {
    if(drag&&sim&&drag.node>=0)sim.unpin(drag.node);
    if(drag&&!drag.moved){if(drag.node>=0)choose(drag.node);else if(drag.node===-2)home();else{walk?.clear();sync();}}
    drag=null;if(canvas?.hasPointerCapture(e.pointerId))canvas.releasePointerCapture(e.pointerId);touched();
  }
  function cancelDrag() { if(drag&&sim&&drag.node>=0)sim.unpin(drag.node);drag=null; }
  function wheel(e: WheelEvent) { if (contained && !engaged) return; e.preventDefault();const [x,y]=at(e);zoomBy(Math.exp(Math.max(-.3,Math.min(.3,-e.deltaY*.0015))),x,y); }
  function dbl(e: MouseEvent) {const [x,y]=at(e),i=hit(x,y);if(i>=0&&graph){choose(i);openReader(graph.nodes[i].path);}}
  function cycleScope() { if(scopeKind==="all"){scopeKind="project";if(sel>=0&&graph)folder=graph.nodes[sel].folder;}else if(scopeKind==="project")scopeKind=sel>=0?"near":"all";else scopeKind="all";userCam=false;touched(); }
  function key(e: KeyboardEvent) {
    if(preview||!active||reading||keys.modal||(e.target as HTMLElement).closest("input,select,textarea,button,a"))return;
    if (e.key === "Escape" && onescape && !keys.pending) { e.preventDefault(); e.stopPropagation(); onescape(); return; }
    const act=graphAction(e,keys.pending);if(!act)return;
    switch(act){
      case "search":search?.focus();break;
      case "next":walk?.next();sync();break;
      case "prev":walk?.prev();sync();break;
      case "follow":if(walk?.follow()){sync();centre(sel);}break;
      case "back":if(walk?.back()){sync();if(vis&&!vis.nodes.has(sel))scopeKind="all";centre(sel);}break;
      case "open":if(sel>=0&&graph)openReader(graph.nodes[sel].path);break;
      case "fit":userCam=false;break;
      case "zoomIn":zoomBy(1.25);break;
      case "zoomOut":zoomBy(.8);break;
      case "scope":cycleScope();break;
      case "index":indexLinks=!indexLinks;break;
      case "problems":problemsOnly=!problemsOnly;break;
      case "clear":if(sel<0)return;walk?.clear();sync();break;
    }
    e.preventDefault();e.stopPropagation();touched();
  }
  function searchKey(e: KeyboardEvent) {
    if(e.ctrlKey||e.altKey||e.metaKey||keys.pending)return;
    if(e.key==="ArrowDown"||e.key==="ArrowUp"){e.preventDefault();e.stopPropagation();matchCursor=(matchCursor+(e.key==="ArrowDown"?1:-1)+matches.length)%Math.max(1,matches.length);}
    else if(e.key==="Enter"&&matches.length){e.preventDefault();choose(matches[Math.min(matchCursor,matches.length-1)].i);query="";}
    else if(e.key==="Escape"){e.preventDefault();query="";box?.focus();}
    if(searchSwallows(e))e.stopPropagation();
  }
  const kinds: Record<string,string>={"dead-link":"Dead link","index-missing-file":"Index entry has no file","not-indexed":"Missing from MEMORY.md","near-duplicate":"Near duplicate","gone-in-repo":"Repository path missing","past-date":"Outdated note","index-over-budget":"MEMORY.md too long","missing-memory-tag":"No memory tag"};
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="graph brain-matrix" class:preview class:contained class:engaged onkeydown={key}>
  {#if error}<ReadFailure what="memory graph" {error} retry={load} retained={!!graph} />{/if}
  {#if healthError}<ReadFailure what="memory graph health" error={healthError} retry={load} retained={health.length>0} />{/if}
  <div class="stage">
    <div class="graph-content" inert={!!reading}>
      {#if preview}
        <div class="canvas" bind:this={box} role="img" aria-label="Memory graph showing your notes and their connections" onpointermove={touched}>
          <canvas bind:this={canvas} aria-hidden="true"></canvas>
        </div>
      {:else}
      <!-- The canvas is an interactive keyboard widget. -->
      <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
      <div class="canvas" bind:this={box} tabindex="0" onfocus={() => engaged = true} onblur={() => {engaged = false;}} role="application" aria-label={`Memory graph: slash searches, j and k browse links, Enter follows, o reads, Escape ${onescape ? "returns to the page" : "clears selection"}`}>
        <canvas bind:this={canvas} onpointerdown={down} onpointermove={move} onpointerup={up} onpointercancel={cancelDrag} onlostpointercapture={cancelDrag} onpointerleave={() => { hover=-1;kick(); }} onwheel={wheel} ondblclick={dbl}></canvas>
      </div>
      <div class="bar">
        <div class="search">
          <input bind:this={search} bind:value={query} onkeydown={searchKey} placeholder="Find a note… ( / )" aria-label="Find a note" role="combobox" aria-expanded={!!query.trim()} aria-controls="brain-matches" aria-activedescendant={matches.length ? `brain-match-${Math.min(matchCursor,matches.length-1)}` : undefined} aria-autocomplete="list" spellcheck="false" data-filter />
          {#if query.trim()}<ul id="brain-matches" class="matches" role="listbox" aria-label="Matching notes">
            {#each matches as m,j (m.i)}<li id="brain-match-{j}" role="option" aria-selected={j===matchCursor}><button type="button" tabindex="-1" onclick={() => {choose(m.i);query="";}}>{m.n.title}<span>{m.n.folder}</span></button></li>{:else}<li role="option" aria-selected="false" class="none">No matching notes</li>{/each}
          </ul>{/if}
        </div>
        <Select bind:value={scopeKind} aria-label="Graph scope" onchange={() => {userCam=false;touched();}} options={[{value: "all", label: "All notes"}, {value: "project", label: "One folder"}, {value: "near", disabled: sel<0, label: "Neighbourhood"}]} />
        {#if scopeKind==="project"}<Select bind:value={folder} aria-label="Folder" onchange={() => {userCam=false;touched();}} options={[...(folders).map(f => ({value: f, label: String(f==="."?"Vault":f)}))]} />{/if}
        <div class="options"><button class:on={indexLinks} aria-pressed={indexLinks} onclick={() => {indexLinks=!indexLinks;box?.focus();}}>Index links <kbd>i</kbd></button><button class:on={problemsOnly} aria-pressed={problemsOnly} onclick={() => {problemsOnly=!problemsOnly;box?.focus();}}>Problems <kbd>p</kbd></button><button aria-pressed={motion&&!reducedMotion} disabled={reducedMotion} title="Light flows for 20 seconds after interaction; reduced motion disables animation" onclick={() => {motion=!motion;box?.focus();}}>{motion&&!reducedMotion?"Motion on":"Motion off"}</button><button onclick={() => {userCam=false;touched();box?.focus();}}>Fit <kbd>f</kbd></button></div>
      </div>
      {/if}
      {#if !graph || !graph.nodes.length}<div class="empty" role="status">{!graph?(error?"Graph unavailable":"Reading your vault…"):"Your vault has no notes yet."}</div>{/if}
      {#if !preview&&sel>=0&&graph}
        {@const n=graph.nodes[sel]}
        <aside class="side" aria-label="Selected note">
          <div class="eyebrow">{n.index?"Memory index":n.type||"Note"} / {n.folder==="."?"Vault":n.folder}</div>
          <h3>{n.title}</h3>
          {#if detailError}<p role="alert">{detailError}</p>{:else if detail?.description}<p class="desc">{detail.description}</p>{/if}
          {#each problemsOf as p}<p class="problem"><b>{kinds[p.kind]??p.kind}</b> {p.text}{#if p.fix}<br />{p.fix}{/if}</p>{/each}
          <div class="eyebrow">Connections · {steps.length}</div>
          <ol class="steps" aria-label="Links of this note">{#each steps as s,i}<li class:on={i===cur}><button onclick={() => {if(walk){walk.cursor=i;walk.follow();sync();centre(sel);touched();box?.focus();}}}><span class="dir">{s.dir==="to"?"→":"←"}</span>{graph.nodes[s.node].title}{#if s.kind==="index"}<span class="kind">index</span>{/if}</button></li>{:else}<li class="none">No links in this scope.</li>{/each}</ol>
          <button class="open" onclick={() => openReader(n.path)}>Read note <kbd>o</kbd></button>
        </aside>
      {/if}
      {#if !preview}<div class="legend" aria-label="Node types"><span class="project">● Project</span><span class="feedback">● Feedback</span><span class="reference">● Reference</span><span class="user">● User</span><span>◇ Memory index</span><span title="Visual folder structure, not links between notes">┄ Vault structure</span></div>
      <footer><span>{vis?.nodes.size??0} notes · {vis?.edges.length??0} links{#if graph?.broken?.length} · {graph.broken.length} broken{/if}</span><span class="keys"><kbd>/</kbd> find · <kbd>j</kbd><kbd>k</kbd> links · <kbd>Enter</kbd> follow · <kbd>⌫</kbd> back · <kbd>o</kbd> read · <kbd>Esc</kbd> {onescape ? "return" : "clear"}</span></footer>{/if}
    </div>
    {#if reading}<BrainReader path={reading} onclose={closeReader} onnotes={(p) => {closeReader();onopen(p);}} />{/if}
  </div>
</div>

<style>
  .graph { display: flex; flex-direction: column; gap: var(--sp-5); height: calc(100vh - 220px); min-height: 480px; color: var(--graph-text); }
  .graph.contained { height: 100%; min-height: 0; }
  .contained:not(.engaged) canvas { touch-action: auto; }
  .graph.preview { height: clamp(280px, 34vw, 560px); min-height: 280px; }
  .preview canvas { cursor: default; touch-action: auto; }
  .stage { flex: 1; min-height: 0; position: relative; background: var(--graph-bg); border: 1px solid var(--graph-border); border-radius: var(--r-lg); overflow: hidden; }
  .graph-content,.canvas { position: absolute; inset: 0; }
  .canvas:focus-visible { outline: 1px solid var(--graph-signal); outline-offset: -1px; }
  canvas { display: block; width: 100%; height: 100%; cursor: grab; touch-action: none; }
  .bar { position: absolute; left: 0; right: 0; top: 0; display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-5); padding: var(--sp-6); pointer-events: none; }
  .bar > * { pointer-events: auto; }
  .search { width: 220px; position: relative; }
  .search input { width: 100%; }
  .bar :global(.select-control) { max-width: 220px; }
  .bar input,.bar :global(.select-trigger),.bar button,.side button { color: var(--graph-text); background: var(--graph-panel); border-color: var(--graph-border); }
  .bar input::placeholder { color: var(--graph-muted); }
  .options { margin-left: auto; display: flex; gap: var(--sp-3); }
  .bar button,.side .open { font: var(--fs-xs) var(--font); border: 1px solid var(--graph-border); border-radius: var(--r-md); padding: var(--sp-4) var(--sp-5); cursor: pointer; min-height: var(--control-h); }
  .options button.on { background: var(--graph-soft); border-color: var(--graph-muted); }
  .bar :is(button,input,:global(.select-trigger)):focus-visible,.side button:focus-visible { outline: 2px solid var(--graph-signal); }
  .matches { position: absolute; top: 100%; left: 0; z-index: 5; width: min(360px,70vw); list-style: none; margin: var(--sp-2) 0 0; padding: var(--sp-2); background: var(--graph-panel); border: 1px solid var(--graph-border); border-radius: var(--r-md); }
  .matches button { all: unset; display: flex; flex-direction: column; gap: var(--sp-2); width: 100%; box-sizing: border-box; padding: var(--sp-4); border-radius: var(--r-sm); cursor: pointer; font-size: var(--fs-sm); }
  .matches li[aria-selected="true"] button,.matches button:hover { background: var(--graph-soft); }
  .matches span { color: var(--graph-muted); font-size: var(--fs-xs); overflow-wrap: anywhere; }
  .empty { position: absolute; inset: 35% 0 auto; text-align: center; color: var(--graph-muted); pointer-events: none; }
  .side { position: absolute; right: 12px; top: 68px; width: 280px; max-height: calc(100% - 150px); overflow-y: auto; padding: var(--sp-10); border: 1px solid var(--graph-border); border-radius: var(--r-lg); background: var(--graph-panel); animation: appear 180ms ease-out; }
  .side h3 { margin: var(--sp-5) 0 var(--sp-6); font-size: var(--fs-lg); font-weight: 550; overflow-wrap: anywhere; }
  .eyebrow { color: var(--graph-muted); font: var(--fs-xs) var(--mono); overflow-wrap: anywhere; }
  .desc { font-size: var(--fs-sm); line-height: 1.7; margin: 0 0 var(--sp-8); }
  .problem { margin: 0 0 var(--sp-4); padding: var(--sp-3) var(--sp-4); border-left: 2px solid var(--error); font-size: var(--fs-xs); }
  .steps { list-style: none; padding: 0; margin: var(--sp-5) 0 var(--sp-8); display: flex; flex-direction: column; gap: var(--sp-1); max-height: 210px; overflow-y: auto; }
  .steps button { all: unset; display: flex; gap: var(--sp-4); align-items: baseline; width: 100%; box-sizing: border-box; padding: var(--sp-4); border-radius: var(--r-sm); cursor: pointer; color: var(--graph-muted); font-size: var(--fs-xs); }
  .steps li.on button,.steps button:hover { background: var(--graph-soft); color: var(--graph-text); }
  .dir { color: var(--graph-signal); }
  .kind { margin-left: auto; color: var(--graph-muted); font-size: var(--fs-xs); }
  .none { color: var(--graph-muted); font-size: var(--fs-xs); padding: var(--sp-4); }
  .side .open { width: 100%; display: flex; justify-content: space-between; background: var(--graph-soft); }
  .legend { position: absolute; bottom: 50px; left: 16px; display: flex; flex-wrap: wrap; gap: var(--sp-6); font-size: var(--fs-xs); color: var(--graph-muted); pointer-events: none; }
  .project { color: var(--ansi-4); } .feedback { color: var(--warn); } .reference { color: var(--ansi-5); } .user { color: var(--ok); }
  footer { position: absolute; bottom: 0; left: 0; right: 0; display: flex; align-items: center; justify-content: space-between; gap: var(--sp-6); padding: var(--sp-6); border-top: 1px solid var(--graph-border); background: var(--graph-bg); color: var(--graph-muted); font-size: var(--fs-xs); }
  kbd { color: var(--graph-muted); border-color: var(--graph-border); }
  @keyframes appear { from { opacity: 0; transform: translateX(10px); } to { opacity: 1; transform: none; } }
  :global([data-motion="reduce"]) .side { animation: none; }
  @media (prefers-reduced-motion: reduce) { .side { animation: none; } }
  @media (max-width: 1100px) { .options kbd,.keys { display: none; } .side { width: 250px; } }
  @media (max-width: 750px) { .graph:not(.contained):not(.preview) { min-height: 560px; } .options { margin-left: 0; } .side { top: 105px; width: 220px; } .legend { max-width: 90%; } }
</style>
