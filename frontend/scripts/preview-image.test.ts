import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as viewer from '../src/lib/preview-view.ts';

test('fit width follows the viewport and keeps its scroll position after restoring', () => {
  const image = { width: 1000, height: 4000 }, viewport = { width: 500, height: 400 };
  const width = viewer.camera({ zoom: 0, x: .5, y: 0, fitWidth: true });
  assert.equal(viewer.metrics(image, viewport, width).height, 2000);
  assert.equal(viewer.scrollFor(width, image, viewport).y, 0);
  const panned = viewer.cameraAtScroll(width, image, viewport, 0, 300);
  const restored = viewer.camera(panned);
  const larger = { width: 800, height: 600 };
  assert.equal(viewer.metrics(image, larger, restored).width, 800);
  assert.equal(viewer.scrollFor(restored, image, larger).y, 500);
});

test('double-click keeps the pointed image pixel in place, accounting for padding and pan', () => {
  const image = { width: 1200, height: 800 }, viewport = { width: 600, height: 500 };
  // Fitted to 600 × 400 and vertically centered. (200, 150) points at pixel (400, 200).
  const first = viewer.zoomAtPoint(viewer.fittedCamera(), image, viewport, 0, 0, 200, 150);
  assert.deepEqual(viewer.scrollFor(first, image, viewport), { x: 200, y: 50 });
  const next = viewer.zoomAtPoint(first, image, viewport, 200, 50, 200, 150);
  assert.deepEqual(viewer.scrollFor(next, image, viewport), { x: 600, y: 250 });
});

test('double-click respects the zoom cap even on a tiny fitted image', () => {
  const fit = viewer.fittedCamera();
  assert.deepEqual(viewer.zoomAtPoint(fit, { width: 1, height: 1 }, { width: 500, height: 400 }, 0, 0, 20, 20), fit);
});
