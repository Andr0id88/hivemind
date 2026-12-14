<script lang="ts">
  // The sidebar: agents and their quota, who needs you, and the views. Pinned
  // (in the layout; Ctrl Shift B hides it), an icon rail, or auto-hide
  // (opening over the content from the window's left edge). Over the
  // content it never reflows the view, so terminals do not refit.
  import type { Status } from "./api/overview";
  import { sidebarQuota, sidebarActivity, sidebarActivityLabel } from "./sidebar-summary";
  import { needsOrder } from "./needs";
  import AgentCard from "./AgentCard.svelte";
  import AgentPeek from "./AgentPeek.svelte";
  import NavPeek from "./NavPeek.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Button from "./ui/Button.svelte";
  import { inbox } from "./inbox.svelte";
  import { nav, type View } from "./nav.svelte";
  import { previews } from "./previews.svelte";
  import { go } from "./keys/global";
  import { keys } from "./keys/keys.svelte";
  import { settings } from "./settings.svelte";
  import { sidebar } from "./sidebar.svelte";
  import { views, viewID } from "./viewlist";
  import NeedsYou from "./NeedsYou.svelte";
  import Icon from "./ui/Icon.svelte";
  import AgentIcon from "./ui/AgentIcon.svelte";
  import SidebarLogo from "./SidebarLogo.svelte";
  import "../styles/sidebar-themes.css";
  import SidebarChassis from "./SidebarChassis.svelte";
  import SidebarThemeArt from "./SidebarThemeArt.svelte";
  import SidebarFigures from "./SidebarFigures.svelte";
  import SidebarScene from "./SidebarScene.svelte";
  import { sidebarMaterial, sidebarScene, sidebarTheme } from "./sidebar-theme-kind";
  import { sidebarSelection } from "./sidebar-selection";
  import { neuralWire } from "./sidebar-neural";
  import SidebarUpdate from "./SidebarUpdate.svelte";
  import { sidebarIndicator } from "./sidebar-indicator";
  import { onDestroy, tick } from "svelte";
  import { fly, fade } from "svelte/transition";
  import { cubicOut } from "svelte/easing";
  const duration = (ms: number) => document.documentElement.dataset.motion === "reduce" ? 0 : ms;

  let { status, now }: { status: Status | null; now: number } = $props();

  const theme = $derived(sidebarTheme(settings.get<string>("sidebar.theme","leaves")));
  const material = $derived(sidebarMaterial(theme));
  const scene = $derived(sidebarScene(theme));
  const accent = $derived(settings.get<string>("sidebar.accent","theme"));
  const glow = $derived(settings.get<string>("sidebar.glow","balanced"));
  const leafAtmosphere = $derived(theme === "leaves" ? settings.get<string>("ui.workspace_background","live") : "off");
  const agents = $derived(status?.agents ?? []);
  // Settings stays reachable after the configurable views in every mode.
  const shown = $derived([
    ...views(settings.get<string[]>("views.order", []), settings.get<string[]>("views.hidden", [])),
    { id: "settings" as const, name: "Settings" },
  ]);
  const navViews = $derived(shown.filter(v => v.id !== "settings"));
  // Previews belongs with Terminals: it shows what the agents there made.
  const previewsAfter = (id: string, index: number) => id === "terminals" || (index === navViews.length - 1 && !navViews.some(v => v.id === "terminals"));

  const peekID = $props.id();
  let peekAgent = $state<string|null>(null), peekAnchor = $state<HTMLElement|null>(null);
  let peekTimer:ReturnType<typeof setTimeout>|undefined, hideTimer:ReturnType<typeof setTimeout>|undefined;
  let hovered:HTMLElement|null=null, focused:HTMLElement|null=null, dismissed:HTMLElement|null=null, overPeek=false;
  let focusPeek=$state(false),railAttentionOpen=$state(false);
  function hidePeek() { clearTimeout(peekTimer); peekTimer=undefined; clearTimeout(hideTimer); peekAgent=null; peekAnchor=null; overPeek=false; focusPeek=false; }
  function laterHidePeek() { clearTimeout(peekTimer); peekTimer=undefined; clearTimeout(hideTimer); hideTimer=setTimeout(()=>{if(!hovered&&!focused&&!overPeek&&!focusPeek){hidePeek();leave();}},180); }
  function peekTrigger(node:HTMLElement, agent:string) {
    const reveal=()=>{clearTimeout(hideTimer);clearTimeout(peekTimer);if(dismissed===node||agentDetail||keys.modal||usageRestoring||railAttentionOpen)return;peekTimer=setTimeout(()=>{peekTimer=undefined;if((hovered===node||focused===node)&&!agentDetail&&!keys.modal&&!railAttentionOpen&&node.isConnected){peekAgent=agent;peekAnchor=node;}},250);};
    const enter=(e:PointerEvent)=>{if(e.pointerType==='touch')return;hovered=node;reveal();};
    const exit=()=>{if(hovered===node)hovered=null;if(dismissed===node&&!focused)dismissed=null;laterHidePeek();};
    const focus=()=>{focused=node;reveal();};
    const blur=()=>{if(focused===node)focused=null;if(dismissed===node&&!hovered)dismissed=null;laterHidePeek();};
    const click=()=>{dismissed=node;hidePeek();};
    const keydown=(e:KeyboardEvent)=>{
      if(agent.startsWith('view:')&&e.key==='Tab'&&!e.shiftKey&&peekAnchor===node){
        const target=document.getElementById(peekID)?.querySelector<HTMLElement>('button:not(:disabled),a[href]');
        if(target){e.preventDefault();e.stopPropagation();target.focus();}
      }
    };
    node.addEventListener('keydown',keydown);
    node.addEventListener('pointerenter',enter);node.addEventListener('pointerleave',exit);node.addEventListener('focus',focus);node.addEventListener('blur',blur);node.addEventListener('click',click);
    return {destroy(){node.removeEventListener('keydown',keydown);node.removeEventListener('pointerenter',enter);node.removeEventListener('pointerleave',exit);node.removeEventListener('focus',focus);node.removeEventListener('blur',blur);node.removeEventListener('click',click);if(hovered===node)hovered=null;if(focused===node)focused=null;if(peekAnchor===node)hidePeek();}};
  }
  $effect(()=>{if(keys.modal||agentDetail||railAttentionOpen)hidePeek();});
  $effect(()=>{
    const escape = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || (!peekAnchor && !peekTimer)) return;
      if (e.target instanceof Element && e.target.closest("[data-terminal-expanded]")) return;
      const back = peekAnchor, restore = focusPeek;
      dismissed = back ?? focused ?? hovered;
      hidePeek();
      // A pending preview is invisible. Let Escape reach the open panel.
      if (!back) return;
      if (restore) back.focus({ preventScroll: true });
      e.preventDefault();
      e.stopImmediatePropagation();
    };
    const scroll=(e:Event)=>{if(!(e.target instanceof Element&&e.target.closest('.agent-peek,.nav-peek')))hidePeek();};
    window.addEventListener('keydown',escape,true);window.addEventListener('scroll',scroll,true);
    return()=>{window.removeEventListener('keydown',escape,true);window.removeEventListener('scroll',scroll,true);};
  });
  onDestroy(hidePeek);
  function allUsage() {hidePeek();pick('analytics');}
  let agentDetail = $state<string | null>(null);
  let usageRestoring = $state(false);
  let previewRestoring = $state(false);
  let previewReturn: HTMLElement | null = null;
  function browsePreviews(source: HTMLElement) {
    previewReturn = source; previewRestoring = true; previews.show();
  }
  $effect(() => {
    if (nav.preview || !previewRestoring) return;
    void tick().then(() => {
      if (previewReturn?.isConnected) previewReturn.focus({ preventScroll: true });
      previewReturn = null; previewRestoring = false;
    });
  });
  let usageReturn: HTMLElement | null = null;
  function openUsage(id: string, source: HTMLElement) {
    usageReturn = source;
    agentDetail = id;
  }
  async function closeUsage() {
    // Keep auto-hide open during the gap between dialog removal and focus
    // restoration. Otherwise its focusout handler removes the return target.
    usageRestoring = true;
    agentDetail = null;
    await tick();
    if (usageReturn?.isConnected) usageReturn.focus();
    else document.querySelector<HTMLElement>("main")?.focus();
    usageReturn = null;
    usageRestoring = false;
  }
  $effect(() => {
    if (!agentDetail) return;
    // Escape belongs to the dialog even before its deferred autofocus runs.
    // Otherwise it reaches the sidebar and removes the focus-return target.
    const escape = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.preventDefault(); e.stopImmediatePropagation();
      void closeUsage();
    };
    window.addEventListener("keydown", escape, true);
    return () => window.removeEventListener("keydown", escape, true);
  });
  const detailAgent = $derived(agents.find(a => a.id === agentDetail));
  const waiting = $derived(needsOrder(inbox.attention));
  const visibleAgents = $derived(agents.filter(a => !a.probed || a.found || inbox.all.some(i => i.agent === a.id)));
  // Live sessions plus recorded failed work, so a failure shows on its agent's row.
  const activity = (id: string) => inbox.error ? "Last known session state" : !inbox.loaded ? "Reading sessions…" : sidebarActivity(inbox.attention.filter(i => i.agent === id), id === 'codex' && !!inbox.discovery?.error);
  const quota = (a: (typeof agents)[number]) => sidebarQuota(a, now, !!status?.lastScan);
  const providerName = (a: (typeof agents)[number]) => ({claude:"Claude",codex:"Codex",copilot:"Copilot",gemini:"Gemini",opencode:"opencode"} as Record<string,string>)[a.id] ?? a.name;
  // A word value (Reset, Unknown, Unavailable…) takes the state's room; the
  // frame colour and the accessible name still carry the state then.
  const alert = (id: string) => /approval|failed/i.test(activity(id));
  // The same wording the rail bell uses; the row never grows, the count is what changes.
  const attentionLabel = $derived(inbox.error
    ? waiting.length ? `Needs you: ${waiting.length}. Last known state; could not refresh attention` : "Attention unavailable"
    : inbox.discovery?.error ? waiting.length ? `Needs you: ${waiting.length} reported. Codex discovery unavailable; requests may be incomplete` : "Attention incomplete: Codex discovery unavailable"
    : !inbox.loaded ? "Reading attention…" : `Needs you: ${waiting.length}`);
  const attentionCount = $derived((inbox.error || inbox.discovery?.error) && !waiting.length ? "!" : !inbox.loaded && !waiting.length ? "…" : String(waiting.length));

  // Width: the setting at 100 % scale; a drag shows live and saves once.
  let dragging = $state<number | null>(null);
  const width = $derived(dragging ?? settings.get("sidebar.width", 230));
  function startDrag(e: PointerEvent) {
    const el = e.currentTarget as HTMLElement;
    el.setPointerCapture(e.pointerId);
    const scale = settings.get("ui.scale", 1);
    const left = (el.parentElement as HTMLElement).getBoundingClientRect().left;
    const move = (ev: PointerEvent) => { dragging = Math.round(Math.min(400, Math.max(180, (ev.clientX - left) / scale))); };
    const up = () => {
      el.removeEventListener("pointermove", move);
      if (dragging !== null) void settings.set("sidebar.width", dragging).finally(() => (dragging = null));
    };
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", up, { once: true });
  }

  // Auto-hide: the pointer resting on the left edge opens it, leaving closes
  // it after a moment, unless the keyboard is inside it.
  let overlay: HTMLElement | undefined = $state();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const later = (f: () => void, ms: number) => { clearTimeout(timer); timer = setTimeout(f, ms); };
  function leave() {
    later(() => { if (!agentDetail && !usageRestoring && !previewRestoring && !overPeek && !focusPeek && !overlay?.contains(document.activeElement)) sidebar.open = false; }, 400);
  }
  function focusOut(e: FocusEvent) {
    if (agentDetail || usageRestoring || previewRestoring || (e.relatedTarget instanceof Element && e.relatedTarget.closest(".nav-peek"))) return;
    // The rail toggle owns this click; closing on blur first would make its
    // subsequent click reopen the panel instead of collapsing it.
    if (e.relatedTarget instanceof Element && e.relatedTarget.closest(".rail .more")) return;
    if (!overlay?.contains(e.relatedTarget as Node) && !overlay?.matches(":hover")) sidebar.open = false;
  }
  onDestroy(() => clearTimeout(timer));
  let returnTo: HTMLElement | null = null;
  function closeOverlay() { sidebar.open = false; }
  function overlayKey(e: KeyboardEvent) {
    if (sidebar.open && e.key === "Escape" && !keys.modal) { e.preventDefault(); e.stopPropagation(); closeOverlay(); }
  }
  // Opened by the key: put focus in it, so j/k and Esc work at once. Opened
  // by the pointer it leaves focus where it was, or leaving would not close it.
  $effect(() => {
    if (agentDetail || usageRestoring || previewRestoring || focusPeek) return;
    if (sidebar.open && sidebar.byKey && overlay && !overlay.contains(document.activeElement)) {
      returnTo = document.activeElement as HTMLElement | null;
      const focus = setTimeout(() => (overlay?.querySelector<HTMLElement>('.views [aria-current="page"]') ?? overlay?.querySelector<HTMLElement>(".views [data-item]"))?.focus({ preventScroll: true }), 0);
      return () => clearTimeout(focus);
    }
    if (!sidebar.open && returnTo) {
      const back = returnTo; returnTo = null;
      queueMicrotask(() => {
        if (document.activeElement === document.body || overlay?.contains(document.activeElement)) {
          if (back.isConnected) back.focus({ preventScroll: true });
          else document.querySelector<HTMLElement>("main")?.focus({ preventScroll: true });
        }
      });
    }
  });
  // A mode change starts closed. The mode is read from every settings
  // change, so it is compared: another setting changing must not close it.
  let lastMode = sidebar.mode;
  $effect(() => {
    const m = sidebar.mode;
    if (m !== lastMode) { lastMode = m; sidebar.open = false; }
  });

  function pick(id: View) {
    go(id);
    if (sidebar.mode !== "pinned") sidebar.open = false;
  }
</script>

{#snippet full()}
  <div class="brand" class:joined={sidebar.mode === "rail"}>
    {#if sidebar.mode !== "rail"}<SidebarLogo minimal={material} />{/if}
  </div>
  <section class="provider-section" aria-label="Agent usage">
    <button class="sh agents-heading" use:peekTrigger={'all'} aria-label="All agent usage. Open Usage & history" aria-describedby={peekAgent==='all'?peekID:undefined} onclick={allUsage}>Agents</button>
    <div class="provider-list">
      {#each visibleAgents as a (a.id)}
        {@const q = quota(a)}
        {@const active = sidebarActivityLabel(activity(a.id))}
        <button class="item row provider" class:attention={alert(a.id)} use:peekTrigger={a.id} aria-describedby={peekAgent===a.id?peekID:undefined} onclick={e => openUsage(a.id, e.currentTarget)} aria-label={`${providerName(a)}: ${activity(a.id)}. ${q.text}. ${q.note}. Open usage details`}>
          <AgentIcon agent={a.id} framed />
          <span class="provider-info">
            <span class="nm"><strong>{providerName(a)}</strong>{#if active && (q.percent !== null || a.quotaReason)}<span class="provider-activity" class:warn={alert(a.id)}>{active}</span>{/if}</span>
            <b class="quota-value" title={a.quotaReason ? q.note : undefined}>{q.short}</b>
          </span>
          {#if q.percent !== null || q.unlimited}<span class="quota-bar" class:stale={q.stale} class:unlimited={q.unlimited} aria-hidden="true">{#if !q.unlimited}<i style:width={`${q.percent}%`}></i>{/if}</span>{/if}
        </button>
      {:else}<p class="quota-scope">{status ? "No installed agents found" : "Reading agents…"}</p>{/each}
    </div>
  </section>
  <div class="navigation-stage" data-neural-stage use:neuralWire={{scale:settings.get("ui.scale",1),atmosphere:leafAtmosphere,tint:accent}} class:art-off={settings.get<string>("ui.workspace_background", "live") === "off"}>
    {#if material}<SidebarThemeArt {theme} atmosphere={settings.get("ui.workspace_background","live")}/>{/if}
    <div class="figure-slot"><SidebarFigures scale={settings.get("ui.scale", 1)} atmosphere={leafAtmosphere} tint={accent} /></div>
  <nav class="views" data-list aria-label="Views" use:sidebarIndicator={viewID(nav.view)}>
    {#each navViews as v, index (v.id)}
      {@const k = keys.keysFor(`go.${v.id}`)[0] ?? ""}
      <button class="item" data-item use:peekTrigger={'view:'+v.id} aria-haspopup="dialog" aria-expanded={peekAgent==='view:'+v.id} aria-controls={peekAgent==='view:'+v.id?peekID:undefined} class:active={viewID(nav.view) === v.id} aria-current={viewID(nav.view) === v.id ? "page" : undefined} onclick={() => pick(v.id)}>
        <Icon name={v.id === "brain" ? "knowledge" : v.id === "hive" ? "board" : v.id} framed /><span class="nm">{v.name}</span>{#if k}<span class="key" aria-hidden="true">{k}</span>{/if}
      </button>
      {#if previewsAfter(v.id, index)}
        <button class="item" data-item use:peekTrigger={'view:previews'} aria-haspopup="dialog" aria-expanded={peekAgent==='view:previews'} aria-controls={peekAgent==='view:previews'?peekID:undefined} aria-label="Browse previews" onclick={e => browsePreviews(e.currentTarget)}><Icon name="folder" framed /><span class="nm">Previews</span></button>
      {/if}
      {#if v.id === "overview" && navViews[index + 1]?.id === "hive"}<div class="view-divider" aria-hidden="true"></div>{/if}
    {/each}
  </nav>
    <div class="figure-slot">{#if theme==="leaves"}<SidebarFigures companion scale={settings.get("ui.scale", 1)} atmosphere={leafAtmosphere} tint={accent} />{/if}</div>
  </div>
  <button class="item row sidebar-needs" use:peekTrigger={'view:needs'} aria-haspopup="dialog" aria-expanded={peekAgent==='view:needs'} aria-controls={peekAgent==='view:needs'?peekID:undefined} class:waiting={waiting.length > 0} class:stale={inbox.error || inbox.discovery?.error} onclick={() => { inbox.acknowledge(); nav.picker = "working"; }} aria-label={`${attentionLabel}. Open agent activity`}>
    <Icon name="bell" framed /><span class="nm">Needs you</span><b class="count">{attentionCount}</b>
  </button>
  <div class="sidebar-utilities">
    <button class="item" use:peekTrigger={'view:settings'} aria-haspopup="dialog" aria-expanded={peekAgent==='view:settings'} aria-controls={peekAgent==='view:settings'?peekID:undefined} class:active={nav.view === "settings"} aria-current={nav.view === "settings" ? "page" : undefined} onclick={() => pick("settings")}><Icon name="settings" framed /><span class="nm">Settings</span></button>
    <SidebarUpdate />
  </div>
{/snippet}

{#if sidebar.mode === "pinned" && !sidebar.hidden}
  <aside data-sidebar-theme={theme} data-sidebar-material={material ? "" : undefined} data-sidebar-scene={scene ? "" : undefined} data-sidebar-accent={accent} data-sidebar-glow={glow} use:sidebarSelection={{scale:settings.get("ui.scale",1),atmosphere:settings.get("ui.workspace_background","live"),effect:settings.get("sidebar.selection_effect","wire")}} class="side" class:large={settings.get("ui.scale", 1) >= 1.4} class:narrow={width < 200} aria-label="Sidebar" style="--side-w: {width}">
    {#if material}<SidebarChassis {theme}/>{/if}{#if scene}<SidebarScene {theme} atmosphere={settings.get("ui.workspace_background","live")}/>{/if}
    {@render full()}
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="edge" title="Drag to resize; double-click for the default width" onpointerdown={startDrag} ondblclick={() => settings.reset("sidebar.width")}></div>
  </aside>
{:else if sidebar.mode === "rail"}
  <aside data-sidebar-theme={theme} data-sidebar-material={material ? "" : undefined} data-sidebar-scene={scene ? "" : undefined} data-sidebar-accent={accent} data-sidebar-glow={glow} use:sidebarSelection={{scale:settings.get("ui.scale",1),atmosphere:settings.get("ui.workspace_background","live"),effect:settings.get("sidebar.selection_effect","wire")}} class="rail" class:expanded={sidebar.open} aria-label="Sidebar">
    <div class="rail-brand" title="Hivemind"><SidebarLogo compact minimal={material} /></div>
    {#each agents.filter((a) => a.found) as a (a.id)}
      {@const q = quota(a)}
      <button class="ra" use:peekTrigger={a.id} aria-describedby={peekAgent===a.id?peekID:undefined} onclick={e => openUsage(a.id, e.currentTarget)} aria-label={`${providerName(a)}: ${activity(a.id)}. ${q.text}. ${q.note}. Open usage details`}>
        {#if q.percent !== null || q.unlimited}<span class="vbar" class:dim={q.stale} class:unlimited={q.unlimited} aria-hidden="true">{#if !q.unlimited}<i style:height={`${q.percent}%`}></i>{/if}</span>{/if}
        <AgentIcon agent={a.id} />
      </button>
    {/each}
    <NeedsYou variant="bell" preview={node=>peekTrigger(node,'view:needs')} previewID={peekID} previewOpen={peekAgent==='view:needs'} onmenuchange={open=>railAttentionOpen=open}/>
    <nav class="rviews" data-list aria-label="Views" use:sidebarIndicator={viewID(nav.view)}>
      {#each shown as v (v.id)}
        {#if v.id === "settings"}
          <div class="nav-gap" aria-hidden="true"></div>
        {/if}
        <button class="ri" data-item use:peekTrigger={'view:'+v.id} aria-haspopup="dialog" aria-expanded={peekAgent==='view:'+v.id} aria-controls={peekAgent==='view:'+v.id?peekID:undefined} class:active={viewID(nav.view) === v.id} aria-current={viewID(nav.view) === v.id ? "page" : undefined} aria-label={v.name} onclick={() => pick(v.id)}>
          <Icon name={v.id === "brain" ? "knowledge" : v.id === "hive" ? "board" : v.id} framed />
        </button>
        {#if v.id !== "settings" && previewsAfter(v.id, navViews.findIndex(x => x.id === v.id))}
          <button class="ri" data-item use:peekTrigger={'view:previews'} aria-haspopup="dialog" aria-expanded={peekAgent==='view:previews'} aria-controls={peekAgent==='view:previews'?peekID:undefined} aria-label="Browse previews" onclick={e => browsePreviews(e.currentTarget)}><Icon name="folder" framed /></button>
        {/if}
      {/each}
    </nav>
    <SidebarUpdate compact />
    <button class="ri more" title="Toggle the full sidebar (Ctrl Shift B)" aria-label={sidebar.open ? "Collapse sidebar" : "Expand sidebar"} aria-expanded={sidebar.open} onkeydown={overlayKey} onclick={() => { sidebar.byKey = false; sidebar.open = !sidebar.open; }}>{sidebar.open ? "«" : "»"}</button>
  </aside>
{:else if sidebar.mode === "autohide"}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="hot" onpointerenter={() => later(() => { sidebar.byKey = false; sidebar.open = true; }, 150)} onpointerleave={() => { if (!sidebar.open) clearTimeout(timer); }}></div>
{/if}

{#if sidebar.mode === "rail" && sidebar.open}
  <div class="rail-lockup" in:fade={{ duration: duration(160) }} out:fade={{ duration: duration(120) }}><SidebarLogo minimal={material} /></div>
{/if}

{#if sidebar.mode !== "pinned" && sidebar.open}
  <!-- svelte-ignore a11y_no_static_element_interactions, a11y_no_noninteractive_element_interactions -->
  <aside data-sidebar-theme={theme} data-sidebar-material={material ? "" : undefined} data-sidebar-scene={scene ? "" : undefined} data-sidebar-accent={accent} data-sidebar-glow={glow} use:sidebarSelection={{scale:settings.get("ui.scale",1),atmosphere:settings.get("ui.workspace_background","live"),effect:settings.get("sidebar.selection_effect","wire")}} aria-label="Expanded sidebar" class="side over" class:large={settings.get("ui.scale", 1) >= 1.4} class:narrow={width < 200} class:fromrail={sidebar.mode === "rail"} bind:this={overlay} style="--side-w: {width}"
    in:fly={{ x: -14, duration: duration(240), easing: cubicOut }} out:fly={{ x: -10, duration: duration(150), easing: cubicOut }}
    onkeydown={overlayKey} onpointerenter={() => clearTimeout(timer)} onpointerleave={leave} onfocusout={focusOut}>
    {#if material}<SidebarChassis {theme}/>{/if}{#if scene}<SidebarScene {theme} atmosphere={settings.get("ui.workspace_background","live")}/>{/if}
    {@render full()}
    {#if sidebar.mode === "autohide"}
      <!-- svelte-ignore a11y_no_static_element_interactions -->
      <div class="edge" title="Drag to resize; double-click for the default width" onpointerdown={startDrag} ondblclick={() => settings.reset("sidebar.width")}></div>
    {/if}
  </aside>
{/if}

{#if peekAgent && peekAnchor && !agentDetail && !keys.modal}
  {#if peekAgent.startsWith('view:')}
    <NavPeek id={peekID} view={peekAgent.slice(5)} {now} {status} anchor={peekAnchor} onenter={()=>{overPeek=true;clearTimeout(hideTimer);clearTimeout(timer);}} onleave={()=>{overPeek=false;laterHidePeek();}}
      onfocus={()=>{focusPeek=true;clearTimeout(hideTimer);clearTimeout(timer);}} onblur={()=>{focusPeek=false;laterHidePeek();}}
      onclose={()=>{dismissed=peekAnchor??dismissed;hidePeek();}}
      onopenview={()=>{const source=peekAnchor!,view=peekAgent!.slice(5);dismissed=source;hidePeek();if(view==='previews')browsePreviews(source);else if(view==='needs'){inbox.acknowledge();nav.picker='working';}else pick(view as View);}}
      onpreview={async id=>{const source=peekAnchor;dismissed=source;await previews.select(id);if(!nav.preview)throw new Error(previews.error||'Could not open this preview');previewReturn=source;previewRestoring=true;}}/>

  {:else}
  <AgentPeek id={peekID} agents={peekAgent==='all'?visibleAgents:visibleAgents.filter(a=>a.id===peekAgent)} {now} scanned={!!status?.lastScan} anchor={peekAnchor} combined={peekAgent==='all'} {activity} onenter={()=>{overPeek=true;clearTimeout(hideTimer);clearTimeout(timer);}} onleave={()=>{overPeek=false;laterHidePeek();}}/>
  {/if}
{/if}

{#if detailAgent && status}
  <Dialog title={`${detailAgent.name} usage`} onclose={closeUsage} restoreFocus={false}>
    <AgentCard agent={detailAgent} {now} tapEnabled={status.tapEnabled} scanned={!!status.lastScan} />
    <Button onclick={closeUsage}>Close</Button>
  </Dialog>
{/if}

<style>
  .agents-heading{background:none;border:0;text-align:left;cursor:pointer;align-self:flex-start}.agents-heading:hover{color:var(--text)}.agents-heading:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
  /* Agents and Needs you are rows of the same shape as the views:
     framed icon, label, one piece of meta at the right edge. */
  .item.row { padding: var(--sp-2) var(--sp-4); min-height: calc(var(--control-h) + var(--sp-2)); width: 100%; position: relative; }
  .row .nm { overflow: hidden; }
  .row:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .side { position: relative; width: calc(var(--side-w) * 1px * var(--ui-scale)); flex: none; background: var(--surface-sidebar); border-right: 1px solid var(--sidebar-border);
    padding: var(--sp-6) var(--sp-5); display: flex; flex-direction: column; gap: var(--sp-1); overflow-y: auto; }
  .brand { position: relative; flex: none; padding: var(--sp-2) 0 var(--sp-5); width: 100%; max-width: calc(300px * var(--ui-scale)); align-self: center; }
  .brand.joined { padding-top: var(--sidebar-hub-height); padding-bottom: var(--sp-8); }
  .rail-brand { width: var(--sidebar-hub-width); height: var(--sidebar-hub-height); margin-bottom: var(--sp-6); flex: none; }
  .rail.expanded .rail-brand { visibility: hidden; }
  .rail-lockup { position: absolute; z-index: 21; left: calc((var(--sidebar-rail-width) - var(--sidebar-hub-width)) / 2); top: var(--sp-6); width: var(--sidebar-lockup-width); pointer-events: none; }
  .side.over { position: absolute; z-index: 20; top: 0; bottom: 0; left: 0; box-shadow: var(--shadow-pop); max-width: calc(100vw - var(--sp-6)); }
  .side.over.fromrail { left: var(--sidebar-rail-width); max-width: calc(100vw - var(--sidebar-rail-width)); }
  .edge { position: absolute; top: 0; right: 0; bottom: 0; width: var(--sp-3); cursor: col-resize; }
  .edge:hover { background: var(--accent); opacity: 0.4; }
  .hot { position: absolute; z-index: 19; top: 0; bottom: 0; left: 0; width: calc(6px * var(--ui-scale)); }

  .rail { position: relative; width: var(--sidebar-rail-width); flex: none; background: var(--surface-rail); border-right: 1px solid transparent;
    padding: var(--sp-6) 0; display: flex; flex-direction: column; align-items: center; gap: var(--sp-3); }
  .rail::after { content: ""; position: absolute; right: 0; top: 0; bottom: 0; width: 1px; background: var(--sidebar-border); pointer-events: none; }
  .rail.expanded::after { top: calc(var(--sp-6) + var(--sidebar-hub-height) + var(--sp-4)); }
  .side, .rviews { scrollbar-width: thin; scrollbar-color: var(--sidebar-icon-border) transparent; }
  .side::-webkit-scrollbar, .rviews::-webkit-scrollbar { width: var(--sp-3); }
  .side::-webkit-scrollbar-thumb, .rviews::-webkit-scrollbar-thumb { background: var(--sidebar-icon-border); border-radius: var(--r-pill); }
  .ra { position: relative; border: 0; border-radius: var(--r-md); padding: var(--sp-2); cursor: pointer; background: none; display: flex; align-items: center; justify-content: center; width: calc(36px * var(--ui-scale)); height: calc(28px * var(--ui-scale)); flex: none; }
  .ra:hover { background: var(--bg-hover); }
  .ra:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .vbar { position: absolute; left: 0; top: var(--sp-2); bottom: var(--sp-2); width: var(--sp-2); background: var(--track); border-radius: var(--r-sm); overflow: hidden; display: flex; align-items: flex-end; }
  .vbar i { display: block; width: 100%; background: var(--accent); }
  .vbar.dim { opacity: 0.55; }
  .vbar.unlimited { background: repeating-linear-gradient(180deg, var(--accent) 0 3px, transparent 3px 6px); opacity: .55; }
  .rviews { position: relative; min-height: 0; display: flex; flex-direction: column; align-items: center; gap: var(--sp-1); margin-top: var(--sp-6); flex: 1; width: 100%; overflow-y: auto; }
  .ri { font: inherit; display: flex; align-items: center; justify-content: center; width: calc(36px * var(--ui-scale)); height: calc(32px * var(--ui-scale));
    border: 0; border-radius: var(--r-md); background: none; color: var(--text-dim); cursor: pointer; flex: none; }
  .ri:hover { background: var(--bg-hover); color: var(--text); }
  .ri.active { background: var(--surface-sidebar-selected); box-shadow: var(--shadow-selected); color: var(--accent); }
  .more { margin-top: auto; color: var(--text-faint); }

  .sh { font: var(--fs-2xs) var(--mono); font-weight: 500; letter-spacing: 0.08em; text-transform: uppercase; color: var(--text-faint); padding: var(--sp-4) var(--sp-4) var(--sp-2); flex: none; }
  .item { display: flex; align-items: center; gap: var(--sp-5); padding: var(--sp-4); border-radius: var(--r-md); color: var(--text-dim); flex: none; }
  button.item { font: inherit; background: none; border: 0; text-align: left; cursor: pointer; }
  button.item:hover { background: var(--bg-hover); }
  .views .item { padding: var(--sp-2) var(--sp-4); position: relative; min-height: calc(var(--control-h) + var(--sp-6)); transition: background .16s ease, color .16s ease; }
  .views .item :global(.icon) { color: var(--text-dim); }
  .item.active { background: var(--surface-sidebar-selected); box-shadow: var(--shadow-selected); color: var(--text); }
  .views .item.active :global(.icon) { color: var(--accent); }
  .nm { flex: 1; min-width: 0; }
  /* Keep every configured route together. Equal flexible slots center the
     group between providers and utility actions; only decoration uses them. */
  .navigation-stage { position:relative;display:grid;grid-template-rows:minmax(0,1fr) auto minmax(0,1fr);flex:1;min-height:min-content; }
  .views .item:hover :global(.icon .edge),.views .item:focus-visible :global(.icon .edge) { stroke:var(--sidebar-icon-light);opacity:1; }
  .views .item:hover :global(.icon),.views .item:focus-visible :global(.icon) { filter:drop-shadow(0 0 var(--sp-2) var(--accent-soft)); }
  .figure-slot { position:relative;min-height:0; }
  .views { position: relative;z-index:1; display: flex; flex-direction: column; gap: var(--sp-1); min-height:0; }
  .view-divider { flex:none;border-top:1px solid var(--border-soft);margin:var(--sp-4) 0; }
  .nav-gap { flex: 1 0 var(--sp-6); min-height: var(--sp-6); border-bottom: 1px solid var(--border-soft); margin: 0 var(--sp-4) var(--sp-3); }
  .rviews .nav-gap { width: var(--sp-8); }
  .views :global(.sidebar-indicator), .rviews :global(.sidebar-indicator) { position: absolute; top: 0; left: 0; width: var(--sp-1); border-radius: var(--r-pill); background: var(--accent); box-shadow: var(--shadow-sidebar-marker); pointer-events: none; }
  .rviews :global(.sidebar-indicator) { left: 1px; }
  .navigation-stage:global([data-neural-wire="ready"]) .views :global(.sidebar-indicator) { left:calc(4px * var(--ui-scale) - var(--sp-1) / 2); }
  .views :global(.sidebar-indicator.ready), .rviews :global(.sidebar-indicator.ready) { transition: transform .24s cubic-bezier(.2,.8,.2,1); }
  .views :global(.icon .casing), .rviews :global(.icon .casing) { fill: var(--sidebar-icon-surface); stroke: var(--sidebar-icon-border); }
  .views .active :global(.icon .casing), .rviews .active :global(.icon .casing) { stroke: var(--sidebar-icon-active); }
  .views .item:is(:hover, :focus-visible) :global(.icon .edge), .ri:is(:hover, :focus-visible) :global(.icon .edge) { stroke: var(--sidebar-icon-light); opacity: .95; animation: frame-light .45s ease-out; }
  @keyframes frame-light { 0% { opacity: .45; filter: none; } 35% { opacity: 1; filter: var(--sidebar-icon-glow); } 100% { opacity: .95; filter: none; } }
  .ri:focus-visible, .views .item:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  .key { color: var(--text-faint); font: var(--fs-2xs) var(--mono); opacity: 0; }
  .side:hover .key, .views:focus-within .key { opacity: 1; }
  .provider-section { flex: none; min-height: 0; display: flex; flex-direction: column; }
  .quota-scope { color: var(--text-faint); font-size: var(--fs-xs); margin: var(--sp-2) var(--sp-4) var(--sp-4); }
  .provider-list { display: flex; flex-direction: column; gap: var(--sp-1); min-height: 0; }
  /* Wrap the value only if the provider and value cannot share a line.
     The activity label uses spare space and never displaces the name. */
  .provider-info { display: flex; flex: 1; min-width: 0; align-items: baseline; flex-wrap: wrap; column-gap: var(--sp-3); }
  .provider .nm { display: flex; align-items: baseline; gap: var(--sp-4); flex: 1 0 auto; }
  .provider strong { color: var(--text); font-size: var(--fs-sm); font-weight: 600; white-space: nowrap; }
  .provider-activity { flex: 1; width: 0; color: var(--text-faint); font-size: var(--fs-2xs); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .provider-activity.warn { color: var(--sidebar-attention); }
  .side.narrow .provider-activity { display: none; }
  .quota-value { color: var(--text-dim); font: var(--fs-xs) var(--mono); font-variant-numeric: tabular-nums; flex: none; }
  /* The meter is the row's own hairline, under the text column. */
  .quota-bar { position: absolute; left: calc(var(--sp-4) + 28px * var(--ui-scale) + var(--sp-5)); right: var(--sp-4); bottom: var(--sp-2); height: 2px; background: var(--track); border-radius: var(--r-sm); overflow: hidden; }
  .quota-bar i { display: block; height: 100%; background: var(--accent); }
  .quota-bar.stale { opacity: .6; }
  .quota-bar.unlimited { background: repeating-linear-gradient(90deg, var(--accent) 0 3px, transparent 3px 6px); opacity: .55; }
  .row :global(.casing) { fill: var(--sidebar-icon-surface); stroke: var(--sidebar-icon-border); }
  .provider.attention :global(.casing), .sidebar-needs.waiting :global(.casing) { stroke: var(--sidebar-attention-border); }
  .sidebar-needs { margin-top: var(--sp-1); }
  .sidebar-needs.waiting :global(.icon) { color: var(--sidebar-attention); }
  .sidebar-needs .count { color: var(--text-faint); font: var(--fs-xs) var(--mono); flex: none; }
  .sidebar-needs.waiting .count, .sidebar-needs.stale .count { color: var(--sidebar-attention); }
  .sidebar-utilities { flex: none; border-top: 1px solid var(--border-soft); padding-top: var(--sp-4); }
  .sidebar-utilities .item { width: 100%; min-height: var(--control-h); }
  .sidebar-utilities .active { background: var(--surface-sidebar-selected); }
  .sidebar-utilities :global(.icon .casing) { fill: var(--sidebar-icon-surface); stroke: var(--sidebar-icon-border); }
  .side.large .provider-section, .side.large .views { flex: none; max-height: none; overflow: visible; }
  .side.large .provider-list { overflow: visible; }
  .side.large .views .item { min-height:calc(var(--control-h) + var(--sp-2)); }
  @media (max-height: 750px) {
    .views .item { min-height:calc(var(--control-h) + var(--sp-2)); }
    .provider-section, .views { flex: none; max-height: none; overflow: visible; }
    .provider-list { overflow: visible; }
  }
</style>
