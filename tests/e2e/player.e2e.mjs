// What a viewer does, in a real browser against the real server: `npm run test:e2e`. Test names carry the record they prove.
import assert from 'node:assert/strict';
import { after, before, beforeEach, test } from 'node:test';
import { openChrome } from './chrome.mjs';
import { openWorld } from './world.mjs';

const MB = 1024 * 1024;
const BAR = `document.querySelector('.cast-bar')?.innerText`;
const PLAYING = `(()=>{const v=document.querySelector('video');return v&&!v.paused&&v.currentTime>0.2&&v.currentTime+0.001})()`;
let world, page;

before(async () => {
  world = await openWorld(process.env.LUMEN_BIN || 'bin/lumen');
  page = await openChrome();
});
after(async () => {
  await Promise.allSettled([page?.close(), world?.close()]);
});
beforeEach(async () => {
  world.endCast('stopped');
  Object.assign(world.state, { swarm: {}, prepared: [], tvOn: true, cover: null });
  await page.goto(world.url);
  await page.until('the home page', `document.body.innerText.includes('Test Film')`);
});

async function openFilm() {
  await page.click('More info');
  await page.until('the sources', `document.body.innerText.includes('Choose another source')`);
  await page.evaluate(`[...document.querySelectorAll('button')].filter(b=>/^(Play|Resume)/.test(b.textContent.trim())).at(-1).click()`);
  await page.until('the player', `Boolean(document.querySelector('[aria-label="Close player"]'))`);
}
const sourceOnScreen = () => page.evaluate(`document.body.innerText.match(/(\\d)\\/3/)?.[1]`);

test('SPC-0001: a film plays from the home page and its start is on record (REQ-0018)', async () => {
  await openFilm();
  await page.until('moving pictures', PLAYING);
  await page.click('Close player');
  await page.until('the journal', `fetch('api/journal/report').then(r=>r.json()).then(r=>r.plays.played>=1)`);
  const r = world.report();
  assert.equal(r.plays.played, 1);
  assert.equal(r.sources.played, 1);
  assert.ok(r.discover.launch >= 1 && r.discover.hero >= 1, JSON.stringify(r.discover));
});

test('REQ-0002: the other sources of a title can be shown and hidden again', async () => {
  await page.click('More info');
  await page.click('Choose another source (2)');
  await page.until('the other sources', `document.body.innerText.includes('Source 2')`);
  await page.click('Hide other sources');
  await page.until('the list to close', `!document.body.innerText.includes('Source 2')`);
});

test('REQ-0005: a nearly ready source is kept after 90 seconds, a dead one is not', async () => {
  world.state.swarm[1] = { state: 'buffering', complete: false, headBytes: 30 * MB, downloadSpeed: 13 * MB };
  await openFilm();
  await page.evaluate('void (window.__skew = 95000)');
  await new Promise((r) => setTimeout(r, 3500));
  assert.equal(await sourceOnScreen(), '1');
  world.state.swarm[1] = { state: 'buffering', complete: false, headBytes: 0, downloadSpeed: 0, peers: 0 };
  await page.until('the next source', `document.body.innerText.match(/(\\d)\\/3/)?.[1]==='2'`);
  await page.until('moving pictures', PLAYING);
  await page.click('Close player');
  await page.until('the journal', `fetch('api/journal/report').then(r=>r.json()).then(r=>r.sources.no_peers>=1)`);
});

test('REQ-0005: a source that turns out to be a cover picture is skipped (FCT-0020)', async () => {
  world.state.cover = '1';
  await openFilm();
  await page.until('moving pictures from the second source', `(${PLAYING})&&document.body.innerText.match(/(\\d)\\/3/)?.[1]==='2'`);
  await page.click('Close player');
});

test('REQ-0017: cast, steer, cast again without a false alarm, and stop', async () => {
  await openFilm();
  await page.until('moving pictures', PLAYING);
  await page.click('Play on the TV');
  await page.click('Test TV');
  await page.until('the remote bar', `${BAR}?.includes('Playing on Test TV')`);
  assert.equal(await page.has('Close player'), false);
  await page.click('Pause on the TV');
  await page.until('paused', `${BAR}?.includes('Paused')`);
  await page.click('Resume on the TV');
  await page.click('Forward 10 seconds on the TV');
  await page.until('the seek', `${BAR}?.match(/0:1\\d/)`);
  const first = world.state.tv.id;

  await openFilm();
  await page.until('moving pictures', PLAYING);
  await page.click('Play on the TV');
  await page.until('the menu', `[...document.querySelectorAll('button')].some(b=>b.textContent.startsWith('Test TV'))`);
  await page.evaluate(`[...document.querySelectorAll('button')].find(b=>b.textContent.startsWith('Test TV')).click()`);
  await page.until('the player to close', `!document.querySelector('[aria-label="Close player"]')`);
  assert.notEqual(world.state.tv.id, first);
  await new Promise((r) => setTimeout(r, 800));
  assert.equal(await page.evaluate(`document.body.innerText.includes('taken over')`), false);

  await page.click('Stop casting');
  await page.until('the bar to go', `!document.querySelector('.cast-bar')`);
  assert.equal(world.state.tv, null);
});

test('REQ-0017: someone else taking the television is said, and without a television there is no button', async () => {
  await openFilm();
  await page.until('moving pictures', PLAYING);
  await page.click('Play on the TV');
  await page.click('Test TV');
  await page.until('the remote bar', `${BAR}?.includes('Playing on Test TV')`);
  await new Promise((r) => setTimeout(r, 300)); // the bar listens
  world.endCast('taken over by YouTube on the receiver');
  await page.until('the message', `document.body.innerText.includes('taken over by YouTube')`);
  world.state.tvOn = false;
  await page.goto(world.url);
  await page.until('the home page', `document.body.innerText.includes('Test Film')`);
  await openFilm();
  await page.until('moving pictures', PLAYING);
  assert.equal(await page.has('Play on the TV'), false);
});

test('REQ-0001: a link to a title outside the home rows opens it', async () => {
  await page.goto(`${world.url}?media=tt0000002&type=tv`);
  await page.until('the title', `[...document.querySelectorAll('h1,h2')].some(h=>h.textContent==='Searched Series')`);
});

test('no error reached the page', () => assert.deepEqual(page.errors, []));
