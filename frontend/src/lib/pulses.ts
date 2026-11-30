// The app's one Activity: the inbox and the Overview's status feed it, and
// the terminal background, while it is shown, listens.
import { Activity, type Pulse } from "./activity";

const activity = new Activity();
const listeners = new Set<(p: Pulse) => void>();
const emit = (ps: Pulse[]) => { for (const p of ps) for (const l of listeners) l(p); };

export const observeStatus = (agents: { id: string; today: { tokens: number } }[]) => emit(activity.status(agents));
const sessionListeners = new Set<() => void>();
export const observeInbox = (items: { agent: string; session: string; state: string; project?: string }[]) => {
  emit(activity.inbox(items));
  for (const l of sessionListeners) l();
};

/** Calls fn after every inbox read until the returned function is called. */
export function onSessions(fn: () => void): () => void {
  sessionListeners.add(fn);
  return () => { sessionListeners.delete(fn); };
}
export const working = () => activity.working();
export const waiting = () => activity.waiting();
export const sessions = () => activity.sessions();

/** Calls fn for each pulse until the returned function is called. */
export function onPulse(fn: (p: Pulse) => void): () => void {
  listeners.add(fn);
  return () => { listeners.delete(fn); };
}
