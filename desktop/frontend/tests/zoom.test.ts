import { test } from "node:test";
import assert from "node:assert/strict";
import { clampScale, fit, maxScale, minScale, zoomAt } from "../src/lib/zoom.ts";

test("a large image is fitted inside the window, centred", () => {
  const v = fit(4000, 2000, 1000, 800);
  assert.ok(v.scale < 1);
  assert.ok(4000 * v.scale <= 1000 - 96 + 0.001);
  assert.ok(Math.abs(v.x - (1000 - 4000 * v.scale) / 2) < 0.001);
});

test("a small image isn't blown up when fitted", () => {
  assert.equal(fit(200, 100, 1000, 800).scale, 1);
});

test("zoom stays between the limits", () => {
  assert.equal(clampScale(100), maxScale);
  assert.equal(clampScale(0), minScale);
});

test("zooming keeps the point under the cursor in place", () => {
  const v = { scale: 1, x: 100, y: 50 };
  const cx = 400;
  const cy = 300;
  const imgX = (cx - v.x) / v.scale;
  const imgY = (cy - v.y) / v.scale;
  const z = zoomAt(v, 2.5, cx, cy);
  assert.ok(Math.abs(z.x + imgX * z.scale - cx) < 0.001);
  assert.ok(Math.abs(z.y + imgY * z.scale - cy) < 0.001);
});
