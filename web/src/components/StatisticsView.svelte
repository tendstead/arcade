<script lang="ts">
  import { onMount } from 'svelte';
  import { api } from '../lib/api';
  import {
    barPercent,
    maxValue,
    chronologicalMonths,
    coveragePercent,
    formatAverageRating,
    platformPlayablePercent,
    resolveStatisticsScope,
    scopeLabel,
    sortedCounts,
    type CountEntry
  } from '../lib/statistics';
  import {
    availabilityLabel,
    formatSize,
    kindLabel,
    platformLabel,
    type Statistics,
    type StatisticsScope
  } from '../lib/types';

  let { isAdmin = false }: { isAdmin?: boolean } = $props();

  let scope = $state<StatisticsScope>('personal');
  let data = $state<Statistics | null>(null);
  let loading = $state(true);
  let refreshing = $state(false);
  let error = $state('');
  let loadSeq = 0;

  async function load(requested: StatisticsScope, manual = false) {
    // Members never attempt the global scope, even if state somehow holds it.
    const next = resolveStatisticsScope(
      requested,
      isAdmin ? 'admin' : 'member'
    );
    if (next !== requested) scope = 'personal';
    const seq = ++loadSeq;
    if (manual) refreshing = true;
    else if (!data) loading = true;
    try {
      const result = await api.getStatistics(next);
      if (seq !== loadSeq) return;
      // Trust the server's scope echo; fall back to what we asked for.
      scope = result.scope === 'global' && isAdmin ? 'global' : 'personal';
      data = result;
      error = '';
    } catch (e) {
      if (seq === loadSeq)
        error = e instanceof Error ? e.message : 'Failed to load statistics';
    } finally {
      if (seq === loadSeq) {
        loading = false;
        refreshing = false;
      }
    }
  }

  function selectScope(next: StatisticsScope) {
    if (next === scope) return;
    void load(next);
  }

  onMount(() => void load('personal'));

  const isGlobal = $derived(scope === 'global');
  const showProvider = $derived(
    isGlobal &&
      isAdmin &&
      data !== null &&
      (data.provider_calls !== undefined || data.cache_hits !== undefined)
  );
  const averageRating = $derived(formatAverageRating(data?.average_rating));
  const descriptionCoverage = $derived(
    coveragePercent(data?.descriptions ?? 0, data?.games ?? 0)
  );
  const coverCoverage = $derived(
    coveragePercent(data?.covers ?? 0, data?.games ?? 0)
  );
  const platformRows = $derived(
    Object.entries(data?.platforms ?? {})
      .map(([label, counts]) => ({ label, ...counts }))
      .sort((a, b) => b.tested - a.tested || a.label.localeCompare(b.label))
  );
  const maxTested = $derived(
    platformRows.reduce((max, row) => Math.max(max, row.tested), 0)
  );

  function chartEntries(
    counts: Record<string, number> | undefined,
    limit = 8
  ): CountEntry[] {
    return sortedCounts(counts, limit);
  }
  function monthEntries(
    counts: Record<string, number> | undefined
  ): CountEntry[] {
    return chronologicalMonths(counts, 12);
  }
  function totalEntries(counts: Record<string, number> | undefined): number {
    return Object.keys(counts ?? {}).filter((k) => (counts?.[k] ?? 0) > 0)
      .length;
  }
</script>

{#snippet barChart(
  title: string,
  entries: CountEntry[],
  total: number,
  labelFor: (label: string) => string = (l) => l
)}
  <section
    class="panel chart"
    aria-labelledby="chart-{title.replaceAll(' ', '-')}"
  >
    <h3 id="chart-{title.replaceAll(' ', '-')}">{title}</h3>
    {#if entries.length === 0}
      <p class="muted">No data yet.</p>
    {:else}
      <ul class="bars">
        {#each entries as entry (entry.label)}
          <li>
            <span class="bar-label">{labelFor(entry.label)}</span>
            <span class="bar-track" aria-hidden="true">
              <span
                class="bar-fill"
                style="width: {barPercent(entry.value, maxValue(entries))}%"
              ></span>
            </span>
            <span class="bar-value">{entry.value}</span>
          </li>
        {/each}
      </ul>
      {#if total > entries.length}<p class="muted small">
          Showing top {entries.length} of {total}.
        </p>{/if}
    {/if}
  </section>
{/snippet}

{#snippet stat(label: string, value: string | number, hint?: string)}
  <div class="stat">
    <span class="stat-label">{label}</span>
    <strong>{value}</strong>
    {#if hint}<span class="muted small">{hint}</span>{/if}
  </div>
{/snippet}

<div class="toolbar stats-tools">
  <div class="settings-switch" role="group" aria-label="Statistics scope">
    <button
      type="button"
      aria-pressed={!isGlobal}
      onclick={() => selectScope('personal')}
    >
      Personal
    </button>
    {#if isAdmin}<button
        type="button"
        aria-pressed={isGlobal}
        onclick={() => selectScope('global')}
      >
        Global
      </button>{/if}
  </div>
  <button
    type="button"
    onclick={() => void load(scope, true)}
    disabled={refreshing || loading}
  >
    {refreshing ? 'Refreshing…' : 'Refresh'}
  </button>
  <span class="muted">
    {isGlobal
      ? 'All games and activity across accounts.'
      : 'Your games and personal activity.'}
  </span>
</div>

{#if loading}
  <p role="status">Loading {scopeLabel(scope).toLowerCase()} statistics…</p>
{:else if error}
  <p class="error" role="alert">{error}</p>
  <button type="button" onclick={() => void load(scope, true)}>Retry</button>
{:else if data}
  {#if data.games === 0 && data.editions === 0 && data.resources === 0}
    <div class="empty">
      <h2>No statistics yet</h2>
      <p>
        {isGlobal
          ? 'The catalog is empty, so there is nothing to report yet.'
          : 'No games are available to you yet, so there is nothing to report.'}
      </p>
    </div>
  {/if}

  <h2>Collection</h2>
  <div class="stats">
    {@render stat('Games', data.games)}
    {@render stat('Editions', data.editions)}
    {@render stat('Resources', data.resources)}
    {@render stat('Unlinked', data.unlinked, 'editions without a source')}
  </div>

  <h2>Storage</h2>
  <div class="stats">
    {@render stat(
      'Logical size',
      formatSize(data.logical_bytes),
      'all known linked editions'
    )}
    {@render stat(
      'Unique size',
      formatSize(data.unique_bytes),
      'each source/path once'
    )}
    {@render stat('Unknown sizes', data.unknown_sizes, 'unique paths')}
    {@render stat(
      'Possible duplicates',
      data.possible_duplicates,
      'sample + size match only'
    )}
  </div>
  <p class="muted small">
    Logical size counts every linked edition, so shared files appear more than
    once. Unique size counts each linked source and path once. Disk usage may
    differ.
  </p>

  <h2>Metadata and preferences</h2>
  <div class="stats">
    {@render stat(
      'Descriptions',
      `${data.descriptions} of ${data.games}`,
      `${descriptionCoverage}% of games`
    )}
    {@render stat(
      'Covers',
      `${data.covers} of ${data.games}`,
      `${coverCoverage}% of games`
    )}
    {@render stat('Favourites', data.favourites)}
    {@render stat(
      'Ratings',
      data.ratings,
      averageRating ? `average ${averageRating}` : 'no ratings yet'
    )}
    {@render stat('Acquired', data.acquired)}
  </div>

  <h2>Downloads</h2>
  <div class="stats">
    {@render stat('Completed', data.completed)}
    {@render stat('Active', data.active)}
    {@render stat('Interrupted', data.interrupted)}
    {@render stat('Bytes served', formatSize(data.served), 'including retries')}
    {@render stat(
      'Bytes covered',
      formatSize(data.covered),
      'excluding repeat ranges'
    )}
  </div>

  {#if showProvider}
    <h2>Metadata providers</h2>
    <div class="stats">
      {@render stat(
        'Provider calls',
        data.provider_calls ?? 0,
        'since service start'
      )}
      {@render stat('Cache hits', data.cache_hits ?? 0, 'since service start')}
    </div>
  {/if}

  <div class="chart-grid">
    {@render barChart(
      'Release years',
      chartEntries(data.years),
      totalEntries(data.years)
    )}
    {@render barChart(
      'Genres',
      chartEntries(data.genres),
      totalEntries(data.genres)
    )}
    {@render barChart(
      'Publishers',
      chartEntries(data.publishers),
      totalEntries(data.publishers)
    )}
    {@render barChart(
      'Availability',
      chartEntries(data.availability),
      totalEntries(data.availability),
      availabilityLabel
    )}
    {@render barChart(
      'Edition kinds',
      chartEntries(data.kinds),
      totalEntries(data.kinds),
      kindLabel
    )}
    {@render barChart(
      'Catalog additions by month',
      monthEntries(data.catalog_months),
      totalEntries(data.catalog_months)
    )}
    {@render barChart(
      'Completed downloads by month',
      monthEntries(data.download_months),
      totalEntries(data.download_months)
    )}
  </div>

  <section class="panel chart" aria-labelledby="platforms-h">
    <h3 id="platforms-h">Playability by platform</h3>
    {#if platformRows.length === 0}
      <p class="muted">No compatibility reports yet.</p>
    {:else}
      <ul class="bars platform-bars">
        {#each platformRows as row (row.label)}
          <li>
            <span class="bar-label">{platformLabel(row.label)}</span>
            <span class="bar-track" aria-hidden="true">
              <span
                class="bar-fill playable"
                style="width: {barPercent(row.playable, maxTested)}%"
              ></span><span
                class="bar-fill tested"
                style="width: {barPercent(row.tested, maxTested)}%"
              ></span>
            </span>
            <span class="bar-value">
              {row.playable} playable of {row.tested} tested ({platformPlayablePercent(
                row
              )}%)
            </span>
          </li>
        {/each}
      </ul>
      <p class="muted small">
        Dark bar: playable. Light bar: all tested reports. Playable means a
        report marked playable or verified.
      </p>
    {/if}
  </section>
{/if}

<style>
  .stats-tools {
    align-items: center;
  }
  .stats-tools .muted {
    flex: 1 1 16rem;
  }
  .stat {
    display: grid;
    gap: 0.15rem;
    align-content: start;
  }
  .stat-label {
    font-size: 0.85rem;
    color: var(--ts-muted, #666);
  }
  .stat strong {
    font-size: 1.35rem;
  }
  .chart-grid {
    margin-top: 1rem;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 20rem), 1fr));
    gap: 1rem;
    align-items: start;
  }
  .chart-grid .chart,
  .chart {
    margin: 0 0 1rem;
  }
  .chart h3 {
    margin-top: 0;
  }
  .bars {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 0.45rem;
  }
  .bars li {
    display: grid;
    grid-template-columns: minmax(6rem, 9rem) minmax(0, 1fr) auto;
    gap: 0.6rem;
    align-items: center;
    font-size: 0.9rem;
  }
  .bar-label {
    overflow-wrap: anywhere;
  }
  .bar-track {
    position: relative;
    display: block;
    height: 0.85rem;
    border-radius: 999px;
    background: var(--ts-surface-subtle, #eee);
    overflow: hidden;
  }
  .bar-fill {
    position: absolute;
    inset: 0 auto 0 0;
    border-radius: 999px;
    background: var(--ts-primary, #6750a4);
  }
  .bar-fill.tested {
    background: var(--ts-selection, #e8e0f5);
    z-index: 0;
  }
  .bar-fill.playable {
    background: var(--ts-primary, #6750a4);
    z-index: 1;
  }
  .bar-value {
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
  @media (max-width: 600px) {
    .bars li {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .bar-track {
      grid-column: 1 / -1;
      order: 3;
    }
  }
</style>
