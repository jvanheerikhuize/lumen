import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cannotKeepUp, giveUpReason, isStillPicture, SpeedMean, type PrepareState } from '../src/lib/failover.ts';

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

test('REQ-0005: one slow moment does not drop a source that downloads well', () => {
  // Seen on 2026-12-22 with blocks of 8 MB: half the start in, dropped at a dip to 90 kB/s.
  const mean = new SpeedMean();
  const half = (speed: number) => s({ headBytes: 8 * MB, headTarget: 16 * MB, downloadSpeed: speed });
  let speed = 0;
  [800, 900, 163, 816, 500, 700, 90].forEach((kb, i) => (speed = mean.add(40_000 + i * 1500, kb * 1024)));
  assert.equal(giveUpReason(half(90 * 1024 * 0.9), 58_000), 'slow');
  assert.equal(giveUpReason(half(speed), 58_000), null);
  // A swarm that has really dried up is still left.
  for (let i = 0; i < 14; i++) speed = mean.add(52_000 + i * 1500, 50 * 1024);
  assert.equal(giveUpReason(half(speed), 73_000), 'slow');
});

test('REQ-0005: a ready source that is too slow is left, also before the first picture', () => {
  const held = { wanted: true, heldMs: 46_000, bytesPerSec: 2 * MB, downloadSpeed: MB, complete: false };
  assert.equal(cannotKeepUp(held), true);
  assert.equal(cannotKeepUp({ ...held, heldMs: 44_000 }), false);
  assert.equal(cannotKeepUp({ ...held, wanted: false }), false); // paused by the viewer
  assert.equal(cannotKeepUp({ ...held, downloadSpeed: 2 * MB }), false);
  assert.equal(cannotKeepUp({ ...held, complete: true }), false);
  assert.equal(cannotKeepUp({ ...held, bytesPerSec: 0 }), false); // length not known
});
