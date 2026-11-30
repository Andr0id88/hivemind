// OSC 52 ("\e]52;<selection>;<base64>") is how a program in a terminal
// copies to the clipboard; tmux's y sends one. The text of a copy, "" for a
// clear, or null for a query ("?") or anything that is not a copy.
export function osc52Text(data: string): string | null {
  const i = data.indexOf(";");
  if (i < 0) return null;
  const payload = data.slice(i + 1).replace(/\s+/g, "");
  if (payload === "?") return null;
  if (payload === "") return "";
  if (payload.length % 4 !== 0 || !/^[A-Za-z0-9+/]*={0,2}$/.test(payload)) return null;
  try {
    const bytes = Uint8Array.from(atob(payload), (c) => c.charCodeAt(0));
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}

/** What to do with an OSC 52 copy (text from osc52Text) from the terminal
 *  called name: only the focused terminal may write the clipboard, and each
 *  write shows a short notice; a write from another terminal is dropped,
 *  with a note so it is not silent. A query or a malformed one does nothing. */
export function osc52Clipboard(text: string | null, focused: boolean, name: string): { write: boolean; notice: string } {
  if (text === null) return { write: false, notice: "" };
  if (!focused) return { write: false, notice: `Ignored a clipboard copy from ${name}: only the focused terminal may copy` };
  return { write: true, notice: text === "" ? `Clipboard cleared from ${name}` : `Copied to clipboard from ${name}` };
}
