// Prefer the view's writing field, then its search, then another text input.
// Hidden, disabled and read-only fields cannot take useful typing focus.
export function focusInput(root: ParentNode | null): boolean {
  if (!root) return false;
  for (const selector of ["[data-primary-input]", "[data-filter]", 'textarea, input:not([type]), input[type=text], input[type=search], input[type=email], input[type=url], input[type=number], input[type=password], [contenteditable=true]']) {
    const field = [...root.querySelectorAll<HTMLElement>(selector)].find((el) =>
      el.getClientRects().length > 0 && !el.matches(':disabled, [readonly], [aria-disabled="true"]'));
    if (field) { field.focus(); return true; }
  }
  return false;
}
