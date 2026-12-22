# Changelog

All notable changes to **Lumen** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- **Playback journal and report (`SPC-0007`):** Lumen records locally how sources, plays and casts went, without title or viewer (`REQ-0018`), and `lumen report` holds the numbers against the claims in the specification (`REQ-0019`).
- **Steadiness of casts:** The journal records how long the television played and stood still during a cast, and the report tests the limit of 3% (`REQ-0016`).
- **Browser test suite:** `npm run test:e2e` plays, fails over and casts in a real browser against the real server; it runs in CI.
- **Cast to the television (`SPC-0006`):** A cast control in the player and a remote bar on every page, through the household cast service. The television fetches one item through a narrow, expiring link (`REQ-0015`) in a form it can show: as it is, repackaged, or converted to H.264 for HEVC, 10-bit, 4K and high frame rate sources (`REQ-0016`). Set `LUMEN_CAST_BASE` to switch it on.
- **Local Discovery Origin Telemetry (`TasteProfile.discoveryMetrics`, `REQ-0007`):** Privacy-local counters (`launches`, `heroOpens`, `pickedForYouOpens`, `otherOpens`, `searchOpens`, `rerolls`) recorded on launch, Hero, *Picked for You*, Search, and manual shuffle interactions to measure `ASM-0002` across real household sessions.
- **Empirical Corpus Updates (`FCT-0012`, `FCT-0013`):** Invalidated `ASM-0003` (`94%`) based on a 14-film subtitle end-credits timing study (`81m–181m`), promoted `FCT-0012` (`>= 97%`), promoted `REQ-0008` to `active` (`SPC-0003` `67% ready`), and added `FCT-0013` verifying algorithmic 12-launch hero non-repetition and genre convergence across 6,000 live-catalog simulations.

### Fixed
- **Kids search found nothing (`REQ-0014`):** The provider's search leaves out genres, so the kids filter dropped every result. Lumen now looks the genres up first. Films that the provider does not mark as Family, Toy Story among them, stay hidden (`FCT-0024`). The server also refuses a kids account the sources of a title that the kids filter blocks.
- **Half-loaded sources dropped at a dip (`REQ-0005`):** The player judged a source on the speed of one moment. It now takes the mean of the last 20 seconds.
- **Live channels on the television (`FCT-0023`):** The television halted between the segments of a broadcast. It now gets one continuous stream, without conversion.
- **Links to any title:** Reloading or sharing the page of a title found through search opens that title again instead of the home page.
- **Live channels that never started (`FCT-0021`):** The player steps over the short gap between the start of sound and picture, and says so when a channel shows nothing for 30 seconds.
- **Cover pictures are not films (`FCT-0020`):** When a provider points at a picture inside a torrent, Lumen takes the film next to it, and the player leaves a source that shows no picture for 60 seconds instead of waiting forever.
- **Real seed counts (`FCT-0019`):** A year or resolution after a word ending in "s" was read as the number of seeders, which put weak sources first for 23 of 25 popular films. Tracker names no longer make a file 4K, and an HDRip is no longer ranked as HDR.

### Changed
- **The start percentage moves inside large torrent blocks (`REQ-0003`):** It now counts the received parts of unfinished first pieces instead of standing at 0% until a whole piece is in. Readiness still waits for verified pieces.
- **Less to wait for before a film starts (`REQ-0003`):** A torrent is ready with the first 0.5% of the file (8 to 16 MB) instead of 2% (16 to 64 MB), next to the last 4 MB. A source too slow for the film is now also left when it has not shown a picture yet (`REQ-0005`).
- **Films start sooner (`FCT-0022`):** Lumen gives up on dead peers after 6 seconds, tries more at a time, and downloads only the first and last part until the film can start. Measured over six films: 12.7 instead of 20.4 seconds on average.
- **Patient failover (`REQ-0005`):** A source that is nearly ready and still downloading is no longer dropped after 90 seconds, and the end of a file is fetched as urgently as its start (`FCT-0018`).
- **Quiet handover (`REQ-0017`):** Casting something else over your own cast no longer reports an ending.
- **Readable log:** The peer network's messages about malformed packets no longer fill the log.
- **Movie Completion Threshold (`0.94` -> `0.97`):** Raised movie Continue Watching auto-removal threshold (`MOVIE_COMPLETION_RATIO` / `MovieCompletionRatio`) across frontend and Go SQLite sync so late ending scenes (`< 97%`) stay resumable while end credits clear cleanly.
- **Listen address (`HOST`):** Lumen now listens only on `HOST` when it is set, as its systemd unit intended; before, it accepted connections on every interface.
- **Hero Candidate Pool Alignment:** Aligned client `pickRandomHero` sampling slice (`12` -> `8`) with `internal/personalization/taste.go` and `REQ-0007`.

## [1.0.0] - 2026-11-15

### Added
- **Household Profile Manager & Nicknames (`REQ-0008`):** Manage household members right from the navigation bar (`ProfileManagerModal`), customize editable `nickname` labels (`nickname || name`), pick avatar color swatches, create or remove profiles, and toggle per-profile `Kids account` mode (`isKids`) synced via SQLite (`/api/state`).
- **Balanced Kids Account (`?kids=1`):** Dedicated Kids experience filtering Home rows, Hero picks, Search (`Search Kids`), Taste Genres, Catalogs (`internal/server/kids.go`, `src/lib/kidsFilter.ts`), and **Kids Live TV** (`Kids` channel category across `All countries`).
- **Viewport-Aware Custom Dropdowns (`SelectDropdown`):** Custom searchable/frosted selector replacing native `<select>` controls and automatically flipping upward or clamping horizontally inside viewports and `<dialog>` modals.

### Changed
- **UI Checkup & Top Menu Legibility:** Strengthened fixed-header gradient scrims, eliminated outer header backdrop-root conflicts so frosted popovers blur cleanly behind them, unified modal/player popup surfaces (`bg-zinc-950/[0.98]` / `bg-zinc-900/95 backdrop-blur-2xl`), centered pill/button icons & text metrics (with descender protection for `.truncate` labels), and eliminated mobile popover horizontal overflow.
- **Direct Free-TV Station Directory (`REQ-0010`):** Stopped prepending hardcoded curated stations onto the front of Live TV rows (keeping curated channels strictly as offline fallback), cleared broken `redbull-tv` logo URLs, and classified Free-TV `Kids` broadcasters.

## [0.2.0] - 2026-11-14

### Changed
- **Single-binary Go appliance rewrite (`FCT-0010`):** Replaced the Next.js/Node.js runtime (`FCT-0009`) with a self-contained pure-Go (`CGO_ENABLED=0`, Go 1.24+) server (`cmd/lumen`, `internal/*`) embedding the compiled Vite 8 + React 19 + Tailwind CSS 4 SPA (`web/embed.go` via `//go:embed all:dist`).
- **BitTorrent swarm engine (`anacrolix/torrent`):** Native Go swarm manager (`internal/streaming/torrent_engine.go`) with piece-level priority scheduling (`headTarget = clamp(2% of fileSize, 16 MB, 64 MB)`, `4 MB` tail for container `moov`/`Cues`, `32 MB` dynamic read-ahead window), HTTP `206 Partial Content` streaming, and 20-minute idle swarm eviction.
- **Atomic SQLite household state sync (`FCT-0011`, promoted from `ASM-0004`):** Replaced whole-file `state.json` overwrite with an embedded pure-Go SQLite (`modernc.org/sqlite`) WAL database (`LUMEN_DATA_DIR/lumen.db`) performing transactional per-item `updatedAt` upserts and per-episode progress merges (with automatic migration from and mirroring to `state.json`).
- **Multi-stage Alpine container (`Dockerfile`):** Compiles the Vite SPA and static Go binary into a minimal `alpine:3.21` + `ffmpeg` runtime image.

### Security
- **Socket-level DNS-rebinding & SSRF guard (`FCT-0012`):** `internal/netguard` verifies the resolved destination IP address inside `net.Dialer.Control` immediately prior to `connect(2)`, eliminating the time-of-check to time-of-use (TOCTOU) window between hostname resolution and socket connection across initial connections and manual redirect hops.

## [0.1.0] - 2026-11-14

### Added
- **Zero-config catalogs:** Movies and TV series via Cinemeta, Anime via AniList + Fribb ID mapping, and airing-today schedule via TVmaze.
- **Personalization & discovery:** Randomized Hero banner (never repeating recent titles), automatic genre taste learning, interactive **"Your taste"** genre chips, **"Surprise me"** / **"Shuffle picks"**, **"Picked for You"**, and **"Your Liked Titles"** rows.
- **Continue Watching & Up Next:** Per-episode and movie resume memory, **"Continue Watching"** carousel with progress bars, **"Up Next"** auto-advance overlay in the final 35s, and LAN state sync (`/api/state`).
- **Unified global search:** Parallel search across Movies, TV Series, Anime (`TMDB`/`Cinemeta` + `AniList`), and Live TV channels with `/` keyboard shortcut.
- **Torrent streaming & on-the-fly conversion:** BitTorrent swarm engine with head/tail piece prioritization (`moov` atom first), HTTP range serving, `ffprobe` codec inspection, on-the-fly `ffmpeg` remuxing/transcoding to fragmented MP4 (`fMP4`), optional hardware acceleration (`LUMEN_HWACCEL`), and concurrent transcode limiting.
- **In-player controls:** Source switcher, audio track switcher, embedded MKV subtitle extraction (`/api/subtitles/embedded`), OpenSubtitles SRT-to-WebVTT proxy with live `±0.5s` sync (`G`/`H`), playback speed (`0.5x–2x`), Picture-in-Picture, `navigator.mediaSession`, and mobile tap/double-tap gestures.
- **Live TV:** ~1,700 free-to-air channels from Free-TV/IPTV + curated feeds with category/country/favorite (`★`) filters, batch on-air verification (`/api/live/status`), Prev/Next channel surfing, and automatic CORS HLS relay (`/api/live/proxy`).
- **Docker, PWA & self-hosted ecosystem:** Multi-arch `Dockerfile`, `compose.yaml`, `/api/health` endpoint, PWA manifest, and CasaOS / Unraid / Homepage templates.
