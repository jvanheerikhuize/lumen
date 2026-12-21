import { test } from 'node:test';
import assert from 'node:assert/strict';
import { giveUpReason, isStillPicture, type PrepareState } from '../src/lib/failover.ts';

const MB = 1024 * 1024;
const s = (p: Partial<PrepareState>): PrepareState => ({ state: 'buffering', headBytes: 0, headTarget: 30 * MB, peers: 5, downloadSpeed: 0, ...p });

test('REQ-0005: a source that is nearly ready and downloading is not dropped at 90 seconds', () => {
  const nearly = s({ headBytes: 30 * MB, downloadSpeed: 13 * MB }); // seen on 2026-12-21: 99%, 13 MB/s
  assert.equal(giveUpReason(nearly, 95_000), null);
  assert.equal(giveUpReason(nearly, 181_000), 'slow');
});

test('REQ-0005: a source without peers, data or hope is dropped', () => {
  assert.equal(giveUpReason(s({ peers: 0 }), 24_000), null);
  assert.equal(giveUpReason(s({ peers: 0 }), 26_000), 'no_peers');
  assert.equal(giveUpReason(s({ downloadSpeed: 0.1 * MB }), 31_000), 'slow');
  assert.equal(giveUpReason(s({ downloadSpeed: 1 * MB }), 31_000), null);
  assert.equal(giveUpReason(s({ headBytes: 30 * MB, downloadSpeed: 1000 }), 91_000), 'slow');
  assert.equal(giveUpReason(s({ state: 'connecting', headTarget: 0, downloadSpeed: MB }), 91_000), 'slow');
  assert.equal(giveUpReason(s({ state: 'error' }), 0), 'error');
  assert.equal(giveUpReason(s({ state: 'ready' }), 500_000), null);
});

test('REQ-0005: a cover picture is not a film', () => {
  assert.equal(isStillPicture({ video: 'mjpeg', duration: 0 }), true); // probed live on 2026-12-21
  assert.equal(isStillPicture({ video: 'mjpeg', duration: 5400 }), false); // an old camera's film
  assert.equal(isStillPicture({ video: 'h264', duration: 0 }), false);
  assert.equal(isStillPicture(null), false);
});
