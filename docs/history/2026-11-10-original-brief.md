# Local Retro Game Library — Project Brief & Handoff

**Status:** Product planning only — no code or technical architecture has been agreed.
**Intended next step:** Review and expand the specification, then choose an architecture with a capable planning model before asking Codex to implement it.
**Last updated:** 2026-11-10

## 1. Vision

Create a **self-hosted, local-first game library** for a personal collection of legally owned, digitized older PC games stored on a **TrueNAS SCALE NAS**. The experience should resemble a lightweight combination of **Steam's familiar library interface** and **Jellyfin's self-hosted catalog**, without trying to recreate Steam or provide a public game storefront.

The application should make it easy to browse games, locate the locally archived installation files, document compatibility fixes, and install or launch games on **Linux Mint** and **Windows**. Older Windows games may need Wine/Lutris and community compatibility patches or mods.

Example games / scenarios: **Empire Earth** (including its expansion and the **NeoEE** compatibility mod) and **Civilization II**. These are examples for validation, not a complete game list.

## 2. Confirmed requirements and constraints

1. **Self-hosted:** The server-side service must run in a **Docker container** on TrueNAS SCALE.
2. **LAN-only use:** The service is intended for the owner's local network, not public internet exposure. No cloud account is required to use it.
3. **Local-first:** The games, associated local files, catalog, and downloaded metadata/artwork should remain stored locally.
4. **Optional internet for metadata:** Internet connectivity may be used to query external game databases and artwork services **when requested or configured**. The library must remain usable offline after metadata/artwork have been cached.
5. **No automatic upload of personal game files:** Game installers, archives and binaries must not be sent to metadata providers. Search queries (e.g., game titles) may be sent when metadata lookup is enabled.
6. **API-first capability:** The service should expose an API usable by its own web frontend and potentially by other clients in the future. The exact API style is **not** yet chosen.
7. **Cross-platform workflows:** Support game installation guidance or helpers for Linux Mint and Windows. Automated installation may vary by game and platform.
8. **Lutris integration target:** Be able to associate Lutris installer YAML recipes with games, **import** existing installer recipes, and **export** compatible recipes where feasible. Distinguish installer recipes from Lutris' installed-game configuration and archives.
9. **Manual controls:** The owner can add and correct game metadata, artwork, instructions, patches, and associations to NAS files.
10. **No implementation yet:** Do not lock in programming languages, framework, database, container layout, or a client implementation before a later architecture review.

## 3. Product goals

- Visually browse a personal collection through cover art, game detail pages, search, and basic filtering.
- Associate each entry with existing game installers / archives / directories on the NAS without duplicating them unnecessarily.
- Keep information about expansions, patches, mods, game versions, and platform compatibility together in one place.
- Offer a practical path to installation, especially on Linux with Wine/Lutris, and straightforward Windows installation where possible.
- Support offline viewing of the catalog and access to locally stored installation resources.
- Maintain game-specific installation instructions or checklists when automated recipes are not reliable.
- Make future client applications possible through a stable, documented API.

## 4. What the user experience should look like

### 4.1 Library view

A familiar Steam-inspired game library, adapted to personal use rather than a storefront:
- Grid or similar gallery of cover art with titles.
- Search and useful filters (e.g., platform, genre, installation method, tags).
- Add/edit/remove entries from the catalog (removing a catalog entry must not silently delete source game files).
- An interface that works well on a desktop browser.

### 4.2 Game details

Selecting a game shows, where available:
- Title, artwork, description, release year, genre, publisher/developer, supported platforms and tags.
- Local source locations on the NAS (installers, ISOs, folders, archives, patches).
- Edition/expansion relationships, versions, and optional mods.
- Linux and Windows installation options and compatibility notes.
- Known issues, workarounds and step-by-step instructions.
- Metadata source/reference and a way to manually correct imported information.

### 4.3 Adding a game

Proposed workflow:
1. Search a title (e.g., *Empire Earth*) using an optional online metadata lookup, or add an entry manually.
2. Pick the correct database match and inspect/edit its details.
3. Save metadata and artwork locally.
4. Associate existing files or directories from the NAS with the game.
5. Add platform-specific installation recipes or manual setup steps.
6. Optionally attach expansions, mods and compatibility fixes, such as NeoEE.
7. The game appears in the local library even with internet disconnected.

### 4.4 Installing a game

**Linux Mint:** Game page should provide a relevant Lutris installer recipe **if one has been prepared and validated**, or a clear manual checklist (game file location, Wine/Lutris setup, compatibility mod and patches, launch steps). Ideally minimize repetitive manual steps, but do not promise fully automatic installation for every old game.

**Windows:** Offer access to local files plus an install/extract/copy checklist or suitable installer when one exists. More automation is possible later if worthwhile.

**Browser limitation to respect:** A web app running on TrueNAS cannot directly install software on a separate Linux/Windows computer without a cooperating local client or another explicit local mechanism. This is a **design constraint**, not a decision to build such a client in v1.

## 5. Metadata and artwork

Explore external providers during the architecture/licensing review; none is fixed yet:
- **IGDB:** Candidate for game names, release details, descriptions, genres and covers.
- **SteamGridDB:** Candidate for Steam-style artwork, grids, hero images and logos.
- **MobyGames:** Candidate particularly worth investigating for older titles and release history.

**Desired behavior:** Search by title, show possible matches, select one, import/cache information locally, and permit editing. Manual edits should not be silently overwritten by subsequent refreshes. Application functionality should not depend on an external metadata API being available at runtime.

**Review before implementation:** Current API access terms, attribution requirements, artwork usage rights, quotas, and feasibility of offline caching. If an API's terms do not permit the intended caching/display, use another provider or manual import.

## 6. Installation recipes, patches, and game variants

The library should model these as related but distinct concepts:
- **Game / edition / expansion:** The base title and related releases.
- **Source files:** Existing installers, discs, archives, and extracted folders on the NAS.
- **Installation method:** A Lutris YAML recipe, a Windows installer, or manual steps.
- **Optional component:** Community patches, compatibility mods, or owner-provided modifications.
- **Platform notes:** Linux Mint/Wine/Lutris requirements versus Windows instructions.

**Lutris YAML:** Support importing and storing existing installer YAML files and downloading/exporting a usable recipe. A recipe's paths, referenced downloads, and commands may need validation or adaptation to this private NAS environment. Do not assume every installed Lutris game can automatically be reverse-exported into a fully reproducible installer script.

**Future compatibility work:** Leave room to maintain custom patches or AI-assisted bug fixes for old games later. This is a future extension, not a required feature for the first release.

## 7. Suggested release scope (provisional)

### First usable version (MVP)

- Docker-hosted service on TrueNAS SCALE with persistent application data.
- Local web UI for browsing, searching, adding and editing games.
- NAS-backed game file associations and safe access/download paths.
- Manual game entry plus optional online metadata search and local caching.
- Game detail pages with cover art, local files, expansions/mods and platform notes.
- Installation checklists for Linux Mint and Windows.
- Attach/import/download Lutris YAML installer recipes, with clear indication that validation is game-specific.
- API sufficient for the web UI and future client consumption.
- Usable without internet once metadata is cached.

### Possible follow-ups (not part of initial commitment)

- Dedicated Linux / Windows helper application for local installation and installed-game detection.
- Automated Lutris recipe generation or execution on the target machine.
- Launch-from-library and installed-state tracking.
- Patch/version dependency management and checksums.
- Additional metadata providers and bulk metadata matching for a whole NAS folder.
- Advanced catalog organization, collections, backups and multi-user features.
- Developer tooling for custom game fixes.

## 8. Non-goals and boundaries

- Not a Steam clone, storefront, DRM platform, or public game distribution service.
- No need for Steam accounts, cloud synchronization, social features, achievements, or payment systems.
- No promise that all legacy games will run automatically on every OS.
- Do not build a desktop helper/client unless later planning shows it is needed.
- Do not alter or delete original game archives by default.
- Do not require network access to external providers for normal catalog browsing and manually documented installations.

## 9. Open decisions for the architecture/planning phase

These questions are intentionally **not decided** in this brief:

1. How should TrueNAS storage be mounted and exposed to the container (ideally with least privileges / read-only source access where practicable)?
2. Should game files be downloaded through the server, accessed via LAN shares, or both? How should large files and browser security be handled?
3. Which backend, frontend, database, persistence format, and API protocol best fit a small personal self-hosted service?
4. Is single-user/no-login acceptable on the trusted LAN, or should a simple authentication mechanism be included?
5. How are paths and installation definitions represented across Windows and Linux?
6. How should Lutris installer YAML be validated, modified and exported safely? How are external installer downloads handled offline?
7. How will metadata licensing, attribution, caching permissions, provider rate limits, and API credentials be handled?
8. How should expansions, editions, required patches and optional mods be represented?
9. Does the MVP require a Windows/Linux local helper, or are browser downloads and checklists enough?
10. Should the NAS be scanned to discover games, or is manually associating paths sufficient initially?
11. What backup/restore and update behavior should be expected for the catalog, cache and recipes?
12. What security safeguards are appropriate when exposing private archives and potentially executable installers over a LAN?

## 10. MVP acceptance scenarios

- **Browse offline:** With internet disconnected, the owner opens the LAN web UI and browses already cached games with artwork and details.
- **Add Empire Earth:** Search/select metadata online (or add manually), attach the existing NAS files, add the expansion and NeoEE notes, and save the entry locally.
- **Linux installation:** Open Empire Earth on a Linux Mint computer, obtain its saved Lutris recipe if available or follow manual Wine/Lutris instructions, and find required source files and mods.
- **Windows installation:** Open the same game from a Windows computer and follow a platform-specific installation path using the owner's existing NAS files.
- **Manual metadata correction:** Fix a title, image or description and ensure a future metadata refresh does not overwrite the edit without consent.
- **Recipe import/export:** Associate an existing installer YAML with a game, then download it again. Validate actual Lutris compatibility separately rather than treating arbitrary YAML as install-ready.
- **API access:** A different local client can, subject to the chosen authorization model, request game listings, details and associated installation resources through a documented API.
- **Safety:** Removing a library entry does not delete archived files, and provider lookups do not upload game binaries.

## 11. Suggested handoff instructions for the next model / Codex

> Treat this document as a **product brief**, not a finalized technical specification. First critique feasibility and identify any essential missing product decisions. Then propose a pragmatic technical architecture and incremental implementation milestones suitable for a small, personal, Docker-hosted service on TrueNAS SCALE. Preserve the local-first / offline-after-caching requirement, API support, Linux Mint + Windows installation workflows and the owner's existing NAS archives. Prefer simple, maintainable components. Distinguish confirmed requirements from speculative features and **do not begin coding until architecture and scope are approved**.

---

**Planning outcome:** We know what the service should achieve and its primary workflows. The technology choices and exact implementation details remain intentionally open for a later architecture session.
