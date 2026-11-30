<script lang="ts">
  // Your image (Background "image"): a preview, choosing one, removing it.
  import Button from "./ui/Button.svelte";
  import { settings } from "./settings.svelte";
  import { terminalWallpaper } from "./wallpaper.svelte";
  import { errText } from "./api/rpc";

  let { id, disabled = false }: { id: string; disabled?: boolean } = $props();
  let input: HTMLInputElement;
  let busy = $state(false);
  let error = $state("");
  const chosen = $derived(!!settings.get("terminal.wallpaper_image", ""));

  async function choose(e: Event) {
    const el = e.target as HTMLInputElement;
    const file = el.files?.[0];
    if (!file) return;
    busy = true; error = "";
    try { await terminalWallpaper.choose(file); }
    catch (e) { error = errText(e); }
    finally { busy = false; el.value = ""; }
  }

  async function remove() {
    busy = true; error = "";
    try { await settings.reset("terminal.wallpaper_image"); }
    finally { busy = false; }
  }
</script>

<div class="wallpaper">
  {#if terminalWallpaper.src}
    <img src={terminalWallpaper.src} alt="Your terminal background" onerror={() => terminalWallpaper.failed()} />
  {:else}
    <div class="empty">No image chosen</div>
  {/if}
  <div class="actions">
    <input bind:this={input} type="file" accept="image/png,image/jpeg,image/gif,image/webp" tabindex="-1" hidden onchange={choose} />
    <Button {id} size="sm" aria-label="Choose background image" disabled={disabled || busy} onclick={() => input.click()}>{busy ? "Saving…" : chosen ? "Choose another…" : "Choose image…"}</Button>
    <Button size="sm" disabled={disabled || busy || !chosen} onclick={remove}>Remove image</Button>
  </div>
  {#if error || terminalWallpaper.error}<p class="error" role="alert">{error || terminalWallpaper.error}</p>{/if}
</div>

<style>
  .wallpaper { display: flex; flex-direction: column; gap: var(--sp-3); width: calc(var(--sp-20) * 6); max-width: 100%; }
  img, .empty { display: block; width: 100%; aspect-ratio: 16 / 9; object-fit: cover; border: 1px solid var(--border-soft); border-radius: var(--r-md); }
  .empty { display: grid; place-items: center; background: var(--bg-raised); color: var(--text-faint); font-size: var(--fs-xs); }
  .actions { display: flex; flex-wrap: wrap; gap: var(--sp-3); }
  .error { margin: 0; color: var(--error); font-size: var(--fs-xs); }
</style>
