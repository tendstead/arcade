<script lang="ts">
  import { api } from '../lib/api';
  import {
    availabilityLabel,
    formatObservedSize,
    formatSize,
    kindLabel,
    type Game,
    type InventoryRow,
    type Source,
    type MetadataJob,
    type Summary
  } from '../lib/types';
  import { formatRetryAt, metadataStateLabel } from '../lib/metadata';
  import ScanReview from './ScanReview.svelte';
  let {
    onOpenGame,
    showUntestedFirst,
    isAdmin = false
  }: {
    onOpenGame: (id: string, distId: string) => void;
    showUntestedFirst: boolean;
    isAdmin?: boolean;
  } = $props();
  let rows = $state<InventoryRow[]>([]);
  let summary = $state<Summary | null>(null);
  let error = $state('');
  let filter = $state('');
  let unknownOnly = $state(false);
  let untestedOnly = $state(false);
  let sortBy = $state<'game' | 'label' | 'kind' | 'size' | 'status'>('game');
  let sources = $state<Source[]>([]);
  let games = $state<Game[]>([]);
  let inboxSourceId = $state('');
  let scanRequest = $state(0);
  let scanTopLevel = $state(false);
  let inboxError = $state('');
  let metadataJobs = $state<MetadataJob[]>([]);
  let metadataError = $state('');
  async function loadMetadataJobs() {
    if (!isAdmin) return;
    try {
      metadataError = '';
      metadataJobs = (await api.metadataOverview()).jobs ?? [];
    } catch (e) {
      metadataError =
        e instanceof Error ? e.message : 'Failed to load metadata jobs';
    }
  }
  async function loadInbox() {
    if (!isAdmin) return;
    try {
      const [s, g] = await Promise.all([api.listSources(), api.listGames()]);
      sources = s ?? [];
      games = g ?? [];
      if (!inboxSourceId)
        inboxSourceId = sources.find((s) => s.enabled)?.id ?? '';
    } catch (e) {
      inboxError = e instanceof Error ? e.message : 'Failed to load sources';
    }
  }
  function startScan(topLevel = false) {
    if (!inboxSourceId) return;
    inboxError = '';
    scanTopLevel = topLevel;
    scanRequest++;
  }
  async function load() {
    try {
      [rows, summary] = await Promise.all([api.inventory(), api.summary()]);
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load inventory';
    }
  }
  $effect(() => {
    void load();
    void loadInbox();
    void loadMetadataJobs();
  });
  const rank: Record<string, number> = {
    untested: 0,
    failed: 1,
    launches: 2,
    playable: 3,
    verified: 4
  };
  const visible = $derived(
    rows
      .filter(
        (r) =>
          (!filter ||
            `${r.game_title} ${r.label} ${r.rel_path}`
              .toLowerCase()
              .includes(filter.toLowerCase())) &&
          (!unknownOnly ||
            (r.size_bytes === undefined && r.partial_bytes === undefined)) &&
          (!untestedOnly || r.status === 'untested')
      )
      .sort((a, b) => {
        if (showUntestedFirst && a.status !== b.status)
          return rank[a.status] - rank[b.status];
        switch (sortBy) {
          case 'label':
            return a.label.localeCompare(b.label);
          case 'kind':
            return a.kind.localeCompare(b.kind);
          case 'size':
            return (a.size_bytes ?? Infinity) - (b.size_bytes ?? Infinity);
          case 'status':
            return rank[a.status] - rank[b.status];
          default:
            return (
              a.game_title.localeCompare(b.game_title) ||
              a.label.localeCompare(b.label)
            );
        }
      })
  );
  const byGame = $derived(
    Object.entries(
      rows.reduce<
        Record<string, { count: number; unknown: number; untested: number }>
      >((acc, r) => {
        const e = (acc[r.game_title] ??= { count: 0, unknown: 0, untested: 0 });
        e.count++;
        if (r.size_bytes === undefined && r.partial_bytes === undefined)
          e.unknown++;
        if (r.status === 'untested') e.untested++;
        return acc;
      }, Object.create(null))
    ).sort((a, b) => a[0].localeCompare(b[0]))
  );
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if summary}<div class="stats">
    <div class="stat"><strong>{summary.games}</strong>Games</div>
    <div class="stat">
      <strong>{summary.distributions}</strong>Distributions
    </div>
    <div class="stat">
      <strong>{formatSize(summary.known_size_bytes)}</strong>Known size
    </div>
    <div class="stat">
      <strong>{summary.unknown_size_count}</strong>Unknown sizes
    </div>
    <div class="stat"><strong>{summary.untested_count}</strong>Untested</div>
    <div class="stat">
      <strong>{summary.playable_count}</strong>Playable / verified
    </div>
  </div>{/if}

<details class="breakdown-toggle">
  <summary>Storage by game</summary>
  {#if byGame.length === 0}<p class="muted">No distributions yet.</p>{/if}
  <ul class="breakdown">
    {#each byGame as [title, s] (title)}<li>
        <strong>{title}</strong> — {s.count} distribution{s.count === 1
          ? ''
          : 's'}{s.unknown ? `, ${s.unknown} unknown size` : ''}{s.untested
          ? `, ${s.untested} untested`
          : ''}
      </li>{/each}
  </ul>
</details>

{#if isAdmin}<section class="panel" aria-labelledby="inbox-h">
    <h3 id="inbox-h">Inbox</h3>
    <div class="toolbar">
      <h4>Metadata queue</h4>
      <button type="button" onclick={() => void loadMetadataJobs()}>
        Refresh queue
      </button>
    </div>
    {#if metadataError}<p class="error" role="alert">{metadataError}</p>{/if}
    {#if metadataJobs.length === 0}<p class="muted">
        No metadata jobs yet. Use Find metadata on a game page to start one.
      </p>{:else}<ul class="breakdown">
        {#each metadataJobs as job (job.game_id + job.revision)}
          <li>
            <button
              type="button"
              class="linklike"
              onclick={() => onOpenGame(job.game_id, '')}
            >
              {games.find((g) => g.id === job.game_id)?.title ??
                job.query ??
                job.game_id}
            </button>
            — <span class="badge">{metadataStateLabel(job.state)}</span>
            {#if job.query}
              “{job.query}”{/if}
            {#if job.cached}
              (cached){/if}
            {#if job.retry_at && formatRetryAt(job.retry_at)}
              · Retry {formatRetryAt(job.retry_at)}{/if}
            {#if job.message}
              · {job.message}{/if}
          </li>
        {/each}
      </ul>{/if}
    <p class="muted">
      Scan a source to update availability, add files or check for moved copies.
    </p>
    {#if inboxError}<p class="error" role="alert">{inboxError}</p>{/if}
    {#if sources.length === 0}<p class="muted">
        No sources yet. Add one in Settings → Storage.
      </p>{:else}
      <div class="toolbar">
        <label>
          Source
          <select
            bind:value={inboxSourceId}
            onchange={() => {
              scanRequest = 0;
              scanTopLevel = false;
            }}
            aria-label="Source to scan"
          >
            {#each sources as s (s.id)}<option
                value={s.id}
                disabled={!s.enabled}
              >
                {s.name} ({s.kind}){s.enabled ? '' : ' — disabled'}
              </option>{/each}
          </select>
        </label>
        <button
          type="button"
          class="primary"
          onclick={() => startScan()}
          disabled={!inboxSourceId ||
            !sources.find((s) => s.id === inboxSourceId)?.enabled}
        >
          Scan for games
        </button>
        <button
          type="button"
          onclick={() => startScan(true)}
          disabled={!inboxSourceId ||
            !sources.find((s) => s.id === inboxSourceId)?.enabled}
        >
          Top level only
        </button>
      </div>
      {#if scanRequest > 0 && inboxSourceId}{#key scanRequest}<ScanReview
            sourceId={inboxSourceId}
            sourceName={sources.find((s) => s.id === inboxSourceId)?.name}
            {games}
            requestId={scanRequest}
            topLevel={scanTopLevel}
            onImported={() => void loadInbox()}
            onRefresh={() => void load()}
          />{/key}{/if}
    {/if}
  </section>{/if}

<div class="toolbar inventory-tools" role="search">
  <label>
    Filter <input
      type="search"
      bind:value={filter}
      placeholder="Game, label, path…"
      aria-label="Filter inventory"
    />
  </label>
  <label class="check">
    <input type="checkbox" bind:checked={unknownOnly} /> Unknown sizes only
  </label>
  <label class="check">
    <input type="checkbox" bind:checked={untestedOnly} /> Untested only
  </label>
  <label>
    Sort by <select bind:value={sortBy} aria-label="Sort inventory">
      <option value="game">Game</option><option value="label">
        Label
      </option><option value="kind">Kind</option><option value="size">
        Size
      </option><option value="status">Status</option>
    </select>
  </label>
</div>

{#if visible.length === 0}<p class="muted">No distributions match.</p>{:else}
  <table class="inventory">
    <thead>
      <tr>
        <th>Game</th><th>Distribution</th><th>Kind</th><th>Location</th><th>
          Size
        </th><th>Status</th>
      </tr>
    </thead>
    <tbody>
      {#each visible as r (r.id)}
        <tr>
          <td>{r.game_title}</td><td>
            <button
              type="button"
              class="linklike"
              onclick={() => onOpenGame(r.game_id, r.id)}
            >
              {r.label}
            </button>
          </td><td>{kindLabel(r.kind)}</td><td>
            <div class="muted">
              {r.source_id ? (r.source_name ?? 'Linked source') : 'Manual'}
            </div>
            <code>{r.rel_path}</code>
          </td><td>{formatObservedSize(r.size_bytes, r.partial_bytes)}</td><td>
            {#if r.source_id}<div>{availabilityLabel(r.availability)}</div>{/if}
            <span class="badge">{r.status}</span>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>{/if}

<style>
  @media (min-width: 761px) {
    table.inventory {
      display: table;
      table-layout: fixed;
    }
    th:nth-child(4) {
      width: 29%;
    }
    th:nth-child(5) {
      width: 11%;
    }
    th:last-child {
      width: 7.25rem;
    }
    th,
    td {
      overflow-wrap: break-word;
    }
    td code {
      overflow-wrap: anywhere;
    }
  }
</style>
