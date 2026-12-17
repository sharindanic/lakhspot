import test from 'node:test';
import assert from 'node:assert/strict';
import { outputSize, clampMask, maskRect, padBox, mergeBoxes } from '../src/lib/mask.js';
import { lakh, day } from '../src/lib/format.js';

test('output is capped at 1280 on the long side and never upscaled', () => {
  assert.deepEqual(outputSize(4032, 3024), { width: 1280, height: 960 });
  assert.deepEqual(outputSize(800, 600), { width: 800, height: 600 });
});

test('mask rectangles round outward and stay inside the photo', () => {
  assert.deepEqual(maskRect({ x: 0.25, y: 0.5, w: 0.125, h: 0.0625 }, 1024, 1024), { x: 256, y: 512, w: 128, h: 64 });
  const r = maskRect({ x: 0.1005, y: 0.2003, w: 0.0999, h: 0.0501 }, 1000, 1000);
  assert.ok(r.x <= 100.5 && r.y <= 200.3 && r.x + r.w >= 200.4 && r.y + r.h >= 250.4, 'covers the whole mask');
  assert.deepEqual(maskRect({ x: 0.95, y: 0.95, w: 0.2, h: 0.2 }, 100, 100), { x: 95, y: 95, w: 5, h: 5 });
});

test('clampMask keeps a mask on the photo with a minimum size', () => {
  const m = clampMask({ x: -0.2, y: 0.99, w: 0.001, h: 0.5 });
  assert.equal(m.x, 0);
  assert.ok(m.y + m.h <= 1 && m.w >= 0.02);
});

test('padBox grows a detection on every side', () => {
  const p = padBox({ x: 0.4, y: 0.4, w: 0.2, h: 0.1 }, 0.2);
  assert.ok(Math.abs(p.x - 0.36) < 1e-9 && Math.abs(p.w - 0.28) < 1e-9 && Math.abs(p.h - 0.14) < 1e-9);
});

test('overlapping detections merge; separate plates stay separate', () => {
  const out = mergeBoxes([
    { x: 0.1, y: 0.1, w: 0.1, h: 0.05, score: 0.5 },
    { x: 0.15, y: 0.12, w: 0.1, h: 0.05, score: 0.9 },
    { x: 0.7, y: 0.7, w: 0.1, h: 0.05, score: 0.6 },
  ]);
  assert.equal(out.length, 2);
  assert.ok(Math.abs(out[0].w - 0.15) < 1e-9 && out[0].score === 0.9);
});

test('lakh and date formatting', () => {
  assert.equal(lakh(13950000), '139.5');
  assert.equal(lakh(123400000), '1,234');
  assert.equal(lakh(6600000), '66');
  assert.equal(lakh(6650000), '66.5');
  assert.equal(day('2026-11-23'), '23 Nov 2026');
});
