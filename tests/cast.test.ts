import { test } from 'node:test';
import assert from 'node:assert/strict';
import { castOutcome, isCastOver, startBody, startCast, televisionsFrom } from '../src/lib/cast.ts';
import type { CastPass, CastRequest, CastView } from '../src/lib/cast.ts';

const view = (partial: Partial<CastView>): CastView => ({
  id: 'c1', app: 'lumen', user: 'sam', receiver: 'TV', title: 'Film', state: 'playing',
  position: 0, duration: 100, volume: 0.5, live: false, ...partial,
});
const req: CastRequest = { receiver: 'tv', title: 'Film', image: 'https://img.test/p.jpg', startAt: 1200, live: false, magnet: 'magnet:?x' };
const pass: CastPass = { id: 'tok', url: 'http://lan/lumen/cast-pass/tok/stream.mp4', contentType: 'video/mp4', live: false, duration: 5400, restart: true };

test('REQ-0017: only available televisions are offered, and none when casting is not allowed', () => {
  const receivers = [
    { id: 'tv', name: 'TV', video: true, available: true, busy: false },
    { id: 'off', name: 'Off', video: true, available: false, busy: false },
    { id: 'spk', name: 'Speaker', video: false, available: true, busy: false },
  ];
  assert.deepEqual(televisionsFrom({ allowed: true, receivers }).map((t) => t.id), ['tv']);
  assert.deepEqual(televisionsFrom({ allowed: false, receivers }), []);
  assert.deepEqual(televisionsFrom(null), []);
});

test('REQ-0017: the cast starts at the viewer position with name and picture', () => {
  const b = startBody(req, pass);
  assert.equal(b.startAt, 1200);
  assert.equal(b.restart, true);
  assert.equal(b.duration, 5400);
  assert.equal(b.image, req.image);
  assert.equal(startBody({ ...req, image: '/local.png' }, pass).image, '');
  assert.equal(startBody(req, { ...pass, live: true }).startAt, 0);
  assert.ok(Buffer.byteLength(startBody({ ...req, title: '進'.repeat(300) }, pass).title) <= 200);
});

test('REQ-0017: the viewer hears why a cast ended', () => {
  assert.ok(isCastOver(view({ state: 'failed' })));
  assert.match(castOutcome(view({ state: 'failed', reason: 'lost the connection' }), false)!, /failed: lost the connection/);
  assert.match(castOutcome(view({ state: 'ended', reason: 'taken over by pubquiz' }), false)!, /taken over by pubquiz/);
  assert.match(castOutcome(view({ state: 'ended', reason: 'finished' }), false)!, /has finished/);
  assert.equal(castOutcome(view({ state: 'ended', reason: 'stopped by sam' }), true), null);
});

test('REQ-0015: a link that was not cast is given back', async () => {
  const calls: string[] = [];
  const original = globalThis.fetch;
  globalThis.fetch = (async (url: string, init?: RequestInit) => {
    calls.push(`${init?.method ?? 'GET'} ${url}`);
    if (url === 'api/cast-pass') return Response.json(pass, { status: 201 });
    if (url.endsWith('/casts')) return Response.json({ error: 'casting works only at home' }, { status: 403 });
    return new Response(null, { status: 204 });
  }) as typeof fetch;
  try {
    await assert.rejects(startCast(req), /only at home/);
  } finally {
    globalThis.fetch = original;
  }
  assert.deepEqual(calls, ['POST api/cast-pass', 'POST ../cast/lumen/api/casts', 'DELETE api/cast-pass/tok']);
});

test('REQ-0017: casting something else over your own cast is not reported as an ending', () => {
  const over = view({ state: 'ended', reason: 'taken over by lumen' });
  assert.equal(castOutcome(over, false, true), null);
  assert.match(castOutcome(over, false) || '', /taken over by lumen/); // someone else in the house did it
  assert.match(castOutcome(view({ state: 'ended', reason: 'taken over by YouTube on the receiver' }), false, true) || '', /YouTube/);
  assert.match(castOutcome(view({ state: 'failed', reason: 'x' }), false, true) || '', /failed/);
});
