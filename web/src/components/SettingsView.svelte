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
    account,
    onNameChange,
    onThemeChange
  }: {
    syncer: Syncer;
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
      api.updateSettings(p as Settings)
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
      Off by default. When enabled, lookups happen only when you explicitly
      search on a game page. Only the title query is sent — never paths, keys or
      catalog data. Wikidata is the fixed public endpoint.
    </p>
    <label>
      Provider
      <select
        value={settings.metadata_enabled ? settings.metadata_provider : ''}
        onchange={(e) => {
          const provider = e.currentTarget.value;
          settings = {
            ...settings,
            metadata_enabled: !!provider,
            metadata_provider: provider
          };
          schedule();
        }}
        aria-label="Metadata provider"
      >
        <option value="">Off</option>
        <option value="wikidata">Wikidata</option>
      </select>
    </label>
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
    <p class="muted">
      Show web links and configured builds in Files. Turning this off keeps
      existing entries and blocks the hosted builds.
    </p>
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
