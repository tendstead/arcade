<script lang="ts">
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api';
  import {
    buildDownloadLimits,
    transferPercent,
    transferStateLabel
  } from '../lib/downloads';
  import {
    formatSize,
    type Account,
    type DownloadsData,
    type Transfer
  } from '../lib/types';

  let {
    isAdmin = false,
    onOpenGame
  }: {
    isAdmin?: boolean;
    onOpenGame: (id: string, distId: string) => void;
  } = $props();

  let data = $state<DownloadsData | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state('');
  let loadSeq = 0;
  let inFlight = false;

  // Administrative changes sync in order and never replay from browser storage.
  let pending = false;
  let timer: ReturnType<typeof setTimeout>;
  let draftInitialized = false;
  let draftGlobal = $state<number | ''>('');
  let draftSlots = $state<number | ''>('');
  let draftLimits = $state<Record<string, number | ''>>({});
  let accounts = $state<Account[]>([]);
  let accountsError = $state('');
  let saving = $state(false);
  let saveError = $state('');
  let saveNotice = $state('');

  async function load(manual = false) {
    if (inFlight) return;
    inFlight = true;
    if (manual) refreshing = true;
    const seq = ++loadSeq;
    try {
      const next = await api.getDownloads();
      if (seq !== loadSeq) return;
      data = next;
      error = '';
      if (!draftInitialized) {
        draftInitialized = true;
        draftGlobal = next.global_mib;
        draftSlots = next.slots;
        draftLimits = { ...(next.limits ?? {}) };
      }
    } catch (e) {
      if (seq === loadSeq)
        error = e instanceof Error ? e.message : 'Failed to load downloads';
    } finally {
      inFlight = false;
      loading = false;
      refreshing = false;
    }
  }

  async function loadAccounts() {
    if (!isAdmin) return;
    accountsError = '';
    try {
      accounts = (await api.getAccess()).accounts ?? [];
    } catch (e) {
      accountsError =
        e instanceof Error ? e.message : 'Failed to load accounts';
    }
  }

  $effect(() => {
    void load();
    void loadAccounts();
    // Modest polling, only while a transfer is active.
    const timer = setInterval(() => {
      if (data?.items.some((t) => t.state === 'active')) void load();
    }, 3000);
    return () => clearInterval(timer);
  });
  onDestroy(() => {
    loadSeq++;
  });

  const byState = (state: Transfer['state']) =>
    (data?.items ?? [])
      .filter((t) => t.state === state)
      .sort((a, b) => b.updated_at.localeCompare(a.updated_at));

  function updatedLabel(t: Transfer): string {
    const d = new Date(t.updated_at);
    return Number.isNaN(d.getTime()) ? '' : ` · Updated ${d.toLocaleString()}`;
  }

  function schedule() {
    pending = true;
    saveNotice = 'Syncing…';
    clearTimeout(timer);
    timer = setTimeout(() => void saveLimits(), 500);
  }
  onDestroy(() => {
    clearTimeout(timer);
    if (pending) void saveLimits();
  });
  async function saveLimits() {
    if (saving) return;
    pending = false;
    saveError = '';
    saveNotice = '';
    const result = buildDownloadLimits(draftGlobal, draftSlots, draftLimits);
    if (!result.ok) {
      saveError = result.errors.join(' ');
      return;
    }
    saving = true;
    try {
      await api.updateDownloadLimits(result.value);
      saveNotice = 'Synced';
      await load();
    } catch (e) {
      saveError = e instanceof Error ? e.message : 'Failed to save limits';
    } finally {
      saving = false;
      if (pending) void saveLimits();
    }
  }
</script>

{#snippet transferCard(t: Transfer)}
  <article class="panel transfer" aria-label={`${t.title} — ${t.filename}`}>
    <header>
      {#if t.game_id}<button
          type="button"
          class="linklike"
          onclick={() => onOpenGame(t.game_id, t.distribution_id)}
        >
          {t.title}
        </button>
      {:else}<strong>{t.title}</strong>{/if}
      <span class="badge">{transferStateLabel(t.state)}</span>
    </header>
    <p class="muted">
      <code>{t.filename}</code> · {formatSize(t.size)}{updatedLabel(t)}
    </p>
    <div class="progress-row">
      <progress
        value={transferPercent(t)}
        max="100"
        aria-label={`${t.title} progress: ${transferPercent(t)} percent served`}
      ></progress>
      <span>{transferPercent(t)}% covered</span>
    </div>
    <p class="muted">
      {formatSize(t.covered)} of {formatSize(t.size)} covered · {formatSize(
        t.served
      )} sent including retries
    </p>
    {#if t.state === 'interrupted'}<p>
        Resume in your browser’s download manager. If resume is unavailable,
        open the game to start over.
      </p>{/if}
  </article>
{/snippet}

{#if loading}<p role="status">Loading downloads…</p>
{:else if error}<p class="error" role="alert">{error}</p>
  <button type="button" onclick={() => void load(true)}>Retry</button>
{:else if data}
  <div class="toolbar">
    <button type="button" onclick={() => void load(true)} disabled={refreshing}>
      {refreshing ? 'Refreshing…' : 'Refresh'}
    </button>
    <span class="muted">
      Your limit: {data.limit_mib} MiB/s · Global aggregate: {data.global_mib}
      MiB/s · {data.slots} simultaneous transfer{data.slots === 1 ? '' : 's'}
    </span>
  </div>
  <p class="muted">
    Downloads use your browser’s native download manager. Pause and resume
    there. One transfer per account can be active across devices. Completed
    means Arcade sent all bytes. Check your browser for disk status.
  </p>

  <h2>Active transfers</h2>
  {#if byState('active').length === 0}<p class="muted">No active transfers.</p>
  {:else}{#each byState('active') as t (t.id)}{@render transferCard(
        t
      )}{/each}{/if}

  <h2>Interrupted transfers</h2>
  {#if byState('interrupted').length === 0}<p class="muted">
      No interrupted transfers.
    </p>
  {:else}{#each byState('interrupted') as t (t.id)}{@render transferCard(
        t
      )}{/each}{/if}

  <h2>Personal history</h2>
  {#if byState('completed').length === 0}<p class="muted">
      No completed downloads yet.
    </p>
  {:else}{#each byState('completed') as t (t.id)}{@render transferCard(
        t
      )}{/each}{/if}

  {#if isAdmin}
    <section class="panel" aria-labelledby="limits-h">
      <h3 id="limits-h">Download limits (administrator)</h3>
      <p class="muted">
        Choose 1–1024 MiB/s and 1–64 simultaneous transfers. Leave an account
        blank to share the global limit. Changes apply to new requests.
      </p>
      {#if accountsError}<p class="error" role="alert">{accountsError}</p>
        <button type="button" onclick={() => void loadAccounts()}>
          Retry accounts
        </button>{/if}
      {#if saveError}<p class="error" role="alert">{saveError}</p>{/if}
      {#if saveNotice}<p role="status">{saveNotice}</p>{/if}
      <div
        class="limits"
        oninput={schedule}
        role="group"
        aria-label="Bandwidth limits"
      >
        <label>
          Global aggregate speed (MiB/s)
          <input
            type="number"
            min="1"
            max="1024"
            step="1"
            bind:value={draftGlobal}
            aria-label="Global aggregate speed in MiB/s"
          />
        </label>
        <label>
          Simultaneous transfers (slots)
          <input
            type="number"
            min="1"
            max="64"
            step="1"
            bind:value={draftSlots}
            aria-label="Simultaneous transfers"
          />
        </label>
        {#if accounts.length === 0 && !accountsError}<p class="muted">
            Loading accounts…
          </p>
        {:else}{#each accounts as a (a.id)}
            <label>
              {a.profile.display_name || a.username} · {a.role} (MiB/s)
              <input
                type="number"
                min="1"
                max="1024"
                step="1"
                bind:value={draftLimits[a.id]}
                aria-label={`Speed limit for ${a.username} in MiB/s`}
              />
            </label>
          {/each}{/if}
      </div>
    </section>
  {/if}
{/if}

<style>
  .limits {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 14rem), 1fr));
    gap: 0.9rem;
  }
  .limits label {
    display: grid;
    align-content: space-between;
    gap: 0.35rem;
  }
  .limits input {
    width: 100%;
    min-width: 0;
  }
  .progress-row {
    display: flex;
    align-items: center;
    gap: 0.6rem;
  }
  progress {
    flex: 1;
    min-width: 0;
  }
  .transfer {
    overflow-wrap: anywhere;
  }

  .transfer header {
    display: flex;
    gap: 0.5rem;
    align-items: baseline;
    flex-wrap: wrap;
  }
  .transfer .progress-row {
    margin: 0.5rem 0;
  }
</style>
