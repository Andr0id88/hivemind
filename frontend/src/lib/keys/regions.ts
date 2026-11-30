/** Navigation shared by the issue menu and its list/inspector views. */
export function editable(target: EventTarget | null): boolean {
  return target instanceof Element && !!target.closest('input,textarea,select,[contenteditable]:not([contenteditable="false"]),[role="textbox"]');
}
export function direction(e: Pick<KeyboardEvent,'key'|'ctrlKey'|'metaKey'|'altKey'|'shiftKey'|'isComposing'>): 'next'|'previous'|'left'|'right'|'first'|'last'|null {
  if (e.isComposing || e.metaKey || e.altKey) return null;
  if (e.ctrlKey) return !e.shiftKey && e.key === 'j' ? 'next' : !e.shiftKey && e.key === 'k' ? 'previous' : null;
  if (e.key === 'G' || e.key === 'End') return 'last';
  if (e.shiftKey) return null;
  return ({j:'next',k:'previous',h:'left',l:'right',ArrowDown:'next',ArrowUp:'previous',ArrowLeft:'left',ArrowRight:'right',Home:'first'} as const)[e.key] ?? null;
}
export function controls(root?: HTMLElement): HTMLElement[] {
  return [...(root?.querySelectorAll<HTMLElement>('button,summary,input,select,textarea,a[href],[tabindex="0"]') ?? [])]
    .filter(el => !el.matches(':disabled') && el.getClientRects().length > 0);
}
// Row navigation follows semantic list items. Other controls in a row, such
// as batch checkboxes, retain their normal Tab/Space interaction. Menus without
// explicit items keep their existing control-by-control navigation.
export function listItems(root?: HTMLElement): HTMLElement[] {
  const rows = [...(root?.querySelectorAll<HTMLElement>('[data-item]') ?? [])];
  return rows.length ? rows.filter(el => !el.matches(':disabled') && el.getClientRects().length > 0) : controls(root);
}
export function regionKey(e: KeyboardEvent, list?: HTMLElement, panel?: HTMLElement): boolean {
  if (editable(e.target) || (e.target as Element)?.closest?.('[aria-label="Document"]')) return false;
  const move = direction(e);
  if (!move) return false;
  const inPanel = panel?.contains(document.activeElement);
  let target: HTMLElement | undefined;
  if (move === 'left') {
    const rows = listItems(list);
    target = rows.find(el => el.matches('[aria-current="true"],.current,.sel')) ?? rows[0];
  }
  else if (move === 'right') target = controls(panel)[0] ?? panel;
  else {
    const all = inPanel ? controls(panel) : listItems(list);
    const i = all.findIndex(el => el === document.activeElement || el.contains(document.activeElement));
    target = all[move === 'first' ? 0 : move === 'last' ? all.length-1 : i < 0 ? 0 : Math.max(0,Math.min(all.length-1,i+(move === 'next'?1:-1)))];
  }
  if (!target) return false;
  if(target === panel && !target.hasAttribute('tabindex')) target.tabIndex = -1;
  e.preventDefault();e.stopPropagation();target.focus();target.scrollIntoView({block:'nearest'});return true;
}
