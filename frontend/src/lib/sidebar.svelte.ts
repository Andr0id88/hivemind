// The sidebar's mode (settings sidebar.*) and whether it is open right now:
// shared by the sidebar, the title bar (which shows who needs you when the
// sidebar does not) and the toggle command.
import { innerWidth } from "svelte/reactivity/window";
import { settings } from "./settings.svelte";

export type SidebarMode = "pinned" | "rail" | "autohide";

class Sidebar {
  /** The full sidebar shown over the content: rail expanded, or auto-hide opened. */
  open = $state(false);
  /** Opened from the keyboard: focus goes into it, and it stays until closed. */
  byKey = $state(false);

  get mode(): SidebarMode {
    const m = settings.get<string>("sidebar.mode", "pinned");
    if (m === "rail" || m === "autohide") return m;
    // Reserve room for controls in small tiles. A temporary rail must
    // never change the saved width or reveal an explicitly hidden sidebar.
    const width = innerWidth.current;
    const pinnedWidth = settings.get("sidebar.width", 230) * settings.get("ui.scale", 1);
    return !this.hidden && width !== undefined && width - pinnedWidth < 300 ? "rail" : "pinned";
  }

  get hidden(): boolean { return settings.get("sidebar.hidden", false); }

  /** Whether the full sidebar, with its Needs you list, is on screen. */
  get full(): boolean { return this.mode === "pinned" ? !this.hidden : this.open; }

  /** Ctrl Shift B: hides and shows a pinned sidebar (remembered), opens and closes the others. */
  toggle() {
    if (this.mode === "pinned") void settings.set("sidebar.hidden", !this.hidden);
    else { this.open = !this.open; this.byKey = this.open; }
  }
}

export const sidebar = new Sidebar();
