export interface ImageCamera { zoom: number; x: number; y: number }
export interface ItemView { scrollTop?: number; readingScale?: number; image?: ImageCamera }
export interface ImageSize { width: number; height: number }
export const fittedCamera = (): ImageCamera => ({ zoom: 0, x: .5, y: .5 });
export const clamp = (value: number, low: number, high: number) => Math.max(low, Math.min(high, Number.isFinite(value) ? value : low));
export function camera(value?: ImageCamera): ImageCamera {
  return value ? { zoom: value.zoom === 0 ? 0 : clamp(value.zoom, .05, 32), x: clamp(value.x, 0, 1), y: clamp(value.y, 0, 1) } : fittedCamera();
}
export function metrics(image: ImageSize, viewport: ImageSize, view: ImageCamera) {
  const fit = image.width > 0 && image.height > 0 && viewport.width > 0 && viewport.height > 0 ? Math.min(viewport.width / image.width, viewport.height / image.height) : 1;
  const scale = view.zoom || fit;
  const width = image.width * scale, height = image.height * scale;
  return { fit, scale, width, height, paddingX: Math.max(0, (viewport.width - width) / 2), paddingY: Math.max(0, (viewport.height - height) / 2) };
}
export function scrollFor(view: ImageCamera, image: ImageSize, viewport: ImageSize) {
  const m = metrics(image, viewport, view);
  return { x: clamp(view.x * m.width + m.paddingX - viewport.width / 2, 0, Math.max(0, m.width - viewport.width)), y: clamp(view.y * m.height + m.paddingY - viewport.height / 2, 0, Math.max(0, m.height - viewport.height)) };
}
export function cameraAtScroll(view: ImageCamera, image: ImageSize, viewport: ImageSize, left: number, top: number): ImageCamera {
  const m = metrics(image, viewport, view);
  return { zoom: view.zoom, x: m.width ? clamp((left + viewport.width / 2 - m.paddingX) / m.width, 0, 1) : .5, y: m.height ? clamp((top + viewport.height / 2 - m.paddingY) / m.height, 0, 1) : .5 };
}

// Fit can legitimately be outside persisted zoom bounds (a huge scan or icon).
// Incremental controls must never move in the opposite direction at a boundary.
export function incrementalZoom(scale: number, direction: 1 | -1): number | null {
  if ((direction < 0 && scale <= .05) || (direction > 0 && scale >= 32)) return null;
  return clamp(scale * (direction > 0 ? 1.25 : .8), .05, 32);
}
