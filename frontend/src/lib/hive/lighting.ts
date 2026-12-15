// Engraved paths in the source hub image. One side is mirrored about the slit.
import { cut, lengthOf, SLOTS, SCREEN, HUB_CROP, NODE_RISE, type Pt, type Fit } from "./layout.ts";
import { hue, path, spot, ease, type Lighting } from "./materials.ts";
import { busy } from "./screen.ts";
import type { HiveNode } from "./sim.ts";
type Context = CanvasRenderingContext2D;
const traces: Pt[][] = [
  [
    [693, 461],
    [676, 449],
    [676, 400],
    [655, 390],
    [655, 347],
    [621, 330],
    [621, 269],
    [603, 259],
  ],
  [
    [676, 402],
    [676, 303],
    [661, 292],
    [661, 254],
    [645, 245],
  ],
  [
    [676, 422],
    [640, 403],
    [640, 369],
    [615, 355],
    [615, 326],
    [586, 309],
    [586, 278],
  ],
  [
    [675, 460],
    [621, 431],
    [621, 392],
    [590, 375],
    [590, 339],
    [550, 314],
    [550, 288],
  ],
  [
    [656, 446],
    [588, 409],
    [533, 380],
    [494, 360],
    [469, 347],
  ],
  [
    [663, 434],
    [548, 374],
    [518, 346],
    [518, 318],
    [506, 312],
  ],
  [
    [657, 466],
    [568, 427],
    [542, 413],
    [516, 409],
    [473, 390],
    [423, 358],
  ],
  [
    [641, 476],
    [584, 451],
    [548, 451],
    [516, 435],
  ],
  [
    [622, 485],
    [579, 463],
    [526, 463],
    [450, 506],
    [408, 515],
  ],
  [
    [656, 505],
    [592, 539],
    [592, 599],
  ],
  [
    [641, 513],
    [576, 548],
    [569, 588],
    [562, 596],
  ],
  [
    [622, 485],
    [622, 514],
    [565, 544],
    [550, 563],
  ],
  [
    [676, 523],
    [640, 548],
    [640, 603],
  ],
  [
    [676, 534],
    [676, 565],
    [665, 576],
    [665, 621],
    [650, 630],
  ],
];
const routes: Pt[][] = [
  ...traces,
  ...traces.map((a) => a.map(([x, y]): Pt => [1394 - x, y])),
  [
    [697, 522],
    [697, 645],
  ],
  [
    [697, 454],
    [697, 216],
  ],
];
const lengths = new WeakMap<Pt[], number>();
export function travel(
  c: Context,
  ink: Lighting,
  points: Pt[],
  t: number,
  col: string,
  strength: number,
  scale = 1,
  { reverse = false, trace = false } = {}
) {
  if (t < 0 || t > 1.25 || strength < 0.01) return;
  if (!lengths.has(points)) lengths.set(points, lengthOf(points));
  const d = lengths.get(points)!,
    head = t * d;
  const part = (a: number, b: number) =>
    reverse ? cut(points, d - head + a, d - head + b) : cut(points, head - b, head - a);
  // Preserve the long sweep inside the glass, but keep each cable light compact.
  const len = trace ? Math.min(97 * scale, d * 0.62) : Math.min(32 * scale, d * 0.18);
  const body = part(0, len);
  if (body.length < 2) return;
  if (trace) {
    path(c, body, col, 7 * scale, 0.16 * strength);
    for (let i = 0; i < 4; i++)
      path(c, part((len * i) / 4, (len * (i + 1)) / 4), col, (2 - 0.24 * i) * scale, (1 - i * 0.23) * strength);
  } else {
    // Blend from transparent tail to bright head with one continuous stroke.
    const start = body[reverse ? body.length - 1 : 0],
      end = body[reverse ? 0 : body.length - 1];
    c.fillStyle = col;
    const rgb = c.fillStyle;
    const tail = c.createLinearGradient(...start, ...end);
    tail.addColorStop(0, rgb + "00");
    tail.addColorStop(0.44, rgb + "38");
    tail.addColorStop(0.83, rgb + "bd");
    tail.addColorStop(1, col);
    const fade = 1 - Math.max(0, head - d) / len;
    path(c, body, tail, 6 * scale, 0.18 * strength * fade * fade);
    path(c, body, tail, 1.95 * scale, strength * fade * fade);
  }
  const tip = part(0, 6 * scale);
  if (!tip.length) return;
  const [x, y] = reverse ? tip[0] : tip[tip.length - 1];
  spot(c, x, y, 16 * scale, 14 * scale, col, 0.58 * strength);
  path(c, tip, ink.frost, 1.3 * scale, strength);
}
export const gaussian = (v: number, b: number, w: number) => Math.exp(-(((v - b) / w) ** 2));
export function circuitry(c: Context, ink: Lighting, now: number, working: number, burst: number, age: number) {
  const q = working ? now : now * 0.65;
  const breath = (1 + Math.sin(q / 1540)) * 0.5;
  const phase = q % 5400;
  const beat = gaussian(phase, 1800, 380) + 0.4 * gaussian(phase, 2500, 350);
  const power = 0.24 + 0.15 * breath + beat * 0.2 + burst * 0.7;
  c.save();
  c.translate(-190, -170);
  c.scale(380 / HUB_CROP[2], 295 / HUB_CROP[3]);
  c.translate(-HUB_CROP[0], -HUB_CROP[1]);
  spot(c, 697, 465, 315, 294, ink.blue, 0.25 * power);
  for (const [i, route] of routes.entries()) {
    const period = 5100 + (i % 5) * 670;
    const progress = ((q + i * 1127) % period) / 1140;
    const end = route[route.length - 1];
    const glow = gaussian(progress, 1, 0.21) + gaussian(age, 930, 350);
    path(c, route, i % 3 ? ink.ice : ink.blue, 2.25, 0.13 + 0.29 * power);
    spot(c, ...end, 12, 12, ink.ice, 0.24 + 0.25 * breath + 0.4 * glow);
    if (progress < 1.2) travel(c, ink, route, progress, ink.ice, 0.52, 1.7, { trace: true });
    if (age > 0 && age < 1550) travel(c, ink, route, (age - 35 * (i % 6)) / 990, ink.ice, 0.92, 2.35, { trace: true });
  }
  spot(c, 697, 493, 305, 12, ink.ice, 0.55 * power);
  spot(c, 697, 493, 54, 136, ink.blue, 0.88 * power);
  spot(c, 697, 493, 17, 76, ink.ice, power);
  path(
    c,
    [
      [697, 462],
      [697, 520],
    ],
    ink.frost,
    5,
    0.55 + power
  );
  c.restore();
}
export function screen(c: Context, ink: Lighting, n: HiveNode, f: Fit, time: number, name: string) {
  const t = ease(n.spawn);
  const [x, y] = SLOTS[n.slot].node,
    col = hue(n, ink),
    hit = n.flash,
    waiting = n.state === "permission",
    live = busy(n.state);
  c.save();
  c.translate(x + SCREEN[0], y + SCREEN[1] + (1 - t) * NODE_RISE);
  spot(c, 0, 0, 54, 40, col, (waiting ? 0.13 : live ? 0.08 : 0.03) + hit * 0.33);
  c.globalCompositeOperation = "source-over";
  spot(c, 0, 0, 61, 19, ink.casing, 0.84);
  const size = Math.min(17, Math.max(14.5, 12.75 / f.k), 65 / (0.604 * name.length));
  c.font = "600 " + size + 'px "DejaVu Sans Mono",monospace';
  c.textAlign = "left";
  c.textBaseline = "middle";
  const width = Math.min(65, c.measureText(name).width),
    offset = -(width + 19) / 2;
  c.fillStyle = live || waiting ? ink.light : ink.standby;
  c.globalAlpha = t;
  c.fillText(name, offset + 17, 0.1, 65);
  c.fillStyle = col;
  c.globalAlpha = t * (live || waiting ? 1 : 0.74);
  c.font = "bold 24px monospace";
  c.fillText(">", offset, -1.45);
  c.globalCompositeOperation = "lighter";
  if (live) {
    c.globalAlpha = 0.32 + 0.62 * (0.5 + 0.5 * Math.sin(time / 320 + n.slot));
    c.fillRect(offset + 18 + width, 5, 5, 1.5);
  }
  if (waiting) {
    const a = 0.75 + 0.22 * Math.sin(time / 690);
    for (const v of [-4.5, 1.5]) {
      c.globalAlpha = a;
      c.fillRect(v, -22, 3, 8);
    }
    spot(c, 0, -18, 18, 12, col, 0.31 * a);
  } else if (live) {
    for (let i = -2; i <= 2; i++) {
      const h = 1.6 + 4 * (0.5 + 0.5 * Math.cos(0.0041 * time + i * 1.41 + n.slot)) ** 2;
      c.globalAlpha = 0.7;
      c.fillRect(i * 3.8 - 1, 20 - h, 2, h);
    }
  } else
    path(
      c,
      [
        [-4, 18],
        [4, 18],
      ],
      col,
      1.55,
      0.52
    );
  spot(c, 0, 105, 30, 5, col, 0.14 + hit * 0.7);
  path(
    c,
    [
      [-7, 107],
      [7, 107],
    ],
    col,
    1.4,
    (live || waiting ? 0.62 : 0.19) + hit
  );
  c.restore();
}
