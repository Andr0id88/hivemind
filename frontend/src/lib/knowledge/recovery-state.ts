import { SvelteMap } from "svelte/reactivity";
import { drafts, rememberRecovery, discardRecovery, clearRecovery, type Document } from "../api/knowledge";
import { errText } from "../api/rpc";

// Serialize edits/removals/save barriers so an older autosave cannot resurrect
// a discarded draft or race a successful document save. Never use localStorage.
export const recoveryStatus = new SvelteMap<string, string>();
const pending = new Map<string, { scope: string; doc: Document; text: string; version: number }>();
const versions = new Map<string, number>();
let timer: ReturnType<typeof setTimeout> | undefined;
let queue: Promise<void> = Promise.resolve();
export const draftKey = (scope: string, path: string) => `${scope}\0${path}`;
export function rememberDraft(scope: string, doc: Document, text: string) {
  const key = draftKey(scope, doc.path);
  if (text !== doc.text) drafts.set(key, {doc, text}); else drafts.delete(key);
  const version = (versions.get(key) ?? 0) + 1; versions.set(key, version);
  pending.set(key, {scope, doc, text, version});
  recoveryStatus.set(key, "Saving recovery copy…");
  clearTimeout(timer); timer = setTimeout(() => { void flushRecovery(); }, 400);
}
export function flushRecovery(): Promise<void> {
  clearTimeout(timer); timer = undefined;
  const batch = [...pending]; pending.clear();
  queue = queue.catch(() => {}).then(async () => {
    for (const [key, d] of batch) {
      try {
        await rememberRecovery(d.scope, d.doc, d.text);
        if (versions.get(key) === d.version) recoveryStatus.set(key, "Recovery copy saved locally");
      } catch (e) { if (versions.get(key) === d.version) recoveryStatus.set(key, `Recovery not saved: ${errText(e)}`); }
    }
  });
  return queue;
}
export async function forgetRecovery(id: string) { await flushRecovery(); await discardRecovery(id); }
export async function clearAllRecovery() {
  await flushRecovery(); await clearRecovery();
  for (const key of drafts.keys()) recoveryStatus.set(key, "Recovery cleared; the next edit saves a new copy");
}
