// Draws the live hive on two canvases: the scene (cables, hub, nodes,
// logo), drawn again only when the layout changes, and the light over it,
// every frame. A third, unseen canvas holds the hub's and the nodes'
// outlines: light in a cable behind them is wiped there.
import { WORDMARK_BOX, WORDMARK_CROP, HUB_CROP, NODE_CROP, HUB_OUTLINE, NODE_OUTLINE, NODE_RISE, SCREEN, SLOTS, cut, lengthOf, nodeConnector, hubConnector, raisedTube, toScreen, tubes, type Fit, type Pt } from "./layout.ts";
import { metalExposure } from "./material.ts";
import { paintReflection } from "./reflection.ts";
import { LEVELS, type Hive, type HiveNode } from "./sim.ts";
import { busy, screenMotion } from "./screen.ts";
import { AGENTS } from "../agents.ts";
import { GlassWordmark, GLASS_FACE, type WordmarkStyle } from "./wordmark";

export interface Sprites { hub: HTMLImageElement; node: HTMLImageElement; logo: HTMLImageElement; connectorLeft: HTMLImageElement; connectorRight: HTMLImageElement; word?: HTMLImageElement }
export interface Look { names: boolean; logo: boolean; wordmark?: WordmarkStyle }

const ease = (t: number) => 1 - Math.pow(1 - Math.min(1, Math.max(0, t)), 3);
const short = (p: string) => { const chars = Array.from(p); return chars.length > 10 ? chars.slice(0, 9).join("") + "…" : p; };
const MATRIX = "01<>/{}[]:;=+λ";

// Shade the metal once, retaining the original alpha and glass exposure.
// Sharing these cached surfaces avoids recolouring large sprites every frame.
const metalCache = new WeakMap<HTMLImageElement, Map<number, HTMLCanvasElement>>();
export function blackMetal(image: HTMLImageElement, depth: number, glass: Pt[] = []) {
  const existing = metalCache.get(image)?.get(depth);
  if (existing) return existing;
  const canvas = document.createElement("canvas");
  canvas.width = image.width; canvas.height = image.height;
  const ctx = canvas.getContext("2d")!;
  ctx.drawImage(image, 0, 0);
  const pixels = ctx.getImageData(0, 0, canvas.width, canvas.height);
  const data = pixels.data;
  const exposure = Float32Array.from({ length: 256 }, (_, peak) => metalExposure(peak, depth));
  for (let i = 0; i < data.length; i += 4) {
    if (!data[i + 3]) continue;
    const gain = exposure[Math.max(data[i], data[i + 1], data[i + 2])];
    data[i] *= gain; data[i + 1] *= gain; data[i + 2] *= gain;
  }
  ctx.putImageData(pixels, 0, 0);
  if (glass.length) {
    ctx.save(); ctx.beginPath();
    glass.forEach(([x, y], i) => i ? ctx.lineTo(x, y) : ctx.moveTo(x, y));
    ctx.closePath(); ctx.clip();
    ctx.clearRect(0, 0, canvas.width, canvas.height); ctx.drawImage(image, 0, 0); ctx.restore();
  }
  if (!metalCache.has(image)) metalCache.set(image, new Map());
  metalCache.get(image)!.set(depth, canvas);
  return canvas;
}

export class HiveRenderer {
  private S: CanvasRenderingContext2D;
  private L: CanvasRenderingContext2D;
  private O: CanvasRenderingContext2D;
  private occ = document.createElement("canvas");
  private shineCanvas = document.createElement("canvas");
  private wordmark = document.createElement("canvas");
  private wordmarkLight = document.createElement("canvas");
  private scene: HTMLCanvasElement;
  private light: HTMLCanvasElement;
  private sprites: Sprites;
  private metal!: Record<"hub" | "node" | "connectorLeft" | "connectorRight", HTMLCanvasElement>;
  private w = 1;
  private h = 1;
  private dpr = 1;
  private c: Record<string, string> = {};
  private rubber: [number, string, number][] = [];
  private coreBands: HTMLCanvasElement[] = [];
  private glassWordmark: GlassWordmark | null = null;

  constructor(scene: HTMLCanvasElement, light: HTMLCanvasElement, sprites: Sprites) {
    this.scene = scene; this.light = light; this.sprites = sprites;
    this.S = scene.getContext("2d")!; this.L = light.getContext("2d")!; this.O = this.occ.getContext("2d")!;
    this.prepareWordmark();
    this.readColours();
    this.shineCanvas.width = 520; this.shineCanvas.height = 106;
  }

  // Cache the artwork at four times its display size. Only the
  // miniature hub's neutral metal is darkened; its blue light and the
  // lettering retain their original colours. Bright bevels remain bright.
  private prepareWordmark() {
    for (const canvas of [this.wordmark, this.wordmarkLight]) { canvas.width = 1024; canvas.height = 208; }
    const C = this.wordmark.getContext("2d")!, E = this.wordmarkLight.getContext("2d")!;
    const height = WORDMARK_CROP[3] / WORDMARK_CROP[2] * 1024;
    C.drawImage(this.sprites.logo, ...WORDMARK_CROP, 0, (208 - height) / 2, 1024, height);
    const pixels = C.getImageData(0, 0, 1024, 208), glow = E.createImageData(1024, 208);
    for (let y = 0; y < 208; y++) for (let x = 0; x < 270; x++) {
      const i = (y * 1024 + x) * 4, p = pixels.data;
      if (!p[i + 3]) continue;
      const blue = p[i + 2] > p[i] * 1.2 && p[i + 2] > p[i + 1] * 1.04;
      if (blue) {
        glow.data[i] = p[i]; glow.data[i + 1] = p[i + 1]; glow.data[i + 2] = p[i + 2];
        glow.data[i + 3] = p[i + 3];
      } else if (x < 197) {
        const gain = metalExposure(Math.max(p[i], p[i + 1], p[i + 2]), 1.3);
        p[i] *= gain; p[i + 1] *= gain; p[i + 2] *= gain;
      }
    }
    C.putImageData(pixels, 0, 0); E.putImageData(glow, 0, 0);
  }

  // The >_ in an agent's colour with its glow, and a project's name: each
  // drawn once per size and colour, then stamped (blurred text every frame
  // is what a software canvas finds slow).
  private stamps = new Map<string, HTMLCanvasElement>();
  private stamp(key: string, w: number, h: number, draw: (x: CanvasRenderingContext2D) => void): HTMLCanvasElement {
    let c = this.stamps.get(key);
    if (!c) {
      if (this.stamps.size > 64) this.stamps.clear();
      c = document.createElement("canvas");
      c.width = Math.max(1, Math.ceil(w * this.dpr)); c.height = Math.max(1, Math.ceil(h * this.dpr));
      const x = c.getContext("2d")!;
      x.scale(this.dpr, this.dpr); draw(x);
      this.stamps.set(key, c);
    }
    return c;
  }

  resize(w: number, h: number, dpr: number) {
    if (this.dpr !== dpr) this.stamps.clear();
    this.w = Math.max(1, w); this.h = Math.max(1, h); this.dpr = dpr;
    for (const c of [this.scene, this.light, this.occ]) { c.width = Math.max(1, Math.round(this.w * dpr)); c.height = Math.max(1, Math.round(this.h * dpr)); }
  }

  /** The theme's colours: read when the theme or the settings change. */
  readColours() {
    this.coreBands = [];
    this.stamps.clear();
    const s = getComputedStyle(this.scene), v = (n: string) => s.getPropertyValue(n).trim();
    const depth = Number(v("--hive-metal-depth")) || 2.25;
    this.metal = {
      hub: blackMetal(this.sprites.hub, depth, [[697, 181], [1030, 329], [1038, 527], [697, 693], [354, 529], [359, 326]]),
      node: blackMetal(this.sprites.node, depth, [[634, 126], [1028, 307], [1038, 512], [634, 657], [288, 511], [294, 307]]),
      connectorLeft: blackMetal(this.sprites.connectorLeft, depth),
      connectorRight: blackMetal(this.sprites.connectorRight, depth),
    };
    this.c = {
      ...Object.fromEntries(AGENTS.map((a) => [a.id, v(`--agent-${a.id}`)])), wait: v("--warn"),
      led: v("--hive-led"), bgCentre: v("--hive-bg-centre"), bgEdge: v("--hive-bg-edge"), vignette: v("--hive-vignette"),
      tubeShadow: v("--hive-tube-shadow"), tube: v("--hive-tube"), tubeLight: v("--hive-tube-light"), tubeShine: v("--hive-tube-shine"),
      backdrop: v("--hive-backdrop"), sheen: v("--hive-sheen"), rain: v("--hive-rain"), rainHead: v("--hive-rain-head"),
      etch: v("--accent"), text: v("--hive-text"), head: v("--hive-head"), shine: v("--hive-shine"),
    };
    this.glassWordmark = this.sprites.word ? new GlassWordmark(this.sprites.word, this.sprites.hub, {etch:this.c.etch,led:this.c.led,rainHead:this.c.rainHead}) : null;
    this.rubber = [3.6, 3.1, 2.6, 2.1, 1.6, 1.1, .6].map((width, i) => [width, v(`--hive-rubber-${i + 1}`), -i * .1]);
  }
  private colour(agent: string) { return (agent && this.c[agent]) || this.c.led; }

  private etched(look: Look) { return look.logo && !!this.glassWordmark && !!look.wordmark && look.wordmark !== "current"; }

  private logoBox(f: Fit) {
    const b = WORDMARK_BOX, [x, y] = toScreen(f, [b.x, b.y]);
    return { x, y, w: b.w * f.k, h: b.h * f.k };
  }

  drawScene(hv: Hive, f: Fit, look: Look) {
    const S = this.S, O = this.O, { w, h, c } = this;
    S.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    // Cover the final device pixel even when layout gives a fractional CSS size.
    // A partially filled edge otherwise accumulates alpha on every redraw.
    S.fillStyle = c.backdrop; S.fillRect(0, 0, Math.ceil(w), Math.ceil(h));
    // A quiet directional reflection in black glass, cached at viewport size.
    // The left reading column stays black; no new animation or blur pass.
    const depth = this.etched(look);
    const glass = this.stamp(`glass:${w}:${h}:${depth}`, w, h, X => {
      paintReflection(X, w, h, depth, c.sheen, c.etch);
    });
    S.drawImage(glass, 0, 0, w, h);
    O.setTransform(this.dpr, 0, 0, this.dpr, 0, 0); O.clearRect(0, 0, w, h);
    // cables under everything, growing out of the hub while their node rises
    for (const n of hv.nodes) {
      const t = ease(n.spawn);
      for (const p of tubes(n.slot)) {
        const route = raisedTube(p, (1 - t) * NODE_RISE);
        const part = cut(route, 0, lengthOf(route) * t);
        if (part.length > 1) this.tube(part, f);
      }
    }
    // the hub and the nodes, back to front, and their outlines for the light
    const items = [{ y: 0, draw: () => this.hub(f, hv) }, ...hv.nodes.map((n) => ({ y: SLOTS[n.slot].node[1], draw: () => this.node(n, f) }))];
    items.sort((a, b) => a.y - b.y).forEach((i) => i.draw());
    if (look.logo && !this.etched(look)) { const b = this.logoBox(f); S.drawImage(this.wordmark, b.x, b.y, b.w, b.h); }

  }

  private tube(part: Pt[], f: Fit) {
    const S = this.S, k = f.k;
    const stroke = (width: number, colour: string, dy: number) => {
      S.strokeStyle = colour; S.lineWidth = width; S.lineJoin = "round"; S.lineCap = "round"; S.beginPath();
      part.forEach((p, i) => { const [x, y] = toScreen(f, p); if (i) S.lineTo(x, y + dy); else S.moveTo(x, y + dy); });
      S.stroke();
    };
    stroke(4.3 * k, this.c.tubeShadow, 0.8 * k);
    for (const [width, rgb, shift] of this.rubber) stroke(width * k, `rgb(${rgb})`, shift * k);
  }
  private hub(f: Fit, hv: Hive) {
    const [x, y] = toScreen(f, [-190, -170]);
    for (const C of [this.S, this.O]) {
      C.save(); C.imageSmoothingQuality = 'high';
      C.drawImage(this.metal.hub, ...HUB_CROP, x, y, 380 * f.k, 295 * f.k); C.restore();
    }
    const outline = HUB_OUTLINE;
    for (const n of hv.nodes) {
      const d = hubConnector(n.slot); if (!d) continue;
      const alpha = ease(n.spawn);
      if (alpha <= 0) continue;
      for (const p of tubes(n.slot)) {
        const segment = cut(p, 0, Math.min(105, lengthOf(p) * alpha));
        this.S.save(); this.S.globalAlpha = alpha; this.S.beginPath();
        outline.forEach((v, i) => { const q = toScreen(f, v); if (i) this.S.lineTo(...q); else this.S.moveTo(...q); });
        this.S.closePath(); this.S.clip(); this.tube(segment, f); this.S.restore();
        this.O.save(); this.O.globalCompositeOperation = 'destination-out'; this.O.globalAlpha = alpha;
        this.O.lineCap = 'round'; this.O.lineWidth = 4.3 * f.k; this.O.beginPath();
        segment.forEach((v, i) => { const q = toScreen(f, v); if (i) this.O.lineTo(...q); else this.O.moveTo(...q); }); this.O.stroke(); this.O.restore();
      }
      for (const C of [this.S, this.O]) {
        C.save(); C.globalAlpha = alpha; C.translate(f.cx, f.cy); C.scale(f.k, f.k); C.transform(...d.matrix);
        C.drawImage(d.right ? this.metal.connectorRight : this.metal.connectorLeft, 0, 0); C.restore();
      }
      // Blend the flexible jacket over the sprite's tail cap, so the joint
      // has continuous rubber shading rather than a visible circular end.
      for (const route of tubes(n.slot)) this.hubJoint(route, f, alpha);
    }
  }

  private hubJoint(route: Pt[], f: Fit, alpha: number) {
    const part = cut(route, 0, Math.min(18, lengthOf(route) * alpha));
    if (part.length < 2) return;
    const start = toScreen(f, part[0]);
    const at = cut(route, 0, 7), end = toScreen(f, at[at.length - 1]);
    const C = this.S, k = f.k;
    C.save(); C.globalAlpha = alpha;
    for (const [width, col, dy] of this.rubber) {
      const g = C.createLinearGradient(...start, ...end); g.addColorStop(0, `rgba(${col},0)`); g.addColorStop(.4, `rgba(${col},.2)`); g.addColorStop(.78, `rgba(${col},1)`); g.addColorStop(1, `rgba(${col},1)`);
      C.strokeStyle = g; C.lineWidth = width * k; C.lineCap = 'round'; C.lineJoin = 'round'; C.beginPath();
      part.forEach((p, i) => { const [x, y] = toScreen(f, p); if (i) C.lineTo(x, y + dy * k); else C.moveTo(x, y + dy * k); }); C.stroke();
    }
    C.restore();
  }

  private node(n: HiveNode, f: Fit) {
    const t = ease(n.spawn), pos = SLOTS[n.slot].node, rise = (1 - t) * NODE_RISE;
    if (t <= 0) return;
    const [x, y] = toScreen(f, [pos[0], pos[1] + rise]);
    for (const ctx of [this.S, this.O]) {
      ctx.save(); ctx.globalAlpha = Math.min(1, t * 1.3);
      ctx.drawImage(this.metal.node, ...NODE_CROP, x - 82 * f.k, y - 111 * f.k, 164 * f.k, 164 * f.k); ctx.restore();
    }
    const dock = nodeConnector(n.slot);
    if (!dock) return;
    for (const p of tubes(n.slot)) {
      const route = raisedTube(p, rise), len = lengthOf(route);
      const moved = cut(route, Math.max(0, len - 75), len * t);
      if (moved.length < 2) continue;
      // The cable lies in front of this face before entering the rendered plug.
      this.S.save(); this.S.globalAlpha = t;
      const shape = NODE_OUTLINE;
      this.S.beginPath(); shape.forEach(([a, b], i) => { const xx = x + a * f.k, yy = y + b * f.k; if (i) this.S.lineTo(xx, yy); else this.S.moveTo(xx, yy); }); this.S.closePath(); this.S.clip();
      this.tube(moved, f); this.S.restore();
      this.O.save(); this.O.globalCompositeOperation = 'destination-out'; this.O.globalAlpha = t;
      this.O.strokeStyle = this.c.tubeShadow; this.O.lineWidth = 4.3 * f.k; this.O.lineCap = 'round'; this.O.beginPath();
      moved.forEach((v, i) => { const q = toScreen(f, v); if (i) this.O.lineTo(...q); else this.O.moveTo(...q); }); this.O.stroke(); this.O.restore();
    }
    for (const ctx of [this.S, this.O]) {
      ctx.save(); ctx.globalAlpha = Math.min(1, t * 1.3); ctx.translate(x, y); ctx.scale(f.k, f.k); ctx.transform(...dock.matrix);
      ctx.drawImage(dock.right ? this.metal.connectorRight : this.metal.connectorLeft, 0, 0); ctx.restore();
    }
  }

  drawLight(hv: Hive, f: Fit, look: Look, now: number) {
    const L = this.L, lv = LEVELS[hv.level], k = f.k, c = this.c;
    L.setTransform(1, 0, 0, 1, 0, 0); L.clearRect(0, 0, this.light.width, this.light.height);
    L.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    L.globalCompositeOperation = "lighter";
    for (const l of hv.lights) {
      const route = tubes(l.slot)[l.tube];
      const seg = cut(route, Math.max(0, l.d - (65 + l.strength * 55)), Math.min(l.len, l.d));
      if (seg.length < 2) continue;
      const pts = seg.map((p) => toScreen(f, p)), [hx, hy] = pts[pts.length - 1], [qx, qy] = pts[0];
      const col = this.colour(l.agent);
      const gr = L.createLinearGradient(qx, qy, hx, hy); gr.addColorStop(0, "transparent"); gr.addColorStop(1, col);
      const path = () => { L.beginPath(); pts.forEach(([x, y], i) => (i ? L.lineTo(x, y) : L.moveTo(x, y))); };
      L.lineCap = "round"; L.lineJoin = "round"; L.strokeStyle = gr;
      L.globalAlpha = lv.glow * 0.18 * lv.halo; L.lineWidth = (6 + 8 * lv.halo) * k; path(); L.stroke();
      L.globalAlpha = lv.glow; L.lineWidth = 1.7 * k; path(); L.stroke();
      L.strokeStyle = c.head; L.lineWidth = 1.2 * k; L.beginPath();
      cut(route, Math.max(0, l.d - 7), Math.min(l.len, l.d)).forEach((p, i) => {
        const q = toScreen(f, p); if (i) L.lineTo(...q); else L.moveTo(...q);
      });
      L.stroke();
    }
    // the hub and the nodes stand in front of the cables
    if (hv.lights.length) {
      L.setTransform(1, 0, 0, 1, 0, 0); L.globalCompositeOperation = "destination-out"; L.globalAlpha = 1;
      L.drawImage(this.occ, 0, 0);
      L.setTransform(this.dpr, 0, 0, this.dpr, 0, 0); L.globalCompositeOperation = "lighter";
    }
    const working = hv.nodes.filter((n) => busy(n.state) && !n.leaving).length;

    // Keep the original digital rain and circuitry alive independently of
    // wordmark placement. The lettering adds light beneath the same threads.
    this.core(hv, f, now, working);
    if (this.etched(look)) this.glassWordmark!.light(L, f, look.wordmark!, now, !hv.still && (hv.heartbeat || working > 0));
    if (hv.overflow > 0) {
      const [ox, oy] = toScreen(f, [0, 222]);
      L.globalCompositeOperation = "source-over"; L.globalAlpha = 0.8; L.fillStyle = c.text;
      L.font = `${14 * k}px monospace`; L.textAlign = "center"; L.textBaseline = "middle"; L.fillText(`+${hv.overflow}`, ox, oy);
      L.globalCompositeOperation = "lighter";
    }
    if (look.logo && !this.etched(look)) {
      const b = this.logoBox(f);
      if (!hv.still && hv.heartbeat) {
        L.globalAlpha = lv.glow * .3 * (.5 - .5 * Math.cos(now * Math.PI / 4000));
        L.drawImage(this.wordmarkLight, b.x, b.y, b.w, b.h);
      }
      if (hv.shine > 0 && lv.shineA > 0) this.shine(b, hv.shine, lv.shineA);
    }
    for (const n of hv.nodes) this.screen(n, f, look, now, lv);
    L.globalCompositeOperation = "source-over"; L.globalAlpha = 1;
  }

  // Cache only the bright engraved pixels. Several overlapping masks let
  // the pulse travel through the circuitry without drawing a circle over it.
  private hubMask: HTMLCanvasElement | null = null;
  private rainCanvas: HTMLCanvasElement | null = null;
  private hubFace(C: CanvasRenderingContext2D) {
    C.beginPath();
    const poly = GLASS_FACE;
    poly.forEach(([x, y], i) => { if (i) C.lineTo(x, y); else C.moveTo(x, y); }); C.closePath();
  }
  private prepareCore() {
    if (this.coreBands.length) return;
    const source = document.createElement('canvas'); source.width = 760; source.height = 590;
    const X = source.getContext('2d')!;
    X.drawImage(this.sprites.hub, ...HUB_CROP, 0, 0, 760, 590);
    const p = X.getImageData(0, 0, 760, 590).data;
    const mask = document.createElement('canvas'); mask.width = 760; mask.height = 590;
    const M = mask.getContext('2d')!, data = M.createImageData(760, 590);
    for (let y = 0; y < 590; y++)for (let x = 0; x < 760; x++) {
      const i = (y * 760 + x) * 4, xx = x / 2 - 190, yy = y / 2 - 170;
      const inside = Math.abs(xx) < 100 && yy > -145 + Math.abs(xx) * .42 && yy < 4 - Math.abs(xx) * .46;
      if (!inside) continue;
      const brightness = Math.max(p[i], p[i + 1], p[i + 2]);
      data.data[i] = 116; data.data[i + 1] = 190; data.data[i + 2] = 246;
      data.data[i + 3] = Math.min(240, Math.max(0, brightness - 92) * 2.1);
    }
    M.putImageData(data, 0, 0); this.hubMask = mask;
    for (let band = 0; band < 5; band++) {
      const c = document.createElement('canvas'); c.width = 760; c.height = 590;
      const C = c.getContext('2d')!, d = C.createImageData(760, 590);
      for (let y = 0; y < 590; y++)for (let x = 0; x < 760; x++) {
        const i = (y * 760 + x) * 4, r = Math.hypot((x - 380) / 207, (y - 210) / 158);
        d.data[i] = 104; d.data[i + 1] = 183; d.data[i + 2] = 247;
        d.data[i + 3] = data.data[i + 3] * Math.exp(-Math.pow((r - band * .25) / .22, 2));
      }
      C.putImageData(d, 0, 0); this.coreBands.push(c);
    }
  }
  private core(hv: Hive, f: Fit, now: number, working: number, etched = false) {
    this.prepareCore();
    const L = this.L, lv = LEVELS[hv.level], moving = !hv.still && (hv.heartbeat || working > 0);
    const time = moving ? now : 1730;
    const [x, y] = toScreen(f, [-190, -170]);
    L.save(); L.globalCompositeOperation = "lighter";
    if (!etched) {
      // Digital rain is below the engraved traces, within the smoked glass.
      if (!this.rainCanvas) { this.rainCanvas = document.createElement('canvas'); this.rainCanvas.width = 760; this.rainCanvas.height = 590; }
      const R = this.rainCanvas.getContext('2d')!; R.setTransform(1, 0, 0, 1, 0, 0); R.clearRect(0, 0, 760, 590);
      R.save(); R.setTransform(2, 0, 0, 2, 380, 340); this.hubFace(R); R.clip();
      const atlas = (colour: string) => this.stamp(`hub-rain|${colour}`, MATRIX.length * 7, 10, ctx => {
        ctx.font = '6px monospace'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.fillStyle = colour;
        Array.from(MATRIX).forEach((glyph, i) => ctx.fillText(glyph, i * 7 + 3.5, 5));
      });
      const rain = atlas(this.c.rain), head = atlas(this.c.rainHead);
      for (let col = 0; col < 27; col++) {
        const xx = -99 + col * 7.6, front = ((time * (.011 + (col % 5) * .0017) + col * 37) % 244) - 163;
        for (let row = 0; row < 12; row++) {
          const yy = front - row * 8, centre = Math.exp(-Math.pow(xx / 24, 2) - Math.pow((yy + 70) / 47, 2));
          // Whole glyphs outside the glass cannot contribute any pixels.
          if (yy + 5 < -146 || yy - 5 > 6) continue;
          const edge = Math.min(1, (105 - Math.abs(xx)) / 15);
          R.globalAlpha = (row === 0 ? .58 : .43) * (1 - row / 12) * (1 - centre * .86) * edge;
          const glyph = (col * 13 + row * 7 + Math.floor(time / 620)) % MATRIX.length;
          R.drawImage(row === 0 ? head : rain, glyph * 7 * this.dpr, 0, 7 * this.dpr, 10 * this.dpr, xx - 3.5, yy - 5, 7, 10);
        }
      }
      R.restore(); R.globalCompositeOperation = 'destination-out'; R.globalAlpha = 1; R.drawImage(this.hubMask!, 0, 0); R.globalCompositeOperation = 'source-over';
      L.globalCompositeOperation = 'lighter'; L.globalAlpha = 1; L.drawImage(this.rainCanvas, x, y, 380 * f.k, 295 * f.k);
    }
    const period = Math.max(2800, Math.min(6000, lv.beat * 1000)), phase = moving ? (time % period) / period : .24;
    const breath = moving ? .5 + .5 * Math.sin(time / 1700) : .5;
    for (let i = 0; i < this.coreBands.length; i++) {
      const p = (phase - i * .045 + 1) % 1;
      const beat = Math.exp(-Math.pow((p - .22) / .075, 2)) + .48 * Math.exp(-Math.pow((p - .43) / .095, 2));
      L.globalAlpha = Math.min(1, lv.glow * (.13 + .07 * breath + (.55 + working * .012) * beat));
      L.drawImage(this.coreBands[i], x, y, 380 * f.k, 295 * f.k);
    }
    L.restore();
  }

  private matrixScreen(n: HiveNode, f: Fit, now: number, lv: (typeof LEVELS)["calm"]) {
    const L = this.L, t = ease(n.spawn), [x, y] = SLOTS[n.slot].node;
    const [sx, sy] = toScreen(f, [x + SCREEN[0], y + (1 - t) * NODE_RISE + SCREEN[1]]);
    const motion = screenMotion(n.state, lv.fps > 0 && !n.leaving);
    const clock = motion.speed ? now * (lv.fps <= 12 ? 0.45 : lv.speed) * motion.speed : 1900 + n.slot * 173;
    const colour = n.state === "permission" ? this.c.wait : this.colour(n.agent);
    // A tiny glyph atlas avoids shaping hundreds of text runs each frame.
    const atlas = (col: string) => this.stamp(`matrix|${col}|${this.dpr}`, MATRIX.length * 7, 12, (ctx) => {
      ctx.font = "8px monospace"; ctx.textAlign = "center"; ctx.textBaseline = "middle"; ctx.fillStyle = col;
      Array.from(MATRIX).forEach((char, i) => ctx.fillText(char, i * 7 + 3.5, 6));
    });
    const trail = atlas(colour), head = atlas(this.c.text);
    L.save(); L.translate(sx, sy); L.scale(f.k, f.k);
    // Follow the inset face of the original sprite, including its perspective.
    L.beginPath();
    [[-44, -17], [0, -36], [45, -17], [45, 17], [0, 36], [-44, 17]].forEach(([a, b], i) => i ? L.lineTo(a, b) : L.moveTo(a, b));
    L.closePath(); L.clip();
    for (let c = 0; c < 10; c++) {
      const xx = -40 + c * 9, front = ((clock * (0.012 + (c % 3) * 0.003) + c * 19 + n.slot * 11) % 113) - 42;
      for (let r = 0; r < 7; r++) {
        const yy = front - r * 9, clearPrompt = Math.abs(yy + 2) < 12 ? 0.13 : 1;
        if (yy + 6 < -36 || yy - 6 > 36) continue;
        L.globalAlpha = t * (r === 0 ? 0.85 : 0.55) * (1 - r / 7) * clearPrompt * motion.opacity;
        const glyph = (c * 11 + r * 3 + n.slot + Math.floor(clock / 510)) % MATRIX.length;
        L.drawImage(r === 0 ? head : trail, glyph * 7 * this.dpr, 0, 7 * this.dpr, 12 * this.dpr, xx - 3.5, yy - 6, 7, 12);
      }
    }
    L.restore();
  }

  private screen(n: HiveNode, f: Fit, look: Look, now: number, lv: (typeof LEVELS)["calm"]) {
    this.matrixScreen(n, f, now, lv);
    const L = this.L, k = f.k, t = ease(n.spawn), [x, y] = SLOTS[n.slot].node;
    const [sx, sy] = toScreen(f, [x + SCREEN[0], y + (1 - t) * NODE_RISE + SCREEN[1]]);
    const col = this.colour(n.agent), project = look.names ? short(n.project) : "";
    const prompt = this.stamp(`prompt|${project}|${col}|${this.c.text}|${this.dpr}`, 120, 40, (ctx) => {
      ctx.textBaseline = "middle";
      ctx.font = "500 12px monospace";
      const measured = ctx.measureText(project).width;
      const size = Math.min(12, 64 / Math.max(1, measured) * 12);
      ctx.font = `500 ${size}px monospace`;
      const width = ctx.measureText(project).width, start = project ? 60 - (width + 34) / 2 : 48;
      ctx.font = "bold 25px monospace"; ctx.fillStyle = col; ctx.shadowColor = col; ctx.shadowBlur = 4 * this.dpr;
      ctx.fillText(">", start, 17);
      ctx.shadowBlur = 0; ctx.font = `500 ${size}px monospace`; ctx.fillStyle = this.c.text;
      ctx.fillText(project, start + 22, 18);
    });
    L.save(); L.translate(sx, sy); L.scale(k, k * 0.85); L.globalCompositeOperation = "source-over";
    L.globalAlpha = t * Math.min(1, 0.90 + n.flash * 0.1);
    L.drawImage(prompt, -60, -20, 120, 40);
    // Cursor sits immediately after the command, while the > stays prominent.
    L.font = "500 12px monospace";
    const width = Math.min(64, L.measureText(project).width);
    const cursor = project ? (width + 34) / 2 - 10 : 8;
    const blink = busy(n.state) && lv.flicker > 0;
    L.globalAlpha = t * (!blink || Math.sin(now / 480 + n.slot * 0.4) > -0.2 ? 0.85 : 0.16);
    L.fillStyle = col; L.fillRect(cursor, 4, 7, 1.4);
    // A waiting/completed worker lights its screen edge, never a halo outside it.
    if (n.state === "permission" || n.flash > 0) {
      const waiting = n.state === "permission";
      L.fillStyle = waiting ? this.c.wait : this.colour(n.flashAgent);
      L.globalAlpha = t * (waiting ? 0.38 + (lv.fps > 0 ? 0.12 * Math.sin(now / 850) : 0) : n.flash * 0.55);
      L.fillRect(-22, 22, 44, 1);
    }
    L.restore(); L.globalCompositeOperation = "lighter";
  }

  private halo(x: number, y: number, r: number, colour: string, a: number) {
    if (a <= 0.01 || r <= 0) return;
    const L = this.L, g = L.createRadialGradient(x, y, 0, x, y, r);
    g.addColorStop(0, colour); g.addColorStop(1, "transparent");
    L.globalAlpha = Math.min(1, a); L.fillStyle = g; L.beginPath(); L.arc(x, y, r, 0, Math.PI * 2); L.fill();
  }

  // A soft band of light across the logo's metal, cut to its shape.
  private shine(b: { x: number; y: number; w: number; h: number }, t: number, strength: number) {
    const lg = this.wordmark, sc = this.shineCanvas, X = sc.getContext("2d")!;
    X.globalCompositeOperation = "source-over"; X.clearRect(0, 0, sc.width, sc.height);
    const x = -60 + (sc.width + 120) * t;
    const g = X.createLinearGradient(x - 70, 0, x + 70, sc.height * 0.5);
    g.addColorStop(0, "transparent"); g.addColorStop(0.5, this.c.shine); g.addColorStop(1, "transparent");
    X.fillStyle = g; X.fillRect(0, 0, sc.width, sc.height);
    X.globalCompositeOperation = "destination-in"; X.drawImage(lg, 0, 0, sc.width, sc.height);
    this.L.globalAlpha = Math.sin(Math.PI * t) * strength * .3;
    this.L.drawImage(sc, b.x, b.y, b.w, b.h);
  }
}
