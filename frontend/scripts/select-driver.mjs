// Interact with the actual shared listbox, including its keyboard commit path.
export async function selectOption(control, value) {
  await control.focus();
  await control.press('Enter');
  const root = control.locator('..');
  const option = root.locator('[role="option"]').filter({ visible: true });
  const candidate = option.locator(`xpath=self::*[@data-value=${xpathString(String(typeof value === 'object' ? value.value : value))}]`);
  await candidate.waitFor();
  if (await candidate.getAttribute('aria-disabled') === 'true') throw new Error('Cannot select a disabled option');
  // Filter by the rendered label, then use Enter so controller/focus behavior is exercised.
  const label = await candidate.locator('span').first().innerText();
  const search = root.getByRole('combobox').filter({ visible: true }).last();
  await search.fill(label);
  await search.press('Enter');
}
function xpathString(value) {
  if (!value.includes("'")) return `'${value}'`;
  return 'concat(' + value.split("'").map(v=>`'${v}'`).join(',"\'",') + ')';
}
export const selectValue = control => control.getAttribute('data-value');
