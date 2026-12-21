---
id: FCT-0018
title: A nearly ready source can wait on its last megabytes while the swarm delivers other parts
status: active
evidence: "Live server, 2026-12-21, a 1.41 GB film with 34 peers: the start of the file was complete (shown as 99%) and data arrived at 13.4 MB/s, but the final megabytes were still missing, and the player dropped the source at its fixed limit of 90 seconds. Chosen again by hand, the same source started within 40 seconds, with part of it already on disk."
---

## Statement
Playback readiness needs both the start and the end of a file (FCT-0004). When the end is requested with less urgency than the start, a fast swarm can fill the middle of the file while the end is still missing, so download speed alone does not show progress towards the start of playback, and a fixed time limit drops sources that are about to be ready.
