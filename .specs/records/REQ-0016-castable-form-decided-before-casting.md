---
id: REQ-0016
title: Hand the television only a form it can show, decided before casting
status: active
because: [FCT-0016, FCT-0003, FCT-0023]
---

## Statement
Before handing out a cast link the system MUST inspect the item and choose the lightest form the television is known to show:
1. **As it is**: 8-bit H.264 up to 1080p and 30 frames per second with stereo AAC or AC-3 as the first audio track, in an `mp4` container, is served unchanged with byte ranges.
2. **Repackaged**: The same video in another container, or with other audio, keeps its video bitstream; AC-3 and stereo AAC audio are kept and any other audio becomes stereo AAC.
3. **Converted**: Any other video, HEVC in particular, is converted to 8-bit H.264 of at most 1080p and 30 frames per second.
4. **Live channels**: A live channel is handed out as one continuous stream and never as a playlist of segments, beginning `5` segments back so that the television has a reserve. Its best playable variant keeps its video bitstream; a channel without one is converted like any item.
5. **No false promise**: An item that cannot be inspected MUST be refused with a clear reason instead of being cast.
6. **Position**: A repackaged or converted stream MUST be able to start at any second of the item.
7. **Steady**: a running cast MUST stand still for at most `3%` of its time; pauses and the loading after a seek or resume do not count.

## Acceptance
- Given an episode whose video is HEVC
- When the viewer casts it at 00:10:00
- Then the link serves H.264 video that starts at 00:10:00

- Given a film in an `mkv` container with 1080p H.264 video and AC-3 5.1 audio
- When it is cast
- Then video and audio are copied without conversion

- Given a film with 10-bit H.264 video
- When it is cast
- Then it is converted to 8-bit H.264
