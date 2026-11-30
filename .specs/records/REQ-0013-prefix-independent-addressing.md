---
id: REQ-0013
title: Prefix-independent addressing of the web client, its assets, and relayed media
status: active
because: [FCT-0014]
---

## Statement
The system MUST work unchanged whether it is served at the root of its origin or under any path prefix that a reverse proxy strips before forwarding:
1. **Relative client addressing**: The web client MUST load its scripts, styles, icon, and manifest, and call every service endpoint, through addresses relative to the page, never through origin-absolute paths.
2. **Relative relayed references**: Rewritten live playlists MUST reference the relay through addresses relative to the playlist address, and subtitle track addresses returned to the client MUST be relative to the page.
3. **Installable start address**: The installable web manifest MUST start the application at its own mount point, not the origin root.

## Acceptance
- Given Lumen mounted under `/lumen/` behind a proxy that strips the prefix
- When a viewer opens `/lumen/`, browses, plays a title with external subtitles, and tunes a live channel
- Then every asset, service call, subtitle track, and relayed playlist segment is requested under `/lumen/`, and no request escapes to the origin root

- Given Lumen served directly at the root of its origin
- When the same viewer journey runs
- Then it behaves exactly as before the change
