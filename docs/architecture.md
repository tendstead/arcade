# Arcade architecture

[Product](product.md) · [UI](design.md) · [Batch gates](implementation-plan.md)

This is the target architecture. Names and budgets below guide implementation. They do not describe an already deployed service.

## Runtime and trust boundaries

Keep a single self-hosted Go service with an HTTP JSON API, Svelte 5, TypeScript 6 and the shared Tendstead UI. Serve the built frontend and API on the same origin. Run on TrueNAS with an independent PostgreSQL database and durable application storage for artwork. A demo may use memory and synthetic sources on loopback. Keep the database, cached artwork, secret store and read-only game roots separate. Document schema migrations, restore tests and secret recovery before deploying.

Use authenticated sessions and enforce authorization on the server for every operation, including downloads, range requests, counts, thumbnails, searches, job results and Web Games. Derive account identity from the session. Limit shared caches to authorized content and prevent cross-account cache leaks. Recheck access after revocation. Protect state changes against cross-site requests. Record administrative changes without secrets or private source paths.

## Relationships

| Entity | Invariant |
| --- | --- |
| Account, profile, collection, grant | Roles control actions. Collection membership controls visibility. Denials win. Preferences never confer access. |
| Game | Stable ID with title and edition relationships independent of filesystem paths. Links to collections, artwork and optional expansions. |
| Distribution | One preserved version or packaging of a game, with one or more resources such as discs. Multiple versions can remain side by side. |
| Source and resource | Source owns the approved root. Resource has a stable ID, observed relative path, type, byte count, timestamps, availability and evidence. A move changes the binding, not the game ID. |
| Method and report | A distribution may support several installation methods. Each report belongs to a method and records author, platform, runner, version, result, date and notes. |
| User state | Personal favourites, acquisition date, rating, guide progress and pending edits stay separate from communal instructions. |
| Metadata, match and job | Provider ID, cached candidate, attribution, per-field origin, manual override and job state. Preserve provider rating and vote count together. |
| Transfer and events | Logical download ID separate from HTTP requests. Store resource version, account, byte ranges, cancellation, completion and timestamps. |
| Web entry | Optional reference to a game, external HTTPS URL or approved static bundle, access collection and enabled state. Independent of downloadable distributions. |

Report storage by unique resource ID. Two associations with one resource should count once. Distinct physical copies count separately even if their bytes match. Label logical sizes explicitly. Snapshot usage, compression and filesystem allocation cannot be inferred from summed download sizes.

## Storage and recognition

A TrueNAS deployment should normally use a directly mounted, read-only Games root. The administrator chooses named local directories below allowed roots or creates SFTP profiles in Settings. Configure host, port, user, remote root, fingerprint and managed key through the UI. Generate a dedicated key, show its public part, verify the host fingerprint independently and block changed keys until reviewed. Keep private keys and provider credentials in server-side secret storage. Never return private material to a browser. The current environment-file profile scheme is transitional.

1. Enumerate explicitly selected directories with bounded, resumable work. Prefer size, name, timestamps and reliable source-specific identifiers. Check change indicators before rereading data. Handle source outages separately from a completed scan reporting a missing file.
2. Keep path and size server-owned. Enforce containment during actual access for local and SFTP files. Reject path traversal, special files and unsafe links. Do not follow a moved resource across access boundaries automatically.
3. For likely moves, compare size and a versioned digest of up to five 64 KiB windows at the start, quarters and end. Merge overlapping windows, cap reads at file length and avoid repeated random seeks on unchanged or remote data. Include sample positions and file length. Invalidate evidence if the file changes during sampling.
4. A sample is a hint. Present conflicting or ambiguous matches in Inbox. Relink only within authorized sources after confirmation. Retain reports and history. Never auto-delete, merge copies or use samples as proof of integrity or strong HTTP validators.
5. Calculate recursive sizes progressively. Report partial, unknown and unavailable separately. Optional full hashes require explicit verification or a complete sequential transfer of one stable file version. No sidecars or writes to library content.

### Experimental identification

Keep this opt-in and separate from ordinary file matching. Initially test synthetic fixtures and a small authorized sample. Compare names-only recognition against reading every executable's version resources **within a chosen game**, including conflicting launcher, patch, setup and uninstaller identities. Read headers and selected resources without executing binaries. Rank the likely main executable and corroborate title, publisher and version with archive indexes, disc labels and bounded README/INI excerpts. Older DOS releases may lack useful metadata. Report uncertainty and allow manual entry.

Start with at most three likely executable candidates, 20 relevant entries, 8 MiB read and five seconds per game, one worker per spinning disk. Stop at the first limit. A separate opt-in experiment can inspect the rest in batches. Measure bytes read, time, false positives, useful matches and improvement over filenames. Limit decompression and recursion. No nested extraction by default. Keep raw paths, samples, fingerprints and file contents local.

## Metadata jobs

Persist requested jobs and candidate sets in PostgreSQL so restart and tab closure do not lose work. Coalesce equivalent pending requests across workers by provider, locale, query or entity ID. Authorize each viewer separately. Never issue remote requests when someone merely browses or searches Library.

- External access starts off. Each installation supplies its own credentials. Admin enables providers and can optionally queue matches for newly added games. Send only necessary title queries, locale and provider IDs. Keep cached information usable offline as permitted by the provider.
- Return lightweight matches as soon as available. Fetch detailed data for the chosen identity only. Confirm the game once. Reject ambiguous editions or years before mixing sources. Do not ask the user to select individual fields.
- Prefer protected manual edits and chosen local artwork, then the best configured source per field. Start evaluation with IGDB for descriptions, release details and player ratings, SteamGridDB for artwork and Wikidata for gaps. Skip unconfigured providers. Verify usage, attribution and storage terms before enabling each. These are candidates, not mandatory services.
- Keep existing populated fields. Fill only missing information. Do not schedule metadata refreshes for completed titles. Repair missing artwork from the cache first. Do not re-request absent fields endlessly or refill a value deliberately cleared by the user. Recheck protected values when a delayed job completes.
- Default to one request in flight per provider across the installation and at least two seconds between requests. Enforce stricter quotas and Retry-After. Batch supported calls. No availability polling or heartbeat requests. On transient failures retry after 15 minutes, one hour, six hours and 24 hours with jitter, then pause for review. Pause immediately for invalid credentials. Cache a genuine no-match for seven days. Timeouts are not no-match results.
- Job states include queued, searching, review available, matched, no match, retry scheduled, needs attention and ignored. Keep provider actions distinct from ordinary autosync. Remove the local JSON import route, parser, provider option and form. Migrate old local-only preferences to disabled without enabling a network provider.

## Delivery and Web Games

Use ordinary browser downloads. Enforce **one active transfer per account** across devices and workers, with an atomic lease, disconnect cleanup and expiry after a crash. Permit legitimate resume without another simultaneous transfer. Start with eight simultaneous transfers globally, 50 MiB/s aggregate and configurable per-account limits, for example 20 MiB/s for family and 5 MiB/s for friends. Apply limits across local and SFTP paths. Count a completed transfer only once across retries and ranges. Track bytes served separately from confirmed client storage.

Provide correct length, range and conditional resume semantics for stable resources. On changed files stop unsafe continuation. Test large files above the prototype's 64 GiB limit without truncation. Avoid buffering whole downloads. Begin with individual directory members. Decide separately whether to prepackage directories and how to budget temporary space.

Web Games requires a global administrator switch, per-entry publication and access grants. When disabled, omit navigation, links and counts and refuse direct access, including on the static origin. Keep authorized static content on a separate origin without catalog cookies, catalog endpoints or directory listing. Enforce access there too. Serve standalone games as static files from dedicated read-only sources. A game requiring a separate backend falls outside this workflow. For an external site, store the URL and catalog details only. Use a normal HTTPS link with `target="_blank"` and `rel="noopener noreferrer"`. Never embed, proxy or mirror the destination. The destination controls access after navigation. See the [two setup blueprints](design.md#web-game-blueprints).

### Browser game isolation and save data

Keep original builds read-only. Store runtime configuration separately from personal saves. Give each hosted game a stable origin based on an immutable ID, independent of title, folder and version. Paths alone share browser storage. Plan host routing and TLS before publishing. Never share catalog session cookies with game hosts. Verify access on launch and asset requests, including after revocation.

A shared browser profile can mix two Arcade accounts even on a dedicated game origin. For independent local saves use account-specific game origins with opaque identifiers or separate browser profiles. Test switching accounts on one device. Never claim account isolation solely because a user signed out. Keep origin mappings stable across upgrades and document how to export progress before changing hostnames.

Classify progress as volatile, session storage, localStorage, IndexedDB, browser filesystem, exported file, server-managed or unknown. Static hosting does not back up browser data. Verify persistence by replaying a synthetic save. Start with game-supported manual export and restore. Later, use explicit per-game adapters for authorized backups with per-account and per-game access, quotas, revision checks, restore points and conflict resolution. Never scrape arbitrary browser storage or silently overwrite divergent saves.
