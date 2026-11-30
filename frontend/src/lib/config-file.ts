// Opens config.toml in the user's editor, in a new shell tab.
import { terminals } from "./terminals.svelte";
import { go } from "./keys/global";

const quote = (s: string) => `'${s.replaceAll("'", "'\\''")}'`;

export async function openConfigFile(path: string): Promise<void> {
  const tab = await terminals.open({ kind: "shell", dir: "" });
  terminals.type(tab.id, `mkdir -p ${quote(path.replace(/\/[^/]*$/, ""))} && \${EDITOR:-vi} ${quote(path)}\r`);
  go("terminals");
}
