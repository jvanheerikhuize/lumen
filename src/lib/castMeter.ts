import type { JournalEvent } from './playJournal.ts';
import type { CastView } from './cast.ts';

/** After the viewer seeks or resumes, the television may load for this long without it counting as a halt. */
const EXCUSED_MS = 15_000;

/**
 * Measures how much of a cast the television really plays (REQ-0018). That a cast started says little: a television
 * can report a start and then stand still most of the time (FCT-0023).
 */
export class CastMeter {
  readonly id: string;
  private live = false;
  private state: CastView['state'] | null = null;
  private since = 0;
  private excusedUntil = 0;
  private playedMs = 0;
  private haltMs = 0;
  private halts = 0;
  private done = false;
  private readonly send: (e: JournalEvent) => void;
  private readonly now: () => number;

  constructor(id: string, send: (e: JournalEvent) => void, now: () => number = Date.now) {
    this.id = id;
    this.send = send;
    this.now = now;
  }

  excuse(): void {
    this.excusedUntil = this.now() + EXCUSED_MS;
  }

  see(view: Pick<CastView, 'id' | 'state' | 'live'>): void {
    if (view.id !== this.id || this.done) return;
    this.live = view.live;
    this.count();
    const halts = view.state === 'buffering' && this.state !== 'buffering' && this.playedMs > 0 && this.now() > this.excusedUntil;
    if (halts) this.halts++;
    this.state = view.state;
    if (view.state === 'ended' || view.state === 'failed') this.end();
  }

  /** Adds the time since the last look to what the television was doing. */
  private count(): void {
    const now = this.now();
    if (this.state === 'playing') this.playedMs += now - this.since;
    else if (this.state === 'buffering' && this.playedMs > 0) this.haltMs += Math.max(0, now - Math.max(this.since, this.excusedUntil));
    this.since = now;
  }

  end(): void {
    if (this.done) return;
    this.count();
    this.done = true;
    if (this.playedMs === 0 && this.haltMs === 0) return;
    this.send({ event: 'cast_end', live: this.live, played_s: Math.round(this.playedMs / 1000), halt_ms: Math.round(this.haltMs), halts: this.halts });
  }
}
