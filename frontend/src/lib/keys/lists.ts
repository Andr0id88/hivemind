// Movement in a list: any element marked data-list whose items are marked
// data-item (and focusable). j/k move focus, g g / G jump, Enter opens.
function items(list: HTMLElement): HTMLElement[] {
  return [...list.querySelectorAll<HTMLElement>("[data-item]")].filter((el) => el.offsetParent !== null);
}

function current(list: HTMLElement, all: HTMLElement[]): number {
  const a = document.activeElement as HTMLElement | null;
  return a ? all.findIndex((el) => el === a || el.contains(a)) : -1;
}

export function move(list: HTMLElement | null, to: "down" | "up" | "first" | "last") {
  if (!list) return;
  const all = items(list);
  if (!all.length) return;
  const i = current(list, all);
  const next = to === "first" ? 0 : to === "last" ? all.length - 1 : i < 0 ? 0 : Math.max(0, Math.min(all.length - 1, i + (to === "down" ? 1 : -1)));
  all[next].focus();
  all[next].scrollIntoView({ block: "nearest" });
}

export function open(list: HTMLElement | null) {
  if (!list) return;
  const all = items(list);
  const i = current(list, all);
  if (i >= 0) all[i].click();
}
