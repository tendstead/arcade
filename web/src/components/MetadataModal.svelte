<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import {
    fillMissingPreview,
    missingFields,
    METADATA_FIELDS,
    fieldValue
  } from '../lib/metadata';
  import {
    isSafeArtworkURL,
    type Game,
    type MetadataCandidate,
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
      onclose();
    }
  });
  const returnFocus =
    typeof document !== 'undefined'
      ? (document.activeElement as HTMLElement | null)
      : null;

  let query = $state(untrack(() => game.title));
  let candidates = $state<MetadataCandidate[]>([]);
  let selected = $state<MetadataCandidate | null>(null);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');
  let settings = $state<Settings | null>(null);
  let settingsLoaded = $state(false);
  $effect(() => {
    api
      .getSettings()
      .then((s) => {
        settings = s;
        settingsLoaded = true;
      })
      .catch(() => (settingsLoaded = true));
  });
  const enabled = $derived(
    settingsLoaded &&
      !!settings?.metadata_enabled &&
      settings?.metadata_provider === 'wikidata'
  );
  $effect(() => {
    if (enabled)
      document.querySelector<HTMLInputElement>('dialog input')?.focus();
  });
  const preview = $derived(
    selected ? fillMissingPreview(game, selected) : null
  );
  const fills = $derived(selected ? missingFields(game, selected) : []);

  async function lookup() {
    if (!enabled || busy) return;
    candidates = [];
    busy = true;
    error = '';
    notice = '';
    selected = null;
    try {
      candidates = await api.metadataLookup(game.id, query);
      if (candidates.length === 0)
        notice = 'No matches found. Try a different title.';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Lookup failed';
    } finally {
      busy = false;
    }
  }
  async function confirmMatch() {
    if (!selected) return;
    busy = true;
    error = '';
    try {
      const updated = await api.metadataApply(game.id, selected);
      onapplied(updated);
      notice =
        'Match confirmed. Missing values were filled; manual edits were preserved.';
      selected = null;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Apply failed';
    } finally {
      busy = false;
    }
  }
</script>

<Modal bind:open title="Find metadata" returnFocus={returnFocus ?? undefined}>
  <p class="muted">
    Search sends the title to Wikidata once. Confirming a match fills only
    missing values — manual edits are preserved.
  </p>
  {#if !settingsLoaded}<p class="muted">Checking metadata settings…</p>
  {:else if !enabled}
    <p role="status">
      Metadata lookup is off. Choose Wikidata in Settings to enable it.
    </p>
  {:else}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    {#if notice}<p role="status">{notice}</p>{/if}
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
      <button type="submit" disabled={busy || !query.trim()}>
        {busy ? 'Searching…' : 'Search'}
      </button>
    </form>
    {#if candidates.length && !selected}
      <div class="cover-grid" role="list" aria-label="Metadata matches">
        {#each candidates as c (c.external_id ?? c.title)}
          <div role="listitem">
            <GameCard
              title={c.title ?? '(no title)'}
              year={c.year}
              coverUrl={c.cover_url}
              rating={c.rating}
              voteCount={c.vote_count}
              ariaLabel={`Preview match ${c.title ?? ''}`}
              onclick={() => {
                selected = c;
                error = '';
              }}
            />
            <p class="muted">
              {c.description ?? c.source}{c.external_id
                ? ` · ${c.external_id}`
                : ''}
            </p>
          </div>
        {/each}
      </div>
    {/if}
    {#if selected && preview}
      <section class="panel" aria-labelledby="meta-preview-h">
        <h3 id="meta-preview-h">Preview: {selected.title ?? ''}</h3>
        {#if preview.cover_url && isSafeArtworkURL(preview.cover_url)}<img
            class="preview-cover"
            src={preview.cover_url}
            alt=""
          />{/if}
        <dl class="preview-fields">
          {#each METADATA_FIELDS as field (field)}
            {#if fieldValue(preview, field)}<dt>{field}</dt>
              <dd>
                {fieldValue(preview, field)}
                {#if fills.includes(field)}<span class="badge">New</span>{/if}
              </dd>{/if}
          {/each}
        </dl>
        <p class="muted">
          {fills.length
            ? `Confirming will fill: ${fills.join(', ')}.`
            : 'All candidate values are already present — confirming changes nothing.'}
        </p>
        <div class="actions">
          <button
            type="button"
            class="primary"
            onclick={confirmMatch}
            disabled={busy}
          >
            {busy ? 'Confirming…' : 'Confirm match'}
          </button>
          <button type="button" onclick={() => (selected = null)}>
            Back to results
          </button>
        </div>
      </section>
    {/if}
  {/if}
</Modal>
