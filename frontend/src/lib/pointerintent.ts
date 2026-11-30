// Keyboard first: a list that opens under a resting pointer must not select
// the row the pointer happens to be over. The browser sends mouseenter (and
// WebKit a mousemove at the same spot) when a row appears under it, so hover
// selects only after the pointer has really moved since the list opened.

export interface PointerIntent {
  /** A pointer event over a row: select runs once the pointer has moved. */
  over(e: { clientX: number; clientY: number }, select: () => void): void;
  /** The list (re)opened: wait for movement again. */
  reset(): void;
}

export function pointerIntent(): PointerIntent {
  let last: { x: number; y: number } | null = null;
  return {
    // Only an event at a new spot is the user's: the first one after opening
    // and any at the same spot (rows redrawn under it) only note where it is.
    over(e, select) {
      const moved = !!last && (e.clientX !== last.x || e.clientY !== last.y);
      last = { x: e.clientX, y: e.clientY };
      if (moved) select();
    },
    reset() { last = null; },
  };
}
