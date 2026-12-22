---
id: ASM-0001
title: Prioritizing the start and final 4 MB tail of a media file enables fast playback startup
status: validated
confidence: 0.9
promoted_to: FCT-0004
---

## Statement
If the peer-to-peer streaming engine prioritizes downloading the leading part of the selected media file alongside the final `4 MB` tail, container headers and index tables become available quickly enough for stream probing and playback to begin without full-file download.

## How we validate it
Stream standard 720p and 1080p MP4 and MKV releases via the peer-to-peer engine and verify that container stream inspection and initial playback succeed as soon as the head and tail ranges complete.

The size of the leading part is set by REQ-0003. It was validated at `2%` (`16–64 MB`). Since 2026-12-22 it is `0.5%` (`8–16 MB`), which tests have not judged against real swarms; the playback journal does (REQ-0018, ASM-0005).
