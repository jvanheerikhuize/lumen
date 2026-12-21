---
id: REQ-0015
title: Narrow, expiring links that let the television fetch one item
status: active
because: [FCT-0016, FCT-0008]
---

## Statement
1. **One item**: A viewer who may use Lumen MUST be able to get a cast link for one film, episode or live channel. The link MUST serve only that item, without an account. For a live channel it MUST serve only addresses that the channel's own playlists name.
2. **Unguessable**: The link MUST carry at least 128 bits of randomness and MUST NOT be written to any log.
3. **Expiry**: The link MUST stop working, including transfers under way, when the cast ends, and at the latest after the item's length plus one hour, or eight hours for live channels and items of unknown length.
4. **Keeps its source**: While a cast link lives, the item's download MUST NOT be stopped by a player that closes or by idle cleanup. When the link ends and no player uses the item, the download MUST be cleaned up as usual.
5. **Off by default**: Without a configured home address for cast links, Lumen MUST hand out none and MUST show no cast control.

## Acceptance
- Given a cast link for one film
- When its token, item or a live address in it is changed
- Then nothing is served

- Given a film is being fetched through a cast link
- When the cast service reports on the link that the cast ended
- Then the transfer stops and the link serves nothing from then on

- Given a film is cast and the viewer closes the player
- When the player asks to stop the download
- Then the download continues until the cast link ends
