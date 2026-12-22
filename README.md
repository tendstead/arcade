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

The four demo buttons are intentionally passwordless. Admin manages everything, Curator edits guides and titles, Member sees Family and Shared, and Guest sees Friends and Shared. Use Settings → Access to edit membership. A deny overrides every allow on a title. New titles start private. Demo binds only to loopback and ignores external storage and Web Games configuration.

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

Sign in with an individual account. The interface is English. Account preferences include a stored language choice. The server applies role checks and collection grants to catalog data, artwork, reports, scoped totals and file endpoints. Only administrators manage access, storage, metadata and the prototype web builds. The dedicated Web Games section is planned separately.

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
- Sizes exclude skipped links, saves and special files. Incomplete totals show a lower bound. Folder imports initially inspect up to 2,000 entries. Scans descend at most six levels. Use a narrower source to inspect deeper subtrees.
- A completed scan can mark a linked file missing. An offline source is unavailable. After reconnecting or re-enabling a source, scan it again. A detected replacement blocks downloads until reviewed. Restore the original and scan again or relink to a matching copy. File size and modification time alone cannot reveal every in-place change.
- Relinking keeps the existing game, edition, reports and access rules. Anyone who could download the old edition can download the replacement. Confirm only after verifying the file and audience. No content is sent to metadata providers.
