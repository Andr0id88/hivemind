<script lang="ts">
  import { onMount, tick } from "svelte";
  import type { TerminalPaste } from "./terminal-paste.svelte";
  import { terminals } from "./terminals.svelte";
  import Button from "./ui/Button.svelte";
  import Dialog from "./ui/Dialog.svelte";
  import PreviewImage from "./PreviewImage.svelte";

  import PreviewShortcuts from "./PreviewShortcuts.svelte";
  import { previewActions, previewDispatcher } from "./keys/preview";

  const dispatch = previewDispatcher();
  const actions = $derived(previewActions(["help", "width", "zoomToggle", "first", "last"]));
  let help = $state(false);
  let { paste }: { paste: TerminalPaste } = $props();
  let viewer: PreviewImage | undefined = $state();
  const images = $derived(paste.images);
  const current = $derived(paste.inspecting);
  const index = $derived(current ? images.indexOf(current) : -1);

  onMount(() => {
    // The active tab can change or disappear before the keyed strip unmounts.
    const owner = paste;
    return () => { owner.inspecting = null; };
  });

  // Switching images replaces the focused zoom controls. Restore focus
  // before a nested dialog can record the page body as its opener.
  $effect(() => {
    const image = current;
    dispatch.reset();
    if (!image) { help = false; return; }
    void tick().then(() => {
      if (current === image && !help && document.activeElement === document.body) viewer?.focus();
    });
  });

  function close() {
    paste.inspecting = null;
    void tick().then(() => { if (terminals.paste === paste) terminals.focusActive(); });
  }
  function step(delta: number) {
    paste.inspecting = images[(index + delta + images.length) % images.length];
  }
  function action(name: string) {
    if (name === "help") help = true;
    else if (name === "first") paste.inspecting = images[0];
    else if (name === "last") paste.inspecting = images[images.length-1];
    else viewer?.action(name);
  }
  function key(e: KeyboardEvent) {
    if (dispatch.handle(e, actions, action)) return true;
    if (viewer?.key(e)) return true;
    if (e.altKey || e.ctrlKey || e.metaKey || e.isComposing) return false;
    if (e.key === "ArrowLeft") step(-1);
    else if (e.key === "ArrowRight") step(1);
    else return false;
    e.preventDefault();
    return true;
  }
</script>

<div class="chips" role="group" aria-label="Images pasted into this prompt">
  <div class="strip">
    {#each images as image, i (image)}
      <button class="chip" aria-label="Inspect image {i + 1}: {image.name}" title={image.path}
        onclick={() => paste.inspecting = image}>
        <img src={image.url} alt="" draggable="false" /><span>{image.name}</span>
      </button>
    {/each}
  </div>
  <span class="note">Saved for 24 hours</span>
  <Button size="sm" variant="ghost" title="Hide previews and keep paths in the prompt" aria-label="Hide pasted images"
    onclick={() => { paste.clear(); close(); }}>Hide</Button>
</div>

{#if current}
  <Dialog title="Pasted images" centered width="min(2400px, 95vw)" height="94dvh"
    restoreFocus={false} onclose={close} onkey={key}>
    {#key current}
      <PreviewImage src={current.url} title={current.name} bind:this={viewer} />
    {/key}
    <div class="controls">
      {#if images.length > 1}
        <Button size="sm" aria-label="Previous image" onclick={() => step(-1)}>←</Button>
        <span>{index + 1} / {images.length}</span>
        <Button size="sm" aria-label="Next image" onclick={() => step(1)}>→</Button>
      {/if}
      <span class="name" title={current.path}>{current.name}</span>
      <Button size="sm" onclick={() => help=true}>Shortcuts</Button>
      <Button size="sm" onclick={close}>Back to prompt</Button>
    </div>
  </Dialog>
  {#if help}
    <PreviewShortcuts {actions} hints={[["Zoom", "+ / −"], ["Fit or actual size", "0 / 1"], ["Pan", "Shift + arrows"], ["Previous or next", "← / →"], ["Return to prompt", "Esc"]]} onclose={()=>help=false}/>
  {/if}
{/if}

<style>
  .chips, .strip, .chip, .controls { display:flex; gap:var(--sp-3); align-items:center; min-width:0; }
  .chips { background:var(--bg-sidebar); border-bottom:1px solid var(--border-soft); padding:var(--sp-1) var(--sp-4); font-size:var(--fs-xs); }
  .strip { flex:1; overflow-x:auto; padding:var(--sp-2); }
  .chip { flex:none; max-width:min(30ch,100%); background:var(--bg-raised); color:var(--text-dim); border:1px solid var(--border-soft); border-radius:var(--r-md); padding:var(--sp-1) var(--sp-3) var(--sp-1) var(--sp-1); font:var(--fs-xs) var(--mono); cursor:zoom-in; }
  .chip:hover { color:var(--text); border-color:var(--accent); }
  .chip:focus-visible { outline:2px solid var(--accent); outline-offset:1px; }
  .chip img { width:calc(42px * var(--ui-scale)); height:calc(30px * var(--ui-scale)); object-fit:contain; border-radius:var(--r-sm); background:var(--bg); }
  .chip span, .name { overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
  .name { flex:1; text-align:center; }
  .note { color:var(--text-faint); }
  .controls { flex-wrap:wrap; padding-top:var(--sp-5); color:var(--text-dim); font-size:var(--fs-sm); }
  @media (max-width:700px) {
    .note { display:none; }
    .name { order:-1; flex-basis:100%; text-align:left; }
  }
</style>
