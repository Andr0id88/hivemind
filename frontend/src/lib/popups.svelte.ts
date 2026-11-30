// Register visible popup surfaces, including non-modal menus. Counting keeps
// the background paused when one popup closes while another is still open.
export const popups = $state({ count: 0 });

export function popup(_node: HTMLElement) {
  popups.count++;
  return { destroy() { popups.count--; } };
}
