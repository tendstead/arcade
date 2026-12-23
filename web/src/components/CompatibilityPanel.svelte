<script lang="ts">
  import {
    allMethods,
    OS_PLATFORMS,
    platformLabel,
    runnerLabel,
    type Distribution,
    type Report
  } from '../lib/types';

  let {
    reports,
    distributions,
    onAddReport
  }: {
    reports: Report[];
    distributions: Distribution[];
    onAddReport?: (distId: string, methodId?: string) => void;
  } = $props();

  let distFilter = $state('all');
  let methodFilter = $state('all');
  let osFilter = $state('all');

  function methodNameFor(r: Report): string {
    if (r.method_name) return r.method_name;
    const d = distributions.find((x) => x.id === r.distribution_id);
    if (!d) return r.method_id ?? 'Default method';
    return (
      allMethods(d).find((m) => m.id === (r.method_id ?? 'default'))?.name ??
      'Default method'
    );
  }
  const methodOptions = $derived(
    [
      ...new Set([
        ...distributions.flatMap((d) => allMethods(d).map((m) => m.name)),
        ...reports.map(methodNameFor)
      ])
    ].sort()
  );
  const osOptions = $derived(
    reports.some((r) => !OS_PLATFORMS.includes(r.platform as never))
      ? [...OS_PLATFORMS, 'unknown' as const]
      : [...OS_PLATFORMS]
  );
  const filtered = $derived(
    reports
      .filter(
        (r) =>
          (distFilter === 'all' || r.distribution_id === distFilter) &&
          (methodFilter === 'all' || methodNameFor(r) === methodFilter) &&
          (osFilter === 'all' || r.platform === osFilter)
      )
      .sort((a, b) => b.tested_on.localeCompare(a.tested_on))
  );
  const groups = $derived(
    distributions
      .map((d) => ({
        dist: d,
        items: filtered.filter((r) => r.distribution_id === d.id)
      }))
      .filter((g) => g.items.length)
  );
  const untested = $derived(
    distributions.filter(
      (d) => !reports.some((r) => r.distribution_id === d.id)
    )
  );
  function isMixed(items: Report[]): boolean {
    return (
      new Set(
        items.map((r) => r.result).filter((result) => result !== 'untested')
      ).size > 1
    );
  }
  function distLabel(id: string): string {
    return (
      distributions.find((d) => d.id === id)?.label ?? 'Unknown distribution'
    );
  }
</script>

<div
  class="compat-filters"
  role="search"
  aria-label="Filter compatibility reports"
>
  <label>
    Distribution
    <select aria-label="Filter by distribution" bind:value={distFilter}>
      <option value="all">All distributions</option>
      {#each distributions as d (d.id)}<option value={d.id}>
          {d.label}
        </option>{/each}
    </select>
  </label>
  <label>
    Method
    <select aria-label="Filter by method" bind:value={methodFilter}>
      <option value="all">All methods</option>
      {#each methodOptions as m (m)}<option value={m}>{m}</option>{/each}
    </select>
  </label>
  <label>
    Operating system
    <select aria-label="Filter by operating system" bind:value={osFilter}>
      <option value="all">All operating systems</option>
      {#each osOptions as os (os)}<option value={os}>
          {platformLabel(os)}
        </option>{/each}
    </select>
  </label>
</div>

{#if reports.length}
  <p class="muted">
    {filtered.length} of {reports.length} reports{#if untested.length}
      · {untested.length}
      untested distribution{untested.length === 1 ? '' : 's'}{/if}
  </p>
{:else}
  <p class="muted">
    No reports yet — every distribution is untested until you record one.
  </p>
{/if}

{#if filtered.length === 0 && reports.length}
  <p class="muted">No reports match these filters.</p>
{/if}

{#each groups as group (group.dist.id)}
  <section class="panel" aria-label={`Compatibility for ${group.dist.label}`}>
    <h3>
      {group.dist.label}
      {#if isMixed(group.items)}<span class="badge">Mixed results</span>{/if}
    </h3>
    {#each group.items as r (r.id)}
      <article class="report-card">
        <p>
          <span class="badge">{r.result}</span>
          <strong>{methodNameFor(r)}</strong> · {platformLabel(r.platform)} · {runnerLabel(
            r.runner
          )}{r.runtime ? ` · ${r.runtime}` : ''}{r.version
            ? ` · Game ${r.version}`
            : ''} · {new Date(r.tested_on).toLocaleDateString()}
        </p>
        {#if r.notes}<p>{r.notes}</p>{/if}
      </article>
    {/each}
  </section>
{/each}
{#each filtered.filter((r) => !distributions.some((d) => d.id === r.distribution_id)) as r (r.id)}
  <p>
    <span class="badge">{r.result}</span>
    {distLabel(r.distribution_id)} · {methodNameFor(r)} · {platformLabel(
      r.platform
    )} · {new Date(r.tested_on).toLocaleDateString()} — {r.notes ?? ''}
  </p>
{/each}

{#if onAddReport}
  <div class="action-group">
    {#each distributions as d (d.id)}
      <button type="button" onclick={() => onAddReport(d.id)}>
        Add report for {d.label}
      </button>
    {/each}
  </div>
{/if}
