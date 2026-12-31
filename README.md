# Tendstead Arcade

A self-hosted archive for privately held game files. The current prototype supports synthetic demo data and optional access to configured resources. Keep it on loopback with test data during review of authentication and access controls.

## Project guide

- [Product scope and decisions](docs/product.md)
- [Architecture and data handling](docs/architecture.md)
- [Design and Web Games blueprints](docs/design.md)
- [Implementation batches and acceptance tests](docs/implementation-plan.md)
- [Original planning brief](docs/history/2026-11-10-original-brief.md)
- [Mandatory dependency and review instructions](AGENTS.md)

## Development checks

Use Make, Go matching go.mod, Node 24 and npm on the worker. Before a new batch, run `make update-deps` on a connected development machine and review dependency changes. Keep TypeScript on stable 6.x. Keep the Playwright image in Dockerfile.check aligned with the pinned test package.

| Target | Behaviour |
| --- | --- |
| `make deps` | Validate the TypeScript pin and locks, download Go modules and install npm dependencies from the lockfile. |
| `make fmt` | Run gofmt and Prettier, including Svelte components. Exclude lockfiles, generated output and dependencies. |
| `make check-local` | Check installed versions, formatting, Go vet and tests, ESLint, Svelte diagnostics, Vitest and both production builds. Uses temporary build output. No Docker or database needed. |
| `make check` | Use Docker BuildKit and Compose v2 to run the connected dependency check, host-equivalent suite, Go race detector, PostgreSQL migrations and Chromium test. No host Go, Node or running database required. |
| `make build` | Write the local executable and frontend assets for a preview. |

The nightly tester contract is `make deps`, verify unchanged Go and npm locks, `make fmt`, then `make check-local`. Checks must leave tracked files unchanged. Keep formatting edits within cmd, internal and web. Dependency updates and live registry freshness checks stay outside that sequence. These targets do not register Arcade with the runner.

The Docker check uses a separate Compose project per run, synthetic records, an internal network and temporary database storage. No host ports, source mounts, personal game files or persistent database credentials are needed. Dependency installation and registry checks require internet access while building the check image.

## Local demo

After `make deps`, run `make build` then `make demo`. Open http://127.0.0.1:8080 to use the in-memory catalog. Rebuild after frontend changes. Checks leave any existing preview assets untouched.

The four demo buttons are intentionally passwordless. Admin manages everything, Curator edits guides and titles, Member sees Family and Shared, and Guest sees Friends and Shared. Use Settings → Access to edit membership. A deny overrides every allow on a title. New titles start private. Demo binds only to loopback and ignores external storage and build manifests. The demo game listener also requires a loopback address.

## PostgreSQL mode

Use one service process and an isolated development database. Supply DATABASE_URL via the environment. For the first start only, provide a unique ARCADE_INITIAL_PASSWORD of 12–72 bytes through the process environment. The initial username is admin. Remove the bootstrap secret from the environment after startup. It cannot reset an existing account. Apply migrations in order before first use.

```sh
for migration in migrations/*.sql; do
  psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$migration" || exit 1
done
go run -buildvcs=false ./cmd/arcade
```

## API

`GET /api/health`, `GET|POST /api/games`, `GET|PUT|DELETE /api/games/{id}`,
`POST /api/games/{id}/distributions`, `PUT|DELETE /api/distributions/{id}`,
`POST /api/distributions/{id}/reports`, `GET /api/summary`.


## Batch 2 review

Sign in with an individual account. The interface is English. Account preferences include a stored language choice. The server applies role checks and collection grants to catalog data, artwork, reports, scoped totals and file endpoints. Only administrators manage access, storage, metadata and Web Games publication. Players see hosted games and external sites only when the feature is enabled and a collection grants access.

The session API uses GET /api/session and POST /api/login or /api/logout. Mutations require the X-Arcade header set to 1. Preserve the returned updated_at value as an opaque revision when editing games, distributions, accounts, collections or settings. Conflicting writes return HTTP 409. Sessions expire after 12 hours or a process restart. Disabling an account, changing its role or resetting its password invalidates its sessions. Refresh other open views after access changes. Access is checked on subsequent requests. Previously delivered files cannot be recalled.

Pending catalog edits and preferences are stored in the browser by account. They replay on reconnect or the next login in that browser. Browser storage is accessible to people who share a browser profile. Use separate browser profiles on shared devices. Passwords and administrator access changes stay out of durable drafts. Finish access changes online before leaving the page. A conflict keeps a draft for review. Copy needed edits before discarding failed drafts.

### Recovery and limits

Stop writes before upgrading. Keep a restricted PostgreSQL custom-format backup made with pg_dump -Fc. Restore with pg_restore --exit-on-error into a separate empty database and apply missing migrations there. Check login, membership, denials, settings and catalog totals before switching databases. Existing titles remain private after migration 006 until assigned. The Docker suite rehearses restoration from the pre-account schema with synthetic data. Database dumps contain password hashes and private catalog data. Keep them separate from game roots and back up operator-managed secrets separately.

This prototype assumes a single service process. Restart after any external changes to account or grant tables. Use loopback for development. Deployment, TLS and reverse proxy review, account recovery beyond administrator resets, per-user checklist progress, and member access to hosted games remain pending.

## Storage setup

Use Settings → Storage as an administrator. The loopback demo provides a temporary example root with a Library subfolder. It ignores remote profiles. In PostgreSQL mode, configure only the storage you need.

- For local sources, mount each game directory read-only and set `ARCADE_ALLOWED_ROOTS` to a comma-separated list of absolute paths **inside the service**. An administrator can name multiple sources under these roots. Use a relative subfolder or leave it empty for the entire root.
- For managed SFTP, provision a dedicated persistent directory owned by the service with mode `0700` and set `ARCADE_SSH_DIR` to its absolute path. Keep it outside game roots, web builds and public assets. Its `0600` files contain unencrypted private key material. Protect the volume and its backups. Use a single service process. Existing `ARCADE_SSH_PROFILES` entries remain operator-managed.
- Obtain the SSH server's SHA256 host fingerprint from the server administrator through a trusted channel. Enter it with the host, port, user and absolute remote directory. Install the generated public key for a dedicated read-only account restricted on the server to that directory. Use **Test connection**, then add a source. Verify any replacement fingerprint independently before updating it. Remove the corresponding authorized key on the server when retiring a profile.
- Scans are manual. Disabling a source blocks new tests, scans, imports and file requests for that source. Active transfers are unaffected. Choose a new source for a new location. File moves are outside this batch.

Test against disposable directories first. Network access from the service should be restricted to trusted storage endpoints. SFTP path checks cannot protect against a hostile server or concurrent remote file replacement.

## Inventory review

Apply migration 007 before starting an existing PostgreSQL catalog. In the demo, sign in as Admin, open Inventory and scan **Example library**. Import **Example.txt** under a new title. Compare **Second copy.txt**, select the match and review both locations. Cancel to keep the original binding, import the second file as another edition, or confirm to change the catalog link. None of these actions changes a file.

- Scan pages process up to 200 entries or folder completions. A folder appears after its contents. Continue with **Load next page**. One in-memory continuation per source expires after 15 minutes of inactivity, a new scan or a restart. Refreshing the page requires starting again. Each directory listing is read as a unit, so memory use still depends on the largest directory.
- Imported files get a private comparison sample. Ordinary scans only read metadata for unchanged, available files with evidence. A sample covers at most 320 KiB. No full integrity or uniqueness guarantee is implied. Comparison and confirmation each reread the target. Empty files and directories do not produce sampled matches.
- Sizes exclude skipped links, saves and special files. Incomplete totals show a lower bound. Folder imports initially inspect up to 2,000 entries. Paged reviews descend at most twelve levels. The original single-response scan retains its six-level limit. Use a narrower source to inspect deeper subtrees.
- A completed scan can mark a linked file missing. An offline source is unavailable. After reconnecting or re-enabling a source, scan it again. A detected replacement blocks downloads until reviewed. Restore the original and scan again or relink to a matching copy. File size and modification time alone cannot reveal every in-place change.
- Relinking keeps the existing game, edition, reports and access rules. Anyone who could download the old edition can download the replacement. Confirm only after verifying the file and audience. No content is sent to metadata providers.

## Background metadata matching

For an existing Batch 4 PostgreSQL database apply only the new migration, `008_metadata.sql`. Keep one Arcade process per database. Jobs, previews and cached results survive restart. The worker holds a PostgreSQL advisory lock. Restart Arcade if its dedicated database session is lost. Demo mode is in memory and always uses synthetic providers.

1. As Admin, open **Settings → Metadata**. The installation starts offline. Choose Wikidata, IGDB or Combined. Searching new titles automatically is a separate opt-in that resets when you switch providers. It queues searches only for subsequently created titles. Browsing, scanning and ordinary edits do not request metadata.
2. Open **Find metadata** on a game. Check the title before sending it. The provider receives a title, language and provider IDs as needed. Do not enter paths or private notes. Closing the dialog leaves work queued. Reopen it later or check **Inventory → Inbox**. Refreshing status reads Arcade’s own database.
3. Preview one identity. Combined starts with IGDB and can fall back to Wikidata when the primary search has no hits or is temporarily unavailable. For missing details, a unique exact title and matching release year are required before merging. Conflicting editions stay separate. Confirm once. Existing values and deliberate clears are protected. Artwork downloads are outside this batch.

Wikidata uses English structured data. See [Wikidata data access and CC0](https://www.wikidata.org/wiki/Wikidata:Data_access) and [MediaWiki API etiquette](https://www.mediawiki.org/wiki/API:Etiquette). The worker identifies Arcade, sets maxlag and batches related entity labels.

For [IGDB](https://api-docs.igdb.com/), review the provider terms for your installation before enabling it. Set `ARCADE_IGDB_CLIENT_ID` and set `ARCADE_IGDB_TOKEN_FILE` to an absolute path containing only a valid Twitch app access token. Keep this regular file readable by the service only (mode 0600 or 0400), outside served directories. Supply your own token and rotate it before expiry. Arcade does not provision or renew tokens. After a credentials rejection, replace the token, restart Arcade and retry explicitly. No secrets belong in Git, the browser or a shared game folder.

- The worker serializes requests, spaces provider calls at least two seconds apart and honors longer Retry-After windows. Temporary failures retry after approximately 15 minutes, one hour, six hours and one day with added jitter. Further failures require attention. There are no provider health checks.
- Equivalent English searches and details share a seven-day cache, including genuine empty searches. Job history and confirmed game data are separate. No scheduled refresh runs on completed games. The open dialog checks local job state with increasing delays and stops when closed or when work has settled.
- In the synthetic demo choose Combined, search for Alpine Signal and preview the 2021 edition. Search for `No match` to try an empty result. The Docker suite uses synthetic providers, a disposable database and a restart test. No production service is needed.

### Artwork, guides and compatibility

For a Batch 5 database, back up the catalog and apply `migrations/009_guides.sql` before starting this version. Backups now include artwork and personal progress. Demo changes disappear on restart.

- In Overview, admins can upload a cover, banner and up to four screenshots per game. Arcade accepts PNG and JPEG files up to 8 MiB, 12 megapixels and 8192 pixels per side. It stores re-encoded PNGs in PostgreSQL, which can use more space than the original files. Access follows game permissions. Removing an uploaded cover restores the bundled cover or title initial.
- In Files, edit an edition to describe the base game, expansion, patch or mod. Add alternative methods as needed. Installation offers a plain-text guide and syncs each reader’s checklist separately. Changing ordered steps invalidates that method’s prior checks. Old shared ticks remain unattributed.
- Compatibility records the tested game version and method name alongside OS, runner, runtime version, date and result. Older Wine, Proton and Lutris entries show an unknown OS. Different tested outcomes appear as mixed. Untested entries do not count as outcomes.

For a demo, open Alpine Signal. Compare the portable and Wine instructions, then filter the two reports by OS. No game files need to be installed or executed.

### Native downloads

After Batch 6 apply `migrations/010_downloads.sql`. The Downloads page shows personal activity and recent history. Admins can adjust the shared speed budget (initially 50 MiB/s), slots (eight) and per-account ceilings. Blank account limits inherit the shared ceiling. Changes apply to new requests. A second simultaneous transfer for an account receives HTTP 429. Disconnected requests release their slot and abandoned leases expire after 30 seconds.

Use the browser download manager to pause and resume. Arcade serves individual files, including directory members, from read-only local and SFTP sources. A single byte range is supported per request. A changed validator stops continuation. Restart from the game page after checking the version. An Inventory rescan may be required. Validators combine source identity, path, size, modification time and bounded samples. A rewrite preserving these observations can go undetected. Keep files stable during transfers.

History counts unique byte coverage separately from all bytes written, including retries. A fresh full request starts a new download. Ranges for the same account, edition, member and version continue the latest transfer. Completion measures server writes. Only the browser can confirm the file reached disk. Browser shutdown, proxy buffering or session expiration can interrupt downloads. Use one Arcade service per catalog as described above.

Try Alpine Signal in demo mode. Set your account to 4 MiB/s and download its 32 MiB synthetic file. Open Downloads to see progress. The file contains only zeros.

### Personal and global statistics

After Batch 7 apply `migrations/011_statistics.sql`. On Overview each account can mark a favourite, rate a title and enter an optional acquisition date. These fields sync separately from shared edits. The Library has a favourites filter and shows completed download counts on the download icon.

Statistics opens in personal mode. Catalog counts cover accessible games. Reports, ratings, favourites, acquisition dates and downloads are your own. Revoking a grant hides that game from all personal totals. Admins can switch to global aggregates. Provider requests and cache hits are counted since service start. Monthly charts use UTC. Download totals include retries in traffic and count each logical completion once, independently of the recent history limit.

Storage uses last catalog observations. Linked editions count toward logical size. Unique size counts a configured root or SSH profile and relative path once, including nested files only once under known directory totals. Hard links, independent mounts, compression and snapshots cannot be identified this way. Unknown and partial sizes are excluded from byte totals. A sample match on two paths is evidence to review. It does not establish that either copy is disposable.

### Web Games (opt-in)

Apply `migrations/012_web_games.sql` after Batch 8. Legacy edition links become private drafts. Web Games is disabled initially. Turning it off hides navigation and denies further hosted asset requests. It cannot retract bytes already loaded in a browser.

**External site** — enable Web Games in Settings and add an HTTPS destination and description. Assign collections, review and publish. Players open the site in another tab. The destination controls its own access, availability and saves. Arcade does not embed or copy it.

**Standalone build** — choose a trusted, redistributable static export with an `index.html`. Use a dedicated read-only folder for each build, separate from game files, keys and the catalog. Set `ARCADE_WEB_BUILDS` to a JSON file outside the served folders. For example, an entry could be:

```json
[{"id":"puzzle","name":"Puzzle","dir":"/srv/web-games/puzzle","origin":"https://puzzle.games.example.org"}]
```

Route that hostname to the separate `ARCADE_WEB_ADDR` listener, preserving the Host header. Use TLS and a distinct hostname per build, ideally on a different site from the catalog. Keep it stable across folder moves. HTTP is limited to local development subdomains of localhost. The launch URL carries a single-use ticket in the fragment for one minute. The game host exchanges it for a host-only HttpOnly cookie. Access is checked on every asset request and ends on logout, expiry or grant revocation.

In Settings enable Web Games. Select the configured build, add controls, save behaviour and collections, then preview and test before publishing. Removing an entry leaves its folder intact. A collection denial wins over an allowance. Without an allowed collection only admins can play. Editing published content returns it to draft. Each hostname serves a single build. All files in the build are for players, so exclude private files. Service workers, embedded frames and external asset requests are blocked. Only ship reviewed builds. Browser saves belong to the browser profile and may be shared between accounts on that profile.

For a local test run demo mode and enable Web Games. Preview **Signal Catch**. Its offline Canvas game needs no external services and stores no persistent data. Tap the moving pulse when it enters the green band, or press Space.

### Engine build delivery

Add a `runtime` to each web build manifest entry. The default is `html`. Set `threads` to true only for builds requiring workers and cross-origin isolation. Use a secure, dedicated hostname and preserve the original export layout, with `index.html` at its root. The build picker checks up to 512 entries and four directory levels for packaging issues. It never runs game code. Preview on the target device before marking a compatibility check.

| Runtime | Delivery profile |
| --- | --- |
| `html` | Static HTML, JavaScript and Canvas. Workers and WebAssembly compilation are disabled by default. |
| `webgl` | HTML with browser WebGL. Use `wasm` for WebGL builds that also compile Wasm. |
| `wasm` | Allows WebAssembly compilation. The module must be served as `application/wasm`. |
| `unity` | Wasm profile with `.data` as binary and JS as `application/javascript`. Preserve the Build directory. The loader handles `.unityweb` fallback compression. |
| `godot` | Wasm profile with binary `.pck` packs. Retain all matching export filenames. Enable threads when required by the export. |

Requests for explicitly compressed assets ending in `.br` or `.gz` receive the underlying MIME type and Brotli or gzip content encoding. Do not have a proxy recompress them. Plain URLs do not automatically select compressed siblings. Threaded pages send `Cross-Origin-Opener-Policy: same-origin` and `Cross-Origin-Embedder-Policy: require-corp`. Workers may load from this origin or a blob. Service workers remain disabled.

The automated fixture checks isolated Chromium at desktop and phone viewport widths using generated test assets. It does not certify Unity or Godot projects, physical phones, device performance, audio or controller support. Review the [Unity web deployment guide](https://docs.unity3d.com/6000.0/Documentation/Manual/webgl-deploying.html) and [Godot web export guide](https://docs.godotengine.org/en/stable/tutorials/export/exporting_for_web.html) when preparing actual exports.

### Browser progress and manual backups

Static hosting alone does not back up a game. The editor records how each build saves progress. Use separate browser profiles on shared devices unless the operator has configured separate player origins. Games on outside websites handle their own storage.

- `account_origins: true` in a hosted build manifest gives each account a stable opaque subdomain of the configured origin. For example, route `*.puzzle.games.example.org` to the build listener with wildcard DNS and TLS. Preserve the Host header. Keep the account, build ID, protocol, hostname and port stable across moves. Export existing saves before changing any of them or enabling this option. A hostname is a storage partition, never an access credential.
- `manual_saves: true` declares that the game supports its own save manager at `/#manage-saves`. Only enable it for games implementing that route. **Manage saves** opens the hosted game in a separate tab. Arcade does not inspect arbitrary browser storage.
- Signal Catch implements both features in demo mode. Catch a pulse and reload. Export the save file, play another round, then import the file and confirm the replacement. **Restore previous save** undoes the last import. Files must contain the expected game and schema version and valid counters. The browser keeps progress and one undo copy locally. An export request cannot confirm that a file reached disk.

Protect exported files like any other personal document. Local saves are not encrypted against other people with access to the browser profile. Clearing site data removes them.

### Optional server backups

Apply `migrations/013_save_backups.sql` after migration 012 before starting this version.

Signal Catch demonstrates a manual transfer between devices. With Web Games enabled, open **Manage saves** and export a file. In Arcade, expand **Server backups**, choose that file, optionally label the device and confirm the upload. On the other device, sign in with the same account, download a version and import it through **Manage saves**. Confirm replacement in the game. A download alone leaves local progress unchanged.

- The only supported integration is `save_adapter: "signal-v1"` with both `manual_saves` and `account_origins` enabled. Omit the adapter to disable uploads. It accepts a Signal Catch v1 JSON save up to 4096 bytes. Arcade stores only validated counters, a device label and revision metadata.
- Each account has ten restore points per catalog entry and build ID. Delete a version explicitly to free a slot. If another device changes the list, reload, review and consent again. Arcade never uploads automatically.
- The demo keeps backups in memory until restart. A configured server uses PostgreSQL. Database operators can read that data. Include it in server backups. Disabling Web Games or revoking access blocks retrieval and preserves existing versions. Removing the catalog entry deletes its server backups for all players. Export anything important first.

### Legacy compatibility notes

Use a separate hosted entry for each prepared web export you have permission to serve. For Flash or DOS, record the emulator, tested version and browser, which controls worked, and what happens to progress on reload. Mark untested behaviour explicitly. Changing notes returns a published entry to draft for review. These labels do not install an emulator or convert raw files.

| Synthetic example | Chromium result under Arcade's game headers | Save limitations |
| --- | --- | --- |
| Pink frame, an original one-frame SWF 7 | Self-hosted Ruffle 0.8.0 rendered the expected RGB (255, 64, 128) with a 160 × 100 movie. | No save code. ActionScript, input and persistence were not tested. |
| DOS text file probe | The emulators 8.5.3 DOSBox worker and direct modes both stopped at a Content Security Policy violation during startup. | The probe could not verify a file write or persistence. |

Both probes ran against the static build handler on loopback with the WebAssembly runtime, thread isolation and local assets. The DOS package attempted dynamic JavaScript evaluation. Keep the script policy in place. Treat this combination as unsupported. No emulator ships with Arcade. These probes cannot establish compatibility for a specific game.

### Mixed folders and archives

Open **Inventory** and select a source. Choose **Top level only** to list its immediate files and folders without reading their contents or refreshing availability. A folder can represent an installed copy. Import it as a single edition and Arcade will measure its contents within the scan bounds. Individual files are downloadable by browsing the folder. Import the corresponding ZIP as a separate edition of the same game for a single resumable download. Arcade leaves both originals in place.

Choose **Scan for games** to examine nested files and reconcile availability. The demo has an example installation and a ZIP with identical sample content so you can compare both views.

### Optional private monitoring

Set `TENDSTEAD_METRICS_ADDR` to an explicit loopback or private IP and port
to serve Prometheus metrics at `/metrics` on a separate listener. Leave it
unset to disable instrumentation. Use an address reachable only by the
collector. This endpoint has no authentication. Do not expose it through
the public proxy. Wildcard binds and hostnames are rejected.

The shared Tendstead backend reports Go runtime metrics, active requests,
HTTP status classes and request durations. Routes use registered patterns
when available. Query strings and raw request paths are excluded. Listener
failure logs a warning and leaves the application running.
