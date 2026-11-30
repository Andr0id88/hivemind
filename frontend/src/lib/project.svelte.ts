// All projects is the default. Scope affects browsing and prefills new
// forms; it never changes the directory of an existing terminal or draft.
export const project = $state({ dir: "" });
export function inProject(dir: string, scope = project.dir): boolean {
  return !scope || dir === scope || dir.startsWith(scope.replace(/\/+$/, "") + "/");
}
