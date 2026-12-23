<script lang="ts">
  import { api } from '../lib/api';
  import {
    OS_PLATFORMS,
    platformLabel,
    type Account,
    type Settings,
    type ThemePref
  } from '../lib/types';
  import type { Syncer } from '../lib/sync';
  import { untrack } from 'svelte';
  import SourcesView from './SourcesView.svelte';
  import AccessView from './AccessView.svelte';

  let {
    syncer,
    onWebChange,
    account,
    onNameChange,
    onThemeChange
  }: {
    syncer: Syncer;
    onWebChange: (enabled: boolean) => void;
    account: Account;
    onNameChange: (name: string) => void;
    onThemeChange?: (theme: ThemePref) => void;
  } = $props();
  const isAdmin = $derived(account.role === 'admin');
  let settings = $state<Settings>(
    untrack(() => ({
      preferred_platforms: account.profile.preferred_platforms,
      default_platform: account.profile.default_platform,
      show_untested_first: account.profile.show_untested_first,
      theme: account.profile.theme,
      language: account.profile.language,
      display_name: account.profile.display_name
    }))
  );
  let error = $state('');
  let loaded = $state(false);
  $effect(() => {
    api
      .getSettings()
      .then((s) => {
        settings = {
          ...s,
          theme: s.theme ?? account.profile.theme,
          language: s.language ?? account.profile.language,
          display_name: s.display_name ?? account.profile.display_name,
          preferred_platforms:
            s.preferred_platforms ?? account.profile.preferred_platforms,
          default_platform:
            s.default_platform ?? account.profile.default_platform,
          show_untested_first:
            s.show_untested_first ?? account.profile.show_untested_first
        };
        loaded = true;
      })
      .catch((e) => {
        error = e instanceof Error ? e.message : 'Failed to load settings';
      });
  });
  function schedule() {
    if (!loaded) return;
    onNameChange(settings.display_name ?? '');
    // Non-admins send only personal fields; globals are preserved server-side
    // and never overwritten from a stale non-admin view. Admins send the
    // complete snapshot so global controls persist.
    const payload: Settings = isAdmin
      ? $state.snapshot(settings)
      : {
          updated_at: settings.updated_at,
          preferred_platforms: settings.preferred_platforms,
          default_platform: settings.default_platform,
          show_untested_first: settings.show_untested_first,
          theme: settings.theme,
          language: settings.language,
          display_name: settings.display_name
        };
    syncer.schedule('settings', payload, (p) =>
      api.updateSettings(p as Settings).then((next) => {
        if (isAdmin) onWebChange(!!next.web_games_enabled);
        return next;
      })
    );
  }
  function toggle(p: string, on: boolean) {
    settings = {
      ...settings,
      preferred_platforms: on
        ? [...settings.preferred_platforms, p]
        : settings.preferred_platforms.filter((x) => x !== p)
    };
    schedule();
  }
  let section = $state('Profile');
  let igdbConfigured: boolean | null = $state(null);
  let metadataDemo = $state(false);
  $effect(() => {
    if (!isAdmin) return;
    api
      .metadataOverview()
      .then((o) => {
        igdbConfigured = o.igdb;
        metadataDemo = o.demo;
      })
      .catch(() => {
        error = 'Could not check provider configuration.';
      });
  });
</script>

{#if isAdmin}
  <nav class="settings-switch" aria-label="Settings sections">
    {#each ['Profile', 'Access', 'Storage', 'Metadata', 'Web Games'] as item (item)}
      <button
        type="button"
        aria-pressed={section === item}
        onclick={() => (section = item)}
      >
        {item}
      </button>
    {/each}
  </nav>
{/if}
{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if !loaded}<p role="status">
    Loading preferences…
  </p>{:else if section === 'Profile'}<section
    class="panel preferences"
    aria-labelledby="personal-h"
  >
    <h3 id="personal-h">Personal preferences</h3>
    <label>
      Display name
      <input
        bind:value={settings.display_name}
        oninput={() => queueMicrotask(schedule)}
        aria-label="Display name"
      />
    </label>
    <label>
      Theme
      <select
        bind:value={settings.theme}
        onchange={() => {
          queueMicrotask(() => {
            onThemeChange?.(settings.theme ?? 'system');
            schedule();
          });
        }}
        aria-label="Theme"
      >
        <option value="system">System</option>
        <option value="light">Light</option>
        <option value="dark">Dark</option>
      </select>
    </label>
    <label>
      Language preference (interface currently in English)
      <select
        bind:value={settings.language}
        onchange={() => queueMicrotask(schedule)}
        aria-label="Language"
      >
        <option value="en">English</option>
        <option value="de">Deutsch</option>
      </select>
    </label>
  </section>
  <section class="panel" aria-labelledby="platforms-h">
    <h3 id="platforms-h">Preferred platforms</h3>
    {#each OS_PLATFORMS as p (p)}
      <label class="check">
        <input
          type="checkbox"
          checked={settings.preferred_platforms.includes(p)}
          onchange={(e) => toggle(p, e.currentTarget.checked)}
        />
        {platformLabel(p)}
      </label>
    {/each}
    <label>
      Default platform <select
        bind:value={settings.default_platform}
        onchange={() => queueMicrotask(schedule)}
        aria-label="Default platform"
      >
        {#each OS_PLATFORMS as p (p)}<option value={p}>
            {platformLabel(p)}
          </option>{/each}
      </select>
    </label>
    <label class="check">
      <input
        type="checkbox"
        bind:checked={settings.show_untested_first}
        onchange={() => queueMicrotask(schedule)}
      /> Show untested distributions first in Inventory
    </label>
  </section>
{:else if isAdmin && section === 'Storage'}
  <section class="panel" aria-labelledby="storage-h">
    <h3 id="storage-h">Storage &amp; discovery</h3>
    <SourcesView />
  </section>
{:else if isAdmin && section === 'Metadata'}
  <section class="panel" aria-labelledby="meta-h">
    <h3 id="meta-h">Metadata lookup</h3>
    <p class="muted">
      Search from a game’s overview. Browsing stays offline. Searches send
      titles, language and provider IDs. File paths and samples stay on your
      server.
    </p>
    {#if metadataDemo}<p role="status">
        Demo · All providers use synthetic data. No external requests.
      </p>{/if}
    <label>
      Provider
      <select
        value={settings.metadata_enabled ? settings.metadata_provider : ''}
        onchange={(e) => {
          const provider = e.currentTarget.value;
          settings = {
            ...settings,
            metadata_enabled: !!provider,
            metadata_auto: false,
            metadata_provider: provider
          };
          schedule();
        }}
        aria-label="Metadata provider"
      >
        <option value="">Off</option>
        <option value="igdb" disabled={!igdbConfigured}>
          IGDB{igdbConfigured === false ? ' (not configured)' : ''}
        </option>
        <option value="wikidata">Wikidata</option>
        <option value="combined" disabled={!igdbConfigured}>
          Combined (IGDB first, Wikidata fallback){igdbConfigured === false
            ? ' (IGDB not configured)'
            : ''}
        </option>
      </select>
    </label>
    {#if settings.metadata_enabled}
      <label class="check">
        <input
          type="checkbox"
          checked={settings.metadata_auto ?? false}
          onchange={(e) => {
            settings = { ...settings, metadata_auto: e.currentTarget.checked };
            schedule();
          }}
        /> Automatically search for newly added game titles
      </label>
      <p class="muted">
        This sends each new title to the selected provider. You still choose and
        confirm the match.
      </p>
    {/if}
    <p>
      Combined starts with IGDB. Arcade uses Wikidata to fill gaps when the
      title and release year agree.
    </p>
    <details>
      <summary>Provider setup and caching</summary>
      <p>
        Wikidata needs no credentials. For IGDB, set <code>
          ARCADE_IGDB_CLIENT_ID
        </code>
        and point <code>ARCADE_IGDB_TOKEN_FILE</code> at a private server file containing
        your app access token.
      </p>
      <p>
        Arcade caches results for seven days. It only retries temporary
        failures. Confirmed details stay in the catalog.
      </p>
    </details>
  </section>
{:else if isAdmin && section === 'Web Games'}
  <section class="panel" aria-labelledby="web-h">
    <h3 id="web-h">Web Games</h3>
    <label class="check">
      <input
        type="checkbox"
        checked={settings.web_games_enabled ?? false}
        onchange={(e) => {
          settings = {
            ...settings,
            web_games_enabled: e.currentTarget.checked
          };
          schedule();
        }}
      /> Enable Web Games (operator opt-in, off by default)
    </label>
    <p>
      Give family and friends a separate shelf for games that open in a browser.
      Turning this off keeps the entries and blocks hosted files.
    </p>
    <div class="stats">
      <article class="stat">
        <h4>Host a standalone game</h4>
        <p>
          Put the static export with its index.html in a dedicated read-only
          folder. Configure a separate game hostname and register the folder in
          ARCADE_WEB_BUILDS.
        </p>
        <p>
          Choose Add standalone game, select the build and preview it. Check
          controls, offline play and whether progress survives a reload.
        </p>
      </article>
      <article class="stat">
        <h4>Link to another site</h4>
        <p>
          Choose Add external website. Enter its HTTPS address, title and any
          notes about controls or saves.
        </p>
        <p>
          The website opens directly in a new tab. It controls access and saves,
          and may need internet access.
        </p>
      </article>
    </div>
    <p>
      Choose the collections that may play, review the draft, then publish. With
      no collections, only administrators have access.
    </p>
    {#if settings.web_games_enabled}<a class="btn" href="#/web-games">
        Open Web Games
      </a>{/if}
  </section>
{:else if isAdmin && section === 'Access'}
  <section class="panel" aria-labelledby="access-h">
    <h3 id="access-h">Accounts and collections</h3>
    <p class="muted">
      New games are private. Add titles to a collection and choose who can see
      them. Administrators can always see every game.
    </p>
    <AccessView {syncer} currentAccountId={account.id} />
  </section>
{/if}
