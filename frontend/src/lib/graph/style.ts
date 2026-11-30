// The brain graph's look ("lit hive"): every colour is a theme token, read
// when drawing starts and again when the theme changes, and every number
// that shapes the look is here. Redoing the look means editing this file.

export type RGB = [number, number, number];

export interface GraphStyle {
  colors: {
    bg: RGB; accent: RGB; text: RGB; faint: RGB; error: RGB;
    project: RGB; feedback: RGB; reference: RGB; user: RGB;
  };
  cell: number;        // a note's hex radius with no links, in CSS px
  cellGrow: number;    // added per √links
  queenGrow: number;   // the same for a MEMORY.md (queen cell)
  queenGlow: number;   // a queen cell's glow, in radii
  nebula: number;      // a folder nebula's base radius (+ per √notes × nebulaGrow)
  nebulaGrow: number;
  nebulaAlpha: number;
  linkAlpha: number;   // a link at rest; lit and dimmed below
  litAlpha: number;
  dimAlpha: number;    // a note or link outside the selection
  curve: number;       // how far a link bows, as a share of its length
  flowMax: number;     // light travelling along links at once
  flowSpeed: number;   // share of a link per frame
  labelZoom: number;   // past this zoom every note has its label
  labelHub: number;    // a queen cell with more links than this always has one
}

/** A CSS colour (#rgb, #rrggbb, rgb(), rgba()) as RGB; fallback otherwise. */
export function parseColor(css: string, fallback: RGB = [128, 128, 128]): RGB {
  const s = css.trim();
  let m = /^#([0-9a-f]{3})$/i.exec(s);
  if (m) return [...m[1]].map((c) => parseInt(c + c, 16)) as RGB;
  m = /^#([0-9a-f]{6})/i.exec(s);
  if (m) return [0, 2, 4].map((i) => parseInt(m![1].slice(i, i + 2), 16)) as RGB;
  m = /^rgba?\(\s*([\d.]+)\s*,\s*([\d.]+)\s*,\s*([\d.]+)/i.exec(s);
  if (m) return [Number(m[1]), Number(m[2]), Number(m[3])];
  return fallback;
}

/** The theme's tokens, read from an element inside the app. */
export function readStyle(el: Element): GraphStyle {
  const cs = getComputedStyle(el);
  const tok = (name: string, fallback: RGB) => parseColor(cs.getPropertyValue(name), fallback);
  return {
    colors: {
      bg: tok("--graph-bg", [2, 6, 5]),
      accent: tok("--graph-signal", [112, 245, 172]),
      text: tok("--graph-text", [213, 235, 222]),
      faint: tok("--graph-muted", [126, 156, 139]),
      error: tok("--error", [244, 120, 127]),
      project: tok("--ansi-4", [120, 201, 230]),
      feedback: tok("--warn", [239, 181, 103]),
      reference: tok("--ansi-5", [199, 146, 234]),
      user: tok("--ok", [95, 211, 155]),
    },
    cell: 3.4, cellGrow: 0.3, queenGrow: 2.1, queenGlow: 4.5,
    nebula: 40, nebulaGrow: 22, nebulaAlpha: 0.07,
    linkAlpha: 0.16, litAlpha: 0.6, dimAlpha: 0.14,
    curve: 0.12, flowMax: 45, flowSpeed: 0.01,
    labelZoom: 2, labelHub: 8,
  };
}

/** A note type's colour; any other type is faint. */
export function typeColor(s: GraphStyle, type: string): RGB {
  switch (type) {
    case "project": return s.colors.project;
    case "feedback": return s.colors.feedback;
    case "reference": return s.colors.reference;
    case "user": return s.colors.user;
  }
  return s.colors.faint;
}

export const rgba = (c: RGB, a: number) => `rgba(${c[0]},${c[1]},${c[2]},${a})`;
