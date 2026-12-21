import { isTestBrowser } from './playJournal.ts';

/**
 * Casting to the television through the household cast service (REQ-0017). The service lives next to Lumen on the
 * same origin; every address is relative to the page, so it works behind Lumen's path prefix (REQ-0013).
 */
const CAST_API = '../cast/lumen/api';

export interface Television {
  id: string;
  name: string;
  busy: boolean;
  activity?: string;
  castId?: string;
}

export interface CastView {
  id: string;
  app: string;
  user: string;
  receiver: string;
  title: string;
  state: 'loading' | 'playing' | 'paused' | 'buffering' | 'ended' | 'failed';
  reason?: string;
  position: number;
  duration: number;
  volume: number;
  live: boolean;
}

export type CastAction = 'play' | 'pause' | 'seek' | 'volume' | 'stop';

/** What the player hands over: one source of one title, or one channel. */
export interface CastRequest {
  receiver: string;
  title: string;
  image?: string;
  startAt: number;
  live: boolean;
  magnet?: string;
  fileIndex?: number;
  url?: string;
  audioStream?: number;
}

/** The link the Lumen server hands out for that item. */
export interface CastPass {
  id: string;
  url: string;
  contentType: string;
  live: boolean;
  duration: number;
  restart: boolean;
}

export function isCastOver(view: CastView): boolean {
  return view.state === 'ended' || view.state === 'failed';
}

/** The televisions to offer from the service's receiver list; none when casting is not allowed here. */
export function televisionsFrom(data: unknown): Television[] {
  const d = data as { allowed?: boolean; receivers?: (Television & { video?: boolean; available?: boolean })[] } | null;
  if (!d?.allowed || !Array.isArray(d.receivers)) return [];
  return d.receivers.filter((r) => r.video && r.available);
}

/** The body that starts a cast of the item behind `pass`. */
export function startBody(req: CastRequest, pass: CastPass) {
  return {
    receiver: req.receiver,
    url: pass.url,
    contentType: pass.contentType,
    title: Array.from(req.title).slice(0, 60).join('') || 'Lumen',
    image: req.image && /^https?:\/\//i.test(req.image) ? req.image : '',
    startAt: pass.live ? 0 : Math.max(0, req.startAt),
    live: pass.live,
    duration: pass.duration,
    restart: pass.restart,
  };
}

/** What to tell the viewer when a cast is over; null when they ended it here themselves, by stop or by a next cast. */
export function castOutcome(view: CastView, stoppedHere: boolean, replacedHere = false): string | null {
  if (replacedHere && view.reason === 'taken over by lumen') return null;
  if (view.state === 'failed') return `Casting to ${view.receiver} failed: ${view.reason || 'unknown reason'}.`;
  if (stoppedHere) return null;
  if (view.reason === 'finished') return `“${view.title}” has finished on ${view.receiver}.`;
  return `Casting to ${view.receiver} ended: ${view.reason || 'stopped'}.`;
}

async function call<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, { cache: 'no-store', ...init });
  const data = await res.json().catch(() => null);
  if (!res.ok || data === null) throw new Error(data?.error || 'The cast service did not answer.');
  return data as T;
}

const post = (body: unknown): RequestInit => ({
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(body),
});

/** Whether this Lumen server can hand out links for the television. */
export async function castEnabled(): Promise<boolean> {
  try {
    return (await call<{ enabled: boolean }>('api/cast')).enabled === true;
  } catch {
    return false;
  }
}

/** The televisions that can be cast to now; empty when the cast service is down. */
export async function fetchTelevisions(): Promise<Television[]> {
  try {
    return televisionsFrom(await call(`${CAST_API}/receivers`));
  } catch {
    return [];
  }
}

export const fetchCast = (id: string) => call<CastView>(`${CAST_API}/casts/${encodeURIComponent(id)}`);

export const castEventsUrl = (id: string) => `${CAST_API}/casts/${encodeURIComponent(id)}/events`;

export const controlCast = (id: string, action: CastAction, value = 0) =>
  call<CastView>(`${CAST_API}/casts/${encodeURIComponent(id)}/${action}`, post({ value }));

/** Get a link for the item and start it on the television. Throws with a message for the viewer. */
export async function startCast(req: CastRequest): Promise<CastView> {
  const { magnet, fileIndex, url, live, audioStream } = req;
  const pass = await call<CastPass>('api/cast-pass', post({ magnet, fileIndex, url: magnet ? undefined : url, live, audioStream, test: isTestBrowser() || undefined }));
  try {
    const view = await call<CastView>(`${CAST_API}/casts`, post(startBody(req, pass)));
    if (view.state === 'failed') throw new Error(castOutcome(view, false) || 'Casting failed.');
    return view;
  } catch (err) {
    fetch(`api/cast-pass/${pass.id}`, { method: 'DELETE', keepalive: true }).catch(() => {});
    throw err;
  }
}
