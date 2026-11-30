/** One light follows the selected view. Hover and keyboard focus never move it.
 * Coordinates are in the nav's scroll content, so scrolling does not detach it. */
export function sidebarIndicator(node: HTMLElement, _view: string) {
  const marker = document.createElement("span");
  marker.className = "sidebar-indicator";
  marker.setAttribute("aria-hidden", "true");
  node.append(marker);
  let frame = 0, readyFrame = 0, initial = true, destroyed = false;
  function measure() {
    frame = 0;
    if (destroyed) return;
    const selected = node.querySelector<HTMLElement>('[aria-current="page"]');
    marker.hidden = !selected;
    if (!selected) return;
    const parent = node.getBoundingClientRect(), row = selected.getBoundingClientRect();
    const height = row.height * .58;
    marker.style.height = `${height}px`;
    marker.style.transform = `translateY(${row.top - parent.top + node.scrollTop + (row.height - height) / 2}px)`;
    if (initial) {
      initial = false;
      readyFrame = requestAnimationFrame(() => marker.classList.add("ready"));
    }
  }
  function schedule() { if (!frame && !destroyed) frame = requestAnimationFrame(measure); }
  const resize = new ResizeObserver(schedule);
  resize.observe(node);
  // Reordering/hiding views and scale/font changes can move a row without
  // changing the nav's overall height. Observe the rows as well as the nav.
  const observeRows = () => {
    resize.disconnect(); resize.observe(node);
    node.querySelectorAll<HTMLElement>("[data-item]").forEach(row => resize.observe(row));
    schedule();
  };
  const children = new MutationObserver(observeRows);
  children.observe(node, { childList: true });
  observeRows();
  return {
    update: schedule,
    destroy() {
      destroyed = true; cancelAnimationFrame(frame); cancelAnimationFrame(readyFrame);
      resize.disconnect(); children.disconnect(); marker.remove();
    },
  };
}
