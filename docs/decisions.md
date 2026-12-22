> Historical prototype notes. The [approved plan](implementation-plan.md) supersedes these decisions.

# Decisions

## Scope (prototype)

Personal catalog of very old PC games. Browse/search, add/edit titles,
associate existing files by safe relative path, record distributions and
compatibility reports. Manual metadata only; offline. Synthetic demo data
only. No live scanning, no reading/serving/executing game files, no
metadata/artwork providers, no Lutris import/export, no browser play.

## Architecture (provisional)

- Go 1.27 HTTP JSON API (`database/sql` + pgx for PostgreSQL), Svelte 5 +
  TypeScript frontend using `@tendstead/ui` AppShell and theme.
- `internal/domain` (pure validation), `internal/store` (MemoryStore for
  demo/tests, PostgresStore), `internal/httpapi`, `cmd/arcade`.
- Demo mode: in-memory store seeded with synthetic examples; no NAS or
  database required. PostgreSQL mode via `DATABASE_URL` + `migrations/001_init.sql`.
- Deleting a catalog entry removes catalog rows only; source files are
  never touched. Paths are validated as data (relative, no `..`, no
  backslashes) and never opened by the server.

## Model decisions

- One game, many distributions. Copies are preservation candidates until
  proven playable; no auto-merge, duplicate deletion, or discard advice.
- Distribution kinds: run installer, extract and play, mount image,
  existing installation, standalone executable, directory, unknown.
- Compatibility reports are per distribution + platform (Wine, Proton,
  Lutris, Windows) with runtime/version, date, notes, and
  untested/failed/launches/playable/verified. No implied compatibility.
- Unknown sizes stay unknown in the inventory summary.
- Saves, worlds and replays stay outside the library.
- Library/Shared/Preservation/Inbox/Unsorted are optional path
  conventions only; no mandatory folders, manifests, or A-Z buckets.

## Outstanding questions

- Single-user/no-login on a trusted LAN, or simple auth?
- How should PostgreSQL be provisioned on the NAS (container, backup)?
- Path representation across Windows/Linux clients?
- Expansion/edition relationships beyond tags and notes?
- Artwork/metadata provider licensing and offline caching (future).

## Future work (not implemented)

- Roadmap #41: optional, authorized browser-play research only.
- Read-only discovery, exact-duplicate evidence, metadata/artwork
  providers, Lutris recipe import/export, user contributions, separate
  private save associations.
