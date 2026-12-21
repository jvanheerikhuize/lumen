---
id: REQ-0017
title: Cast from the player and control the television from any page
status: active
because: [FCT-0016, FCT-0009]
---

## Statement
1. **Start**: The player MUST offer a cast control that lists the available televisions and starts the current title or channel there, with its name and picture, from the viewer's current position. Playback in the browser then stops.
2. **Remote**: While a Lumen cast runs, every signed-in viewer at home MUST see a control bar with title, state and position, and MUST be able to pause, resume, seek, change volume and stop, also in a browser that did not start the cast.
3. **Outcome**: When a cast fails, is taken over or ends, the viewer MUST be told why. The viewer's own stop, or their own next cast from the same browser, is not an ending to report.
4. **Progress**: The browser that started the cast MUST keep saving watch progress from the television's position.
5. **Hidden when useless**: When the cast service is down, casting is not allowed for the viewer, or no television is known, the control MUST be hidden and everything else MUST keep working.

## Acceptance
- Given a film at 00:20:00 in the player at home
- When the viewer chooses the television
- Then the browser stops playing, the television starts at 00:20:00 and the control bar follows its position

- Given a film cast from a phone
- When a second browser opens Lumen
- Then it shows the same title, state and position and can pause it

- Given the cast service is not running
- When the viewer opens the player
- Then no cast control is shown and playback works as before
