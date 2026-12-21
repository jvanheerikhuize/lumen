---
id: ASM-0005
title: A film or episode shows its first picture within 30 seconds in four of five plays
status: open
confidence: 0.5
---

## Statement
With source ranking, urgent head and tail pieces and automatic failover, a viewer who presses play on a film or episode sees the first picture within `30` seconds in at least `80%` of plays, failed sources included.

## How we validate it
The playback journal (REQ-0018) records the wait of every play. The claim is judged once at least `20` plays are on record; plays that the viewer leaves within ten seconds do not count.
