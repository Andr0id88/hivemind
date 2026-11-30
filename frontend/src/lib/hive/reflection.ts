/** Static shading for the terminal's near-black glass surface.
 * Ordinary 8-bit gradients become long solid bands after the reading mask and
 * wallpaper opacity. Stochastic rounding spreads those few levels over space,
 * preserving the average light without a moving noise layer or a blur pass.
 * Called only when the viewport/theme changes, never from the animation loop.
 */
export function paintReflection(
  ctx: CanvasRenderingContext2D, w: number, h: number,
  depth: boolean, sheen: string, etch: string,
) {
  const sample = document.createElement('canvas');
  sample.width = sample.height = 1;
  const S = sample.getContext('2d')!;
  const rgb = (color: string) => {
    S.clearRect(0, 0, 1, 1);
    S.fillStyle = color;
    S.fillRect(0, 0, 1, 1);
    return S.getImageData(0, 0, 1, 1).data;
  };
  const metal = rgb(sheen), grid = rgb(etch);
  const { width, height } = ctx.canvas;
  const pixels = ctx.createImageData(width, height), p = pixels.data;
  const sx = w / width, sy = h / height;
  const smooth = (v: number) => {
    const t = Math.max(0, Math.min(1, v));
    return t * t * (3 - 2 * t);
  };
  const line = (n: number) => Math.max(0, .75 - Math.abs((n % 48) - 24));
  const ax = w * .66, ay = h * .18, dx = w * .27, dy = h * .72;
  const lengthSquared = dx * dx + dy * dy, radius = Math.max(w, h) * .62;

  for (let py = 0; py < height; py++) {
    const y = (py + .5) * sy;
    for (let px = Math.floor(width * .38); px < width; px++) {
      const x = (px + .5) * sx, reading = smooth((x / w - .38) / .40);
      const t = ((x - ax) * dx + (y - ay) * dy) / lengthSquared;
      const band = t < .54 ? smooth((t - .40) / .14) : 1 - smooth((t - .54) / .18);
      const glow = depth ? .65 * smooth(1 - Math.hypot(x - w * .75, y - h * .50) / radius) : 0;
      const light = glow + (1 - glow) * band;
      // Preserve the stationary etched grid, with subpixel coverage at any DPR.
      const gridAlpha = depth ? .025 * Math.max(line(x), line(y)) : 0;
      // A stable, nonrepeating spatial hash. A shared threshold keeps the hue
      // neutral between channels; eight-level steps survive low group opacity.
      let hash = Math.imul(px ^ Math.imul(py, 374761393), 668265263);
      hash = Math.imul(hash ^ (hash >>> 13), 1274126177);
      const noise = ((hash ^ (hash >>> 16)) >>> 0) / 4294967296;
      const at = (py * width + px) * 4;
      for (let c = 0; c < 3; c++) {
        const value = (metal[c] * light * (1 - gridAlpha) + grid[c] * gridAlpha) * reading;
        p[at + c] = Math.min(255, Math.floor(value / 8 + noise) * 8);
      }
      p[at + 3] = 255;
    }
  }
  ctx.putImageData(pixels, 0, 0);
}
