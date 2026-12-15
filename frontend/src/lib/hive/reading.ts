import type { Terminal } from "@xterm/xterm";

// Keep only a coarse silhouette of the visible rows. This lives below xterm,
// so the text, cursor and selections never inherit the backdrop's opacity.
// No strings, history or per-frame scans are needed.
export function watchReading(term: Terminal, layer: HTMLCanvasElement) {
  const ctx = layer.getContext("2d")!;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let previous = "";
  const width = 128;
  function paint() {
    timer = undefined;
    if (document.hidden || !term.element?.isConnected) return;
    const { cols, rows } = term;
    const b = term.buffer.active,
      cell = b.getNullCell();
    const cutoff = layer.clientWidth < 600 ? 0 : Math.floor(cols * 0.26);
    const edges = new Uint8Array(rows);
    const cursorRow = b.baseY + b.cursorY - b.viewportY;
    for (let y = 0; y < rows; y++) {
      const line = b.getLine(b.viewportY + y);
      if (!line) continue;
      let end = y === cursorRow ? b.cursorX + 1 : 0;
      // On narrow screens the hive can extend across the entire terminal.
      for (let x = cols - 1; x >= Math.max(end, cutoff); x--) {
        const value = line.getCell(x, cell);
        if (!value) continue;
        const code = value.getCode();
        if ((code !== 0 && code !== 32) || value.isInverse() || value.isUnderline()) {
          end = x + Math.max(1, value.getWidth());
          break;
        }
      }
      edges[y] = Math.min(width, Math.ceil((width * end) / cols));
    }
    const colour = getComputedStyle(layer).getPropertyValue("--term-bg").trim();
    const key = colour + edges.join(",");
    if (previous === key) return;
    previous = key;
    layer.width = width;
    layer.height = rows;
    ctx.fillStyle = colour;
    for (let y = 0; y < rows; y++) {
      // Pad one neighbouring row for terminal insets and soften the edge.
      const edge = Math.max(edges[y - 1] || 0, edges[y], edges[y + 1] || 0);
      if (!edge) continue;
      ctx.globalAlpha = 0.78;
      ctx.fillRect(0, y, edge + 2, 1);
      for (let i = 0; i < 12; i++) {
        ctx.globalAlpha = 0.39 * (1 + Math.cos((Math.PI * i) / 12));
        ctx.fillRect(edge + 2 + i, y, 1, 1);
      }
    }
  }
  function schedule() {
    if (!document.hidden && timer === undefined) timer = setTimeout(paint, 100);
  }
  const render = term.onRender(schedule);
  document.addEventListener("visibilitychange", schedule);
  schedule();
  return () => {
    clearTimeout(timer);
    render.dispose();
    document.removeEventListener("visibilitychange", schedule);
  };
}
