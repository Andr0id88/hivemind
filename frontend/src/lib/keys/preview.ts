import { chord, label, type Binding } from "./bindings";
import { keys } from "./keys.svelte";

export function previewActions(names: string[]) {
  const commands = new Set(names.map(n => "preview." + n));
  return keys.bindings.filter(b => b.scope === "preview" && commands.has(b.command) && b.keys.length);
}

export function previewLabel(b: Binding) {
  return b.keys.map(label).join(" / ");
}

// Each dialog owns its prefix. A change of target or a pause ends a sequence,
// so a key typed in search cannot complete a command in the viewer.
export function previewDispatcher() {
  let prefix = "";
  let last = 0;
  let target: EventTarget | null = null;
  function reset() {
    prefix = "";
    target = null;
  }
  function handle(e: KeyboardEvent, actions: Binding[], run: (name: string) => void) {
    if (e.isComposing || e.defaultPrevented || (e.target as HTMLElement)?.closest(
      "input,textarea,select,[contenteditable],[role=combobox],[role=listbox],.xterm"
    )) {
      reset();
      return false;
    }
    if (["Shift", "Control", "Meta", "Alt"].includes(e.key)) return false;
    if (e.target !== target || e.timeStamp - last > 900) reset();
    const key = chord(e);
    const options = prefix ? [prefix + " " + key, key] : [key];
    reset();
    for (const seq of options) {
      const match = actions.find(b => b.keys.includes(seq));
      if (match) {
        e.preventDefault();
        const name = match.command.slice("preview.".length);
        if (!e.repeat || ["textLarger", "textSmaller", "halfDown", "halfUp", "nextMatch", "prevMatch"].includes(name)) run(name);
        return true;
      }
      if (actions.some(b => b.keys.some(k => k.startsWith(seq + " ")))) {
        prefix = seq;
        target = e.target;
        last = e.timeStamp;
        e.preventDefault();
        return true;
      }
    }
    return false;
  }
  return { handle, reset };
}
