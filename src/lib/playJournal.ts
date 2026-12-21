/**
 * What the player tells the server's playback journal (REQ-0018): how sources and plays went, never what was watched
 * or by whom.
 */
export interface SourceFacts {
  torrent: boolean;
  live: boolean;
  quality?: string;
  codec?: string;
  seeds?: number;
  size?: string;
}

export interface JournalEvent {
  event: 'source' | 'play' | 'cast' | 'cast_end' | 'discover';
  [field: string]: string | number | boolean | undefined;
}

export type SourceOutcome =
  | 'played' | 'error' | 'no_peers' | 'slow' | 'cannot_keep_up' | 'unplayable' | 'offline' | 'viewer' | 'closed';

/** A browser that tests Lumen says so once: localStorage.setItem('lumen_journal_test', '1'). */
export function isTestBrowser(): boolean {
  try {
    return localStorage.getItem('lumen_journal_test') === '1';
  } catch {
    return false;
  }
}

export function sendJournal(event: JournalEvent): void {
  try {
    const body = JSON.stringify(isTestBrowser() ? { ...event, test: true } : event);
    // A beacon survives the page being closed; its type keeps it a simple request.
    if (navigator.sendBeacon?.('api/journal', new Blob([body], { type: 'application/json' }))) return;
    fetch('api/journal', { method: 'POST', body, headers: { 'Content-Type': 'application/json' }, keepalive: true }).catch(() => {});
  } catch {
    // the journal never gets in the way of playback
  }
}

/** "1.51 GB" and "745.82 MB" in megabytes. */
export function sizeInMB(size?: string): number | undefined {
  const m = /([\d.]+)\s*(GB|MB)/i.exec(size || '');
  return m ? Math.round(parseFloat(m[1]) * (m[2].toUpperCase() === 'GB' ? 1024 : 1)) : undefined;
}

/** One word for a codec label such as "HEVC/x265 • HDR". */
export function codecWord(codec?: string): string | undefined {
  const c = (codec || '').toLowerCase();
  if (!c) return undefined;
  if (/265|hevc/.test(c)) return 'hevc';
  if (/264|avc/.test(c)) return 'h264';
  if (/av1/.test(c)) return 'av1';
  return 'other';
}

/** Follows one visit to the player and reports each source it leaves, then the visit itself. */
export class PlayJournal {
  private readonly id: string;
  private readonly startedAt: number;
  private sourceAt: number;
  private tried = 0;
  private facts: SourceFacts | null = null;
  private readyMs?: number;
  private sourceFrameMs?: number;
  private playFrameMs?: number;
  private stalls = 0;
  private stallMs = 0;
  private stallAt = 0;
  private playingAt = 0;
  private watchedMs = 0;
  private mode?: string;
  private swarm: { head_pct?: number; speed_kbps?: number; peers?: number } = {};
  private closed = false;
  private cast = false;
  private lastOutcome: SourceOutcome = 'closed';
  private readonly kind: string;
  private readonly sources: number;
  private readonly send: (e: JournalEvent) => void;
  private readonly now: () => number;

  constructor(kind: string, sources: number, send = sendJournal, now = () => Date.now()) {
    this.kind = kind;
    this.sources = sources;
    this.send = send;
    this.now = now;
    this.startedAt = this.sourceAt = now();
    this.id = Array.from({ length: 16 }, () => Math.floor(Math.random() * 16).toString(16)).join('');
  }

  /** The player starts on a source; the one before must have been left. */
  source(facts: SourceFacts): void {
    this.facts = facts;
    this.sourceAt = this.now();
    this.tried++;
    this.readyMs = this.sourceFrameMs = undefined;
    this.stalls = this.stallMs = this.stallAt = 0;
    this.mode = undefined;
    this.swarm = {};
  }

  preparing(s: { headBytes: number; headTarget: number; downloadSpeed: number; peers: number }): void {
    if (this.readyMs !== undefined) return;
    this.swarm = {
      head_pct: s.headTarget > 0 ? Math.floor((Math.min(s.headBytes, s.headTarget) / s.headTarget) * 100) : 0,
      speed_kbps: Math.round(s.downloadSpeed / 1024),
      peers: s.peers,
    };
  }

  ready(): void {
    this.readyMs ??= this.now() - this.sourceAt;
  }

  playing(mode: string): void {
    const t = this.now();
    this.mode = mode;
    this.sourceFrameMs ??= t - this.sourceAt;
    this.playFrameMs ??= t - this.startedAt;
    if (this.stallAt) this.stallMs += t - this.stallAt;
    this.stallAt = 0;
    if (!this.playingAt) this.playingAt = t;
  }

  paused(): void {
    if (this.playingAt) this.watchedMs += this.now() - this.playingAt;
    this.playingAt = 0;
  }

  /** Playback ran dry; a wait after the viewer's own seek is not a stall. */
  stalled(): void {
    if (this.sourceFrameMs === undefined || this.stallAt) return;
    this.stalls++;
    this.stallAt = this.now();
  }

  left(outcome: SourceOutcome): void {
    if (!this.facts) return;
    this.paused();
    const t = this.now();
    const f = this.facts;
    this.lastOutcome = outcome === 'closed' && this.sourceFrameMs !== undefined ? 'played' : outcome;
    this.send({
      event: 'source', play: this.id, n: this.tried, outcome: this.lastOutcome, torrent: f.torrent, live: f.live,
      quality: f.quality?.toLowerCase(), codec: codecWord(f.codec), seeds: f.seeds, size_mb: sizeInMB(f.size), mode: this.mode,
      ready_ms: this.readyMs, first_frame_ms: this.sourceFrameMs, total_ms: t - this.sourceAt,
      stalls: this.stalls, stall_ms: this.stallMs + (this.stallAt ? t - this.stallAt : 0), ...this.swarm,
    });
    this.facts = null;
  }

  handedToTV(on: boolean): void {
    this.cast = on;
  }

  close(): void {
    if (this.closed) return;
    this.closed = true;
    this.left('closed');
    const failed = !['closed', 'played', 'viewer'].includes(this.lastOutcome);
    this.send({
      event: 'play', play: this.id, kind: this.kind, sources: this.sources, tried: this.tried,
      outcome: this.cast ? 'cast' : this.playFrameMs !== undefined ? 'played' : failed ? 'failed' : 'abandoned',
      first_frame_ms: this.playFrameMs, waited_s: Math.round((this.playFrameMs ?? this.now() - this.startedAt) / 1000),
      watched_s: Math.round(this.watchedMs / 1000),
    });
  }
}
