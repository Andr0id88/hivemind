// Puts the appearance settings on the page: scale and density as the
// variables every size token is multiplied by (styles/tokens.css), the UI
// font, and whether things may move.
import { settings } from "./settings.svelte";

const DENSITY: Record<string, number> = { compact: 0.8, comfortable: 1, roomy: 1.2 };
const BUILT_IN_FONT = getComputedStyle(document.documentElement).getPropertyValue("--font");
export const desktopMotion = matchMedia("(prefers-reduced-motion: reduce)");

export function reducedMotion(): boolean {
  const motion = settings.get<string>("ui.reduce_motion", "follow-os");
  return motion === "on" || (motion === "follow-os" && desktopMotion.matches);
}

function apply() {
  const root = document.documentElement;
  const scale = settings.get("ui.scale", 1);
  root.style.setProperty("--ui-scale", String(scale >= 0.8 && scale <= 1.6 ? scale : 1));
  root.style.setProperty("--density", String(DENSITY[settings.get<string>("ui.density", "comfortable")] ?? 1));
  const font = settings.get<string>("ui.font_family", "").trim();
  // A named font goes first; the built-in stack stays behind it for what it lacks.
  // A single family is quoted ("Noto Sans"); a list is taken as written.
  const named = font.includes(",") || /^["']/.test(font) ? font : `"${font.replaceAll('"', "")}"`;
  root.style.setProperty("--font", font ? `${named}, ${BUILT_IN_FONT}` : BUILT_IN_FONT);
  if (reducedMotion()) root.dataset.motion = "reduce"; else delete root.dataset.motion;
}

/** Applies the appearance now, and again on every change. */
export function startAppearance() {
  apply();
  settings.onChange(apply);
  desktopMotion.addEventListener("change", apply);
}

/** Steps the UI scale (Ctrl + / Ctrl − outside a terminal); 0 resets it. */
export function zoomUI(dir: 1 | -1 | 0) {
  const now = settings.get("ui.scale", 1);
  const next = dir === 0 ? 1 : Math.round((now + dir * 0.1) * 10) / 10;
  if (next >= 0.8 && next <= 1.6 && next !== now) void settings.set("ui.scale", next);
}
