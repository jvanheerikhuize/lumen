import { test } from 'node:test';
import assert from 'node:assert/strict';
import { codecWord, PlayJournal, sizeInMB, type JournalEvent } from '../src/lib/playJournal.ts';

const facts = { torrent: true, live: false, quality: '1080p', codec: 'HEVC/x265 • HDR', seeds: 42, size: '1.51 GB' };
function start(kind = 'movie') {
  const sent: JournalEvent[] = [];
  let t = 1000;
  const j = new PlayJournal(kind, 8, (e) => sent.push(e), () => t);
  return { j, sent, wait: (ms: number) => (t += ms) };
}

test('REQ-0018: a failed source and the one that played are both on record', () => {
  const { j, sent, wait } = start();
  j.source(facts);
  j.preparing({ headBytes: 5, headTarget: 10, downloadSpeed: 2048, peers: 3 });
  wait(31_000);
  j.left('slow');
  j.source({ ...facts, codec: 'H.264' });
  wait(4000);
  j.ready();
  wait(2000);
  j.playing('direct');
  wait(60_000);
  j.stalled();
  wait(3000);
  j.playing('direct');
  wait(1000);
  j.close();
  j.close(); // closing twice is one visit
  assert.equal(sent.length, 3);
  const [bad, good, play] = sent;
  assert.deepEqual([bad.outcome, bad.head_pct, bad.speed_kbps, bad.codec, bad.size_mb, bad.total_ms], ['slow', 50, 2, 'hevc', 1546, 31_000]);
  assert.deepEqual([good.outcome, good.n, good.ready_ms, good.first_frame_ms, good.stalls, good.stall_ms], ['played', 2, 4000, 6000, 1, 3000]);
  assert.deepEqual([play.outcome, play.tried, play.first_frame_ms, play.watched_s], ['played', 2, 37_000, 64]);
  assert.equal(new Set(sent.map((e) => e.play)).size, 1);
});

test('REQ-0018: a visit is cast, failed or abandoned', () => {
  const cast = start();
  cast.j.source(facts);
  cast.j.playing('convert');
  cast.j.handedToTV(true);
  cast.j.close();
  assert.equal(cast.sent.at(-1)!.outcome, 'cast');
  const failed = start('live');
  failed.j.source({ torrent: false, live: true });
  failed.j.left('offline');
  failed.j.close();
  assert.deepEqual([failed.sent.length, failed.sent.at(-1)!.outcome], [2, 'failed']);
  const gone = start();
  gone.j.source(facts);
  gone.wait(4000);
  gone.j.close();
  assert.deepEqual([gone.sent.at(-1)!.outcome, gone.sent.at(-1)!.waited_s], ['abandoned', 4]);
});

test('REQ-0018: nothing that names a title or viewer is sent', () => {
  const { j, sent } = start();
  j.source({ ...facts, label: 'A Film 2020' } as never);
  j.close();
  assert.ok(!JSON.stringify(sent).includes('A Film'));
  assert.equal(codecWord('Something odd'), 'other');
  assert.equal(sizeInMB('745.82 MB'), 746);
});
