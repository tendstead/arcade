> Historical prototype notes. The [approved plan](implementation-plan.md) supersedes these decisions.

## Pass 1 — usability and working catalog (implemented)

- Routes: hash routes `#/`, `#/inventory`, `#/games/:id`, `#/settings` with AppShell active nav, back/forward, direct reload. Library = searchable browser only; Inventory = separate view with summary, by-game breakdown, sortable/filterable table (game/label/kind/size/status), unknown-size and untested filters, drill-down to game/distribution. Duplicates preserved; saves never listed.
- Theme: sun/moon icon toggle in header, accessible label + aria-pressed, persisted in localStorage, applied via `data-theme`.
- Add/Edit: forms are native `<dialog>`s inside the app (focused, Escape/cancel). "Add game" only in header primary action; search only filters. New entries use explicit Create/Add (duplicate-click guarded); edits autosave.
- Controls: vertical action groups per game/distribution; destructive actions separated in a Danger zone.
- Guides: per-distribution install/run steps (checkable, persisted `checklist_done`), runtime, known issues, compatibility notes, patch/mod notes, http(s)-only links (validated server + client). Autosync: debounced, serialized per entity, durable localStorage drafts, header Synced/Saving/Offline/Needs attention status with Retry. No Save buttons for edits.
- Settings: real route, preferred OS platforms (Linux/Windows/Android/Web/macOS) + default + untested-first, persisted via `GET/PUT /api/settings` (memory + Postgres, migration 002). Platforms distinguished from runners (Wine/Proton/Lutris). Pass 2/3 sections are informational placeholders, no dead buttons.
- Backend: `GET /api/inventory`, settings endpoints; distribution guide columns in Postgres (migration 002_pass1.sql). Existing API unchanged.

Verification: `make check` PASS (gofmt, go vet, Go tests, svelte-check 0 errors, Vitest, Vite build). Playwright smoke (local demo, loopback only): library load, theme toggle+persist, create game, add distribution with steps, checklist autosave persisted, inventory filter, settings autosave persisted, back/forward, mobile 390px no horizontal overflow, no page errors. Postgres not exercised (no DB in sandbox); migration untested against a live DB.

Remaining: Pass 2 (locations/discovery/downloads) and Pass 3 (metadata, web platform) not started. Real-device/mobile-keyboard testing still recommended.

## Pass 2 — locations, discovery and downloads (implemented)

- Operator config (default-deny): `ARCADE_ALLOWED_ROOTS` (comma-separated absolute dirs) and `ARCADE_SSH_PROFILES` (JSON file: id/name/host/port/user/base_path/key_file/known_hosts_file). Key files and known_hosts are server-side only; the API exposes only non-secret profile metadata. No passwords, no arbitrary paths/URLs/shell.
- Settings → Storage & discovery: add named sources (local root or SSH profile + safe relative subpath), enable/disable, remove. Explicit Scan only (never on startup): read-only, bounded (2000 entries, depth 6), symlinks skipped, `saves/`-style dirs excluded. Preview candidates with kind/size/already-associated; manual import associates to an existing game or creates a new one (duplicates preserved, no deletions).
- Downloads: single-file distributions linked to a source stream via `GET /api/distributions/{id}/download` (local: `ServeContent` with range support; SFTP: streamed, capped). Directory distributions get safe browse (`/browse`, `/browse/download`) with traversal/symlink rejection. Unlinked distributions return a clear 409. SFTP uses `pkg/sftp` + `x/crypto/ssh` with pinned known_hosts and key-file auth only, bounded dial/op timeouts.
- Persistence: `sources` table + `distributions.source_id` (migration 003_pass2.sql), memory + Postgres stores. Existing API unchanged.
- Config example: `ARCADE_ALLOWED_ROOTS=/srv/games ARCADE_SSH_PROFILES=/etc/arcade/ssh-profiles.json`. Limitations: SFTP exercised only via fake RemoteFS tests (no live SSH server in sandbox); Postgres migration untested against a live DB; local roots are shown by path to the loopback-only operator UI.

Verification: `make check` PASS (gofmt, go vet, Go tests incl. new sources/httpapi tests, svelte-check 0 errors, Vitest, Vite build). Playwright smoke (local demo, loopback, synthetic temp root): add source → scan (saves excluded) → import as new game → Download file returns exact bytes, no page errors. Test server stopped.

Remaining: Pass 3 (metadata, web platform) not started. Live-SFTP and live-Postgres verification still recommended.

## Pass 3 — metadata, web and review (implemented)

- Metadata (opt-in, offline default): Settings → Metadata lookup enables a provider (Wikidata fixed public endpoint or local JSON only). Lookup is explicit per game; only the title query is sent, never paths/keys/catalog data. Wikidata search + claim enrichment (year/developer/publisher/genre) via `internal/metadata` (fake-HTTP tested). Local JSON import (file or paste) is validated server-side. Matches are previewed with per-field checkboxes; Apply writes only selected non-empty fields, preserving manual edits. Disabled lookup returns 403 with a clear message.
- Web platform: distributions carry an external HTTPS-only `web_url` (opens in a new tab, labelled external/not local-offline) and/or an operator-configured `web_build_id`. Local builds are configured only via `ARCADE_WEB_BUILDS` JSON file (`id`/`name`/`dir`) and served on a separate origin (`ARCADE_WEB_ADDR`, default 127.0.0.1:8081) by `internal/webbuilds`: no catalog API, no directory listing, traversal/symlink rejection, restrictive CSP. `GET /api/web-builds` exposes only id+name. Synthetic original test page in `web-builds-example/` (no third-party games/assets).
- Persistence: migration 004 (settings metadata fields, distributions web_url/web_build_id), memory + Postgres stores. Existing API unchanged.
- Roadmap #41: compatibility testing per game and local multiplayer remain research only — no safe generic multiplayer approach was implemented; single-player local builds only.

Verification: `make check` PASS (gofmt, go vet, Go tests incl. metadata fake-HTTP, webbuilds traversal/symlink, httpapi gate/apply; svelte-check 0 errors, Vitest, Vite build). Playwright smoke (local demo + isolated web origin, loopback, synthetic): enable local metadata → create game → local JSON preview → apply genre only (manual fields preserved) → add distribution with HTTPS link + local build → external link is new-tab, web origin serves synthetic page and returns 404 for /api/games, no page errors. Test server stopped.

Remaining: live Wikidata not exercised (no external network in sandbox; fake-HTTP tests only); Postgres migration 004 untested against a live DB; live-SFTP from Pass 2 still untested. Multiplayer/compatibility-testing infrastructure (#41) not started.
