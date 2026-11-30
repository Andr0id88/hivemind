// Dark neutral TUI panels can blend into the terminal's backdrop. Keep colour
// cues and dark text on lighter panels readable; this is a rendering choice,
// never a rewrite of the terminal stream or its scrollback.
import type { Terminal, IBufferCell } from "@xterm/xterm";

let enabled = false;
export function setNeutralBlend(on: boolean) { enabled = on; }
export function neutralBlendEnabled() { return enabled; }

/** Packed RGB values, without alpha. Deliberately excludes tinted diff fills. */
export function blendableBackground(bg: number, fg: number): boolean {
  const r = bg >>> 16 & 255, g = bg >>> 8 & 255, b = bg & 255;
  const high = Math.max(r, g, b), low = Math.min(r, g, b);
  return high <= 64 && high - low <= 8 && Math.max(fg >>> 16 & 255, fg >>> 8 & 255, fg & 255) >= 100;
}

interface Colour { rgba: number }
export interface Colours { ansi: Colour[]; foreground: Colour }
export function foregroundRGB(packed: number, colours: Colours): number {
  switch (packed & 0x3000000) {
    case 0x3000000: return packed & 0xffffff;
    case 0x1000000:
    case 0x2000000: return (colours.ansi[packed & 255]?.rgba ?? 0) >>> 8;
    default: return colours.foreground.rgba >>> 8;
  }
}

const patched = new WeakSet<object>();
/** xterm's fallback must get the same neutral panels as the GPU renderer. */
export function patchDomNeutralBackgrounds(term: Terminal): boolean {
  // xterm has no public per-cell paint hook. Guard the private integration and
  // leave its renderer intact if a dependency update changes it.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const renderer = (term as any)._core?._renderService?._renderer?.value;
  const factory = renderer?._rowFactory;
  if (!factory || typeof factory.createRow !== "function") return false;
  if (patched.has(factory)) return true;
  patched.add(factory);
  const create = factory.createRow;
  factory.createRow = function (...args: unknown[]) {
    const spans: HTMLSpanElement[] = create.apply(this, args);
    if (!enabled || term.buffer.active.type !== "normal") return spans;
    const line = term.buffer.active.getLine(Number(args[1]));
    if (!line) return spans;
    const colours: Colours = this._themeService.colors;
    let x = 0, cell: IBufferCell | undefined;
    for (const span of spans) {
      const first = line.getCell(x);
      // Consume cell strings rather than Unicode codepoints: wide, combined,
      // and invisible characters do not have the same string and cell widths.
      let consumed = 0;
      const length = span.textContent?.length ?? 0;
      while (x < term.cols && consumed < length) {
        cell = line.getCell(x, cell);
        if (!cell) break;
        if (cell.getWidth() === 0) { x++; continue; }
        consumed += cell.isInvisible() ? 1 : (cell.getChars() || " ").length;
        x += cell.getWidth();
      }
      if (!first || first.isInverse() || first.isBgDefault() || span.classList.contains("xterm-cursor") || span.classList.contains("xterm-decoration-top")) continue;
      const bg = first.isBgRGB() ? first.getBgColor() : (colours.ansi[first.getBgColor()]?.rgba ?? 0) >>> 8;
      const fg = first.isFgDefault() ? colours.foreground.rgba >>> 8 : first.isFgRGB() ? first.getFgColor() : (colours.ansi[first.getFgColor()]?.rgba ?? 0) >>> 8;
      if (blendableBackground(bg, fg)) span.style.backgroundColor = "transparent";
    }
    return spans;
  };
  return true;
}
