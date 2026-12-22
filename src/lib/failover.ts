/** When the player gives up on a torrent that is still preparing (REQ-0005). */
export interface PrepareState {
  state: 'connecting' | 'buffering' | 'ready' | 'error';
  headBytes: number;
  headTarget: number;
  peers: number;
  downloadSpeed: number;
}

export type GiveUp = 'error' | 'no_peers' | 'slow';

export const NO_PEERS_MS = 25_000;
export const SLOW_CHECK_MS = 30_000;
export const MAX_ETA_SECONDS = 90;
/** Without data coming in, and with it: a source that is nearly ready gets the time to finish. */
export const MAX_PREPARE_MS = 90_000;
export const MAX_PATIENT_MS = 180_000;
/** Below this a swarm counts as standing still. */
export const ALIVE_BYTES_PER_SEC = 256 * 1024;

const SPEED_WINDOW_MS = 20_000;

/** The mean of the speeds seen in the last 20 seconds: a swarm's speed of one moment says little. */
export class SpeedMean {
  private seen: { at: number; speed: number }[] = [];

  add(at: number, speed: number): number {
    this.seen = [...this.seen.filter((s) => at - s.at < SPEED_WINDOW_MS), { at, speed }];
    return this.seen.reduce((sum, s) => sum + s.speed, 0) / this.seen.length;
  }
}

export function giveUpReason(s: PrepareState, elapsedMs: number): GiveUp | null {
  if (s.state === 'ready') return null;
  if (s.state === 'error') return 'error';
  if (elapsedMs > NO_PEERS_MS && s.peers === 0) return 'no_peers';
  const remaining = Math.max(0, s.headTarget - s.headBytes);
  const eta = s.downloadSpeed > 0 ? remaining / s.downloadSpeed : Infinity;
  if (s.state === 'buffering' && elapsedMs > SLOW_CHECK_MS && eta > MAX_ETA_SECONDS) return 'slow';
  const alive = s.state === 'buffering' && s.downloadSpeed >= ALIVE_BYTES_PER_SEC;
  return elapsedMs > (alive ? MAX_PATIENT_MS : MAX_PREPARE_MS) ? 'slow' : null;
}

/** A ready source that holds playback back this long, and downloads slower than the film plays, is left (REQ-0005). */
export const MAX_STALL_MS = 45_000;

/** `wanted` is whether the viewer wants it to play, which is so before the first picture too. */
export function cannotKeepUp(s: { wanted: boolean; heldMs: number; bytesPerSec: number; downloadSpeed: number; complete: boolean }): boolean {
  if (!s.wanted || s.complete || s.bytesPerSec <= 0) return false;
  return s.heldMs > MAX_STALL_MS && s.downloadSpeed < s.bytesPerSec * 0.9;
}

/** A ready source that shows nothing for this long is not going to. Converting a heavy file starts well within it. */
export const NO_PICTURE_MS = 60_000;

/** The probed file is a still picture, such as the cover inside a torrent, and not a film. */
export function isStillPicture(info: { video?: string | null; duration?: number } | null | undefined): boolean {
  return Boolean(info && !info.duration && /^(mjpeg|png|webp|gif|bmp|tiff)$/i.test(info.video || ''));
}

export const GIVE_UP_TEXT: Record<GiveUp, string> = {
  error: 'Couldn’t connect to this source.',
  no_peers: 'No peers for this source.',
  slow: 'This source is too slow.',
};
