// The list the list keys (j, k, Enter…) act in for where focus is: the
// data-list around the focused data-item. Not when focus is on a control
// of its own inside an item (a card's Remove, a run's Cancel): Enter must
// press that, not open the item.
interface Node { tagName: string; hasAttribute(a: string): boolean; isContentEditable?: boolean; parentElement: Node | null }

const CONTROLS = new Set(["BUTTON", "A", "INPUT", "SELECT", "TEXTAREA", "SUMMARY"]);

export function listOf<T extends Node>(target: T | null): T | null {
  let item: Node | null = null;
  for (let n: Node | null = target; n; n = n.parentElement) {
    if (n.hasAttribute("data-item")) { item = n; break; }
  }
  if (!item) return null;
  for (let n: Node | null = target; n && n !== item; n = n.parentElement) {
    if (CONTROLS.has(n.tagName) || n.isContentEditable) return null;
  }
  for (let n: Node | null = item.parentElement; n; n = n.parentElement) {
    if (n.hasAttribute("data-list")) return n as T;
  }
  return null;
}
