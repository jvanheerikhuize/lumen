import { test } from 'node:test';
import assert from 'node:assert/strict';
import { CastMeter } from '../src/lib/castMeter.ts';
import type { JournalEvent } from '../src/lib/playJournal.ts';

function run(steps: [state: string, seconds: number][], excuseAt = -1) {
  const sent: JournalEvent[] = [];
  let t = 1_000_000;
  const m = new CastMeter('a', (e) => sent.push(e), () => t);
  steps.forEach(([state, s], i) => {
    if (i === excuseAt) m.excuse();
    m.see({ id: 'a', live: true, state: state as never });
    t += s * 1000;
  });
  m.end();
  m.end();
  return sent;
}

test('REQ-0018: a television that keeps halting shows in the numbers', () => {
  const [e, ...more] = run([['loading', 3], ['buffering', 4], ['playing', 1], ['buffering', 4], ['playing', 1], ['buffering', 4], ['playing', 1]]);
  assert.deepEqual(e, { event: 'cast_end', live: true, played_s: 3, halt_ms: 8000, halts: 2 });
  assert.equal(more.length, 0);
});

test('REQ-0018: loading at the start, a pause and a seek are not halts', () => {
  assert.deepEqual(run([['buffering', 5], ['playing', 60], ['paused', 300], ['playing', 10]])[0], { event: 'cast_end', live: true, played_s: 70, halt_ms: 0, halts: 0 });
  assert.deepEqual(run([['playing', 60], ['buffering', 7], ['playing', 10]], 1)[0], { event: 'cast_end', live: true, played_s: 70, halt_ms: 0, halts: 0 });
  assert.equal(run([['loading', 9], ['failed', 0]]).length, 0);
});
