// The world around Lumen for the browser suite: the real server behind a path prefix, as at home, with the outside
// (catalogues, swarms, the cast service and its television) played by this script.
import { execFileSync, spawn } from 'node:child_process';
import { createReadStream, mkdtempSync, rmSync, statSync } from 'node:fs';
import http from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const MB = 1024 * 1024;
export const film = { id: 'tt0000001', imdbId: 'tt0000001', title: 'Test Film', mediaType: 'movie', overview: 'A film.', genres: ['Comedy'], voteAverage: 7, posterPath: null, backdropPath: null, releaseDate: '1920-01-01' };
const magnet = (n) => `magnet:?xt=urn:btih:${String(n).repeat(40)}`;
export const sources = [1, 2, 3].map((n) => ({ id: `s${n}`, name: `Source ${n}`, title: `Test Film ${n}`, magnet: magnet(n), quality: '1080p', codec: 'H.264', size: '1.2 GB', seeds: 100 - n, provider: 'test', type: 'torrent' }));

function listen(handler) {
  const server = http.createServer(handler);
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve(server)));
}

export async function openWorld(bin) {
  const dir = mkdtempSync(join(tmpdir(), 'lumen-e2e-'));
  const video = join(dir, 'film.mp4');
  execFileSync('ffmpeg', ['-v', 'error', '-f', 'lavfi', '-i', 'testsrc=s=320x180:r=10', '-f', 'lavfi', '-i', 'sine', '-t', '60',
    '-c:v', 'libx264', '-pix_fmt', 'yuv420p', '-g', '10', '-preset', 'ultrafast', '-c:a', 'aac', '-movflags', '+faststart', video]);
  const spare = await listen(() => {});
  const port = spare.address().port;
  await new Promise((r) => spare.close(r));
  const lumen = spawn(bin, [], { env: { PATH: process.env.PATH, HOME: dir, HOST: '127.0.0.1', PORT: String(port), LUMEN_DATA_DIR: dir }, stdio: 'ignore' });
  for (let i = 0; ; i++) {
    if (await fetch(`http://127.0.0.1:${port}/api/health`).then((r) => r.ok, () => false)) break;
    if (i > 100) throw new Error('Lumen did not start');
    await new Promise((r) => setTimeout(r, 100));
  }

  const state = { swarm: {}, tv: null, tvOn: true, castSeq: 0, listeners: new Set(), prepared: [] };
  const swarm = (n) => ({ state: 'ready', fileSize: statSync(video).size, headBytes: 30 * MB, headTarget: 30 * MB, aheadBytes: 100 * MB, complete: true, peers: 9, downloadSpeed: 5 * MB, files: [], ...state.swarm[n] });
  const tell = (cast) => state.listeners.forEach((l) => l.id === cast.id && l.res.write(`data: ${JSON.stringify(cast)}\n\n`));
  const endCast = (reason) => state.tv && (Object.assign(state.tv, { state: 'ended', reason }), tell(state.tv), (state.tv = null));

  const server = await listen(async (req, res) => {
    const url = new URL(req.url, 'http://x');
    const path = url.pathname;
    const json = (v, status = 200) => (res.writeHead(status, { 'Content-Type': 'application/json' }), res.end(JSON.stringify(v)));
    let body = '';
    for await (const c of req) body += c;
    if (path === '/lumen/api/media/trending') return json({ featured: film, trending: [film], rows: [{ key: 'trending', title: 'Trending now', items: [film] }] });
    if (path === `/lumen/api/media/${film.id}`) return json({ ...film, streams: sources });
    if (path === '/lumen/api/media/tt0000002') return json({ ...film, id: 'tt0000002', imdbId: 'tt0000002', title: url.searchParams.get('type') === 'tv' ? 'Searched Series' : 'Another Film', mediaType: url.searchParams.get('type'), streams: [] });
    if (path === '/lumen/api/subtitles') return json({ subtitles: [] });
    if (path === '/lumen/api/stream/prepare') {
      const n = /btih:(\d)/.exec(url.searchParams.get('magnet'))[1];
      state.prepared.push(n);
      return json(swarm(n));
    }
    if (path === '/lumen/api/stream/release') return json({});
    if (path === '/lumen/api/playback/probe' && state.cover === /btih:(\d)/.exec(url.searchParams.get('magnet'))[1]) return json({ duration: 0, video: 'mjpeg', directPlayable: false, reencodesVideo: true, audioStreams: [], subtitleStreams: [] });
    if (path === '/lumen/api/playback/probe') return json({ duration: 60, directPlayable: true, audioStreams: [], subtitleStreams: [] });
    if (path === '/lumen/api/stream') {
      const size = statSync(video).size;
      const m = /bytes=(\d+)-(\d*)/.exec(req.headers.range || '');
      const from = m ? Number(m[1]) : 0;
      const to = m && m[2] ? Number(m[2]) : size - 1;
      res.writeHead(m ? 206 : 200, { 'Content-Type': 'video/mp4', 'Accept-Ranges': 'bytes', 'Content-Length': to - from + 1, ...(m && { 'Content-Range': `bytes ${from}-${to}/${size}` }) });
      return createReadStream(video, { start: from, end: to }).pipe(res);
    }
    if (path === '/lumen/api/cast') return json({ enabled: true });
    if (path === '/lumen/api/cast-pass') return json({ id: 'pass', url: 'http://tv/x', contentType: 'video/mp4', live: false, duration: 60, restart: false, form: 'original' }, 201);
    if (path.startsWith('/cast/lumen/api/')) {
      const rest = path.slice('/cast/lumen/api/'.length).split('/');
      if (rest[0] === 'receivers') return json({ allowed: true, receivers: [{ id: 'tv', name: 'Test TV', video: true, available: state.tvOn, busy: Boolean(state.tv), activity: state.tv?.title, castId: state.tv?.id }] });
      if (rest.length === 1) {
        const ask = JSON.parse(body);
        endCast('taken over by lumen');
        state.tv = { id: `c${++state.castSeq}`, app: 'lumen', user: 'sam', receiver: 'Test TV', title: ask.title, state: 'playing', position: ask.startAt, duration: 60, volume: 0.5, live: false };
        return json(state.tv, 201);
      }
      const cast = state.tv?.id === rest[1] ? state.tv : null;
      if (!cast) return json({ error: 'This cast has ended.' }, 404);
      if (rest[2] === 'events') {
        res.writeHead(200, { 'Content-Type': 'text/event-stream' });
        const l = { id: cast.id, res };
        state.listeners.add(l);
        req.on('close', () => state.listeners.delete(l));
        return tell(cast);
      }
      if (rest[2] === 'stop') { const last = { ...cast, state: 'ended', reason: 'stopped by sam' }; endCast('stopped by sam'); return json(last); }
      if (rest[2] === 'pause') cast.state = 'paused';
      if (rest[2] === 'play') cast.state = 'playing';
      if (rest[2] === 'seek') cast.position = JSON.parse(body).value;
      tell(cast);
      return json(cast);
    }
    if (!path.startsWith('/lumen/')) return json({}, 404);
    // Everything else is the real Lumen: the page, the household state and the journal.
    const up = http.request({ host: '127.0.0.1', port, path: req.url.slice('/lumen'.length), method: req.method, headers: req.headers }, (r) => (res.writeHead(r.statusCode, r.headers), r.pipe(res)));
    up.on('error', () => json({}, 502));
    up.end(body);
  });

  return {
    state, endCast, url: `http://127.0.0.1:${server.address().port}/lumen/`,
    report: () => JSON.parse(execFileSync(bin, ['report', '--json'], { env: { LUMEN_DATA_DIR: dir } })),
    close: async () => {
      server.closeAllConnections();
      server.close();
      await new Promise((resolve) => (lumen.once('exit', resolve), lumen.kill()));
      rmSync(dir, { recursive: true, force: true });
    },
  };
}
