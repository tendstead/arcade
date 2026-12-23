<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { WEB_GAME_CHECK_LABELS } from '../lib/webgames';
  let detailsOpen = $state(false);
  import { api } from '../lib/api';
  import {
    isSafeWebURL,
    type Collection,
    type WebBuild,
    type WebGame
  } from '../lib/types';
  import {
    accountOriginsNote,
    BROWSER_STORAGE_WARNING,
    canManageSaves,
    checksPassed,
    EXTERNAL_SAVES_NOTE,
    hostnameOf,
    isHostedLegacy,
    LEGACY_COMPATIBILITY_NOTE,
    legacyRuntimeLabel,
    openPlayTab,
    publicationPayload,
    savesLabel,
    webGameKind,
    type PlayTab
  } from '../lib/webgames';
  import { canUseServerBackups } from '../lib/serverbackups';
  import ServerBackupsPanel from './ServerBackupsPanel.svelte';
  import WebGameForm from './WebGameForm.svelte';

  let { isAdmin }: { isAdmin: boolean } = $props();

  let entries = $state<WebGame[]>([]);
  let builds = $state<WebBuild[]>([]);
  let collections = $state<Collection[]>([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let selectedId = $state<string | null>(null);
  let editing = $state<{
    entry: WebGame | null;
    kind: 'build' | 'external';
  } | null>(null);
  let busyId = $state('');
  let managingId = $state('');

  const selected = $derived(entries.find((e) => e.id === selectedId) ?? null);
  const shown = $derived(
    entries.filter((e) =>
      e.title.toLowerCase().includes(query.trim().toLowerCase())
    )
  );

  async function load() {
    loading = true;
    error = '';
    try {
      const [list, access, buildList] = await Promise.all([
        api.listWebGames(),
        isAdmin ? api.getAccess() : Promise.resolve(null),
        isAdmin ? api.listWebBuilds().catch(() => []) : Promise.resolve([])
      ]);
      entries = list;
      collections = access?.collections ?? [];
      builds = buildList;
      if (selectedId && !entries.some((e) => e.id === selectedId))
        selectedId = null;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load web games';
    } finally {
      loading = false;
    }
  }
  $effect(() => {
    void load();
  });

  async function play(entry: WebGame) {
    busyId = entry.id;
    const res = await openPlayTab({
      openWindow: () =>
        window.open('about:blank', '_blank') as unknown as PlayTab | null,
      play: () => api.playWebGame(entry.id)
    });
    if (!res.ok) error = res.error;
    busyId = '';
  }
  async function manageSaves(entry: WebGame) {
    managingId = entry.id;
    const res = await openPlayTab({
      openWindow: () =>
        window.open('about:blank', '_blank') as unknown as PlayTab | null,
      play: () => api.playWebGame(entry.id, true)
    });
    if (!res.ok) error = res.error;
    managingId = '';
  }
  async function togglePublished(entry: WebGame) {
    busyId = entry.id;
    error = '';
    try {
      await api.updateWebGame(
        entry.id,
        publicationPayload(entry, !entry.published)
      );
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Publication change failed';
    } finally {
      busyId = '';
    }
  }
  async function remove(entry: WebGame) {
    if (
      !confirm(
        `Remove the catalog entry “${entry.title}”? This permanently deletes all players’ server backups for this entry. The hosted build files and any external website are not touched.`
      )
    )
      return;
    busyId = entry.id;
    try {
      await api.deleteWebGame(entry.id);
      if (selectedId === entry.id) selectedId = null;
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Remove failed';
    } finally {
      busyId = '';
    }
  }
  function openNew(kind: 'build' | 'external') {
    editing = { entry: null, kind };
  }
</script>

<section aria-label="Browser games">
  <p class="muted">
    Play in a new tab. Your progress may stay in this browser.
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if isAdmin}
    <div class="actions" role="group" aria-label="Add web game">
      <button type="button" onclick={() => openNew('build')}>
        Add standalone game
      </button>
      <button type="button" onclick={() => openNew('external')}>
        Add external website
      </button>
    </div>
  {/if}
  <div class="toolbar" role="search">
    <label class="grow">
      <input
        type="search"
        bind:value={query}
        placeholder="Search web games…"
        aria-label="Search web games"
      />
    </label>
    <span class="muted">
      {shown.length}
      {shown.length === 1 ? 'entry' : 'entries'}
    </span>
  </div>
  {#if loading}
    <p role="status">Loading web games…</p>
  {:else if shown.length === 0}
    <div class="empty">
      <h3>No web games</h3>
      <p>
        {query
          ? 'No entries match your search.'
          : isAdmin
            ? 'Add a standalone game or an external website, then publish it.'
            : 'No published web games are available to you yet.'}
      </p>
    </div>
  {:else}
    <ul class="web-games-list">
      {#each shown as entry (entry.id)}
        <li>
          <button
            type="button"
            class="web-game-row"
            onclick={() => {
              selectedId = entry.id;
              detailsOpen = true;
            }}
          >
            <span
              class={['game-tile', { external: !!entry.url }]}
              aria-hidden="true"
            >
              {entry.url ? '↗' : '▶'}
            </span>
            <strong>{entry.title}</strong>
            <span class="muted">
              {entry.url ? hostnameOf(entry.url) : 'Hosted here'}
            </span>
            {#if isAdmin}<span class="badge">
                {entry.published ? 'Published' : 'Draft'}
              </span>{/if}
          </button>
        </li>
      {/each}
    </ul>
  {/if}

  {#if selected && detailsOpen && !editing}
    <Modal bind:open={detailsOpen} title={selected.title}>
      <article>
        <p class="muted">
          {selected.url
            ? 'External website · ' + hostnameOf(selected.url)
            : 'Hosted here · Opens in a new tab'}
          {#if isAdmin}· {selected.published ? 'Published' : 'Draft'}{/if}
          {#if isAdmin}
            · {selected.collections.length
              ? collections
                  .filter((c) => selected.collections.includes(c.id))
                  .map((c) => c.name)
                  .join(', ')
              : 'Administrators only'}{/if}
        </p>
        {#if selected.description}<p>{selected.description}</p>{/if}
        {#if selected.controls}<p>
            <strong>Controls:</strong>
            {selected.controls}
          </p>{/if}
        <p><strong>Saves:</strong> {savesLabel(selected.saves)}</p>
        {#if isHostedLegacy(selected)}
          <details>
            <summary>
              Legacy compatibility — {legacyRuntimeLabel(
                selected.legacy_runtime
              )} (unverified)
            </summary>
            <p class="muted">{LEGACY_COMPATIBILITY_NOTE}</p>
            <dl>
              <dt>Legacy runtime</dt>
              <dd>{legacyRuntimeLabel(selected.legacy_runtime)}</dd>
              {#if selected.compatibility_notes?.trim()}
                <dt>Compatibility notes</dt>
                <dd>{selected.compatibility_notes.trim()}</dd>
              {/if}
              {#if selected.save_limitations?.trim()}
                <dt>Save limitations</dt>
                <dd>{selected.save_limitations.trim()}</dd>
              {/if}
            </dl>
            {#if !selected.compatibility_notes?.trim() && !selected.save_limitations?.trim()}
              <p class="muted">
                No compatibility notes or save limitations recorded yet.
              </p>
            {/if}
          </details>
        {/if}
        {#if webGameKind(selected) === 'build'}
          <p class="muted">{accountOriginsNote(selected.account_origins)}</p>
          <p class="muted">{BROWSER_STORAGE_WARNING}</p>
          {#if canManageSaves(selected)}<p class="muted">
              Manage saves opens the game in a new tab, where the game itself
              handles exporting and importing saves.
            </p>{/if}
        {:else}
          <p class="muted">{EXTERNAL_SAVES_NOTE}</p>
        {/if}
        {#if checksPassed(selected)}
          <details>
            <summary>Verified features ({checksPassed(selected)})</summary>
            <ul>
              {#each Object.entries(selected.checks) as [key, passed] (key)}
                {#if passed}<li>{WEB_GAME_CHECK_LABELS[key] ?? key}</li>{/if}
              {/each}
            </ul>
          </details>
        {:else}<p class="muted">No compatibility checks recorded yet.</p>{/if}
        <div class="actions">
          {#if webGameKind(selected) === 'build'}
            <button
              type="button"
              class="primary"
              onclick={() => void play(selected)}
              disabled={busyId === selected.id}
            >
              {busyId === selected.id
                ? 'Opening…'
                : selected.published
                  ? 'Play'
                  : 'Preview'}
            </button>
            {#if canManageSaves(selected)}
              <button
                type="button"
                onclick={() => void manageSaves(selected)}
                disabled={managingId === selected.id}
              >
                {managingId === selected.id ? 'Opening…' : 'Manage saves'}
              </button>
            {/if}
          {:else if isSafeWebURL(selected.url)}
            <a
              class="btn primary"
              href={selected.url}
              target="_blank"
              rel="noopener noreferrer"
            >
              Open website ↗
            </a>
          {/if}
          {#if isAdmin}
            <button
              type="button"
              onclick={() =>
                (editing = { entry: selected, kind: webGameKind(selected) })}
            >
              Edit
            </button>
            <button
              type="button"
              onclick={() => void togglePublished(selected)}
              disabled={busyId === selected.id}
            >
              {selected.published ? 'Unpublish' : 'Publish'}
            </button>
            <button
              type="button"
              class="danger"
              onclick={() => void remove(selected)}
              disabled={busyId === selected.id}
            >
              Remove catalog entry
            </button>
          {/if}
        </div>
        {#if canUseServerBackups(selected)}
          {#key selected.id}
            <ServerBackupsPanel gameId={selected.id} />
          {/key}
        {/if}
        {#if error}<p role="alert" class="error">{error}</p>{/if}
      </article>
    </Modal>
  {/if}
</section>

{#if editing}
  <WebGameForm
    entry={editing.entry}
    {builds}
    {collections}
    initialKind={editing.kind}
    onclose={() => (editing = null)}
    onSaved={(saved) => {
      selectedId = saved.id;
      detailsOpen = true;
      editing = null;
      void load();
    }}
  />
{/if}

<style>
  .web-games-list {
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 14rem), 1fr));
    gap: 1rem;
    list-style: none;
  }
  .web-games-list li {
    min-width: 0;
  }
  .web-game-row {
    display: flex;
    flex-direction: column;
    align-items: start;
    gap: 0.45rem;
    padding: 0.85rem;
    width: 100%;
    height: 100%;
    text-align: left;
    overflow-wrap: anywhere;
    white-space: normal;
  }
  .web-game-row strong {
    font-size: 1.04rem;
  }
  .game-tile {
    background:
      radial-gradient(circle at 75% 30%, #b5eadc 0 7%, transparent 7.5%),
      linear-gradient(125deg, #302354, #6750a4 55%, #5a8b97);
    color: #fff5da;
    border-radius: 0.6rem;
    display: grid;
    place-items: center;
    aspect-ratio: 2.4;
    width: 100%;
    font-size: 2rem;
    margin-bottom: 0.3rem;
  }
  .external {
    background: linear-gradient(135deg, #164854, #368282);
  }
  article {
    overflow-wrap: anywhere;
  }
  article .actions {
    margin-top: 1rem;
  }
</style>
