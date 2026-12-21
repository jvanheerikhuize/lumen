---
id: REQ-0018
title: A local playback journal that names neither title nor viewer
status: active
because: [FCT-0017]
---

## Statement
Lumen MUST keep a journal, on its own server only, of how playback goes:
1. **What**: each source the player tried with its outcome, waiting times, stalls and swarm state; each visit to the player with its outcome and the time to the first picture; each cast, with how long the television played and how long it stood still, and each link for the television; and where titles are opened from.
2. **Not**: a title, a viewer, an address of a source or a free text MUST NOT be stored, and the time MUST be no finer than the hour. Fields that the journal does not know MUST be dropped on arrival.
3. **Bounded**: the journal MUST stay small by dropping its oldest events.
4. **Tests apart**: events made by tests MUST be marked and MUST NOT count in the report on real use.
5. **Never in the way**: playback MUST NOT wait for the journal or fail with it.

## Acceptance
- Given a viewer whose first source is dropped and whose second one plays
- When they close the player or the page
- Then the journal holds both sources with the reason and the waiting time, and one visit with the time to the first picture

- Given an event that carries a title and an account name
- When it reaches the server
- Then neither is stored
