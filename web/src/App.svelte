<script lang="ts">
  import { AppShell, Modal } from '@tendstead/ui';
  import '@tendstead/ui/theme.css';
  import { api, bindAccount } from './lib/api';
  import {
    allMethods,
    availabilityLabel,
    formatObservedSize,
    isSafeArtworkURL,
    kindLabel,
    type Distribution,
    type Game,
    type Personal,
    type GameDetail,
    type Settings
  } from './lib/types';
  import { createSyncer, type SyncStatus } from './lib/sync';
  import { untrack } from 'svelte';
  import type { Account, ThemePref } from './lib/types';

  let { account }: { account: Account } = $props();
  const isAdmin = $derived(account.role === 'admin');
  const canEdit = $derived(
    account.role === 'admin' || account.role === 'curator'
  );
  const canCreate = $derived(isAdmin);
  import GameForm from './components/GameForm.svelte';
  import DistributionForm from './components/DistributionForm.svelte';
  import ReportForm from './components/ReportForm.svelte';
  import Artwork from './components/Artwork.svelte';
  import InstallationGuide from './components/InstallationGuide.svelte';
  import CompatibilityPanel from './components/CompatibilityPanel.svelte';
  import InventoryView from './components/InventoryView.svelte';
  import PersonalGame from './components/PersonalGame.svelte';
  import DownloadsView from './components/DownloadsView.svelte';
  import StatisticsView from './components/StatisticsView.svelte';
  import SettingsView from './components/SettingsView.svelte';
  import BrowsePanel from './components/BrowsePanel.svelte';
  import MetadataModal from './components/MetadataModal.svelte';
  import WebGamesView from './components/WebGamesView.svelte';
  import GameCard from './components/GameCard.svelte';
  import { onMount } from 'svelte';

  type Route =
    | { name: 'library' }
    | { name: 'downloads' }
    | { name: 'inventory' }
    | { name: 'statistics' }
    | { name: 'web-games' }
    | { name: 'game'; id: string; dist?: string }
    | { name: 'settings' };
  function parseHash(): Route {
    const h = location.hash.replace(/^#/, '') || '/';
    const [pathPart, queryPart] = h.split('?');
    if (pathPart.startsWith('/games/')) {
      const params = new URLSearchParams(queryPart ?? '');
      return {
        name: 'game',
        id: decodeURIComponent(pathPart.slice(7)),
        dist: params.get('dist') ?? undefined
      };
    }
    if (pathPart === '/downloads') return { name: 'downloads' };
    if (pathPart === '/inventory') return { name: 'inventory' };
    if (pathPart === '/statistics') return { name: 'statistics' };
    if (pathPart === '/web-games') return { name: 'web-games' };
    if (pathPart === '/settings') return { name: 'settings' };
    return { name: 'library' };
  }
  function navigate(hash: string) {
    if (location.hash !== hash) location.hash = hash;
  }

  let route = $state<Route>(parseHash());
  let games = $state<Game[]>([]);
  let favouritesOnly = $state(false);
  const shownGames = $derived(
    favouritesOnly ? games.filter((g) => g.personal?.favourite) : games
  );
  let detail = $state<GameDetail | null>(null);
  let settings = $state<Settings>({
    preferred_platforms: ['linux', 'windows'],
    show_untested_first: false
  });
  let query = $state('');
  let error = $state('');
  const cover = $derived(detail?.game.artwork?.cover ?? detail?.game.cover_url);
  const scene = $derived(detail?.game.artwork?.banner ?? cover);
  const downloads = $derived(
    detail?.distributions.filter(
      (d) => d.source_id && (!d.availability || d.availability === 'available')
    ) ?? []
  );
  let picking = $state(false);
  function showFile(id: string, browse = false) {
    picking = false;
    highlightDist = id;
    activeTab = 'files';
    if (browse) browseFor = id;
    requestAnimationFrame(() =>
      document
        .getElementById('dist-' + id)
        ?.scrollIntoView({ block: 'nearest' })
    );
  }
  let highlightDist = $state('');
  let activeTab = $state<
    'overview' | 'installation' | 'files' | 'compatibility' | 'history'
  >('overview');
  let gameForm = $state<{ game: Game | null } | null>(null);
  let distForm = $state<{ dist: Distribution | null } | null>(null);
  let reportFor = $state<{
    id: string;
    label: string;
    methodId?: string;
  } | null>(null);
  const reportDist = $derived(
    reportFor && detail
      ? detail.distributions.find((d) => d.id === reportFor!.id)
      : undefined
  );
  let browseFor = $state<string | null>(null);
  let metadataFor = $state<Game | null>(null);
  let webGamesGate = $state<'loading' | 'ok' | 'disabled' | 'denied'>(
    'loading'
  );
  const webGamesVisible = $derived(
    isAdmin ? !!settings.web_games_enabled : !!settings.web_games_available
  );
  let displayName = $state(untrack(() => account.profile.display_name));
  let themePref = $state<ThemePref>(untrack(() => account.profile.theme));
  let dark = $state(false);
  const options = { accountId: untrack(() => account.id), debounceMs: 600 };
  const syncer = createSyncer(options);
  bindAccount(options.accountId);
  function applyTheme() {
    const effective =
      themePref === 'system'
        ? matchMedia('(prefers-color-scheme: dark)').matches
        : themePref === 'dark';
    dark = effective;
    document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  }
  $effect(() => {
    applyTheme();
  });
  async function persistTheme(pref: ThemePref) {
    themePref = pref;
    applyTheme();
    try {
      const current =
        syncer.restoreDraft<Settings>('settings') ?? (await api.getSettings());
      syncer.schedule('settings', { ...current, theme: pref }, (p) =>
        api.updateSettings(p as Settings)
      );
    } catch {
      /* theme still applies locally; Settings can retry */
    }
  }
  async function signOut() {
    try {
      await syncer.retryAll();
      await api.logout();
    } catch {
      error = 'Sign out failed. Reconnect and try again.';
      return;
    }
    history.replaceState(null, '', '/');
    location.reload();
  }
  let syncStatus = $state<SyncStatus>('synced');
  let syncError = $state('');
  onMount(() =>
    syncer.subscribe(() => {
      syncStatus = syncer.status;
      syncError = syncer.lastError;
    })
  );

  async function finishEdit(key: string) {
    const id = detail?.game.id;
    await syncer.flush(key);
    if (
      syncer.status === 'synced' &&
      id &&
      route.name === 'game' &&
      route.id === id
    )
      await loadDetail(id);
  }

  let searchNumber = 0;
  async function loadLibrary() {
    try {
      const current = ++searchNumber;
      const matches = await api.listGames(query);
      if (current === searchNumber) games = matches;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load';
    }
  }
  async function loadDetail(id: string) {
    try {
      const next = await api.getGame(id);
      if (route.name === 'game' && route.id === id) detail = next;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load';
      detail = null;
    }
  }
  async function loadSettings() {
    try {
      settings = await api.getSettings();
      if (settings.theme) themePref = settings.theme;
      displayName = settings.display_name ?? '';
    } catch {
      /* defaults stay */
    }
  }
  async function applyRoute() {
    error = '';
    if (route.name === 'library') {
      detail = null;
      await Promise.all([loadLibrary(), loadSettings()]);
    } else if (route.name === 'game') {
      highlightDist = route.dist ?? '';
      activeTab = route.dist ? 'files' : 'overview';
      await Promise.all([loadDetail(route.id), loadSettings()]);
    } else if (
      route.name === 'inventory' ||
      route.name === 'downloads' ||
      route.name === 'statistics'
    ) {
      await loadSettings();
    } else if (route.name === 'web-games') {
      webGamesGate = 'loading';
      await loadSettings();
      webGamesGate =
        isAdmin && !settings.web_games_enabled
          ? 'disabled'
          : isAdmin || settings.web_games_available
            ? 'ok'
            : 'denied';
    }
  }
  onMount(() => {
    applyTheme();
    const onHash = async () => {
      gameForm = null;
      distForm = null;
      reportFor = null;
      metadataFor = null;
      if (route.name === 'settings') await syncer.retryAll();
      window.scrollTo(0, 0);
      route = parseHash();
      void applyRoute();
    };
    const reconnect = async () => {
      await syncer.retryAll();
      if (syncer.status === 'synced') await applyRoute();
    };
    addEventListener('online', reconnect);
    addEventListener('hashchange', onHash);
    void syncer
      .resume((key, payload) => {
        const [kind, id] = key.split(':');
        if (kind === 'personal')
          return api.updatePersonal(id, payload as Personal);
        if (kind === 'game') return api.updateGame(id, payload as Game);
        if (kind === 'dist')
          return api.updateDistribution(id, payload as Distribution);
        if (kind === 'progress')
          return api.saveProgress(
            id,
            payload as {
              method_id: string;
              guide_revision: string;
              done: boolean[];
            }
          );
        return api.updateSettings(payload as Settings);
      })
      .then(applyRoute);
    return () => {
      removeEventListener('hashchange', onHash);
      removeEventListener('online', reconnect);
    };
  });
  function discardFailed() {
    if (
      !confirm(
        'Discard failed local edits and reload the latest server values?'
      )
    )
      return;
    syncer.discardFailed();
    location.reload();
  }
  let searchTimer: ReturnType<typeof setTimeout>;
  function onSearch() {
    clearTimeout(searchTimer);
    searchTimer = setTimeout(() => void loadLibrary(), 250);
  }
  function switchTab(event: KeyboardEvent, index: number) {
    const next = {
      ArrowRight: (index + 1) % tabs.length,
      ArrowLeft: (index + tabs.length - 1) % tabs.length,
      Home: 0,
      End: tabs.length - 1
    }[event.key];
    if (next === undefined) return;
    event.preventDefault();
    activeTab = tabs[next][0];
    document.getElementById('tab-' + activeTab)?.focus();
  }
  function toggleTheme() {
    void persistTheme(dark ? 'light' : 'dark');
  }
  async function removeGame(id: string) {
    if (
      !confirm(
        'Remove this catalog entry? Source files on disk are never touched.'
      )
    )
      return;
    await api.deleteGame(id);
    navigate('#/');
    await loadLibrary();
  }
  async function removeDist(id: string) {
    if (
      !confirm(
        'Remove this distribution from the catalog? The source file is never touched.'
      )
    )
      return;
    await api.deleteDistribution(id);
    if (detail) await loadDetail(detail.game.id);
  }
  function openReport(distId: string, methodId?: string) {
    const d = detail?.distributions.find((x) => x.id === distId);
    if (d) reportFor = { id: d.id, label: d.label, methodId };
  }
  const pathname = $derived(
    route.name === 'game'
      ? '/'
      : route.name === 'downloads'
        ? '/downloads'
        : route.name === 'inventory'
          ? '/inventory'
          : route.name === 'statistics'
            ? '/statistics'
            : route.name === 'web-games'
              ? '/web-games'
              : route.name === 'settings'
                ? '/settings'
                : '/'
  );
  // Path destinations (no hash): AppShell strips fragments when computing
  // active paths, so onNavigate maps the path back to a hash route.
  const destinations = $derived([
    { id: 'library', label: 'Library', href: '/', match: 'exact' as const },
    {
      id: 'downloads',
      label: 'Downloads',
      href: '/downloads',
      match: 'exact' as const
    },
    {
      id: 'inventory',
      label: 'Inventory',
      href: '/inventory',
      match: 'exact' as const
    },
    {
      id: 'statistics',
      label: 'Statistics',
      href: '/statistics',
      match: 'exact' as const
    },
    {
      id: 'web-games',
      label: 'Web Games',
      href: '/web-games',
      match: 'exact' as const,
      visible: webGamesVisible
    },
    {
      id: 'settings',
      label: 'Settings',
      href: '/settings',
      match: 'exact' as const
    }
  ]);
  const pageTitle = $derived(
    route.name === 'game'
      ? (detail?.game.title ?? 'Game')
      : route.name === 'downloads'
        ? 'Downloads'
        : route.name === 'inventory'
          ? 'Inventory'
          : route.name === 'statistics'
            ? 'Statistics'
            : route.name === 'web-games'
              ? 'Web Games'
              : route.name === 'settings'
                ? 'Settings'
                : 'Library'
  );
  const statusLabel = $derived(
    {
      synced: 'Synced',
      saving: 'Saving…',
      offline: 'Offline — changes kept locally',
      attention: 'Needs attention'
    }[syncStatus]
  );
  const tabs = [
    ['overview', 'Overview'],
    ['installation', 'Installation'],
    ['files', 'Files'],
    ['compatibility', 'Compatibility'],
    ['history', 'History']
  ] as const;
</script>

{#snippet identity()}
  <div class="account-line">
    <span class="avatar" aria-hidden="true">
      {account.username.slice(0, 1).toUpperCase()}
    </span>
    <div>
      <strong>{displayName || account.username}</strong><small>
        {account.role}
      </small>
    </div>
    <button type="button" onclick={() => void signOut()}>Sign out</button>
  </div>
{/snippet}
<AppShell
  account={identity}
  brand="Arcade"
  appLabel="tendstead"
  {pageTitle}
  {pathname}
  {destinations}
  mobilePrimaryIds={[
    'library',
    'downloads',
    'inventory',
    webGamesVisible ? 'web-games' : 'statistics'
  ]}
  primaryAction={route.name === 'library' && canCreate
    ? {
        id: 'add',
        label: 'Add game',
        onclick: () => (gameForm = { game: null })
      }
    : undefined}
  onNavigate={(event, dest) => {
    event.preventDefault();
    navigate(`#${dest.href}`);
  }}
>
  {#snippet pageActions()}
    <span
      class="sync-status"
      role="status"
      aria-live="polite"
      data-status={syncStatus}
    >
      {statusLabel}{#if syncStatus === 'attention' && syncError}: {syncError}{/if}
    </span>
    {#if syncStatus === 'attention' || syncStatus === 'offline'}<button
        type="button"
        onclick={() => void syncer.retryAll()}
      >
        Retry sync
      </button>{/if}
    {#if syncStatus === 'attention'}<button
        type="button"
        onclick={discardFailed}
      >
        Discard failed edits
      </button>{/if}
    <button
      type="button"
      class="icon-btn"
      onclick={toggleTheme}
      aria-label={dark ? 'Switch to light theme' : 'Switch to dark theme'}
      aria-pressed={dark}
    >
      {#if dark}<svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          aria-hidden="true"
        >
          <circle cx="12" cy="12" r="4" /><path
            d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"
          />
        </svg>
      {:else}<svg
          width="20"
          height="20"
          viewBox="0 0 24 24"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          aria-hidden="true"
        >
          <path d="M21 12.8A9 9 0 1 1 11.2 3 7 7 0 0 0 21 12.8Z" />
        </svg>{/if}
    </button>
  {/snippet}

  {#if error}<p class="error" role="alert">{error}</p>{/if}

  {#if route.name === 'library'}
    <div class="toolbar library-tools" role="search">
      <label class="grow">
        <input
          type="search"
          bind:value={query}
          oninput={onSearch}
          placeholder="Search your library…"
          aria-label="Search games"
        />
      </label>
      <button
        type="button"
        aria-pressed={favouritesOnly}
        onclick={() => (favouritesOnly = !favouritesOnly)}
      >
        {favouritesOnly ? '★' : '☆'} Favourites
      </button>
      <span class="muted">
        {shownGames.length}
        {shownGames.length === 1 ? 'game' : 'games'}
      </span>
    </div>
    {#if shownGames.length === 0}
      <div class="empty">
        <h2>No games found</h2>
        <p>
          {favouritesOnly
            ? 'No matching favourites. Turn off the filter to see other games.'
            : query
              ? 'Try another title or clear the search.'
              : canCreate
                ? 'Choose Add game to start your library.'
                : 'No games are available to you yet.'}
        </p>
      </div>
    {:else}
      <div class="cover-grid">
        {#each shownGames as g (g.id)}
          <GameCard
            status={g.compatibility}
            favourite={g.personal?.favourite}
            downloaded={g.completed}
            title={g.title}
            year={g.year}
            coverUrl={g.artwork?.cover ?? g.cover_url}
            rating={g.rating}
            voteCount={g.vote_count}
            onclick={() => navigate(`#/games/${g.id}`)}
          />
        {/each}
      </div>
    {/if}
  {:else if route.name === 'downloads'}
    <DownloadsView
      {isAdmin}
      onOpenGame={(id, distId) =>
        navigate(`#/games/${id}?dist=${encodeURIComponent(distId)}`)}
    />
  {:else if route.name === 'inventory'}
    <InventoryView
      {isAdmin}
      showUntestedFirst={settings.show_untested_first}
      onOpenGame={(id, distId) =>
        navigate(`#/games/${id}?dist=${encodeURIComponent(distId)}`)}
    />
  {:else if route.name === 'statistics'}
    <StatisticsView {isAdmin} />
  {:else if route.name === 'web-games'}
    {#if webGamesGate === 'loading'}<p role="status">Loading…</p>
    {:else if webGamesGate === 'disabled'}<div class="empty">
        <h2>Web Games are turned off</h2>
        <p>An administrator can enable Web Games in Settings.</p>
      </div>
    {:else if webGamesGate === 'denied'}<div class="empty">
        <h2>No web games available</h2>
        <p>You have not been granted access to any published web games.</p>
      </div>
    {:else}<WebGamesView {isAdmin} />{/if}
  {:else if route.name === 'settings'}
    <SettingsView
      onWebChange={(enabled) => (settings.web_games_enabled = enabled)}
      onNameChange={(name) => (displayName = name)}
      {syncer}
      {account}
      onThemeChange={(t) => (themePref = t)}
    />
  {:else if detail}
    <button type="button" onclick={() => navigate('#/')}>
      ← Back to library
    </button>
    <header class="banner">
      {#if scene && isSafeArtworkURL(scene)}<img
          class="scene"
          src={scene}
          alt=""
        />{/if}
      {#if cover && isSafeArtworkURL(cover)}<img
          class="banner-cover"
          src={cover}
          alt=""
        />
      {:else}
        <span class="banner-fallback" aria-hidden="true">
          {detail.game.title.slice(0, 1).toUpperCase()}
        </span>
      {/if}
      <div>
        <h2>{detail.game.title}</h2>
        <p class="muted">
          {detail.game.year ?? 'Year unknown'}{detail.game.genre
            ? ` · ${detail.game.genre}`
            : ''}{detail.game.developer
            ? ` · ${detail.game.developer}`
            : ''}{detail.game.publisher ? ` · ${detail.game.publisher}` : ''}
        </p>
        {#if detail.game.rating !== undefined}<p>
            ★ {detail.game.rating.toFixed(
              1
            )}{#if detail.game.vote_count !== undefined}
              · {detail.game.vote_count} votes{/if}
          </p>{/if}
        {#if downloads.length || canEdit || canCreate}<nav
            class="action-group"
            aria-label="Game actions"
          >
            {#if downloads.length === 1 && downloads[0].kind !== 'directory'}<a
                class="btn"
                href={api.downloadUrl(downloads[0].id)}
                download
              >
                Download
              </a>
            {:else if downloads.length}<button
                type="button"
                onclick={() => (picking = true)}
              >
                Download options
              </button>{/if}
            {#if canEdit}<button
                type="button"
                onclick={() => (gameForm = { game: detail!.game })}
              >
                Edit game
              </button>{/if}
            {#if canCreate}<button
                type="button"
                onclick={() => (distForm = { dist: null })}
              >
                Add distribution
              </button>{/if}
            {#if canCreate}<button
                type="button"
                onclick={() => (metadataFor = detail!.game)}
              >
                Find metadata
              </button>{/if}
          </nav>{/if}
      </div>
    </header>

    <Modal bind:open={picking} title="Download options">
      <div class="picker">
        {#each downloads as d (d.id)}
          <div>
            <strong>{d.label}{d.version ? ' · ' + d.version : ''}</strong>
            <span class="muted">
              {kindLabel(d.kind)} · {formatObservedSize(
                d.size_bytes,
                d.partial_bytes
              )}
            </span>
            {#if d.kind === 'directory'}<button
                type="button"
                onclick={() => showFile(d.id, true)}
              >
                Browse files
              </button>
            {:else}<a
                class="btn"
                href={api.downloadUrl(d.id)}
                download
                onclick={() => (picking = false)}
              >
                Download
              </a>{/if}
          </div>
        {/each}
      </div>
    </Modal>
    <div class="tabs" role="tablist" aria-label="Game sections">
      {#each tabs as [id, label], index (id)}
        <button
          type="button"
          role="tab"
          id="tab-{id}"
          tabindex={activeTab === id ? 0 : -1}
          onkeydown={(event) => switchTab(event, index)}
          aria-selected={activeTab === id}
          class={{ selected: activeTab === id }}
          onclick={() => (activeTab = id)}
        >
          {label}
        </button>
      {/each}
    </div>

    {#if activeTab === 'overview'}
      <section aria-label="Overview">
        {#key detail.game.id}<PersonalGame
            game={detail.game}
            {syncer}
            onchange={(p) => {
              if (detail) detail.game.personal = p;
            }}
          />{/key}
        <div class="editions">
          {#each detail.distributions as d (d.id)}<button
              type="button"
              onclick={() => showFile(d.id)}
            >
              {d.label}{d.version ? ' · ' + d.version : ''}
              <span class="badge">
                {d.role === 'base' || !d.role ? kindLabel(d.kind) : d.role}
              </span>
            </button>{/each}
        </div>
        {#if detail.game.description}<p>{detail.game.description}</p>{/if}
        {#each detail.game.tags ?? [] as t, i (i)}<span class="badge">
            {t}
          </span>{/each}
        {#if !detail.game.description}<p class="muted">
            No description yet.{#if canCreate}
              Use Find metadata or Edit game to add one.{/if}
          </p>{/if}
      </section>
      {#key detail.game.id}<Artwork
          game={detail.game}
          {isAdmin}
          refresh={() => loadDetail(detail!.game.id)}
        />{/key}
    {:else if activeTab === 'installation'}
      <section aria-label="Installation">
        <InstallationGuide
          onProgress={(id, method, done) => {
            const d = detail?.distributions.find((x) => x.id === id);
            if (d) d.progress = { ...d.progress, [method]: done };
          }}
          distributions={detail.distributions}
          {syncer}
          onAddReport={openReport}
        />
      </section>
    {:else if activeTab === 'files'}
      <section aria-label="Files">
        {#if detail.distributions.length === 0}<div class="empty">
            <p>No distributions yet.</p>
          </div>{/if}
        {#each detail.distributions as d (d.id)}
          <section
            class={['panel', { highlight: highlightDist === d.id }]}
            id="dist-{d.id}"
            aria-label={d.label}
          >
            <h3>{d.label} <span class="badge">{kindLabel(d.kind)}</span></h3>
            <p>
              <code>{d.rel_path}</code> · {formatObservedSize(
                d.size_bytes,
                d.partial_bytes
              )}{d.version ? ` · v${d.version}` : ''}{d.runtime
                ? ` · ${d.runtime}`
                : ''}
            </p>
            {#if d.source_id && d.availability && d.availability !== 'available'}
              <p>
                {availabilityLabel(d.availability)} · Check the source in Inventory.
              </p>
            {:else if d.source_id}
              <nav class="action-group" aria-label="Download for {d.label}">
                {#if d.kind === 'directory'}<button
                    type="button"
                    onclick={() =>
                      (browseFor = browseFor === d.id ? null : d.id)}
                  >
                    {browseFor === d.id
                      ? 'Hide files'
                      : 'Browse files & download'}
                  </button>
                {:else}<a class="btn" href={api.downloadUrl(d.id)} download>
                    Download file
                  </a>{/if}
              </nav>
              {#if browseFor === d.id}<BrowsePanel distId={d.id} />{/if}
            {/if}
            <nav class="action-group" aria-label="Actions for {d.label}">
              {#if canEdit}<button
                  type="button"
                  onclick={() => (distForm = { dist: d })}
                >
                  Edit distribution &amp; guide
                </button>{/if}
              <button type="button" onclick={() => openReport(d.id)}>
                Add compatibility report
              </button>
            </nav>
            {#if canCreate}<div class="danger-zone">
                <button
                  type="button"
                  class="danger"
                  onclick={() => removeDist(d.id)}
                >
                  Remove distribution
                </button>
              </div>{/if}
          </section>
        {/each}
      </section>
    {:else if activeTab === 'compatibility'}
      <section aria-label="Compatibility">
        <CompatibilityPanel
          reports={detail.reports}
          distributions={detail.distributions}
          onAddReport={openReport}
        />
      </section>
    {:else if activeTab === 'history'}
      <section aria-label="History">
        <p>
          Catalogued: {new Date(detail.game.created_at).toLocaleDateString()} · Updated:
          {new Date(detail.game.updated_at).toLocaleDateString()}
        </p>
        {#each detail.distributions as d (d.id)}<p>
            {d.label} — added {new Date(d.created_at).toLocaleDateString()}
          </p>{/each}
        {#each detail.reports as r (r.id)}<p>
            Compatibility report ({r.result}) — {new Date(
              r.tested_on
            ).toLocaleDateString()}
          </p>{/each}
      </section>
    {/if}
    {#if canCreate}<div class="danger-zone">
        <h3>Danger zone</h3>
        <p class="muted">Removing an entry never touches source files.</p>
        <button
          type="button"
          class="danger"
          onclick={() => removeGame(detail!.game.id)}
        >
          Remove catalog entry
        </button>
      </div>{/if}
  {/if}
</AppShell>

{#if gameForm}<GameForm
    game={gameForm.game}
    {syncer}
    onclose={() => {
      const id = gameForm?.game?.id;
      gameForm = null;
      if (id) void finishEdit('game:' + id);
    }}
    oncreated={(g) => {
      gameForm = null;
      navigate(`#/games/${g.id}`);
    }}
  />{/if}
{#if distForm && detail}<DistributionForm
    dist={distForm.dist}
    gameId={detail.game.id}
    {syncer}
    onclose={() => {
      const id = distForm?.dist?.id;
      distForm = null;
      if (id) void finishEdit('dist:' + id);
    }}
    oncreated={() => {
      distForm = null;
      void loadDetail(detail!.game.id);
    }}
  />{/if}
{#if reportFor}<ReportForm
    distId={reportFor.id}
    distLabel={reportFor.label}
    methods={reportDist ? allMethods(reportDist) : []}
    methodId={reportFor.methodId}
    onclose={() => (reportFor = null)}
    oncreated={() => {
      reportFor = null;
      if (detail) void loadDetail(detail.game.id);
    }}
  />{/if}
{#if metadataFor}<MetadataModal
    game={metadataFor}
    onclose={() => (metadataFor = null)}
    onapplied={(g) => {
      if (detail)
        detail = {
          ...detail,
          game: {
            ...g,
            artwork: detail.game.artwork,
            personal: detail.game.personal,
            completed: detail.game.completed
          }
        };
      metadataFor = null;
    }}
  />{/if}
