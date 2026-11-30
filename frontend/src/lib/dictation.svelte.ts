import { nav } from "./nav.svelte";
import { terminals } from "./terminals.svelte";
import { service } from "./api/rpc";

type Field = HTMLInputElement | HTMLTextAreaElement;
type Destination = { kind: "field"; element: Field; before: string; start: number; end: number; label: string }
  | { kind: "terminal"; pane: string; tab: string; label: string };
export const dictation = $state({ open: false, minimized: false, text: "", target: null as Destination | null, resolving: false });
let lookup = 0;

export async function openDictation() {
  if (dictation.open) { dictation.minimized = false; return; }
  const request = ++lookup;
  const el = document.activeElement;
  dictation.target = null;
  dictation.resolving = false;
  if ((el instanceof HTMLTextAreaElement || (el instanceof HTMLInputElement && ["text", "search", "tel"].includes(el.type))) && !el.closest(".xterm") && !el.readOnly && !el.disabled) {
    dictation.target = { kind: "field", element: el, before: el.value, start: el.selectionStart ?? el.value.length, end: el.selectionEnd ?? el.value.length, label: el.getAttribute("aria-label") || el.labels?.[0]?.textContent?.trim() || "Focused text field" };
  }
  // Terminal dictation starts unobtrusively, without taking keyboard focus.
  dictation.minimized = !dictation.target && nav.view === "terminals";
  dictation.open = true;
  if (!dictation.target && nav.view === "terminals") {
    dictation.resolving = true;
    try {
      const t = await terminals.context();
      if (dictation.open && request === lookup && t) dictation.target = { kind: "terminal", pane: t.pane, tab: t.tab, label: `${t.agent || "Terminal"} · ${t.pane ? "pane " + t.pane : "terminal tab"}` };
    } catch { /* Copy remains available when the original terminal disappeared. */ }
    finally { if (request === lookup) dictation.resolving = false; }
  }
}

export async function insertDictation() {
  const target = dictation.target;
  const text = dictation.text.trim().replace(/[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]/g, "");
  if (!target || !text) throw new Error("Focus a text field or terminal before opening dictation, or copy the transcript.");
  if (target.kind === "field") {
    const el = target.element;
    if (!el.isConnected || el.readOnly || el.disabled || el.value !== target.before) throw new Error("The original text field changed. Your transcript is kept; copy it or reopen dictation from the intended field.");
    el.focus(); el.setSelectionRange(target.start, target.end);
    el.setRangeText(text, target.start, target.end, "end");
    el.dispatchEvent(new Event("input", { bubbles: true }));
  } else {
    // Bracketed paste only: paragraph breaks never submit a shell command.
    await service("TerminalService")("Paste", target.pane, target.tab, text.replace(/[\r\n]+/g, " "));
  }
  dictation.text = ""; dictation.open = false;
  if (target.kind === "terminal") setTimeout(() => terminals.focusActive(), 0);
}
