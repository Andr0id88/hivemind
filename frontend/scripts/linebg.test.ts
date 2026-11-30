// Agent-painted line backgrounds: translucent over the backdrop, and no
// wider than the text they sit behind.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { setNeutralBlend } from "../src/lib/neutralbg.ts";
import { fitLimits, PAD, setLineAlpha, setLineFit, patchRenderer, type RowInfo } from "../src/lib/linebg.ts";

const COLS = 80;
// Rows as "paint:end": where the row's background stops (0 for none) and
// where its text does.
function rows(spec: string[]): (y: number) => RowInfo | undefined {
  return (y) => {
    const s = spec[y];
    if (s === undefined) return undefined;
    const [paint, end] = s.split(":").map(Number);
    return { paint, end };
  };
}
function limits(spec: string[], from = 0, count = spec.length - from): number[] {
  const out = new Int32Array(count);
  const all = rows(spec);
  fitLimits(count, COLS, (y) => all(y + from), out);
  return [...out];
}

test("a run of rows painted to one column ends together, past its longest text", () => {
  assert.deepEqual(limits(["0:10", "74:20", "74:35", "74:5", "0:60", "74:12"]),
    [COLS, 35 + PAD, 35 + PAD, 35 + PAD, COLS, 12 + PAD]);
});

test("rows painted to different columns are separate runs", () => {
  assert.deepEqual(limits(["74:20", "60:5"]), [20 + PAD, 5 + PAD]);
});

test("never past where the paint stopped, so a highlighted word is left alone", () => {
  assert.deepEqual(limits(["74:73", "74:3", "9:9"]), [74, 74, 9]);
});

test("a run cut by the viewport is measured past it, so scrolling does not jitter", () => {
  const spec = ["74:50", "74:5", "74:5", "74:5", "74:5", "74:70"];
  assert.deepEqual(limits(spec, 1, 4), [70 + PAD, 70 + PAD, 70 + PAD, 70 + PAD]);
});

// Shaped like xterm's RectangleRenderer: updateBackgrounds walks the model
// and calls _updateRectangle, which writes eight attributes, alpha last at 1.
const INVERSE = 0x4000000;
const BG = 0x3000000 | 0x203020; // an RGB background
type Rect = { x0: number; x1: number; y: number; v: Float32Array };
class FakeRects {
  _terminal = { cols: 10, rows: 2, buffer: { active: { viewportY: 0, baseY: 0, cursorX: 0, cursorY: 5, getLine: () => undefined } } };
  drawn: Rect[] = [];
  updateBackgrounds(model: { cells: Uint32Array }) {
    this.drawn = [];
    const { cols, rows } = this._terminal;
    for (let y = 0; y < rows; y++) {
      // One rectangle per row over its painted cells, as xterm draws a line
      // whose background runs on past its text.
      const fg = model.cells[(y * cols) * 4 + 2];
      let x1 = 0;
      while (x1 < cols && model.cells[(y * cols + x1) * 4 + 1]) x1++;
      if (!x1) continue;
      const v = { attributes: new Float32Array(8) };
      this._updateRectangle(v, 0, fg, model.cells[(y * cols) * 4 + 1], 0, x1, y);
      this.drawn[this.drawn.length - 1].v = v.attributes;
    }
  }
  _updateRectangle(v: { attributes: Float32Array }, offset: number, _fg: number, bg: number, x0: number, x1: number, y: number) {
    v.attributes.set([x0, y, x1 - x0, 1, (bg >>> 16 & 255) / 255, (bg >>> 8 & 255) / 255, (bg & 255) / 255, 1], offset);
    this.drawn.push({ x0, x1, y, v: v.attributes });
  }
}
// A 10×2 screen: row 0 says "ab" on a background that stops two columns short
// of the edge, as Claude's do; row 1 the same in inverse.
function model(): { cells: Uint32Array } {
  const cells = new Uint32Array(10 * 2 * 4);
  for (let y = 0; y < 2; y++) for (let x = 0; x < 10; x++) {
    const i = (y * 10 + x) * 4;
    cells[i] = x < 2 ? 97 + x : 32;
    cells[i + 1] = x < 8 ? BG : 0;
    cells[i + 2] = y === 1 ? INVERSE : 0;
  }
  return { cells };
}
const rects = new FakeRects();
const addon = { _renderer: { _rectangleRenderer: { value: rects } } };

test("the renderer draws painted lines translucent and fitted, inverse video untouched", () => {
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  assert.equal(patchRenderer(addon as any), true);
  rects.updateBackgrounds(model());
  assert.deepEqual(rects.drawn.map((r) => [r.x1, r.v[7]]), [[8, 1], [8, 1]], "untouched until switched on");

  setLineAlpha(0.4);
  setLineFit(true);
  rects.updateBackgrounds(model());
  const [plain, inverse] = rects.drawn;
  assert.equal(plain.x1, 2 + PAD);
  assert.ok(Math.abs(plain.v[7] - 0.4) < 1e-6);
  assert.deepEqual([inverse.x1, inverse.v[7]], [8, 1]);

  // The cursor's cell is drawn as a background too: never cut off.
  rects._terminal.buffer.active.cursorY = 0;
  rects._terminal.buffer.active.cursorX = 7;
  rects.updateBackgrounds(model());
  assert.equal(rects.drawn[0].x1, 8);

  setLineAlpha(1);
  setLineFit(false);
  rects.updateBackgrounds(model());
  assert.deepEqual(rects.drawn.map((r) => [r.x1, r.v[7]]), [[8, 1], [8, 1]]);
});

test("an addon without the expected internals is left alone", async () => {
  const fresh = await import("../src/lib/linebg.ts?fresh");
  assert.equal(fresh.patchRenderer({} as never), false);
});

// The patch reaches into xterm's private renderer. If an upgrade renames what
// it relies on, fail here rather than quietly drawing solid lines again.
test("the installed WebGL addon still has the internals the patch uses", () => {
  const lib = readFileSync(new URL("../node_modules/@xterm/addon-webgl/lib/addon-webgl.js", import.meta.url), "utf8");
  assert.match(lib, /this\._renderer=this\.register\(new \w+\.WebglRenderer\(/);
  assert.match(lib, /_rectangleRenderer\.value=new \w+\.RectangleRenderer\(/);
  assert.match(lib, /updateBackgrounds\(\w\)\{const \w=this\._terminal/);
  assert.match(lib, /_updateRectangle\(\w,\w,\w,\w,\w,\w,\w\)\{/);
  assert.match(lib, /\w+=\(\w+\*\w+\.cols\+\w+\)\*\w+\.RENDER_MODEL_INDICIES_PER_CELL,\w+=\w+\.cells\[\w+\+\w+\.RENDER_MODEL_BG_OFFSET\]/);
  const model = readFileSync(new URL("../node_modules/@xterm/addon-webgl/src/RenderModel.ts", import.meta.url), "utf8");
  assert.match(model, /RENDER_MODEL_INDICIES_PER_CELL = 4;[\s\S]*RENDER_MODEL_BG_OFFSET = 1;[\s\S]*RENDER_MODEL_FG_OFFSET = 2;/);
});


test("neutral blending preserves inverse, cursor, selection and alternate-screen paint", () => {
  const terminal = rects._terminal;
  Object.assign(terminal.buffer.active, { type: "normal" });
  Object.assign(rects, { _themeService: { colors: { foreground: { rgba: 0xe4edf3ff }, ansi: [] } } });
  setLineAlpha(.45);
  setLineFit(false);
  setNeutralBlend(true);
  const m = model();
  for (let i = 1; i < m.cells.length; i += 4) if (m.cells[i]) m.cells[i] = 0x3000000 | 0x242628;
  rects.updateBackgrounds(m);
  assert.deepEqual(rects.drawn.map(r => r.v[7]), [0, 1]);
  rects.updateBackgrounds({ ...m, cursor: { x: 1, y: 0, width: 1 } } as typeof m);
  assert.equal(rects.drawn[0].v[7], 1);
  rects.updateBackgrounds({ ...m, selection: { hasSelection: true, isCellSelected: (_t: unknown, x: number) => x === 3 } } as typeof m);
  assert.equal(rects.drawn[0].v[7], 1);
  Object.assign(terminal.buffer.active, { type: "alternate" });
  rects.updateBackgrounds(m);
  assert.ok(Math.abs(rects.drawn[0].v[7] - .45) < 1e-6);
  Object.assign(terminal.buffer.active, { type: "normal" });
  setNeutralBlend(false);
  rects.updateBackgrounds(m);
  assert.ok(Math.abs(rects.drawn[0].v[7] - .45) < 1e-6);
  setLineAlpha(1);
});
