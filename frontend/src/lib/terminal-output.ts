import type { Delivery } from "./termfeed";
import type { Terminal } from "@xterm/xterm";

/** Additional windows need the same screen and modes. Only the first reader
 * of an output chunk should answer queries. Clipboard copies are handled
 * by the focused terminal, except when restoring old output. */
export function terminalOutput(term: Terminal) {
  let delivery: Delivery = "live";
  const replay = () => delivery !== "live";
  const parser = term.parser;
  // Consume queries at the parser, so ordinary input and even split escape
  // sequences still go through xterm unchanged. Live queries fall through.
  for (const id of [
    { final: "c" }, { prefix: ">", final: "c" }, // device attributes
    { final: "n" }, { prefix: "?", final: "n" }, // device status and cursor
    { intermediates: "$", final: "p" }, { prefix: "?", intermediates: "$", final: "p" }, // modes
  ]) parser.registerCsiHandler(id, replay);
  parser.registerCsiHandler({ final: "t" }, ([op]) => replay() && (op === 14 || op === 16 || op === 18));
  parser.registerDcsHandler({ intermediates: "$", final: "q" }, replay);
  for (const code of [4, 10, 11, 12]) {
    parser.registerOscHandler(code, data => replay() && data.split(";").includes("?"));
  }
  // This handler runs before the clipboard handler registered by the caller.
  parser.registerOscHandler(52, () => delivery === "history");

  return (bytes: Uint8Array, kind: Delivery = "live") => {
    if (kind === "live") return term.write(bytes);
    // Writes are queued. Change the flag in the write queue itself, never
    // while an earlier live chunk can still be waiting to be parsed.
    term.write("", () => { delivery = kind; });
    term.write(bytes, () => { delivery = "live"; });
  };
}
