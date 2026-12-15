<script lang="ts">
  import { tick, untrack, type Snippet } from "svelte";
  import Button from "./ui/Button.svelte";
  import Notice from "./ui/Notice.svelte";
  import { camera, cameraAtScroll, fittedCamera, incrementalZoom, metrics, scrollFor, zoomAtPoint, type ImageCamera } from "./preview-view";
  let { src, title, picked = false, initial, onchange, navigation }: { src: string; title: string; picked?: boolean; initial?: ImageCamera; navigation?: Snippet; onchange?: (view: ImageCamera) => void } = $props();
  let canvas: HTMLDivElement | undefined = $state();
  let width = $state(0), height = $state(0);
  let naturalWidth = $state(0), naturalHeight = $state(0);
  let view = $state(camera(untrack(() => initial)));
  const imageSize = $derived({ width: naturalWidth, height: naturalHeight });
  const viewport = $derived({ width, height });
  const measured = $derived(metrics(imageSize, viewport, view));
  const scale = $derived(measured.scale);
  const canPan = $derived(measured.width > width + 1 || measured.height > height + 1);
  let dragging = $state(false);
  let failed = $state(false);
  let drag: { id: number; x: number; y: number; left: number; top: number } | null = null;
  let expectedScroll: { x: number; y: number } | null = null;
  let revision = 0;

  function loaded(e: Event) {
    const img = e.currentTarget as HTMLImageElement;
    naturalWidth = img.naturalWidth; naturalHeight = img.naturalHeight;
  }
  // Resizing a window preserves the image-space center. Fit follows the viewport.
  $effect(() => {
    void width; void height; void naturalWidth; void naturalHeight;
    untrack(() => { if (naturalWidth && canvas) void applyCamera(view); });
  });
  export async function applyCamera(next: ImageCamera, emit = false) {
    const mine = ++revision;
    view = camera(next);
    if (emit) onchange?.({ ...view });
    await tick();
    if (mine !== revision || !canvas || !naturalWidth) return;
    const scroll = scrollFor(view, imageSize, viewport);
    canvas.scrollLeft = scroll.x; canvas.scrollTop = scroll.y;
    expectedScroll = { x: canvas.scrollLeft, y: canvas.scrollTop };
  }
  function change(zoom: number) {
    if (!canvas || !naturalWidth) return;
    const center = cameraAtScroll(view, imageSize, viewport, canvas.scrollLeft, canvas.scrollTop);
    void applyCamera(zoom === 0 ? fittedCamera() : { ...center, zoom }, true);
  }
  function adjust(direction: 1 | -1) {
    const next = incrementalZoom(scale, direction);
    if (next !== null) change(next);
  }
  function doubleClick(e: MouseEvent) {
    if (!canvas || !naturalWidth || e.button !== 0) return;
    const rect = canvas.getBoundingClientRect();
    const x = e.clientX - rect.left - canvas.clientLeft;
    const y = e.clientY - rect.top - canvas.clientTop;
    void applyCamera(zoomAtPoint(view, imageSize, viewport, canvas.scrollLeft, canvas.scrollTop, x, y), true);
  }
  function scrolled() {
    if (!canvas || !naturalWidth) return;
    if (expectedScroll && Math.abs(canvas.scrollLeft - expectedScroll.x) < 1 && Math.abs(canvas.scrollTop - expectedScroll.y) < 1) { expectedScroll = null; return; }
    expectedScroll = null;
    view = cameraAtScroll(view, imageSize, viewport, canvas.scrollLeft, canvas.scrollTop);
    onchange?.({ ...view });
  }
  function down(e: PointerEvent) {
    if (e.button !== 0 || !canPan || !canvas) return;
    e.preventDefault(); canvas.focus({ preventScroll: true });
    drag = { id: e.pointerId, x: e.clientX, y: e.clientY, left: canvas.scrollLeft, top: canvas.scrollTop };
    dragging = true; canvas.setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!drag || drag.id !== e.pointerId || !canvas) return;
    canvas.scrollLeft = drag.left + drag.x - e.clientX;
    canvas.scrollTop = drag.top + drag.y - e.clientY;
  }
  function end(e: PointerEvent) {
    if (drag?.id !== e.pointerId) return;
    scrolled();
    drag = null; dragging = false;
    if (canvas?.hasPointerCapture(e.pointerId)) canvas.releasePointerCapture(e.pointerId);
  }
  export function ready(): boolean { return naturalWidth > 0 && !failed; }
  export function focus() { canvas?.focus(); }
  export function action(name: string): boolean {
    if (!ready()) return false;
    if (name === "width") void applyCamera({ zoom: 0, fitWidth: true, x: .5, y: 0 }, true);
    else if (name === "zoomToggle") change(view.zoom === 1 ? 0 : 1);
    else return false;
    return true;
  }
  export function currentCamera(): ImageCamera { return { ...view }; }
  export function key(e: KeyboardEvent): boolean {
    if (e.ctrlKey || e.metaKey || e.altKey || e.isComposing || !naturalWidth) return false;
    if ((e.target as HTMLElement)?.closest("input,textarea,select,[contenteditable=true]")) return false;
    if (e.key === "+" || e.key === "=") adjust(1);
    else if (e.key === "-") adjust(-1);
    else if (e.key === "0") change(0);
    else if (e.key === "1") change(1);
    else if (e.shiftKey && ["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown"].includes(e.key)) {
      if (canvas) {
        canvas.scrollLeft += e.key === "ArrowRight" ? 80 : e.key === "ArrowLeft" ? -80 : 0;
        canvas.scrollTop += e.key === "ArrowDown" ? 80 : e.key === "ArrowUp" ? -80 : 0;
      }
    } else return false;
    e.preventDefault(); e.stopPropagation(); return true;
  }
</script>

<div class="image-viewer">
  <div class="image-tools" role="group" aria-label="Image zoom controls">
    <div class="zoom-step">
    <Button size="sm" aria-label="Zoom out" title="Zoom out (-)" disabled={!naturalWidth || scale <= .05} onclick={() => adjust(-1)}>−</Button>
    <span class="zoom" role="status" aria-label="Image zoom">{Math.round(scale * 100)}%</span>
    <Button size="sm" aria-label="Zoom in" title="Zoom in (+)" disabled={!naturalWidth || scale >= 32} onclick={() => adjust(1)}>+</Button>
    </div><div class="zoom-presets">
    <Button size="sm" aria-pressed={view.zoom === 0 && !view.fitWidth} disabled={!naturalWidth} title="Fit to window (0)" onclick={() => change(0)}>Fit</Button>
    <Button size="sm" aria-pressed={!!view.fitWidth} disabled={!naturalWidth} title="Fit image to width" onclick={() => action("width")}>Fit width</Button>
    <Button size="sm" aria-pressed={view.zoom === 1} disabled={!naturalWidth} title="One image pixel per CSS pixel (1)" onclick={() => change(1)}>Actual size</Button>
    </div>
    {#if naturalWidth}<span class="dimensions" class:optional={!!navigation}>{naturalWidth} × {naturalHeight}</span>{/if}
    {@render navigation?.()}
  </div>
  {#if failed}<Notice>The image could not be decoded. Choose another item or reopen this set to retry.</Notice>{/if}
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
  <div class="image-canvas" class:picked class:pannable={canPan} class:dragging role="region" aria-label="Image canvas" tabindex="0" bind:this={canvas} bind:clientWidth={width} bind:clientHeight={height} onscroll={scrolled} ondblclick={doubleClick} onpointerdown={down} onpointermove={move} onpointerup={end} onpointercancel={end} onlostpointercapture={end}>
    <div class="image-plane" style:width={`${Math.max(width, naturalWidth * scale)}px`} style:height={`${Math.max(height, naturalHeight * scale)}px`}>
      <img {src} alt={title} style:visibility={naturalWidth ? undefined : "hidden"} draggable="false" onload={loaded} onerror={() => failed = true} style:width={naturalWidth ? `${naturalWidth * scale}px` : undefined} style:height={naturalHeight ? `${naturalHeight * scale}px` : undefined} />
    </div>
  </div>
</div>

<style>
  .image-viewer { display:flex;flex-direction:column;gap:var(--sp-4);flex:1;min-height:0;min-width:0; }
  .image-tools { display:flex;align-items:center;gap:var(--sp-3);flex-wrap:wrap;flex-shrink:0; }
  .zoom-step,.zoom-presets { display:flex;align-items:center;gap:var(--sp-2); }
  .zoom-presets { flex-wrap:wrap; }
  .image-tools :global(.btn.sm) { padding-inline:var(--sp-3); }
  .zoom-step :global(button) { min-width:var(--control-h-sm); }
  .zoom-step { border-right:1px solid var(--border-soft);padding-right:var(--sp-3); }
  .zoom-presets :global([aria-pressed=true]) { border-color:var(--accent);background:var(--surface-menu-selected); }
  .zoom { min-width:5ch;text-align:center;color:var(--text);font:var(--fs-xs) var(--mono); }
  .dimensions { margin-left:auto;font-family:var(--mono);color:var(--text-dim);font-size:var(--fs-xs); }
  @media(max-width:500px) {
    .dimensions { order:-1; }
    .zoom-step { order:-2; }
  }
  @media(max-width:1000px) { .dimensions.optional { display:none; } }
  .image-canvas { flex:1;min-height:0;min-width:0;overflow:auto;overscroll-behavior:contain;touch-action:none;background:var(--bg);border:1px solid var(--border-soft);border-radius:var(--r-lg); }
  .image-canvas.pannable { cursor:grab; }
  .image-canvas.dragging { cursor:grabbing; }
  .image-canvas.picked { border-color:var(--ok); }
  .image-canvas:focus-visible { outline:2px solid var(--accent);outline-offset:-2px; }
  .image-plane { display:flex;align-items:center;justify-content:center; }
  img { display:block;max-width:none;max-height:none;flex-shrink:0;user-select:none; }
</style>
