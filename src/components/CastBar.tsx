import React, { useEffect, useRef, useState } from 'react';
import { Cast, Pause, Play, RotateCcw, RotateCw, Square, Volume2 } from 'lucide-react';
import type { CastControl } from '@/lib/useCast';
import { formatTime } from '@/lib/formatTime';

const STATE_LABEL: Record<string, string> = {
  loading: 'Loading',
  buffering: 'Buffering',
  playing: 'Playing',
  paused: 'Paused',
};

/** A slider that follows the television but keeps the viewer's own value until the television has caught up. */
function useHeldValue(actual: number, commit: (v: number) => void): [number, (v: number) => void] {
  const [held, setHeld] = useState<number | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    []
  );
  const change = (v: number) => {
    setHeld(v);
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      commit(v);
      timer.current = setTimeout(() => setHeld(null), 2500);
    }, 350);
  };
  return [held ?? actual, change];
}

/** Remote control for what Lumen plays on the television, on every page (REQ-0017). */
export const CastBar: React.FC<{ cast: CastControl }> = ({ cast }) => {
  const { view, message, control } = cast;
  const [position, seek] = useHeldValue(view?.position ?? 0, (v) => control('seek', v));
  const [volume, changeVolume] = useHeldValue(view?.volume ?? 0, (v) => control('volume', v));
  if (!view && !message) return null;

  const paused = view?.state === 'paused';
  const seekable = Boolean(view && !view.live && view.duration > 0);
  const clamp = (t: number) => Math.max(0, Math.min(t, (view?.duration ?? 0) - 1));

  return (
    <div className="fixed inset-x-0 bottom-0 z-50 px-3 pb-3 sm:px-6 sm:pb-5 pointer-events-none">
      {message && (
        <p
          role="status"
          className="pointer-events-auto mx-auto mb-2 w-fit max-w-md px-4 py-2.5 rounded-xl bg-zinc-900/95 border border-zinc-700 text-xs text-zinc-200 shadow-xl text-center"
        >
          {message}
        </p>
      )}
      {view && (
        <section
          aria-label={`Playing on ${view.receiver}`}
          className="cast-bar pointer-events-auto mx-auto max-w-3xl px-3 py-2 sm:px-4"
        >
          <div className="flex items-center gap-2 sm:gap-3">
            <Cast className="player-accent w-5 h-5 shrink-0" aria-hidden />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-semibold text-white">{view.title}</p>
              <p className="truncate text-xs text-zinc-400" role="status">
                {STATE_LABEL[view.state] ?? view.state} on {view.receiver}
              </p>
            </div>
            {seekable && (
              <button type="button" onClick={() => seek(clamp(position - 10))} aria-label="Back 10 seconds on the TV" className="player-btn max-sm:hidden">
                <RotateCcw className="w-5 h-5" />
              </button>
            )}
            <button
              type="button"
              onClick={() => control(paused ? 'play' : 'pause')}
              aria-label={paused ? 'Resume on the TV' : 'Pause on the TV'}
              className="player-btn player-btn-primary"
            >
              {paused ? <Play className="w-5 h-5 fill-current" /> : <Pause className="w-5 h-5 fill-current" />}
            </button>
            {seekable && (
              <button type="button" onClick={() => seek(clamp(position + 10))} aria-label="Forward 10 seconds on the TV" className="player-btn max-sm:hidden">
                <RotateCw className="w-5 h-5" />
              </button>
            )}
            <button type="button" onClick={() => control('stop')} title="Stop casting" aria-label="Stop casting" className="player-btn">
              <Square className="w-4 h-4 fill-current" />
            </button>
          </div>
          <div className="mt-1 flex items-center gap-3">
            {seekable ? (
              <>
                <span className="player-time text-right">{formatTime(position)}</span>
                <input
                  type="range"
                  min={0}
                  max={view.duration}
                  step={1}
                  value={Math.min(position, view.duration)}
                  aria-label="Position on the TV"
                  aria-valuetext={`${formatTime(position)} of ${formatTime(view.duration)}`}
                  onChange={(e) => seek(clamp(parseFloat(e.target.value)))}
                  className="cast-range min-w-0 flex-1"
                />
                <span className="player-time">{formatTime(view.duration)}</span>
              </>
            ) : (
              <span className="flex-1">{view.live && <span className="player-live !ml-0">Live</span>}</span>
            )}
            <label className="flex items-center gap-1.5 shrink-0">
              <Volume2 className="w-4 h-4 text-zinc-300" aria-hidden />
              <input
                type="range"
                min={0}
                max={1}
                step={0.05}
                value={volume}
                aria-label="TV volume"
                onChange={(e) => changeVolume(parseFloat(e.target.value))}
                className="cast-range w-16 sm:w-24"
              />
            </label>
          </div>
        </section>
      )}
    </div>
  );
};
