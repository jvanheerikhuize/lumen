import { useCallback, useEffect, useRef, useState } from 'react';
import {
  castEnabled, castEventsUrl, castOutcome, CastAction, CastRequest, CastView, controlCast, fetchCast,
  fetchTelevisions, isCastOver, startCast, Television,
} from './cast';
import { CastMeter } from './castMeter';
import { sendJournal } from './playJournal';

const REFRESH_MS = 15_000;

export interface CastControl {
  /** Televisions to offer; empty hides the cast control. */
  televisions: Television[];
  /** The Lumen cast that runs now, whoever started it. */
  view: CastView | null;
  /** Why the last cast ended, for the viewer. */
  message: string | null;
  start: (req: CastRequest) => Promise<CastView>;
  control: (action: CastAction, value?: number) => void;
}

/** Follow the televisions and the running Lumen cast. onUpdate sees every state, the last one included. */
export function useCast(onUpdate: (view: CastView) => void): CastControl {
  const [enabled, setEnabled] = useState(false);
  const [televisions, setTelevisions] = useState<Television[]>([]);
  const [castId, setCastId] = useState<string | null>(null);
  const [view, setView] = useState<CastView | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const over = useRef(new Set<string>());
  const stoppedHere = useRef<string | null>(null);
  const replacing = useRef(false);
  /** Measures the cast that this browser started; another browser's cast is measured there. */
  const meter = useRef<CastMeter | null>(null);
  const onUpdateRef = useRef(onUpdate);
  useEffect(() => {
    onUpdateRef.current = onUpdate;
  }, [onUpdate]);

  useEffect(() => {
    castEnabled().then(setEnabled);
  }, []);

  const accept = useCallback((next: CastView) => {
    if (over.current.has(next.id)) return;
    onUpdateRef.current(next);
    meter.current?.see(next);
    if (!isCastOver(next)) {
      setView(next);
      return;
    }
    over.current.add(next.id);
    setMessage(castOutcome(next, stoppedHere.current === next.id, replacing.current));
    setView((current) => (current?.id === next.id ? null : current));
    setCastId((current) => (current === next.id ? null : current));
  }, []);

  // Look for televisions, and for a Lumen cast that another browser started.
  useEffect(() => {
    if (!enabled) return;
    let cancelled = false;
    const refresh = async () => {
      if (document.hidden) return;
      const tvs = await fetchTelevisions();
      if (cancelled) return;
      setTelevisions(tvs);
      for (const tv of tvs) {
        if (!tv.castId || over.current.has(tv.castId)) continue;
        const running = await fetchCast(tv.castId).catch(() => null);
        if (!cancelled && running?.app === 'lumen' && !isCastOver(running)) setCastId(running.id);
      }
    };
    void refresh();
    const timer = setInterval(refresh, REFRESH_MS);
    document.addEventListener('visibilitychange', refresh);
    return () => {
      cancelled = true;
      clearInterval(timer);
      document.removeEventListener('visibilitychange', refresh);
    };
  }, [enabled]);

  // Follow the running cast live.
  useEffect(() => {
    if (!castId) return;
    const events = new EventSource(castEventsUrl(castId));
    events.onmessage = (e) => {
      const next = JSON.parse(e.data) as CastView;
      accept(next);
      if (isCastOver(next)) events.close();
    };
    events.onerror = () => {
      if (events.readyState !== EventSource.CLOSED) return; // it reconnects by itself
      // The service no longer knows this cast, or it restarted; the next refresh finds what runs.
      setView(null);
      setCastId(null);
    };
    return () => events.close();
  }, [castId, accept]);

  useEffect(() => {
    const leave = () => meter.current?.end();
    window.addEventListener('pagehide', leave);
    return () => window.removeEventListener('pagehide', leave);
  }, []);

  useEffect(() => {
    if (!message) return;
    const t = setTimeout(() => setMessage(null), 10_000);
    return () => clearTimeout(t);
  }, [message]);

  const start = useCallback(async (req: CastRequest) => {
    setMessage(null);
    replacing.current = true; // a cast of ours that runs now ends because of this one
    try {
      const started = await startCast(req);
      meter.current?.end();
      meter.current = new CastMeter(started.id, sendJournal);
      meter.current.see(started);
      setView(started);
      setCastId(started.id);
      return started;
    } finally {
      // The end of the old cast may reach us a moment after the new one has started.
      setTimeout(() => (replacing.current = false), 5000);
    }
  }, []);

  const control = useCallback(
    (action: CastAction, value?: number) => {
      if (!castId) return;
      if (action === 'seek' || action === 'play') meter.current?.excuse();
      if (action === 'stop') stoppedHere.current = castId;
      controlCast(castId, action, value).then(accept, (err: Error) => {
        if (!over.current.has(castId)) setMessage(err.message);
      });
    },
    [castId, accept]
  );

  return { televisions, view, message, start, control };
}
