<script lang="ts">
  import { api } from '../lib/api';
  import {
    formatSize,
    kindLabel,
    type InventoryRow,
    type Summary
  } from '../lib/types';
  let {
    onOpenGame,
    showUntestedFirst
  }: {
    onOpenGame: (id: string, distId: string) => void;
    showUntestedFirst: boolean;
  } = $props();
  let rows = $state<InventoryRow[]>([]);
  let summary = $state<Summary | null>(null);
  let error = $state('');
  let filter = $state('');
  let unknownOnly = $state(false);
  let untestedOnly = $state(false);
  let sortBy = $state<'game' | 'label' | 'kind' | 'size' | 'status'>('game');
  async function load() {
    try {
      [rows, summary] = await Promise.all([api.inventory(), api.summary()]);
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load inventory';
    }
  }
  $effect(() => {
    void load();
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
          (!unknownOnly || r.size_bytes === undefined) &&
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
        if (r.size_bytes === undefined) e.unknown++;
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
        <th>Game</th><th>Distribution</th><th>Kind</th><th>Path</th><th>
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
            <code>{r.rel_path}</code>
          </td><td>{formatSize(r.size_bytes)}</td><td>
            <span class="badge">{r.status}</span>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>{/if}
