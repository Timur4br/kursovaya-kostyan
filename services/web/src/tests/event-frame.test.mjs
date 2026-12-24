import test from 'node:test';
import assert from 'node:assert/strict';
import { pixelBox } from '../static/event-frame.mjs';

test('uses normalized xyxy edges, not box dimensions, on a non-square frame', () => {
  assert.deepEqual(pixelBox([0.1, 0.2, 0.5, 0.8], 1000, 500), { x: 100, y: 100, width: 400, height: 300 });
  assert.deepEqual(pixelBox([0, 0, 1, 1], 320, 480), { x: 0, y: 0, width: 320, height: 480 });
});

test('includes partial pixels up to the right and bottom edges', () => {
  assert.deepEqual(pixelBox([0.999, 0.999, 1, 1], 640, 480), { x: 639, y: 479, width: 1, height: 1 });
  assert.deepEqual(pixelBox([0.15, 0.25, 0.43, 0.62], 10, 10), { x: 1, y: 2, width: 4, height: 5 });
});

test('missing or malformed boxes show the original frame without a false outline', () => {
  for (const box of [undefined, null, [], [0, 0, 1], [0, 0, 1, 1, 0], [0, 0, 0, 1], [0, 1, 1, 0],
    [0, 0, 1.1, 1], [-1, 0, 1, 1], [0, NaN, 1, 1], [0, 0, '1', 1]]) {
    assert.equal(pixelBox(box, 640, 480), null);
  }
});
