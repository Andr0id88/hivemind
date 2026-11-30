/** Suggestions never identify a tmux window; duplicate labels are harmless. */
export function windowName(dir: string, agent: string, task = ""): string {
  const project = dir.trim().replace(/\/+$/, "").split("/").pop() || "Home";
  return [...(task.trim() ? [task.trim()] : []), project, agent || "shell"].join(" · ").replace(/[\x00-\x1f\x7f]/g, " ").slice(0, 80);
}

export function validWindowName(name: string): boolean {
  return !!name.trim() && [...name.trim()].length <= 80 && !/[\x00-\x1f\x7f-\x9f]/.test(name);
}
