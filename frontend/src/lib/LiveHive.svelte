<script lang="ts">
  // The live hive behind the terminals (lib/hive): a node for each running
  // session and light in its cables. The scene is drawn when the layout
  // changes, the light every frame at the level's rate; nothing is drawn
  // while the window is hidden, and Off or Reduce motion draws one still
  // frame per change.
  import { onMount } from "svelte";
  import hubUrl from "../assets/hive/hub-v2.png";
  import nodeUrl from "../assets/hive/worker-v2.png";
  import connectorLeftUrl from "../assets/hive/connector-left.png";
  import connectorRightUrl from "../assets/hive/connector-right.png";
  import logoUrl from "../assets/hive/wordmark-hub.png";
  import wordUrl from "../assets/hive/wordmark.svg";
  import type { WordmarkStyle } from "./hive/wordmark";
  import { fit, type Fit } from "./hive/layout";
  import { Hive, type Level, type Session } from "./hive/sim";
  import { HiveRenderer, type Sprites } from "./hive/render";
  import { onPulse, onSessions, sessions } from "./pulses";
  import { settings } from "./settings.svelte";

  let { level, names, logo, heartbeat, wordmark = "current", paused = false }: { wordmark?: WordmarkStyle; level: Level; names: boolean; logo: boolean; heartbeat: boolean; paused?: boolean } = $props();
  let scene: HTMLCanvasElement | undefined = $state();
  let light: HTMLCanvasElement | undefined = $state();
  let wake = () => {};

  $effect(() => { void level; void names; void logo; void heartbeat; void wordmark; void paused; wake(); });

  const base = (p: string) => p.replace(/\/+$/, "").split("/").pop() ?? "";
  const current = (): Session[] => sessions().map((s) => ({ ...s, project: base(s.project) }));
  const load = (src: string) => new Promise<HTMLImageElement>((ok, fail) => { const i = new Image(); i.onload = () => ok(i); i.onerror = fail; i.src = src; });

  onMount(() => {
    let r: HiveRenderer | null = null, frame = 0, last = 0, nextAt = 0, w = 1, h = 1, dirty = true, alive = true, wasAnimating = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const hive = new Hive();
    let f: Fit = { k: 1, cx: 0, cy: 0 };
    const reduced = () => document.documentElement.dataset.motion === "reduce";
    let incoming = current();
    hive.sync(incoming);
    const target = () => fit(hive.nodes.map((n) => n.slot), w, h);
    const look = () => ({ names, logo, wordmark });

    function resize() {
      const box = scene!.getBoundingClientRect();
      w = Math.max(1, box.width); h = Math.max(1, box.height);
      r?.resize(w, h, Math.min(window.devicePixelRatio || 1, 2));
      f = target(); dirty = true;
    }
    function still() {
      if (!r || document.hidden || paused) { dirty = true; return; }
      hive.sync(incoming); hive.step(0); f = target();
      drawScene(); r.drawLight(hive, f, look(), performance.now());
    }
    function drawScene() { r!.drawScene(hive, f, look()); }
    function tick(now: number) {
      frame = 0;
      if (!r || document.hidden || paused || hive.still) return;

      if (!last) nextAt = now;
      const dt = Math.min(0.18, (now - (last || now)) / 1000);
      last = now;
      const before = hive.nodes.length;
      let moved = hive.step(dt);
      // A departing node holds its socket until it finishes sinking.
      if (hive.overflow && hive.nodes.length < before) hive.sync(incoming);
      const to = target(), e = Math.min(1, dt * 4);
      if (Math.abs(to.k - f.k) > 1e-4 || Math.abs(to.cx - f.cx) > 0.3 || Math.abs(to.cy - f.cy) > 0.3) {
        f = { k: f.k + (to.k - f.k) * e, cx: f.cx + (to.cx - f.cx) * e, cy: f.cy + (to.cy - f.cy) * e };
        moved = true;
      }
      const drawn = moved || dirty;
      if (drawn) { drawScene(); dirty = false; }
      // Light only while something moves, and once more as it stops.
      const animating = hive.animating;
      if (animating || wasAnimating || drawn) r.drawLight(hive, f, look(), now);
      wasAnimating = animating;

      // Sleep between the chosen animation frames instead of checking at the
      // monitor's refresh rate (often 60–144 Hz). rAF still aligns each draw
      // with display refresh; leave a small allowance for that alignment.
      // Advance an absolute deadline so drawing time and timer jitter do not
      // accumulate into a slower animation. Never catch up with a burst.
      nextAt = Math.max(nextAt + 1000 / hive.fps, now);
      const delay = Math.max(0, nextAt - performance.now() - 2);
      timer = setTimeout(() => {
        timer = undefined;
        if (alive && !document.hidden && !paused && !hive.still) frame = requestAnimationFrame(tick);
      }, delay);
    }
    function cancelFrame() {
      if (frame) cancelAnimationFrame(frame);
      clearTimeout(timer); timer = undefined; frame = 0;
    }
    wake = () => {
      hive.level = reduced() ? "off" : level;
      hive.heartbeat = heartbeat;
      dirty = true; wasAnimating = true;
      if (document.hidden || paused) { cancelFrame(); return; }
      if (hive.still) { cancelFrame(); still(); return; }
      if (!frame && timer === undefined && !document.hidden && r) { last = 0; frame = requestAnimationFrame(tick); }
    };

    const ro = new ResizeObserver(() => { resize(); if (hive.still) still(); });
    ro.observe(scene!);
    const offPulse = onPulse((p) => { if (!paused && !document.hidden) hive.apply(p); });
    const offSessions = onSessions(() => {
      incoming = current();
      // A token update can follow the inbox before the next animation frame.
      // Route it using the new membership, including sessions beyond the hub.
      if (hive.sync(incoming)) {
        dirty = true;
        if (hive.still) still();
      }
    });
    const offSettings = settings.onChange(() => { r?.readColours(); wake(); });
    const visible = () => { cancelFrame(); if (!document.hidden) wake(); };
    document.addEventListener("visibilitychange", visible);
    const mo = new MutationObserver(() => { r?.readColours(); wake(); });
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ["data-motion", "data-theme"] });

    Promise.all([load(hubUrl), load(nodeUrl), load(logoUrl), load(connectorLeftUrl), load(connectorRightUrl), load(wordUrl).catch(() => undefined)]).then(([hub, node, logoImg, connectorLeft, connectorRight, word]) => {
      if (!alive) return;
      const sprites: Sprites = { hub, node, logo: logoImg, connectorLeft, connectorRight, word };
      r = new HiveRenderer(scene!, light!, sprites);
      resize(); wake();
    }).catch(() => { /* the backdrop stays the terminal's own colour */ });

    return () => {
      alive = false; ro.disconnect(); mo.disconnect(); offPulse(); offSessions(); offSettings();
      document.removeEventListener("visibilitychange", visible);
      cancelFrame();
      wake = () => {};
    };
  });
</script>

<canvas class="scene" bind:this={scene} aria-hidden="true"></canvas>
<canvas bind:this={light} aria-hidden="true"></canvas>

<style>
  canvas { position: absolute; inset: 0; width: 100%; height: 100%; pointer-events: none; filter: var(--term-art-filter); }
</style>
