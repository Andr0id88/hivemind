// Every text/background pair in every theme, measured (WCAG 2.x), not eyeballed.
// Text needs 4.5:1; an agent's colour mark, a non-text graphic, needs 3:1.
// Translucent colours are composited over the surface they sit on.
import fs from "node:fs";

const css = fs.readFileSync(new URL("../src/styles/tokens.css", import.meta.url), "utf8");

// One shipped palette, independent of legacy settings or OS colour scheme.
const themes = { hivemind: {} };
for (const m of css.matchAll(/:root\s*\{([^}]*)\}/g)) {
  const scheme = m[1].match(/(?:^|[;\s])color-scheme:\s*(\w+)/);
  if (scheme) themes.hivemind["color-scheme"] = scheme[1];
  for (const d of m[1].matchAll(/--([\w-]+):\s*([^;]+);/g)) themes.hivemind[d[1]] = d[2].trim();
}
if (Object.keys(themes.hivemind).length < 50 || css.includes(":root[data-theme")) {
  throw new Error("Expected one complete Hivemind palette");
}

function parse(c) {
  c = c.trim();
  let m = c.match(/^#([0-9a-f]{3}|[0-9a-f]{6})$/i);
  if (m) {
    let h = m[1];
    if (h.length === 3) h = [...h].map((x) => x + x).join("");
    return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)).concat(1);
  }
  m = c.match(/^rgba?\(([^)]+)\)$/);
  if (m) {
    const p = m[1].split(",").map((x) => parseFloat(x));
    return [p[0], p[1], p[2], p[3] ?? 1];
  }
  throw new Error(`cannot measure colour ${c}`);
}
const over = (fg, bg) => { const a = fg[3]; return [0, 1, 2].map((i) => fg[i] * a + bg[i] * (1 - a)).concat(1); };
const lum = (c) => {
  const [r, g, b] = c.slice(0, 3).map((v) => { v /= 255; return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4; });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };

const surfaces = ["bg", "bg-sidebar", "bg-panel", "bg-raised"];
const texts = ["text", "text-dim", "text-faint", "text-section", "accent", "ok", "warn", "error"];
let failed = 0;
const rows = [];
for (const [name, v] of Object.entries(themes)) {
  const col = (k) => { if (!(k in v)) throw new Error(`${name}: --${k} missing`); return parse(v[k]); };
  const check = (what, fg, bg, min) => {
    const r = ratio(fg, bg);
    if (r < min) { failed++; rows.push(`FAIL ${name}: ${what} ${r.toFixed(2)} < ${min}`); }
    return r;
  };
  let worst = 99;
  for (const s of surfaces) {
    const base = over(col(s), col("bg"));
    for (const t of texts) worst = Math.min(worst, check(`--${t} on --${s}`, over(col(t), base), base, 4.5));
    // the soft fills that carry coloured text
    for (const k of ["ok", "warn", "error"]) {
      const soft = over(col(`${k}-soft`), base);
      check(`--${k} on --${k}-soft over --${s}`, col(k), soft, 4.5);
    }
    for (const a of ["agent-claude", "agent-codex", "agent-copilot", "agent-gemini", "agent-opencode"]) check(`--${a} mark on --${s}`, col(a), base, 3);
  }
  // a gauge: its track must show on the panel and sidebar, its fill on the track
  for (const s of ["bg-panel", "bg-sidebar"]) check(`--track on --${s}`, col("track"), col(s), 1.15);
  for (const a of ["agent-claude", "agent-codex", "agent-copilot", "agent-gemini", "agent-opencode"]) check(`--${a} fill on --track`, col(a), col("track"), 3);
  check("--on-accent on --accent-fill", col("on-accent"), col("accent-fill"), 4.5);
  check("--term-fg on --term-bg", col("term-fg"), col("term-bg"), 4.5);
  // Popup text and keycaps, including both ends of the selected-row fill.
  for (const s of ["bg-dialog", "menu-selected-start", "menu-selected-end", "sidebar-bg-top", "sidebar-bg-bottom", "sidebar-selected-start", "sidebar-selected-end"]) {
    for (const t of ["text", "text-dim", "text-faint", "accent"]) {
      check(`--${t} on --${s}`, col(t), col(s), 4.5);
    }
  }
  check("--text-keycap on --bg-keycap", col("text-keycap"), col("bg-keycap"), 4.5);
  check("Sidebar attention badge", col("sidebar-attention"), col("sidebar-attention-bg"), 4.5);
  rows.push(`ok   ${name}: lowest text contrast ${worst.toFixed(2)}`);
}
console.log(rows.join("\n"));
// Native controls (a dropdown's open list, scrollbars) are painted by the
// toolkit, not by these tokens: a theme says whether it is dark, or a dark
// theme gets white popups under its own near-white text.
for (const [name, t] of Object.entries(themes)) {
  const want = lum(parse(t.bg)) < 0.5 ? "dark" : "light";
  if (t["color-scheme"] !== want) {
    failed++;
    console.error(`FAIL ${name}: color-scheme is ${t["color-scheme"] ?? "unset"}, its background is ${want}`);
  }
}

if (failed) { console.error(`${failed} problem(s): text below WCAG AA or a wrong color-scheme`); process.exit(1); }
