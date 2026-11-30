/** Ctrl J/K are the down/up equivalents while choosing in a menu. */
export function menuStep(e: KeyboardEvent): 1 | -1 | null {
  if (!e.ctrlKey || e.altKey || e.metaKey || e.shiftKey || e.isComposing) return null;
  const key = e.key.toLowerCase();
  return key === "j" ? 1 : key === "k" ? -1 : null;
}

/** Native selects need a real value change, rather than a synthetic arrow. */
export function changeSelect(e: KeyboardEvent): boolean {
  const step = menuStep(e);
  const select = e.target instanceof HTMLSelectElement ? e.target : null;
  if (step === null || !select || select.multiple) return false;
  e.preventDefault();
  e.stopPropagation();
  if (select.matches(":disabled")) return true;
  const options = [...select.options].filter((option) =>
    !option.disabled && !option.hidden && !option.closest("optgroup:disabled"));
  if (!options.length) return true;
  const current = options.indexOf(select.options[select.selectedIndex]);
  const next = current < 0 ? (step === 1 ? 0 : options.length - 1)
    : Math.max(0, Math.min(options.length - 1, current + step));
  if (options[next].selected) return true;
  select.selectedIndex = options[next].index;
  select.dispatchEvent(new Event("input", { bubbles: true }));
  select.dispatchEvent(new Event("change", { bubbles: true }));
  return true;
}

/** A dialog field's letter: Alt and the letter from anywhere in the dialog,
 *  the plain letter only where it would not be typed. */
export function fieldJump(e: KeyboardEvent, letter: string, typing: boolean): boolean {
  if (e.ctrlKey || e.metaKey || e.shiftKey || e.isComposing || e.key.toLowerCase() !== letter) return false;
  return e.altKey || !typing;
}
