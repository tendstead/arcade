# Arcade interaction design

[Product](product.md) · [Architecture](architecture.md) · [Verification](implementation-plan.md)

Use the installed Tendstead AppShell, native control styles and shared Modal. Match Lookout's visual language. Confirm English and German copy, keyboard operation and light/dark themes. Use the sun/moon control with an accessible action label. No new UI framework.

## Navigation

| Destination | What the user can do |
| --- | --- |
| Library | Browse and search accessible downloadable games. Place Add game in the curator header away from search. |
| Web Games | Open browser entries, only when enabled and authorized. Distinguish external websites from hosted builds. |
| Favourites | Revisit personal choices within current access rights. |
| Downloads | See active transfers, limits, interrupted transfers and personal history. |
| Inventory | Inspect storage, file availability, size, versions and duplicate evidence, then open a title or relink a resource. |
| Inbox | Review unassociated local files, suggested moves, unresolved matches and completed metadata searches. |
| Statistics | Switch between personal and authorized global views. |
| Settings | Preferences for all users. Administrative sections for access, locations, metadata, bandwidth and Web Games. |

Use distinct routes with reload, back/forward and active navigation. Never leave an empty Web Games placeholder when disabled. Keep search scoped to the current view.

## Library and search results

Use Lookout-style 2:3 covers, a shared surface and border, 11 px corners and 16 px gaps. Start with minimum card widths of 170 px on desktop and 130 px on mobile. Fit one to five cards to the available content width, including inside the metadata modal. Avoid oversized single results or horizontal scrolling. Retain the grid when artwork is missing.

Show title and year beneath the cover. Use compact upper-right icons for selected-platform compatibility, completed downloads and favourite status. Offer an optional calendar for acquisition date. Put community rating and vote count in a lower corner. Hide unknown values or show an explicit unknown icon. Never convert an unknown date to the scan date. Tooltips, touch details and accessible names provide the meaning and relevant version. Distinguish mixed reports and untested copies. Colour alone cannot convey status.

## Game details

Use a wide banner, cover, title or logo, year, genre and primary Download action. Open a distribution picker if multiple versions exist. Browser play appears only for authorized entries when enabled. Use a short vertical overflow menu for secondary actions. Keep deletion separate and state that it removes catalog data only.

| Tab | Contents |
| --- | --- |
| Overview | Description, screenshots, player rating, related editions and Find metadata |
| Installation | Method selector, checkable install and run steps, patches, known issues, reference links and recipe downloads |
| Files | Distribution cards, size, location, availability, download and authorized Relink action |
| Compatibility | Reports by method, platform and runtime, with dates and notes |
| History | Acquisition, catalog and permitted download and testing events |

Open Add and Edit in the shared Modal with initial focus, visible errors, Escape, focus return and narrow-screen scrolling. New entries use an explicit Create or Add action. Existing edits sync automatically, with Shopping List style Synced, Saving, Offline and Needs attention states. Preserve unsent edits across navigation, serialize writes, retry safely and flag conflicts. Never display Synced while changes are pending. Keep destructive changes explicit.

## Find metadata

Use one compact action on the detail page. The shared modal starts with the title prefilled. Search queues a job. Closing the dialog never cancels work. Present a compact result grid, loading state, cached results, retry time or no-match guidance. Open the selected result as a visual preview with the projected cover, description and preserved manual values. Confirm the matched game once. Allow alternate artwork separately. Omit JSON upload, pasted JSON, per-field checkboxes and a permanent lookup panel.

## Web game blueprints

These are planned administrator workflows. Keep Web Games off by default. Show the explanation and setup guides in administrator Settings even while the navigation entry is hidden.

### Host a standalone single-player game

1. Choose **Add web game → Standalone game**. Select a folder from a dedicated read-only Web Games source. A typical folder contains `index.html`, scripts and assets. The game must run in a browser without a separate game server.
2. Detect the entry page and let the administrator confirm it. If the page is missing or several are possible, explain what to select before previewing.
3. Add a title, optional artwork, controls, save behaviour and collection grants. Link to an existing game if applicable.
4. Choose **Preview** to open the game on an isolated origin. Check that assets load, controls work and saves behave as described after reopening. Test with the server reachable over the LAN and internet access disconnected before claiming LAN-only play.
5. Publish after review. Members choose **Play**. Verify allowed and denied access on the build origin. Disabling the entry or the feature must block direct build URLs while preserving the original files and any downloadable edition.

Start with a synthetic build. ZIP upload remains an optional idea, outside the initial folder workflow. Multiplayer and game servers are deferred. See [Roadmap #41](https://github.com/tendstead/Roadmap/issues/41) for later feasibility research.

### Link an external site

1. Choose **Add web game → External website**. Enter a title and HTTPS URL, then optionally add a cover, short description or controls.
2. Select the permitted collections and publish. Show the destination hostname and **Open website ↗** on the details page.
3. Open the link directly in a new tab. No iframe, proxy or local copy is involved. Removing the entry hides it in Arcade and leaves the destination unchanged.

### Browser game checklist

Record results by build, browser and device. Leave untested items unknown. Show play requirements and save location before launch.

- [ ] Starts and loads all assets from the configured source
- [ ] Works with internet disconnected and the host reachable over the LAN
- [ ] Audio works
- [ ] Keyboard and mouse work
- [ ] Touch controls work
- [ ] Controller works
- [ ] Progress survives closing and reopening the browser
- [ ] Manual save export and restore work
- [ ] Cloud synchronization works for this build and account

Offer **Manage saves** only for supported integrations. Show the save location, last backup, size, device and available restore points where known. Distinguish device-only progress from a verified server backup.
