---
id: REQ-0019
title: Claims about playback are held against real use
status: active
because: [FCT-0017]
---

## Statement
Lumen MUST report, for a chosen period, how playback went and whether the journal supports, contradicts or says too little about each measurable claim of this specification, naming the record. A claim MUST NOT be called supported or contradicted with fewer cases than it asks for. The report MUST be readable by people and by agents that improve Lumen, so that a contradicted claim leads to the next change.

## Acceptance
- Given five sources dropped as too slow while nearly ready
- When the report is made
- Then the claim of REQ-0005 is contradicted

- Given four of them
- When the report is made
- Then the same claim has too few cases
