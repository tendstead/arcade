<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../lib/api';
  import {
    formatRetryAt,
    isPollableState,
    metadataStateLabel,
    pollDelayMs
  } from '../lib/metadata';
  import {
    isSafeArtworkURL,
    type Game,
    type MetadataJob,
    type Settings
  } from '../lib/types';
  import GameCard from './GameCard.svelte';

  let {
    game,
    onclose,
    onapplied
  }: {
    game: Game;
    onclose: () => void;
    onapplied: (g: Game) => void;
  } = $props();

  let open = $state(true);
  let wasOpen = true;
  $effect(() => {
    if (!open && wasOpen) {
      wasOpen = false;
      stopPolling();
      onclose();
    }
  });
  const returnFocus =
    typeof document !== 'undefined'
      ? (document.activeElement as HTMLElement | null)
      : null;

  let query = $state(untrack(() => game.title));
  let job = $state<MetadataJob | null>(null);
  let busy = $state(false);
  let error = $state('');

  let settings = $state<Settings | null>(null);
  let settingsLoaded = $state(false);
  let igdbConfigured: boolean | null = $state(null);
  let demo = $state(false);

  let timer: ReturnType<typeof setTimeout> | undefined;
  let pollAttempt = 0;
  let generation = 0;

  function stopPolling() {
    if (timer !== undefined) clearTimeout(timer);
    timer = undefined;
    generation++;
  }
  function schedulePoll() {
    stopPolling();
    if (!open || !job || !isPollableState(job.state)) return;
    const gen = generation;
    timer = setTimeout(() => {
      if (gen !== generation || !open) return;
      void refresh(true);
    }, pollDelayMs(pollAttempt++));
  }
  function applyJob(next: MetadataJob) {
    const jobBefore = job;
    job = next;
    if (next.query && !jobBefore) query = next.query;
    if (isPollableState(next.state)) schedulePoll();
    else stopPolling();
  }

  async function refresh(fromPoll = false) {
    if (!open) return;
    const gen = generation;
    try {
      const next = await api.metadataJob(game.id);
      if (!open || gen !== generation) return;
      applyJob(next);
      if (!fromPoll) error = '';
    } catch (e) {
      stopPolling();
      error = e instanceof Error ? e.message : 'Status check failed';
    }
  }

  $effect(() => {
    void (async () => {
      try {
        const [s, overview] = await Promise.allSettled([
          api.getSettings(),
          api.metadataOverview()
        ]);
        if (s.status === 'fulfilled') settings = s.value;
        if (overview.status === 'fulfilled') {
          igdbConfigured = overview.value.igdb;
          demo = overview.value.demo;
        }
        await refresh();
      } finally {
        settingsLoaded = true;
      }
    })();
  });
  onDestroy(stopPolling);

  const provider = $derived(settings?.metadata_provider ?? '');
  const enabled = $derived(
    settingsLoaded && !!settings?.metadata_enabled && !!provider
  );
  const igdbRequired = $derived(provider === 'igdb' || provider === 'combined');
  const igdbMissing = $derived(igdbRequired && igdbConfigured === false);
  $effect(() => {
    if (enabled && !igdbMissing)
      document.querySelector<HTMLInputElement>('dialog[open] input')?.focus();
  });

  let hidePreview = $state(false);
  const candidates = $derived(job?.candidates ?? []);
  const preview = $derived(hidePreview ? null : (job?.preview ?? null));
  const retryLabel = $derived(formatRetryAt(job?.retry_at));
  const canIgnore = $derived(
    !!job?.revision && !['idle', 'ignored', 'matched'].includes(job.state)
  );

  async function lookup() {
    if (!enabled || igdbMissing || busy || !query.trim()) return;
    stopPolling();
    busy = true;
    error = '';

    hidePreview = false;
    pollAttempt = 0;
    try {
      applyJob(await api.metadataLookup(game.id, query.trim()));
    } catch (e) {
      error = e instanceof Error ? e.message : 'Lookup failed';
    } finally {
      busy = false;
    }
  }
  async function previewCandidate(index: number) {
    if (!job?.revision || busy) return;
    stopPolling();
    busy = true;
    error = '';
    hidePreview = false;
    pollAttempt = 0;
    try {
      applyJob(await api.metadataPreview(game.id, job.revision, index));
    } catch (e) {
      error = e instanceof Error ? e.message : 'Preview failed';
    } finally {
      busy = false;
    }
  }
  async function ignore() {
    if (!job?.revision || busy) return;
    stopPolling();
    busy = true;
    error = '';
    try {
      applyJob(await api.metadataIgnore(game.id, job.revision));
    } catch (e) {
      error = e instanceof Error ? e.message : 'Ignore failed';
    } finally {
      busy = false;
    }
  }
  async function confirmMatch() {
    if (!job?.revision || !preview || busy) return;
    stopPolling();
    busy = true;
    error = '';
    try {
      onapplied(await api.metadataApply(game.id, job.revision));
    } catch (e) {
      error = e instanceof Error ? e.message : 'Apply failed';
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title="Find metadata" returnFocus={returnFocus ?? undefined}>
  <p class="muted">
    You can close this window and return later. Confirming a match fills missing
    fields and keeps your edits.
  </p>
  {#if !settingsLoaded}<p class="muted">Checking metadata settings…</p>
  {:else if !enabled}
    <p role="status">
      Metadata lookup is off. Choose a provider in Settings to enable it.
    </p>
  {:else if igdbMissing}
    <p role="status">
      IGDB is not configured on this server, so this provider cannot search yet.
      Choose Wikidata in Settings, or configure IGDB credentials on the server.
    </p>
  {:else}
    {#if error}<p class="error" role="alert">{error}</p>{/if}

    {#if demo}<p role="status">Demo · Synthetic results only.</p>{/if}
    <form
      class="lookup"
      onsubmit={(e) => {
        e.preventDefault();
        void lookup();
      }}
    >
      <label>
        Search title <input
          bind:value={query}
          aria-label="Metadata search title"
        />
      </label>
      <button
        type="submit"
        disabled={busy ||
          !query.trim() ||
          (job ? isPollableState(job.state) : false)}
      >
        {busy ? 'Working…' : 'Search'}
      </button>
      {#if job && (isPollableState(job.state) || job.state === 'retry' || error)}<button
          type="button"
          onclick={() => void refresh()}
          disabled={busy}
        >
          Refresh status
        </button>{/if}
    </form>
    {#if job && job.state !== 'idle'}
      <p role="status">
        <span class="badge">{metadataStateLabel(job.state)}</span>
        {#if job.cached}
          (cached){/if}
        {#if job.message}
          — {job.message}{/if}
      </p>
      {#if isPollableState(job.state)}<p class="muted">
          Checking the local queue…
        </p>{/if}
      {#if job.state === 'retry' && retryLabel}<p role="status">
          Next automatic attempt {retryLabel}.
        </p>{/if}
      {#if job.state === 'no_match'}<p role="status">
          No matches found. Try a different title.
        </p>{/if}
      {#if job.state === 'attention'}<p role="alert">
          Review the message above before searching again.
        </p>{/if}
      {#if job.state === 'ignored'}<p role="status">
          This search was ignored. Search again with a different title if you
          want another attempt.
        </p>{/if}
      {#if job.state === 'matched'}<p role="status">
          No further lookup is scheduled.
        </p>{/if}
    {/if}
    {#if candidates.length && !preview && job?.state === 'review'}
      <div class="cover-grid" role="list" aria-label="Metadata matches">
        {#each candidates as c, index (c.external_id ?? `${c.title}-${index}`)}
          <div role="listitem">
            <GameCard
              title={c.title ?? '(no title)'}
              year={c.year}
              coverUrl={c.cover_url}
              rating={c.rating}
              voteCount={c.vote_count}
              ariaLabel={`Preview match ${c.title ?? ''}`}
              onclick={() => void previewCandidate(index)}
            />
            <p class="muted">
              {c.description ?? ''}{c.external_id ? ` · ${c.source}` : ''}
            </p>
          </div>
        {/each}
      </div>
    {/if}
    {#if preview}
      <section class="panel" aria-labelledby="meta-preview-h">
        <h3 id="meta-preview-h">
          Preview · {job?.selected?.title ?? preview.title}
        </h3>
        {#if preview.cover_url && isSafeArtworkURL(preview.cover_url)}<img
            class="preview-cover"
            src={preview.cover_url}
            alt=""
          />{/if}
        <dl class="preview-fields">
          {#if preview.year}<dt>year</dt>
            <dd>{preview.year}</dd>{/if}
          {#if preview.developer}<dt>developer</dt>
            <dd>{preview.developer}</dd>{/if}
          {#if preview.publisher}<dt>publisher</dt>
            <dd>{preview.publisher}</dd>{/if}
          {#if preview.genre}<dt>genre</dt>
            <dd>{preview.genre}</dd>{/if}
          {#if preview.description}<dt>description</dt>
            <dd>{preview.description}</dd>{/if}
          {#if preview.tags?.length}<dt>tags</dt>
            <dd>{preview.tags.join(', ')}</dd>{/if}
          {#if preview.rating !== undefined}<dt>rating</dt>
            <dd>{preview.rating}</dd>{/if}
          {#if preview.vote_count !== undefined}<dt>Votes</dt>
            <dd>{preview.vote_count}</dd>{/if}
        </dl>
        <p class="muted">Review the merged details before confirming.</p>
        <div class="actions">
          <button
            type="button"
            class="primary"
            onclick={confirmMatch}
            disabled={busy}
          >
            {busy ? 'Confirming…' : 'Confirm match'}
          </button>
          <button type="button" onclick={() => (hidePreview = true)}>
            Back to results
          </button>
        </div>
      </section>
    {/if}
    {#if canIgnore}<div class="actions">
        <button type="button" onclick={ignore} disabled={busy}>
          Ignore this search
        </button>
      </div>{/if}
  {/if}
  {#if enabled}<small class="muted">
      Metadata from {provider === 'combined'
        ? 'IGDB and Wikidata'
        : provider === 'igdb'
          ? 'IGDB'
          : 'Wikidata'}
    </small>{/if}
</Modal>
