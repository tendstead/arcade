# Arcade implementation and review plan

[Product](product.md) · [Architecture](architecture.md) · [Design](design.md) · [Agent instructions](../AGENTS.md)

## Starting point

Batch 0 records the approved direction. The uncommitted prototype contains a synthetic demo, PostgreSQL migrations, basic catalog routes, editable guides, basic sync, local and SFTP adapters, Wikidata and a static web example. Its original [decisions](decisions.md) and [pass notes](review.md) describe past experiments. Do not treat them as release evidence.

Batches 7 through 9 are in local review. Use synthetic data on loopback. Review the access and storage controls before exposing the service to family or attaching a live archive.

## Delivery loop

1. Choose one approved batch. Record scope, dependencies, expected user interaction, acceptance tests and explicit exclusions. Preserve a recoverable baseline of the current draft. Do not assign multiple dependent batches at once.
2. The connected coordinator performs the [dependency preflight](../AGENTS.md). Supply Pi a sanitized snapshot, current instructions, matching tools, synthetic fixtures and the relevant sections of these documents. Replace earlier prototype prompts. Keep unrelated projects, keys and real libraries outside the sandbox.
3. Pi implements the slice and tests it locally. Return a change summary, test results, failures, open decisions and manual verification steps. Stop at this boundary.
4. The coordinator reviews diffs and data handling, verifies the dependency gate, reruns independent checks and starts a fresh local preview of that revision. Include desktop and mobile flows and an isolated PostgreSQL run when persistence changes.
5. The owner reviews the preview. Resolve feedback before the next dependent handoff. No unattended publication, deployment, merge or signing. Keep the initial commit separate from planning approval.

## Batches and exit criteria

| Batch | Deliverable | Evidence required before handoff |
| --- | --- | --- |
| 0 | Documents, preserved brief, dependency policy and prototype audit | Review target vs prototype, confirm checks reject stale dependencies and TypeScript 7. |
| 1 | Shared Modal, Lookout cards, navigation, empty states and responsive layout | Library and Inventory differ. Verify 1–5 columns, focus return, Add/Edit, refresh and back on phone and desktop. Hide Web Games by default. Remove JSON import UI, option, endpoints and tests for successful import. Test safe migration of existing preferences. |
| 2 | Persistence, authenticated accounts, profiles, roles, collection grants and durable sync | Migrate an existing database and restore a backup. Test two users with disjoint collections, shared items, revoked access, direct URLs, denied writes, offline edits and reconnect. |
| 3 | Admin UI for local and SFTP sources | Connect to temporary roots and a disposable SFTP service. Verify host key changes block access. Test offline sources, containment, restriction of private key material and permission errors. |
| 4 | Inventory, manual association, sampled move suggestions and read-only physical fields | Detect a rename, cross-drive copy and ambiguous sample. Preserve multiple editions and history. Check source files unchanged, partial folder sizes, offline recovery and large scans. Defer executable experiments. |
| 5 | Persistent metadata queue, matching and automatic fallback | Fake providers return partial data, empty results, timeouts, 429 responses and bad credentials. Verify retry timing, restart, duplicate suppression, manual protection and zero refresh traffic for complete titles. Validate terms before live use. |
| 6 | Artwork, details, installation guides and compatibility | Test a DOS-era title, multiple installers, an expansion, portable archive, unknown copy and missing artwork. Confirm independent users' checklist progress and mixed compatibility. |
| 7 | Native downloads, limits and resume | Test local and SFTP transfers, disconnects, modified files, duplicate tabs, parallel users, revoked access and files over 64 GiB. One active transfer per account. No double-counting resumed downloads. |
| 8 | Personal and global statistics | Reconcile synthetic download and storage totals. Verify restricted items never leak into member counts. Leave external export for later. |
| 9a | Optional [Web Games](design.md#web-game-blueprints), off by default | Start with dedicated read-only sources, standalone HTML5, JavaScript and Canvas, separate navigation and a preview. Test allowed and denied access, isolation, removal, LAN-only play and the [compatibility checklist](design.md#browser-game-checklist). External sites get a details page and direct new-tab link only. |
| 9b | WebGL, WebAssembly and engine exports | Test WebGL, Unity Web and Godot builds on desktop and phone. Document required MIME types, compression, threads and headers per build. Keep the catalog isolated. |
| 9c | Identify save mechanisms and support manual backups | Test browser persistence, separate accounts, export and restore where supported. Verify saves survive a build move. Keep personal data out of shared game folders. |
| 9d | Optional cloud saves for supported games | Require a compatible integration and user consent. Test versioned backups, restore, conflicts, revocation and cross-device continuation. Never promise universal synchronization. |
| 9e | Optional legacy preservation | Evaluate Flash via Ruffle and DOS browser emulation separately with authorized examples. Record compatibility and save limitations per title. |
| 10 | Optional research | Separately approve bounded executable metadata trials and per-title browser or multiplayer feasibility. Report results before proposing production changes. |

## Local review checklist

- **Downloads and statistics** — resume a transfer, check the per-account limit and compare unique coverage with total traffic. Switch accounts to verify restricted titles stay private.
- **Web Games** — enable the section, then try the separate game origin, preview, publication and removal. WebAssembly, WebGL and worker fixtures cover browser capabilities. Real Unity and Godot exports, a physical phone and offline LAN play still need testing.
- **Saves** — try Signal Catch on two browser profiles. Compare local progress with an explicitly uploaded version. Verify older versions remain available after a conflict. The demo loses server data on restart.
- **Legacy** — see the [synthetic test results](../README.md#legacy-compatibility-notes). The Ruffle frame rendered. DOSBox startup failed under the script policy. No real titles have been verified.

Batch 10 requires separate approval.

Multiplayer, dedicated game servers, ZIP uploads and games requiring external backends are outside the initial Web Games scope. Revisit them separately.

### Inventory follow-up

Offer an explicit top-level view for sources that mix archives with installed directories. List immediate children without descending or changing availability. Keep full scans available for reconciliation. Verify paging, save exclusions, folder import and downloads with synthetic fixtures.
