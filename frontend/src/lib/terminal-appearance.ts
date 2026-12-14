// The renderer and DOM fallback share the same appearance settings.
import { reducedMotion } from "./appearance.svelte";
import { settings as conf } from "./settings.svelte";

const defaultFont = '"Hack Nerd Font", "Hack Nerd Font Mono", "Hack", "JetBrains Mono", "DejaVu Sans Mono", monospace';

export function terminalAppearance() {
  return {
    fontFamily: conf.get("terminal.font_family", defaultFont) || defaultFont,
    fontSize: conf.get("terminal.font_size", 12),
    scrollback: conf.get("terminal.scrollback", 10000),
    copyOnSelect: conf.get("terminal.copy_on_select", true),
    cursorBlink: conf.get("terminal.cursor_blink", true) && !reducedMotion(),
  };
}

// The theme's terminal tokens, as xterm wants them.
export function terminalPalette() {
  const st = getComputedStyle(document.documentElement);
  const v = (n: string) => st.getPropertyValue(`--${n}`).trim();
  const ansi = ["black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"];
  const colours: Record<string, string> = {};
  ansi.forEach((name, i) => {
    colours[name] = v(`ansi-${i}`);
    colours["bright" + name[0].toUpperCase() + name.slice(1)] = v(`ansi-${i + 8}`);
  });
  return {
    // See-through over any backdrop; with none, the surface under it is term-bg too.
    background: conf.get<string>("terminal.background", "live") !== "none" ? v("term-clear") : v("term-bg"),
    foreground: v("term-fg"), cursor: v("term-cursor"), cursorAccent: v("term-bg"),
    selectionBackground: v("term-selection"), ...colours,
  };
}
