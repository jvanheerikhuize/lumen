---
id: REQ-0014
title: Bind the viewer profile and kids mode to the gateway account
status: active
because: [FCT-0015, FCT-0009, FCT-0024]
---

## Statement
When a request carries a gateway identity, the system MUST:
1. **Own profile only**: Read and write viewer state only for the household profile that belongs to that account, whatever profile the client names, and never change the household member roster.
2. **Kids accounts**: Treat every request from a kids account as kids mode, including catalog, search, home rows and the live channel directory (which then lists only kids channels), regardless of what the client asks for. A title that the kids filter blocks MUST NOT be served by its identifier either, and a search MUST judge each result by its genres, also when the provider's search leaves them out. Next to the family genres, a title MUST also be shown when open age-rating data rates it for all ages or up to 6 years, counting the strictest of the known rating systems, unless one of its genres is never shown to children (owner's decision, 2026-12-22; FCT-0024). A title without a known rating, or whose rating cannot be fetched, is judged by its genres alone.
3. **No switcher**: Replace the household profile switcher and profile manager with the gateway's shared account menu, showing the account's display name. Lumen keeps its single dark look and does not follow the theme setting.
4. **Hand-over**: The first time a device signs in, move the progress, favourite channels and taste of the profile that device used before to the account's profile, when that profile has no data on the device yet and both are of the same kind (kids or adult).
5. **Unchanged without gateway**: Without a gateway identity, behave exactly as before.

## Acceptance
- Given a kids account signed in through the gateway
- When the client asks for an adult household profile's state, or searches without the kids flag
- Then it receives its own empty profile and kids-safe results only

- Given a kids account signed in through the gateway
- When it searches for Toy Story, which has no family genre but is rated for all ages
- Then the film is found and opens; Rick and Morty, rated 16, stays hidden

- Given an adult who watched films on this device under "Member 1" before the gateway
- When they sign in through the gateway for the first time on that device
- Then their Continue Watching row still shows those films under their account
