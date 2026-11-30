// A component names tokens, never values: no literal colour, font size,
// radius, shadow or spacing outside src/styles/tokens.css, and every token it
// names exists. A line that must hold a value says why with "token-exempt".
//
// Before checking the tree it checks itself: planted mistakes must all be
// caught, so a rule that stops matching fails here instead of passing quietly.
import fs from "node:fs";
import path from "node:path";

const root = new URL("../src/", import.meta.url).pathname;
const tokensCss = fs.readFileSync(path.join(root, "styles/tokens.css"), "utf8");

const NAMED = "white|black|red|green|blue|yellow|orange|purple|gray|grey|pink|brown|cyan|magenta|navy|teal|silver|gold|lime|maroon|olive|aqua|fuchsia|violet|indigo";
const colourFn = /\b(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix)\(/;
const colourWord = new RegExp(`(^|[\\s,(])(${NAMED})($|[\\s,)])`, "i");
const hex = /#[0-9a-fA-F]{3,8}\b/;

// defined in a stylesheet, or set by the component itself in a style attribute ("--agent: …")
const defined = (css) => new Set([...css.matchAll(/(?:^|[\s;{"'`])(--[\w-]+)\s*:/g)].map((m) => m[1]));

// split a value on spaces outside parentheses: "0 calc(-1 * var(--sp-4))" is two parts
const parts = (v) => v.match(/(?:[^\s(]+|\((?:[^()]|\([^()]*\))*\))+/g) ?? [];
const lengthOk = (v) =>
  /^(0|auto|1px|-1px|inherit|\d+(\.\d+)?(%|vh|vw))$/.test(v) ||
  /^var\(--[\w-]+\)$/.test(v) ||
  (/^calc\(/.test(v) && /var\(--/.test(v) && !/\d(\.\d+)?px/.test(v));

function checkCss(css, rel, lineOf, known, problems) {
  // Comments go first: "/* was: 9px */ padding: 7px" must still be read as padding.
  css = css.replace(/\/\*[\s\S]*?\*\//g, (c) => c.replace(/[^\n]/g, " "));
  for (const m of css.matchAll(/([\w-]+)\s*:\s*([^;{}]+);?/g)) {
    const [, prop, raw] = m;
    const v = raw.trim();
    const bad = (why) => problems.push(`${rel}:${lineOf(m.index)}  ${prop}: ${v}  (${why})`);
    if (hex.test(v) || colourFn.test(v) || colourWord.test(v)) bad("literal colour");
    for (const t of v.matchAll(/var\((--[\w-]+)/g)) if (!known.has(t[1]) && !t[1].endsWith("-")) bad(`unknown token ${t[1]}`);
    if (prop === "font-size" && !lengthOk(v)) bad("font size");
    if (prop === "font" && /\b\d+(\.\d+)?px/.test(v)) bad("font size in shorthand");
    if (prop === "border-radius" && !parts(v).every((x) => lengthOk(x) || x === "50%")) bad("radius");
    if (prop === "box-shadow" && !/^(none|var\(--shadow-[\w-]+\))$/.test(v)) bad("shadow");
    if (/^(padding|margin)(-(top|right|bottom|left|inline|block)(-(start|end))?)?$|^(row-|column-)?gap$/.test(prop) && !parts(v).every(lengthOk)) bad("spacing");
  }
}

/** Problems in one file's source; known is the set of token names. */
export function scan(src, rel, known) {
  const problems = [];
  // An exempt line is blanked, keeping line numbers.
  src = src.split("\n").map((l) => (l.includes("token-exempt") ? "" : l)).join("\n");
  const isCss = rel.endsWith(".css");
  if (rel.endsWith(".svelte") && /<select(?:\s|>)/.test(src.replace(/<!--[\s\S]*?-->/g, "")))
    problems.push(`${rel}  native select: use lib/ui/Select.svelte`);
  const local = new Set([...known, ...defined(src)]);
  const blocks = isCss ? [[src, 0]] : [...src.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => [m[1], m.index + m[0].indexOf(m[1])]);
  for (const [css, at] of blocks) checkCss(css, rel, (i) => src.slice(0, at + i).split("\n").length, local, problems);
  if (!isCss) {
    const code = src.replace(/<style[^>]*>[\s\S]*?<\/style>/g, (b) => b.replace(/[^\n]/g, " "));
    code.split("\n").forEach((line, i) => {
      const attr = new RegExp(`\\b(fill|stroke|color|stop-color)="(#|(${NAMED})")`, "i");
      if (hex.test(line.replace(/\{#\w+/g, "")) || /\b(rgba?|hsla?|oklch|color-mix)\(\s*[\d.]/.test(line) || attr.test(line))
        problems.push(`${rel}:${i + 1}  ${line.trim().slice(0, 90)}  (literal colour)`);
    });
  }
  return problems;
}

// --- self-test: each planted mistake must be found ---
const known = defined(tokensCss);
const planted = {
  "padding literal": ".a { padding: 7px; }",
  "comment hides decl": ".a { /* was: 9px */ padding: 7px; }",
  "unknown token": ".a { padding: var(--sp-11); }",
  "unknown colour token": ".a { color: var(--nope); }",
  "px inside calc": ".a { margin: calc(13px + var(--sp-2)); }",
  "named colour later in value": ".a { border: 1px solid white; }",
  "named colour": ".a { color: red; }",
  "oklch": ".a { color: oklch(0.7 0.1 200); }",
  "color-mix": ".a { background: color-mix(in srgb, var(--bg) 50%, var(--text)); }",
  "hex": ".a { color: #fff; }",
  "font size": ".a { font-size: 13px; }",
  "font shorthand": ".a { font: 12px/1.5 var(--mono); }",
  "radius": ".a { border-radius: 50% 7px; }",
  "shadow": ".a { box-shadow: 0 1px 2px var(--scrim); }",
};
const missed = Object.entries(planted).filter(([, css]) => scan(css, "planted.css", known).length === 0).map(([k]) => k);
for (const [name, src] of Object.entries({
  "native select": `<select aria-label="Agent"><option>Claude</option></select>`,
  "svg fill": `<rect fill="white" />`,
  "hsl in script": `const c = "hsl(200 50% 50%)";`,
  "rgb in markup": `<div style="color: rgb(1, 2, 3)"></div>`,
})) if (scan(src, "planted.svelte", known).length === 0) missed.push(name);
const clean = [".a { padding: 0 calc(-1 * var(--sp-4)); color: var(--text); border-radius: var(--r-md) 50%; }", ".a { gap: var(--sp-2); font: var(--fs-sm)/1.5 var(--mono); }"];
const falseAlarms = clean.flatMap((c) => scan(c, "clean.css", known));
if (missed.length || falseAlarms.length) {
  console.error(`check-tokens self-test failed\n  not caught: ${missed.join(", ") || "-"}\n  false alarms: ${falseAlarms.join("; ") || "-"}`);
  process.exit(2);
}

// --- the tree ---
const files = [];
(function walk(d) {
  for (const e of fs.readdirSync(d, { withFileTypes: true })) {
    const p = path.join(d, e.name);
    if (e.isDirectory()) walk(p);
    else if (/\.(svelte|css|ts)$/.test(e.name) && !p.endsWith("styles/tokens.css")) files.push(p);
  }
})(root);
const problems = files.flatMap((f) => scan(fs.readFileSync(f, "utf8"), path.relative(root, f), known));
if (problems.length) {
  console.error(problems.join("\n") + `\n${problems.length} literal(s): use a token from src/styles/tokens.css`);
  process.exit(1);
}
console.log(`tokens: ${files.length} files use tokens only (self-test: ${Object.keys(planted).length + 4} planted mistakes caught)`);
