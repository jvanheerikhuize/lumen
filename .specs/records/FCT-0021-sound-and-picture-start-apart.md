---
id: FCT-0021
title: Live segments can start their sound before their picture, which leaves a playhead in front of the buffer
status: active
evidence: "Omroep Flevoland, 2026-12-21: in each segment the sound starts 0.55 seconds before the picture. The playhead stood at 70.00 while the buffer began at 70.33 and nothing played for over 45 seconds, although the channel was on air and its segments answered. The other 12 Dutch channels in the directory played within 1.4 seconds."
---

## Statement
When sound and picture of a live segment start at different times, the buffered range of a player begins a little after the position it chose to start from. A player that waits until its position is buffered then waits without end on a channel that is on air.
