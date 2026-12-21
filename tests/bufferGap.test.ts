import { test } from 'node:test';
import assert from 'node:assert/strict';
import { pastGap } from '../src/lib/bufferGap.ts';

const ranges = (...r: [number, number][]) => ({ length: r.length, start: (i: number) => r[i][0], end: (i: number) => r[i][1] });

test('REQ-0010: playback steps over the gap between the start of sound and picture', () => {
  assert.equal(pastGap(ranges([70.33, 169.75]), 70), 70.38); // Omroep Flevoland, 2026-12-21
  assert.equal(pastGap(ranges([0, 10], [10.5, 20]), 10), 10.55);
});

test('REQ-0010: a playhead that can play, or a real hole, is left alone', () => {
  assert.equal(pastGap(ranges([70, 169]), 70), null);
  assert.equal(pastGap(ranges([80, 169]), 70), null);
  assert.equal(pastGap(ranges([0, 10]), 12), null);
  assert.equal(pastGap(ranges(), 0), null);
});
