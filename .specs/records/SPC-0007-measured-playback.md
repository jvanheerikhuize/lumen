---
id: SPC-0007
title: Measure playback and let the numbers steer the next change
status: active
tier: feature
depends_on: [SPC-0001, SPC-0006]
requirements: [REQ-0018, REQ-0019]
---

## Purpose
Closes the loop from intent to use: records state what should be true, tests prove it before a release, the journal shows whether it holds at home, and the report hands contradicted claims to whoever makes the next change.

## Non-goals
- Do not send anything to a server outside the household.
- Do not profile viewers or show who watched what.
