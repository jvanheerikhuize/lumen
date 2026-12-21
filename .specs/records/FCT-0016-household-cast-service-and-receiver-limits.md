---
id: FCT-0016
title: The household cast service plays app media on the television through links the app hands out, and the receiver shows only some forms
status: active
review_after: "2027-06-21"
evidence: "Household cast service records FCT-0006, FCT-0007 and FCT-0008 and its receiver test session at the television on 2026-12-21: H.264 up to 1080p at 30 frames per second with stereo AAC or AC-3 5.1 played as progressive, fragmented and adaptive segmented streams; HEVC showed nothing while the receiver reported that it played; the receiver fetched media over the plain home LAN address without an account, asked for byte ranges, and stopped at an expired link."
---

## Statement
1. **Shared service**: One household cast service finds the television, starts and controls playback there, and admits only signed-in members at home. It never carries media: the receiver fetches it from the app that owns it, without an account, through a link on the home LAN.
2. **Link lifetime**: The cast service tells the owning app, on the link itself, when a cast has ended.
3. **What the television shows**: H.264 video up to 1080p at 30 frames per second with stereo AAC or AC-3 surround. For HEVC it shows nothing and still reports that it plays, so an unplayable form cannot be noticed afterwards.
4. **Converted streams**: The receiver cannot seek in a stream that is converted while it plays; the cast service then asks the same link again from another start second.
