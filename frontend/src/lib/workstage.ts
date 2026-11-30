// Where a piece of work stands: the Work view's groups, from its task (made
// by hand or by the board) and its board item, either of which may be
// missing. Pure, so the node tests can import it.

export type Stage = "needs" | "running" | "review" | "ready" | "stopped" | "queued" | "done";

/** The groups, in the order the view shows them, with what each means. */
export const STAGES: { id: Stage; name: string; hint: string }[] = [
  { id: "needs", name: "Needs you", hint: "asking permission, or its turn is over" },
  { id: "running", name: "Running", hint: "an agent is working in its worktree" },
  { id: "review", name: "In review", hint: "another vendor reads the change" },
  { id: "ready", name: "Checks passed", hint: "required command passed for current code; inspect before merging" },
  { id: "stopped", name: "Agent stopped", hint: "no agent running: merge, discard, or open it again" },
  { id: "queued", name: "Queued", hint: "waiting for the board to start it" },
  { id: "done", name: "Done", hint: "merged, discarded or failed" },
];

/** The stage of the work a task and a board item describe. */
export function stageOf(task?: { live: string; state: string; checkReady?: boolean }, item?: { state: string }): Stage {
  if (task && task.state !== "open") return "done";
  if (item && (item.state === "done" || item.state === "failed")) return "done";
  if (!task) return item?.state === "queued" ? "queued" : "running";
  if (task.live === "permission") return "needs";
  if (item?.state === "review") return "review";
  if (task.checkReady && task.live !== "working") return "ready";
  if (item?.state === "ready") return "needs";
  if (task.live === "idle") return "needs";
  if (task.live === "stopped") return "stopped";
  return "running";
}
