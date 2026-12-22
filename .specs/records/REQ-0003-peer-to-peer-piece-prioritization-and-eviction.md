---
id: REQ-0003
title: Peer-to-peer head-and-tail piece prioritization, byte-range streaming, and idle swarm eviction
status: active
because: [FCT-0004, FCT-0011, FCT-0022]
---

## Statement
When streaming from a peer-to-peer swarm, the system MUST:
1. Augment magnet URIs with a daily-refreshed list of live public tracker announce URLs alongside built-in fallback trackers.
2. Select the target video file (by explicit `fileIdx`, exact season/episode pattern match `SxxExx` / `1x02` / anime episode number, or largest video file fallback).
3. Immediately prioritize piece ranges covering the **head** (`0.5%` of file size, clamped between `8 MB` and `16 MB`: what stream inspection and the first seconds need) and the **tail** (final `4 MB` of the file) with high priority, deselecting all other pieces until initial buffering succeeds, for at most `40` seconds.
4. Expose real-time buffer and swarm telemetry (`state`, `headBytes`, `headTarget`, `tailReady`, `aheadBytes`, `peers`, `downloadSpeed`, `progress`, `complete`, and normalized `[startRatio, endRatio]` `downloadedRanges` for verified on-disk piece intervals) and serve the selected file over HTTP byte-range (`206 Partial Content`) responses. The reported start progress (`headBytes`) includes the received parts of unfinished head pieces, as far as they are known to belong to the file, so that it moves inside large pieces; readiness, `aheadBytes`, `tailReady` and `downloadedRanges` count only verified pieces.
5. Look for peers fast: give up a connection attempt after at most `6` seconds and keep up to `80` attempts per swarm open.
6. Automatically tear down and remove torrent engines and temporary cache files after `20 minutes` of inactivity or explicit session release.

## Acceptance
- Given a magnet link for a 2 GB media file whose container index resides in the final 4 MB
- When the stream prepare endpoint is polled prior to playback
- Then the engine prioritizes the leading 10.24 MB (0.5%) and trailing 4 MB piece ranges, exposes coalesced normalized `downloadedRanges` for verified piece intervals, and reports `ready` once either the head+tail targets are on disk, or, with the tail still missing, the contiguous start reaches 1.5x of `2%` of the file size clamped between `16 MB` and `64 MB` (60 MB here)

- Given a file with `8 MB` pieces whose head pieces are partly, or wholly, received but not yet verified
- When the stream prepare endpoint is polled
- Then `headBytes` is above 0 and adds up the received parts, while the state stays `buffering` and `aheadBytes` stays 0

- Given an active torrent swarm that has received no read or status requests for 20 minutes
- When the periodic cleanup sweep runs
- Then the swarm engine is destroyed and its temporary cache files are removed from disk
