import type { Where } from "./terminals.svelte";
import { agentName } from "./agents.ts";

/** The New terminal agent row: the letters are shown on the choices, plain
 *  where nothing is typed, with Alt from a text field. */
export const agentChoices: { value: string; label: string; name?: string; key: string }[] = [
  { value: "claude", label: "Claude", name: agentName("claude"), key: "c" },
  { value: "codex", label: "Codex", key: "x" },
  { value: "copilot", label: "Copilot", name: agentName("copilot"), key: "p" },
  { value: "gemini", label: "Gemini", key: "g" },
  { value: "opencode", label: "opencode", key: "o" },
  { value: "shell", label: "Shell", key: "s" },
];

/** Where a new terminal goes when the dialog opens: always a new window.
 *  Splits and tabs are one key away (r, d, t). */
export const initialPlacement: Where = "window";

/** A path under the home folder as "~/…", for showing. Others are unchanged,
 *  as is every path while the home folder is unknown. */
export function tildePath(path: string, home: string): string {
  const h = home.replace(/\/+$/, "");
  if (!h) return path;
  if (path === h || path === h + "/") return "~";
  return path.startsWith(h + "/") ? "~" + path.slice(h.length) : path;
}

/** The reverse of tildePath, for comparing and for requests. */
export function fullPath(path: string, home: string): string {
  const h = home.replace(/\/+$/, "");
  if (!h) return path;
  if (path === "~") return h;
  return path.startsWith("~/") ? h + path.slice(1) : path;
}
