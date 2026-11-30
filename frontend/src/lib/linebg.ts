// Backgrounds the agents paint behind whole lines: a diff, Claude's prompt
// bar. xterm's GPU renderer draws them opaque (the alpha is hard-coded to 1)
// and to the right edge, however short the text, so a line of 30 characters
// hides the backdrop across the whole window.
//
// The renderer is not public, so its rectangle code is wrapped once, on the
// prototype every terminal's renderer shares. Backgrounds are then drawn at
// lineAlpha, and with lineFit a run of rows whose paint stops at the same
// column (the edge, or a few short of it as Claude's do) ends together, PAD
// cells past its longest text: a diff hunk becomes one block as wide as its
// widest line. Inverse video (a selected menu item) is left as it is, or
// its text would lose its contrast.
import { blendableBackground, foregroundRGB, neutralBlendEnabled, type Colours } from "./neutralbg.ts";
import type { WebglAddon } from "@xterm/addon-webgl";

const INVERSE = 0x4000000; // xterm's FgFlags.INVERSE
const CELL = 4; // RENDER_MODEL_INDICIES_PER_CELL: code, bg, fg, ext
const BG = 1;
const FG = 2;
const ALPHA = 7; // a rectangle's alpha, in its eight attributes
const NULL = 0;
const SPACE = 32;
const COMBINED = 0x80000000;
/** Cells of background kept past the longest text. */
export const PAD = 2;
/** How far past the viewport a run is measured, in lines. */
const REACH = 500;

let lineAlpha = 1;
let lineFit = false;
let wrapped = false;

/** The opacity of agent-painted backgrounds, 0..1, for every terminal. */
export function setLineAlpha(a: number) { lineAlpha = Math.min(1, Math.max(0, a)); }
/** Whether painted lines stop past their text instead of at the edge. */
export function setLineFit(on: boolean) { lineFit = on; }

/** A line by where its background stops (0 for none) and where its text does. */
export interface RowInfo { paint: number; end: number }

/**
 * Where each of rows' backgrounds may end. row(y) describes a line by its
 * place in the viewport, and also above and below it (undefined past the
 * buffer), so a run cut by the viewport keeps its width while it scrolls.
 */
export function fitLimits(rows: number, cols: number, row: (y: number) => RowInfo | undefined, out: Int32Array) {
  out.fill(cols);
  for (let y = 0; y < rows;) {
    const paint = row(y)?.paint ?? 0;
    if (!paint) { y++; continue; }
    const same = (r: RowInfo | undefined): r is RowInfo => r?.paint === paint;
    let end = 0;
    let b = y;
    for (let r; b < rows && same(r = row(b)); b++) end = Math.max(end, r.end);
    if (y === 0) for (let k = -1, r; k >= -REACH && same(r = row(k)); k--) end = Math.max(end, r.end);
    if (b === rows) for (let k = rows, r; k < rows + REACH && same(r = row(k)); k++) end = Math.max(end, r.end);
    out.fill(Math.min(paint, end + PAD), y, b);
    y = b;
  }
}

interface Vertices { attributes: Float32Array }
interface Model { cells: Uint32Array; selection?: { hasSelection: boolean; isCellSelected(terminal: Rects["_terminal"], x: number, y: number): boolean }; cursor?: { x: number; y: number; width: number } }
interface Cell { isBgDefault(): boolean; isInverse(): number }
interface Line { length: number; getCell(x: number, reuse?: Cell): Cell | undefined; translateToString(trim: boolean): string }
interface Buffer { type?: string; viewportY: number; baseY: number; cursorX: number; cursorY: number; getLine(y: number): Line | undefined }
interface Rects {
  _terminal: { cols: number; rows: number; buffer: { active: Buffer } };
  _lineFit?: Int32Array;
  _lineModel?: Model;
  _themeService?: { colors: Colours };
}
type Update = (this: Rects, v: Vertices, offset: number, fg: number, bg: number, x0: number, x1: number, y: number) => void;
type Backgrounds = (this: Rects, model: Model) => void;

function painted(bg: number, fg: number) { return bg !== 0 && !(fg & INVERSE); }

function measure(r: Rects, model: Model): Int32Array {
  const { cols, rows, buffer } = r._terminal;
  const buf = buffer.active;
  const cells = model.cells;
  const fromModel = (y: number): RowInfo => {
    const at = (x: number) => (y * cols + x) * CELL;
    let paint = cols;
    while (paint > 0 && !painted(cells[at(paint - 1) + BG], cells[at(paint - 1) + FG])) paint--;
    let end = paint;
    while (end > 0) {
      const code = cells[at(end - 1)];
      if (code !== NULL && code !== SPACE || code & COMBINED) break;
      end--;
    }
    return { paint, end };
  };
  let cell: Cell | undefined;
  const fromBuffer = (y: number): RowInfo | undefined => {
    const line = buf.getLine(buf.viewportY + y);
    if (!line) return undefined;
    let paint = cols;
    for (; paint > 0; paint--) {
      cell = line.getCell(paint - 1, cell);
      if (cell && !cell.isBgDefault() && !cell.isInverse()) break;
    }
    return { paint, end: paint ? Math.min(paint, line.translateToString(true).length) : 0 };
  };
  const out = r._lineFit?.length === rows ? r._lineFit : (r._lineFit = new Int32Array(rows));
  fitLimits(rows, cols, (y) => (y >= 0 && y < rows ? fromModel(y) : fromBuffer(y)), out);
  // The block cursor is drawn as a background too: never cut it off.
  const cy = buf.baseY + buf.cursorY - buf.viewportY;
  if (cy >= 0 && cy < rows) out[cy] = Math.max(out[cy], Math.min(cols, buf.cursorX + 1));
  return out;
}

/** Wraps the renderer behind addon, once. False if xterm's internals have moved. */
export function patchRenderer(addon: WebglAddon): boolean {
  if (wrapped) return true;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const r = (addon as any)._renderer?._rectangleRenderer?.value;
  const proto = r && Object.getPrototypeOf(r);
  const update: Update | undefined = proto?._updateRectangle;
  const backgrounds: Backgrounds | undefined = proto?.updateBackgrounds;
  if (typeof update !== "function" || typeof backgrounds !== "function") return false;
  proto.updateBackgrounds = function (this: Rects, model: Model) {
    this._lineModel = model;
    if (lineFit) measure(this, model);
    else this._lineFit = undefined;
    backgrounds.call(this, model);
  } as Backgrounds;
  proto._updateRectangle = function (this: Rects, v: Vertices, offset: number, fg: number, bg: number, x0: number, x1: number, y: number) {
    const model = this._lineModel;
    const cursor = model?.cursor;
    let protectedPaint = !!(cursor && cursor.y === y && cursor.x < x1 && cursor.x + cursor.width > x0);
    if (!protectedPaint && model?.selection?.hasSelection) {
      for (let x = x0; x < x1; x++) {
        if (model.selection.isCellSelected(this._terminal, x, y + this._terminal.buffer.active.viewportY)) { protectedPaint = true; break; }
      }
    }
    const plain = !(fg & INVERSE) && !protectedPaint;
    const limit = plain ? this._lineFit?.[y] : undefined;
    if (limit !== undefined && x1 > limit) x1 = Math.max(x0, limit);
    update.call(this, v, offset, fg, bg, x0, x1, y);
    if (plain && lineAlpha < 1) v.attributes[offset + ALPHA] = lineAlpha;
    if (plain && neutralBlendEnabled() && this._terminal.buffer.active.type === "normal" && this._themeService) {
      const a = v.attributes;
      const rgb = Math.round(a[offset + 4] * 255) << 16 | Math.round(a[offset + 5] * 255) << 8 | Math.round(a[offset + 6] * 255);
      if (blendableBackground(rgb, foregroundRGB(fg, this._themeService.colors))) {
        // A rectangle can span foreground changes. Keep the whole panel if
        // any cell needs its original backing to make dark text readable.
        let readable = true;
        if (model) for (let x = x0; x < x1; x++) {
          if (!blendableBackground(rgb, foregroundRGB(model.cells[(y * this._terminal.cols + x) * CELL + FG], this._themeService.colors))) { readable = false; break; }
        }
        if (readable) a[offset + ALPHA] = 0;
      }
    }
  } as Update;
  wrapped = true;
  return true;
}
