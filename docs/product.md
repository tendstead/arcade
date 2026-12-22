# Arcade product specification

Approved direction · 22 December 2026 · [Design](design.md) · [Delivery and prototype gaps](implementation-plan.md)

Arcade is a private game archive for a household and invited friends. A member can find a game they are allowed to access, choose a preserved copy, read its instructions, and download it. The owner can still find the same title after moving files between drives. Normal browsing works without external providers.

This specification describes the target. The [November brief](history/2026-11-10-original-brief.md) records the original idea. Later decisions here supersede its launcher and automatic installation proposals.

## Collection boundaries

- **Library** lists authorized titles associated with downloadable files or folders in configured storage. If a location goes offline, keep the association, history and availability state. Hide unavailable items from the default downloadable view and keep them in Inventory. A user can search their existing collection. No store imports, recommendations, external game discovery, ownership-only listings or desktop launcher.
- **Web Games** is a separate, administrator-enabled section, off by default. The priority is standalone single-player browser games served from dedicated Web Games sources. External sites get a details page and a direct link that opens in a new tab. Either kind can exist without a download or share a title with a downloadable edition. Multiplayer and game servers are deferred. See [publishing blueprints](design.md#web-game-blueprints).
- **Personal material** stays separate. Never import saves, worlds, replays, personal screenshots or player profiles into the shared game archive by default.
- Source layout is flexible. Accept individual files and directories side by side. Library, Shared, Preservation, Inbox and Unsorted are optional conventions. No A–Z buckets, marker files, required manifests, forced compression or changes to originals.

## People and access

| Capability | Member | Curator | Administrator |
| --- | --- | --- | --- |
| Browse, download, use enabled Web Games | Granted collections | Granted collections | All |
| Personal favourites, ratings and reports | Own | Own | Own |
| Review matches, edit guides and distributions | No | Assigned collections | All |
| View statistics | Own | Own plus explicit grants | Own and global |
| Manage accounts, profiles, access, sources, credentials and limits | No | No | Yes |

Use individual accounts. A profile holds preferences, including theme, language and visible platforms. An administrator can manage profiles and collection grants. One title can appear in several collections without another physical copy. Explicit denials take precedence. New resources remain private until assigned. Never expose a hidden title through search, artwork, counters, downloads or direct URLs.

## Owner workflow

1. Configure a read-only local root or SSH/SFTP connection in Settings. Scan only selected directories. Review results in Inbox. External discovery is outside scope.
2. Associate an existing file or folder with a game or create a title manually. Distinguish an installer, portable archive, disc image, previously installed copy, standalone executable, directory and unknown. Extracting a file does not establish portability.
3. Keep multiple copies intentionally. Attach editions, expansions, patches and optional mods. Record installation and run steps, known issues, links and optional downloadable recipes. Never execute them on the server.
4. Record platform, runtime, version, date, notes and result for each tested method. Windows, Linux, Android and Web are platforms. Wine, Proton and Lutris are runtime or tooling choices. Distinguish untested, failed, launches, playable and verified. Do not infer success from a download or a similar copy.
5. Optionally request a metadata match and leave the page. Return when ready, select a title once and preview the merged result. Manual corrections win. Missing data can be filled later. Completed metadata never gets a scheduled refresh. No metadata JSON import, field-selection checklist or end-user API credentials.

## Member workflow

Review cover art, player rating with vote count and provenance, compatibility, available versions and file sizes. Read the installation guide, choose a distribution and use the native browser download manager. A single user can have **one active download** across devices. Offer resumable transfers and configurable bandwidth ceilings. A long transfer should continue where the browser and OS allow. Do not promise completion after browser shutdown.

## Statistics

Record discovery, catalog addition and optional acquisition dates separately. Track favourites, personal ratings, completed downloads, actual transferred bytes, compatibility and game availability. Separate personal history from administrator aggregates. Global views cover storage growth, physical resources versus associations, distribution sizes, duplicate evidence, metadata coverage, provider calls/cache use, downloads, bandwidth, release years, publishers, genres and playability by platform. Never infer play time from a transfer.

Keep data in Arcade initially. Statistics export, Grafana integration, experimental binary identification and multiplayer research are separate future decisions. No third-party analytics.
