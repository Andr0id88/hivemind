<script lang="ts">
  import { onMount, tick } from "svelte";
  import { nav } from "./nav.svelte";
  import { previews } from "./previews.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import Button from "./ui/Button.svelte";
  import Select from "./ui/Select.svelte";
  import Notice from "./ui/Notice.svelte";
  import PreviewGrid from "./PreviewGrid.svelte";
  import { previewGridIndex, previewItemLabel } from "./preview-library";
  import { previewActions, previewDispatcher } from "./keys/preview";
  import PreviewShortcuts from "./PreviewShortcuts.svelte";
  import PreviewDoc from "./PreviewDoc.svelte";
  import PreviewImage from "./PreviewImage.svelte";
  import PreviewThumbnails from "./PreviewThumbnails.svelte";
  import PreviewComparison from "./PreviewComparison.svelte";
  import type { ItemView, ImageCamera } from "./preview-view";
  import { errText, service } from "./api/rpc";
  import PreviewLibrary from "./PreviewLibrary.svelte";
  import { keys } from "./keys/keys.svelte";
  import { label } from "./keys/bindings";
  const reopen = $derived(keys.keysFor("preview.show").map(label).join(" / "));
  let imageViewer: PreviewImage | undefined = $state();
  let docViewer: PreviewDoc | undefined = $state();
  let comparison: PreviewComparison | undefined = $state();
  let choosingComparison = $state(false);
  let comparisonChoice = $state("");
  const saveView = (setID: string, name: string) => (view: ItemView) => previews.updateView(setID, name, view);
  const saveImageView = (setID: string, name: string) => (view: ImageCamera) => previews.updateView(setID, name, { image: view });
  let copiedPath = $state("");
  let copyError = $state("");
  let folderError = $state("");
  let openingFolder = $state("");
  let shortcutsOpen = $state(false);
  async function openFolder(setID: string, index: number) {
    const key = `${setID}:${index}`;
    openingFolder = key; folderError = "";
    try { await service("PreviewService")("OpenFolder", setID, index); }
    catch (e) { if (previews.set?.id === setID && previews.index === index) folderError = `Could not open source folder: ${errText(e)}`; }
    finally { if (openingFolder === key) openingFolder = ""; }
  }
  async function copyPath(path: string, setID: string, index: number) {
    copiedPath = ""; copyError = "";
    try { await service("PasteService")("ToClipboard", path); if (previews.set?.id === setID && previews.index === index) copiedPath = path; }
    catch (e) { if (previews.set?.id === setID && previews.index === index) copyError = `Could not copy path: ${errText(e)}`; }
  }
  $effect(() => { void previews.set?.id; void previews.index; copiedPath = ""; copyError = ""; folderError = ""; openingFolder = ""; });
  let libraryEl: HTMLDivElement | undefined = $state();
  const inViewer = $derived(previews.screen === "viewer");
  const activeReview = $derived(inViewer && previews.reviewing && previews.set?.pick);
  const outstanding = $derived(previews.reviews.filter(set => set.pick));

  onMount(() => previews.start());

  // A mode change unmounts the focused tile; put focus back on the viewer so
  // the dialog keeps receiving keys.
  let viewerEl: HTMLElement | undefined = $state();
  $effect(() => {
    void previews.mode; void previews.set?.id; void previews.index; void previews.screen; void previews.compareIndex;
    // Only when focus was lost with the removed element; leave a footer button or another overlay alone.
    void tick().then(() => {
      const a = document.activeElement;
      if (!a || a === document.body || !a.isConnected || !(a as HTMLElement).getClientRects().length) {
        const target = inViewer ? viewerEl : (libraryEl?.querySelector<HTMLElement>('[aria-current="true"]') ?? libraryEl?.querySelector<HTMLElement>("input"));
        target?.focus({ preventScroll: true });
        if (!inViewer) target?.scrollIntoView({ block: "nearest" });
      }
    });
  });

  // A new image waits behind an existing form or palette, then opens when
  // it closes. Closing the same image does not cause it to reopen on a poll.
  $effect(() => {
    if (!previews.pending || (keys.modal && !nav.preview) || nav.palette || nav.navigationMenu || nav.help || nav.newTerminal || nav.startTeam || nav.projectPicker || nav.issueDialog || nav.agentMenu || nav.continueTerminal || nav.picker) return;
    if (nav.preview) previews.pending = false;
    else previews.show("viewer");
  });

  const dispatch = previewDispatcher();
  const item = $derived(previews.set?.items[previews.index]);
  const count = $derived(previews.set?.items.length ?? 0);
  const comparing = $derived(previews.compareIndex !== null);
  const detail = $derived(inViewer && previews.mode === "large" && !comparing);
  const isImage = $derived(detail && item?.kind === "image");
  const canCompare = $derived(isImage && previews.set!.items.some((it,i)=>it.kind==="image" && i !== previews.index));
  let info = $state(false);
  let focusMode = $state(false);
  let more = $state(false);
  const currentActions = $derived.by(() => {
    const names = ["help"];
    if (!inViewer) names.push("find");
    else if (comparing) names.push("paneA", "paneB", "sync", "wipe", "width", "zoomToggle");
    else {
      if (count > 1 || item?.kind === "doc") names.push("first", "last");
      if (detail) {
        names.push("info", "copy", "folder", "focus");
        if (isImage) {
          names.push("width", "zoomToggle");
          if (count > 1) names.push("panel");
          if (canCompare) names.push("compare");
        } else {
          names.push("find", "textLarger", "textSmaller", "textReset", "nextMatch", "prevMatch", "halfUp", "halfDown");
          names.push(item?.mime === "text/plain" ? "lines" : "panel");
        }
      }
    }
    return previewActions(names);
  });
  const hints = $derived.by(() => {
    const rows: [string,string][] = [["Toggle fullscreen", "F"], ["Go back", "Esc"]];
    if (!inViewer || (!detail && !comparing)) rows.push(["Choose and open", "Arrows · Enter"]);
    if (detail && count > 1) rows.push(["Previous or next item", "← / →"]);
    if (isImage || comparing) rows.push(["Zoom", "+ / −"], ["Fit or actual size", "0 / 1"], ["Pan", "Shift + arrows"]);
    if (detail && !isImage) rows.push(["Scroll", "J / K · PgUp / PgDn"], ["Search in text", "Ctrl F"], ["Next or previous in search", "Enter / Shift Enter"]);
    if (activeReview && (item?.kind === "image" || comparing)) rows.push(["Toggle pick", "P"]);
    rows.push([activeReview ? "Finish review" : "Close", "Q"]);
    return rows;
  });

  $effect(() => {
    void previews.set?.id;
    void previews.index;
    void previews.screen;
    void previews.mode;
    void previews.compareIndex;
    void nav.preview;
    info = false;
    more = false;
    shortcutsOpen = false;
    choosingComparison = false;
    comparisonChoice = "";
    dispatch.reset();
    if (!nav.preview || !detail) focusMode = false;
  });

  function toggleFocus() {
    focusMode = !focusMode;
    if (focusMode) docViewer?.action("focus");
    info = false;
    more = false;
    choosingComparison = false;
    void tick().then(() => viewerEl?.focus({preventScroll:true}));
  }

  let helpOpener: HTMLElement | null = null;
  function openShortcuts() {
    helpOpener = document.activeElement as HTMLElement;
    shortcutsOpen = true;
  }
  function closeShortcuts() {
    shortcutsOpen = false;
    void tick().then(() => {
      if (document.activeElement === document.body) {
        const fallback = inViewer ? viewerEl : libraryEl?.querySelector<HTMLInputElement>("input");
        const target = helpOpener?.isConnected && helpOpener !== document.body ? helpOpener : fallback;
        target?.focus({preventScroll:true});
      }
    });
  }

  function chooseComparison() {
    focusMode = false;
    choosingComparison = !choosingComparison;
    if (choosingComparison) void tick().then(() => viewerEl?.querySelector<HTMLElement>('.comparison-choice [role=combobox]')?.focus());
  }

  function runAction(name: string) {
    if (name === "help") { openShortcuts(); return; }
    if (!inViewer) {
      if (name === "find") libraryEl?.querySelector<HTMLInputElement>("input")?.select();
      return;
    }
    if (comparing) { comparison?.action(name); return; }
    if (name === "first" || name === "last") {
      if (detail && !isImage) docViewer?.action(name);
      else previews.cursor(name === "first" ? 0 : count - 1);
      return;
    }
    const set = previews.set;
    if (!set || !item || !detail) return;
    switch (name) {
      case "copy": void copyPath(item.source, set.id, previews.index); break;
      case "folder": void openFolder(set.id, previews.index); break;
      case "info": focusMode = false; info = !info; break;
      case "focus": toggleFocus(); break;
      case "compare": if (canCompare) chooseComparison(); break;
      case "panel":
        focusMode = false;
        if (isImage) previews.toggleThumbnails();
        else docViewer?.action("contents");
        break;
      default:
        if (isImage) imageViewer?.action(name);
        else docViewer?.action(name);
    }
  }

  function key(e: KeyboardEvent): boolean {
    if (previews.finishing) { e.preventDefault(); return true; }
    if (e.isComposing || e.defaultPrevented) return false;
    if (shortcutsOpen) return true;
    if (docViewer?.key(e)) return true;
    if (e.key === "Escape" && (choosingComparison || info || more || focusMode)) {
      if (choosingComparison) choosingComparison = false;
      else if (info) info = false;
      else if (more) more = false;
      else toggleFocus();
      void tick().then(() => viewerEl?.focus({preventScroll:true}));
      e.preventDefault();
      return true;
    }
    if (dispatch.handle(e, currentActions, runAction)) return true;
    if (comparison?.key(e)) return true;
    if (e.ctrlKey || e.altKey || e.metaKey) return false;
    const target = e.target as HTMLElement;
    if (target.closest("input, textarea, select, [contenteditable], [role=combobox], [role=listbox]")) return false;
    const k = e.key;
    if (k === "q" || k === "Q") void previews.close();
    else if (k === "f" || k === "F") { if (!e.repeat) nav.previewFullscreen = !nav.previewFullscreen; }
    else if (!inViewer || comparing || target.closest(".library-panel")) return false;
    else if (imageViewer?.key(e)) return true;
    else if (detail && !isImage && scrollDoc(e)) return true;
    else if ((k === "p" || k === "P") && activeReview) { if (!e.repeat) void previews.togglePick(); }
    else if (k === "Escape") { if (detail && count > 1) previews.back(); else previews.browse(); }
    else if (detail && (k === "ArrowRight" || k === "l")) previews.step(1);
    else if (detail && (k === "ArrowLeft" || k === "h")) previews.step(-1);
    else if (!detail && k === "Enter" && enterOpens(e.target)) previews.open(previews.index);
    else if (!detail) {
      const aliases: Record<string,string> = { h:"ArrowLeft", j:"ArrowDown", k:"ArrowUp", l:"ArrowRight" };
      if (k === "Home" || k === "End") return false;
      const next = previewGridIndex(aliases[k] ?? k, previews.index, count, cols());
      if (next === undefined) return false;
      previews.cursor(next);
    } else return false;
    e.preventDefault();
    return true;
  }
  function scrollDoc(e: KeyboardEvent): boolean {
    const doc = viewerEl?.querySelector<HTMLElement>(".md");
    if (!doc) return false;
    const line = parseFloat(getComputedStyle(doc).lineHeight) || 24;
    let to: number;
    switch (e.key) {
      case "j": case "ArrowDown": to = doc.scrollTop + line * 3; break;
      case "k": case "ArrowUp": to = doc.scrollTop - line * 3; break;
      case "PageDown": to = doc.scrollTop + doc.clientHeight * .85; break;
      case "PageUp": to = doc.scrollTop - doc.clientHeight * .85; break;
      default: return false;
    }
    doc.scrollTop = to;
    e.preventDefault(); e.stopPropagation();
    return true;
  }
  // Enter opens the cursor tile only from the viewer, the dialog or a tile, never from a footer button.
  function enterOpens(t: EventTarget | null): boolean {
    const el = t as HTMLElement | null;
    return !!el && (el === viewerEl || el.getAttribute("role") === "dialog" || el.classList.contains("tile"));
  }
  // Columns in the grid as laid out now, for up and down.
  let gridEl: HTMLElement | undefined = $state();
  function cols(): number {
    const g = gridEl?.querySelector(".grid");
    return g ? getComputedStyle(g).gridTemplateColumns.split(" ").filter(track => parseFloat(track) > 0).length || 1 : 1;
  }
</script>

{#snippet itemNavigation()}
  {#if count > 1 && !comparing}
    <div class="item-controls" role="group" aria-label="Navigate preview items">
      <Button size="sm" aria-label="Previous item" onclick={() => previews.step(-1)}>Previous</Button>
      <Button size="sm" disabled={!detail} onclick={() => previews.back()}>All items</Button>
      <Button size="sm" aria-label="Next item" onclick={() => previews.step(1)}>Next</Button>
      {#if detail}
        <Button size="sm" class="secondary" aria-pressed={previews.thumbnails} onclick={() => previews.toggleThumbnails()}>Thumbnails</Button>
        {#if canCompare}
          <Button size="sm" class="secondary" aria-label="Compare images" aria-expanded={choosingComparison} onclick={chooseComparison}>Compare</Button>
        {/if}
      {/if}
    </div>
  {/if}
{/snippet}

{#if nav.preview}
  <Dialog title="Previews" busy={previews.finishing} onclose={() => previews.dismiss()} onkey={key}
    centered width={nav.previewFullscreen ? undefined : inViewer ? "min(95vw, 2400px)" : "min(94vw, 1780px)"}
    height="94dvh" fullscreen={nav.previewFullscreen}>
    {#snippet heading()}
      <div class="preview-heading" class:more inert={previews.finishing}>
        {#if inViewer}
          <Button size="sm" aria-label="Back to previews" onclick={() => previews.browse()}>Library</Button>
        {/if}
        <h2 title={inViewer ? previews.set?.title : undefined}>{inViewer ? previews.set?.title || "Untitled preview" : "Previews"}</h2>
        {#if inViewer && count > 1}<span class="position">{previews.index + 1} / {count}</span>{/if}
        <div class="window-tools">
          <Button size="sm" class="compact-only" aria-expanded={more} onclick={()=>more=!more}>More</Button>
          {#if detail}<Button size="sm" class="secondary" aria-pressed={focusMode} onclick={toggleFocus}>{focusMode ? "Exit focus" : "Focus"}</Button>{/if}
          <Button size="sm" class="secondary" onclick={openShortcuts}>Shortcuts</Button>
          <Button size="sm" class="secondary" onclick={() => nav.previewFullscreen = !nav.previewFullscreen}>{nav.previewFullscreen ? "Exit fullscreen" : "Fullscreen"}</Button>
          <Button size="sm" variant={activeReview ? "primary" : "default"} onclick={() => previews.close()}>{activeReview ? "Finish review" : "Close"}</Button>
        </div>
      </div>
    {/snippet}
    <div class="preview-browser" class:more class:focused={focusMode} inert={previews.finishing}>
      {#if previews.pollError}<div class="poll-error"><Notice>{previews.pollError}</Notice><Button size="sm" onclick={() => previews.refresh()}>Retry new previews</Button></div>{/if}
      {#if previews.incoming}
        <div class="incoming" role="status"><span>A new set arrived: <strong>{previews.incoming.title || 'Untitled preview'}</strong></span><Button size="sm" onclick={() => previews.viewIncoming()}>View new set</Button></div>
      {/if}
      <div class="library-screen" hidden={inViewer} bind:this={libraryEl}>
        {#if outstanding.length}
          <div class="reviews" aria-label="Unfinished preview reviews"><span>Unfinished reviews</span>{#each outstanding as set (set.id)}<Button size="sm" aria-label={`Resume review: ${set.title || 'Untitled preview'}`} onclick={() => previews.resumeReview(set.id)}>Resume review: {set.title || 'Untitled preview'}</Button>{/each}</div>
        {/if}
        <PreviewLibrary />
      </div>
      {#if inViewer}
        <section class="viewer" class:fullscreen={nav.previewFullscreen} tabindex="-1" data-autofocus bind:this={viewerEl} aria-label="Preview items">
          {#if previews.set}
            {@const it = previews.set.items[previews.index]}
            {#if !isImage && !comparing}
              <div class="item-bar">
                {@render itemNavigation()}
                <span class="summary">{activeReview ? "Image review" : "Browsing saved preview"} · {detail && it ? previewItemLabel(it) : count + " items"}</span>
              </div>
            {/if}
            {#if choosingComparison && previews.compareIndex === null}
              <div class="comparison-choice"><span>Second image in this set</span><Select aria-label="Choose second image" placeholder="Choose an image…" bind:value={comparisonChoice} options={previews.set.items.flatMap((candidate,i) => candidate.kind === 'image' && i !== previews.index ? [{value:String(i),label:candidate.title}] : [])} /><Button size="sm" disabled={comparisonChoice === ""} onclick={() => { previews.compare(Number(comparisonChoice)); choosingComparison = false; }}>Open comparison</Button></div>
            {/if}
            <div class="content-shell">
              {#if detail && previews.thumbnails && !focusMode}<PreviewThumbnails />{/if}
              <div class="content">
              {#if previews.compareIndex !== null}
                <PreviewComparison bind:this={comparison} />
              {:else if previews.mode === "grid"}
                <div class="grid-area" bind:this={gridEl}><PreviewGrid /></div>
              {:else if it?.kind === "doc"}
                {#key `${previews.set.id}:${it.name}`}
                  <PreviewDoc index={previews.index} enhanced initialView={previews.views[it.name]} onviewchange={saveView(previews.set.id, it.name)} bind:this={docViewer} />
                {/key}
              {:else if it}
                {#key `${previews.set.id}:${previews.index}`}
                  {#await previews.full(previews.index)}{@render itemNavigation()}<span class="faint" role="status">Loading image…</span>{:then src}<PreviewImage {src} navigation={itemNavigation} title={it.title} initial={previews.views[it.name]?.image} onchange={saveImageView(previews.set.id, it.name)} picked={previews.picks.includes(previews.index)} bind:this={imageViewer} />{:catch}{@render itemNavigation()}<Notice>The image is unavailable or could not be displayed. Choose another item or reopen this set to retry.</Notice>{/await}
                {/key}
              {/if}
              </div>
            </div>
            {#if it && detail}
              {#if info}
                <section class="file-info" aria-label="File information">
                  <strong>{previewItemLabel(it)} · {it.mime}</strong>
                  <span>{it.source}</span>
                  <span>Snapshot saved {new Date(previews.set.created).toLocaleString()}</span>
                </section>
              {/if}
              <div class="item-source secondary">
                <span title={it.source}>{it.source.split("/").pop() || it.title}</span>
                <Button size="sm" aria-expanded={info} onclick={() => info=!info}>Info</Button>
                <Button size="sm" onclick={() => runAction("copy")}>{copiedPath === it.source ? "Path copied" : "Copy path"}</Button>
                <Button size="sm" aria-label="Open source folder" disabled={openingFolder !== ""} onclick={() => runAction("folder")}>{openingFolder ? "Opening…" : "Open folder"}</Button>
              </div>
              {#if copyError}<Notice>{copyError}</Notice>{/if}
              {#if folderError}<Notice>{folderError}</Notice>{/if}
            {/if}
            {#if previews.reviewing && previews.set.pick && previews.compareIndex === null}
              <div class="pick-controls"><span>{previews.picks.length} picked</span>{#if it?.kind === 'image'}<Button size="sm" aria-pressed={previews.picks.includes(previews.index)} onclick={() => previews.togglePick()}>{previews.picks.includes(previews.index) ? 'Unpick image' : 'Pick image'} <kbd>P</kbd></Button>{/if}</div>
            {:else if previews.set.pick && !previews.reviewing}<p class="history-note">Saved picks are shown for reference. Resume an unfinished review to change or submit them.</p>{/if}
          {:else}
            <p class="empty">Choose a saved preview, or publish images and documents with <code>hive preview</code>.</p>
          {/if}
        </section>
      {/if}
      {#if previews.error}<Notice>{previews.error}</Notice>{/if}
      {#if !inViewer}
        <footer>Arrows to choose · Enter to open {#if reopen} · Reopen with <kbd>{reopen}</kbd>{/if}</footer>
      {/if}
    </div>
  </Dialog>
  {#if shortcutsOpen}
    <PreviewShortcuts actions={currentActions} {hints} onclose={closeShortcuts}/>
  {/if}
{/if}

<style>
  .preview-browser { display:flex;flex-direction:column;gap:var(--sp-5);min-height:0;flex:1; }
  .library-screen { display:flex;flex-direction:column;gap:var(--sp-5);min-height:0;flex:1; }
  .library-screen[hidden] { display:none; }
  .viewer { display:flex;flex-direction:column;gap:var(--sp-4);min-width:0;min-height:0;flex:1;padding:var(--sp-1); }
  .viewer:focus-visible { outline:2px solid var(--accent);outline-offset:1px; }
  .poll-error { display:flex;align-items:center;gap:var(--sp-4);flex-wrap:wrap; }
  .incoming,.reviews { flex-shrink:0;display:flex;align-items:center;justify-content:space-between;gap:var(--sp-4);flex-wrap:wrap;padding:var(--sp-4) var(--sp-5);border:1px solid var(--border-soft);border-radius:var(--r-md);background:var(--bg-raised);font-size:var(--fs-sm); }
  .incoming strong { font-weight:550;overflow-wrap:anywhere; }
  .reviews { justify-content:flex-start;max-height:25vh;overflow:auto; }
  .reviews > span { color:var(--text-dim); }
  .position { margin-left:auto;text-align:right; }
  .position,.pick-controls,.history-note { color:var(--text-dim);font-size:var(--fs-xs); }
  .item-controls,.pick-controls { flex-shrink:0;display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap; }
  .content-shell { display:flex;gap:var(--sp-5);flex:1;min-width:0;min-height:0; }
  .comparison-choice { display:flex;align-items:center;gap:var(--sp-4);flex-wrap:wrap;font-size:var(--fs-sm); }
  .comparison-choice :global(.select-control) { max-width:100%; }
  .content { min-width:0;display:flex;flex-direction:column;min-height:0;flex:1;overflow:hidden; }
  .content :global(.md) { max-height:none;flex:1; }
  .grid-area { min-height:0;overflow-y:auto; }
  .faint { color:var(--text-faint); }
  .item-source { display:flex;align-items:center;gap:var(--sp-4);flex-shrink:0;min-width:0;color:var(--text-dim);font-size:var(--fs-xs); }
  .item-source > span { flex:1;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;user-select:text; }
  :global(.box:has(> .preview-browser)) { padding:var(--sp-7); }
  :global(.box:has(> .preview-browser) > header) { margin-bottom:var(--sp-5); padding-bottom:var(--sp-4); border-bottom:1px solid var(--border-soft); }
  :global(.box:has(> .preview-browser) .escape) { display:none; }
  .preview-heading,.window-tools,.item-bar { display:flex;min-width:0;align-items:center;gap:var(--sp-4); }
  .preview-heading { flex:1; }
  .preview-heading h2 { font-size:var(--fs-dialog-title);font-weight:550;margin:0;min-width:0;white-space:nowrap;overflow:hidden;text-overflow:ellipsis; }
  .window-tools { margin-left:auto;gap:var(--sp-3);flex-shrink:0; }
  .position { margin:0;font-family:var(--mono);color:var(--accent);white-space:nowrap; }
  .summary,footer { font-size:var(--fs-xs);color:var(--text-dim); }
  .summary { margin-left:auto; }
  .item-bar { flex-wrap:wrap; }
  .item-controls { gap:var(--sp-2);flex-shrink:1; }
  .file-info { display:grid;gap:var(--sp-2);font:var(--fs-xs) var(--mono);color:var(--text-dim);background:var(--bg-raised);padding:var(--sp-4);border-radius:var(--r-md);max-height:22vh;overflow:auto;overflow-wrap:anywhere;user-select:text; }
  .file-info strong {color:var(--text)}
  .history-note {margin:0}
  .focused .item-source,.focused .item-bar,.focused .item-controls,.focused :global(.image-tools),.focused :global(.doc-toolbar) { display:none; }
  .window-tools :global(.compact-only) { display:none; }
  @media(max-width:920px),(max-height:540px) {
    :global(.box:has(> .preview-browser)) { padding:var(--sp-4);overflow-y:auto; }
    :global(.box:has(> .preview-browser) > header) { margin-bottom:var(--sp-3);padding-bottom:var(--sp-3); }
    .preview-heading,.window-tools { gap:var(--sp-2); }
    .preview-heading h2 { font-size:var(--fs-sm); }
    .window-tools :global(.compact-only) { display:inline-flex; }
    .window-tools,.preview-heading.more {flex-wrap:wrap}
    .preview-heading.more .window-tools {flex-basis:100%}
    .preview-heading:not(.more) :global(.secondary),.preview-browser:not(.more) :global(.secondary),.summary {display:none}
    .content-shell {min-height:calc(120px * var(--ui-scale))}
    .preview-browser,.viewer {gap:var(--sp-3)}
    .item-source {flex-wrap:wrap}
    .item-source>span {flex-basis:100%}

  }
  @media(max-width:750px) {
    .content-shell {flex-direction:column}
    .item-bar:empty {display:none}
    footer {display:none}
  }
  @media(max-width:560px) {
    .preview-heading {flex-wrap:wrap}
    .preview-heading h2 {max-width:24vw;}
    .item-controls {flex-wrap:wrap}
  }
</style>
