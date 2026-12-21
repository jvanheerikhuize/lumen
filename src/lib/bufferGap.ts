/** The part of TimeRanges that is needed here. */
export interface Ranges {
  length: number;
  start(i: number): number;
  end(i: number): number;
}

/** A gap wider than this is a real hole in the stream and not a difference between the start of sound and picture. */
export const MAX_GAP_SECONDS = 2;

/**
 * Where playback can start when the playhead waits just before what is buffered (FCT-0021), or null when it is
 * already inside a range or nothing begins close by.
 */
export function pastGap(buffered: Ranges, at: number): number | null {
  for (let i = 0; i < buffered.length; i++) {
    if (buffered.start(i) <= at && buffered.end(i) > at) return null;
    const gap = buffered.start(i) - at;
    if (gap > 0) return gap <= MAX_GAP_SECONDS ? buffered.start(i) + 0.05 : null;
  }
  return null;
}
