<script lang="ts">
  import { onMount } from "svelte";
  import { onPulse } from "./pulses";
  import { settings } from "./settings.svelte";
  import type { View } from "./nav.svelte";
  import WorkspaceMotion from "./WorkspaceMotion.svelte";
  import activityMask from "../assets/workspace/commands-mask.svg?url";
  const artwork = import.meta.glob("../assets/workspace/*-v{2,3,4}.png", { eager: true, query: "?url", import: "default" }) as Record<string, string>;

  let { view, paused = false }: { view: View; paused?: boolean } = $props();
  let visible = $state(true), reduced = $state(false), onscreen = $state(true);
  let root: HTMLDivElement | undefined = $state();
  let signal: HTMLImageElement | undefined = $state();
  let animation: Animation | undefined;
  const mode = $derived(settings.get<string>("ui.workspace_background", "live"));
  const running = $derived(visible && onscreen && !reduced && !paused && mode === "live");
  const src = $derived(artwork[`../assets/workspace/${view}-v4.png`] ?? artwork[`../assets/workspace/${view}-v3.png`] ?? artwork[`../assets/workspace/${view}-v2.png`] ?? artwork["../assets/workspace/overview-v2.png"]);

  $effect(() => { if (!running) animation?.cancel(); });
  $effect(() => { void view; animation?.cancel(); });
  $effect(() => {
    if (!root) return;
    const observer = new IntersectionObserver(entries => { onscreen = entries[0].isIntersecting; });
    observer.observe(root);
    return () => observer.disconnect();
  });
  onMount(() => {
    const sync = () => { visible = !document.hidden; reduced = document.documentElement.dataset.motion === "reduce"; };
    sync();
    const observer = new MutationObserver(sync);
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-motion"] });
    document.addEventListener("visibilitychange", sync);
    const off = onPulse(p => {
      if (!running || !signal || animation?.playState === "running" || (p.kind === "wait" && !p.on)) return;
      animation = signal.animate([
        { opacity: 0 }, { opacity: .3, offset: .3 }, { opacity: 0 },
      ], { duration: 2400, easing: "ease-in-out" });
    });
    return () => { off(); observer.disconnect(); document.removeEventListener("visibilitychange", sync); animation?.cancel(); };
  });
</script>

<!-- Reuse one decoded image for the resting surface and local reflections.
     Motion uses opacity and clipped scans, without a JavaScript frame loop. -->
{#if mode !== "off"}
<div class="atmosphere" class:running class:cutout={view === "commands"} style:mask-image={view === "commands" ? `url("${activityMask}")` : undefined} style:-webkit-mask-image={view === "commands" ? `url("${activityMask}")` : undefined} bind:this={root} aria-hidden="true" data-artwork={view}>
  <img class="artwork beacon" {src} alt="" width="1536" height="1024" decoding="async" draggable="false" />
  <img class="artwork signal" {src} alt="" width="1536" height="1024" decoding="async" draggable="false" bind:this={signal} />
  {#if running}{#key view}<WorkspaceMotion {view} {src} />{/key}{/if}
</div>
{/if}

<style>
  .atmosphere { position: absolute; inset: 0; overflow: hidden; pointer-events: none; contain: strict; }
  /* Mask the entire scene so pulses and scans cannot bring the backdrop back. */
  .cutout { -webkit-mask-position: center; mask-position: center; -webkit-mask-size: contain; mask-size: contain; -webkit-mask-repeat: no-repeat; mask-repeat: no-repeat; }
  .artwork { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: contain; display: block; filter: brightness(.72) contrast(1.2); }
  .beacon { opacity: .9; }
  .signal { opacity: 0; filter: brightness(.95) contrast(1.15); }
  .running .beacon { animation: breathe 10s ease-in-out infinite; }
  @keyframes breathe { 0%, 100% { opacity: .86; } 50% { opacity: 1; } }
</style>
