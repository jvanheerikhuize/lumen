---
id: FCT-0022
title: Finding living peers, more than bandwidth, decides how soon a film can start
status: active
evidence: "Measured 2026-12-21 from a home connection, six films from 1921 to 1968 with 58 to 196 seeders, each time with an empty cache, versions taking turns; time until the start and end of the file were in. As it was: mean 20.4 s, 15 of 24 starts over 20 s. Only the start and end requested at first: 16.7 s (12 starts). Connection attempts given up after 6 instead of 20 seconds and 80 instead of 25 at a time: 14.6 s (12 starts). Both: 12.7 s, 1 of 12 over 20 s. Swarms vary much from one start to the next, so differences of a few seconds mean little; the step from the first to the last does not."
---

## Statement
Most addresses a swarm hands out do not answer. With few connection attempts at a time and a long wait for each, a client spends the first half minute mostly on dead addresses. What it receives in that time also goes to parts of the file that playback does not wait for, unless those are left unrequested.
