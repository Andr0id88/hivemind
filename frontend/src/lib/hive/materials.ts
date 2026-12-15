// Static materials and light sources use the same coordinates as the physical sprites.
import { AGENTS } from "../agents.ts";
import { SLOTS, type Pt, type Fit, NODE_RISE } from "./layout.ts";
import { busy } from "./screen.ts";
import type { Hive, HiveNode } from "./sim.ts";

type Context = CanvasRenderingContext2D;
export function readLighting(style: Pick<CSSStyleDeclaration, "getPropertyValue">) {
  const token = (name: string) => style.getPropertyValue("--hive-" + name).trim();
  const ice = token("ice");
  const agents = new Map<string, string>(AGENTS.map(({ id }) => [
    id, token(id) || style.getPropertyValue("--agent-" + id).trim(),
  ]));
  return {
    ice,
    blue: token("blue"),
    amber: token("amber"),
    casing: token("casing"),
    rubber: token("rubber"),
    cord: token("cord"),
    ridge: token("ridge"),
    trough: token("trough"),
    seam: token("seam"),
    horizon: token("horizon"),
    surface: token("surface"),
    reflection: token("reflection"),
    bounce: token("bounce"),
    steel: token("steel"),
    frost: token("frost"),
    standby: token("standby"),
    light: token("light"),
    agent: (name: string) => agents.get(name) || ice,
  };
}
export type Lighting = ReturnType<typeof readLighting>;
export const hue = (n: HiveNode, ink: Lighting) => (n.state === "permission" ? ink.amber : ink.agent(n.agent));
const intensity = (n: HiveNode) => (busy(n.state) ? 1 : n.state === "permission" ? 0.9 : 0.24);
export const ease = (t: number) => 1 - Math.pow(1 - Math.min(1, Math.max(0, t)), 3);
export function lightPlane(c: Context, f: Fit) {
  c.save();
  c.translate(f.cx, f.cy);
  c.scale(f.k, f.k);
  c.lineCap = "round";
  c.lineJoin = "round";
  c.globalCompositeOperation = "lighter";
}
export function path(c: Context, pts: Pt[], col: string | CanvasGradient, width: number, alpha: number) {
  if (pts.length < 2 || alpha < 0.002) return;
  c.beginPath();
  c.moveTo(pts[0][0], pts[0][1]);
  for (let i = 1; i < pts.length; i++) c.lineTo(pts[i][0], pts[i][1]);
  c.lineWidth = width;
  c.strokeStyle = col;
  c.globalAlpha = Math.min(alpha, 1);
  c.stroke();
}
const soft = new Map<string, HTMLCanvasElement>();
export function spot(c: Context, x: number, y: number, w: number, h: number, col: string, alpha: number, rot = 0) {
  if (alpha < 0.003) return;
  let tile = soft.get(col);
  if (!tile) {
    tile = document.createElement("canvas");
    tile.width = tile.height = 128;
    const C = tile.getContext("2d")!,
      g = C.createRadialGradient(64, 64, 0, 64, 64, 64);
    C.fillStyle = col;
    const hex = C.fillStyle;
    for (const [t, a] of [
      [0, "ff"],
      [0.15, "d5"],
      [0.38, "72"],
      [0.62, "29"],
      [0.82, "08"],
      [1, "00"],
    ] as const)
      g.addColorStop(t, hex + a);
    C.fillStyle = g;
    C.fillRect(0, 0, 128, 128);
    soft.set(col, tile);
  }
  c.globalAlpha = Math.min(1, alpha);
  if (rot) {
    c.save();
    c.translate(x, y);
    c.rotate(rot);
    c.drawImage(tile, -w, -h, w * 2, h * 2);
    c.restore();
  } else c.drawImage(tile, x - w, y - h, w * 2, h * 2);
}
function edge(c: Context, a: Pt, b: Pt, col: string, strength: number) {
  const [x, y] = a,
    [u, v] = b;
  const midX = (x + u) / 2,
    midY = (y + v) / 2;
  const angle = Math.atan2(v - y, u - x),
    radius = Math.hypot(u - x, v - y) * 0.8;
  spot(c, midX, midY, radius, 4, col, strength * 0.26, angle);
  path(c, [a, b], col, 1.15, strength);
}
function footprint(c: Context, x: number, y: number, scale: number, col: string, opacity: number, ink: Lighting) {
  c.save();
  c.translate(x, y);
  c.scale(scale, scale);
  c.globalCompositeOperation = "source-over";
  spot(c, -16, 19, 303, 133, ink.casing, 1);
  spot(c, 0, 12, 231, 119, ink.casing, 1);
  c.globalCompositeOperation = "lighter";
  for (const side of [-1, 1]) {
    const a = -0.47 * side;
    spot(c, side * 96, 49, 195, 68, ink.bounce, 0.5 * opacity, a);
    spot(c, side * 115, 28, 127, 42, col, 0.27 * opacity, a);
    spot(c, side * 83, 57, 95, 17, col, 0.445 * opacity, a);
    spot(c, side * 88, 50, 89, 4, col, 0.31 * opacity, a);
    c.save();
    c.translate(side * 103, 46);
    c.rotate(a);
    for (let i = 1; i < 24; i++) {
      let t = i * 13.46873,
        p = Math.sin(t) * 61,
        q = Math.cos(t * 0.34) * 12;
      path(
        c,
        [
          [p, q],
          [p - 17 - i * 0.45, q + (side === -1 ? -0.4 : 1.3)],
        ],
        col,
        0.45,
        0.037 * opacity
      );
    }
    c.restore();
  }
  spot(c, 0, 94, 94, 17, col, 0.215 * opacity);
  c.globalCompositeOperation = "source-over";
  // Dark lip where the bottom plate meets its reflection.
  path(
    c,
    [
      [-174, -4],
      [-149, 26],
      [-37, 86],
      [37, 86],
      [149, 26],
      [174, -4],
    ],
    ink.casing,
    10,
    0.82
  );
  c.restore();
}
export function floor(c: Context, hv: Hive, f: Fit, ink: Lighting) {
  lightPlane(c, f);
  spot(c, 55, 8, 902, 560, ink.horizon, 0.23, -0.27);
  spot(c, -100, -15, 665, 313, ink.surface, 0.14, 0.62);
  // Three oblique strips of reflected light on a satin work surface.
  spot(c, 40, 10, 980, 270, ink.reflection, 0.1, -0.49);
  spot(c, 145, -174, 688, 102, ink.reflection, 0.07, -0.49);
  spot(c, 30, 233, 760, 57, ink.reflection, 0.045, -0.49);
  footprint(c, 0, 39, 1, ink.ice, 1, ink);
  for (const n of hv.nodes) {
    const [x, y] = SLOTS[n.slot].node;
    if (n.spawn >= 1) footprint(c, x, y + 13, 0.454, hue(n, ink), 0.3 + 0.57 * intensity(n), ink);
  }
  c.restore();
}
export function sleeve(c: Context, part: Pt[], f: Fit, ink: Lighting) {
  lightPlane(c, f);
  c.globalCompositeOperation = "source-over";
  path(c, part, ink.casing, 5.7, 0.96);
  path(c, part, ink.rubber, 4.2, 1);
  path(c, part, ink.cord, 3.3, 1);
  c.translate(0, -0.53);
  path(c, part, ink.ridge, 1.05, 0.76);
  c.translate(0, 1.3);
  path(c, part, ink.trough, 1.25, 0.97);
  c.restore();
}
export function hull(c: Context, f: Fit, n: HiveNode | null, ink: Lighting) {
  lightPlane(c, f);
  if (!n) {
    // The front edge, the metal seam and three fasteners follow the actual crop.
    for (const s of [-1, 1]) {
      edge(c, [s * 38, 116], [s * 157, 53], ink.ice, 0.6);
      edge(c, [s * 43, 73], [s * 144, 21], ink.steel, 0.28);
      path(
        c,
        [
          [s * 43, 83],
          [s * 158, 22],
          [s * 178, 13],
        ],
        ink.seam,
        0.85,
        0.35
      );
      path(
        c,
        [
          [s * 20, 49],
          [s * 126, -3],
          [s * 155, -16],
        ],
        ink.ice,
        0.65,
        0.47
      );
      edge(c, [s * 19, -166], [s * 141, -112], ink.ice, 0.42);
      edge(c, [s * 10, -148], [s * 85, -113], ink.ice, 0.42);
      path(
        c,
        [
          [s * 91, -109],
          [s * 102, -103],
          [s * 104, -42],
          [s * 3, 5],
        ],
        ink.ice,
        0.93,
        0.4
      );
      spot(c, s * 104, -43, 12, 2, ink.ice, 0.39, -0.42 * s);
      spot(c, s * 27, 117, 42, 4, ink.blue, 0.48);
      edge(c, [s * 21, 121], [s * 1, 121], ink.ice, 0.78);
    }
    spot(c, -73, -137, 72, 7, ink.steel, 0.34, -0.43);
    spot(c, 84, 7, 72, 4, ink.ice, 0.21, -0.46);
    c.globalCompositeOperation = "source-over";
    path(
      c,
      [
        [-18, 101],
        [18, 101],
      ],
      ink.casing,
      7,
      0.92
    );
    path(
      c,
      [
        [-18, 99],
        [18, 99],
      ],
      ink.reflection,
      0.7,
      0.6
    );
  } else {
    const col = hue(n, ink),
      power = intensity(n);
    c.translate(...SLOTS[n.slot].node);
    c.translate(0, (1 - ease(n.spawn)) * NODE_RISE);
    for (const s of [-1, 1]) {
      edge(c, [s * 13, 45], [s * 63, 17], col, 0.28 + power * 0.44);
      edge(c, [s * 11, 25], [s * 67, -5], ink.ice, 0.2);
      edge(c, [s * 2, -29], [s * 50, -49], col, 0.32 + power * 0.5);
      edge(c, [s * 1, -105], [s * 48, -83], ink.ice, 0.2);
      spot(c, s * 25, -40, 27, 4, col, 0.27 * power, -s * 0.41);
    }
    spot(c, -36, -90, 26, 3, ink.steel, 0.32, -0.42);
    path(
      c,
      [
        [-10, 45],
        [10, 45],
      ],
      col,
      0.9,
      0.33
    );
  }
  c.restore();
}
