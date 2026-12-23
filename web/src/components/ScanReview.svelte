<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { api } from '../lib/api';
  import {
    availabilityLabel,
    formatObservedSize,
    kindLabel,
    type Candidate,
    type Game,
    type InventoryRow
  } from '../lib/types';

  let {
    sourceId,
    sourceName,
    games,
    requestId,
    topLevel = false,
    onImported,
    onRefresh
  }: {
    sourceId: string;
    sourceName?: string;
    games: Game[];
    /** Increment to start a fresh explicit scan. */
    requestId: number;
    /** Shallow review: immediate children only, no availability refresh. */
    topLevel?: boolean;
    onImported?: () => void;
    /** Called after each page and after errors so Inventory can refresh. */
    onRefresh?: () => void;
  } = $props();

  let items = $state<Candidate[]>([]);
  let start = $state(0);
  const pageSize = 20;
  let cursor = $state<string | undefined>(undefined);
  let done = $state(false);
  let started = $state(false);
  let loading = $state(false);
  let error = $state('');
  let notice = $state('');
  let importGame = $state<Record<string, string>>({});
  let importTitle = $state<Record<string, string>>({});
  let importing = $state('');
  let stale = $state(false);
  let comparing = $state('');
  let compareError = $state('');
  let matches = $state<{ relPath: string; rows: InventoryRow[] } | null>(null);
  let selectedId = $state('');
  let confirmOpen = $state(false);
  let relinking = $state(false);
  let confirmFocus = $state<HTMLElement | null>(null);

  const selectedRow = $derived(
    matches?.rows.find((r) => r.id === selectedId) ?? null
  );
  const compareCandidate = $derived.by(() => {
    const m = matches;
    return m ? (items.find((c) => c.rel_path === m.relPath) ?? null) : null;
  });

  async function fetchPage(nextCursor?: string) {
    loading = true;
    error = '';
    try {
      const page = await api.reviewSource(sourceId, nextCursor, topLevel);
      start = items.length;
      matches = null;
      selectedId = '';
      const seen = new Set(items.map((c) => c.rel_path));
      items = [...items, ...page.items.filter((c) => !seen.has(c.rel_path))];
      cursor = page.cursor;
      done = !page.cursor;
      started = true;
      onRefresh?.();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Scan failed';
      onRefresh?.();
    } finally {
      loading = false;
    }
  }

  // Start only on an explicit request from the parent's Scan button.
  let lastRequest = 0;
  $effect(() => {
    if (requestId > 0 && requestId !== lastRequest) {
      lastRequest = requestId;
      items = [];
      cursor = undefined;
      done = false;
      started = false;
      matches = null;
      selectedId = '';
      importGame = {};
      importTitle = {};
      notice = '';
      void fetchPage();
    }
  });

  async function importCandidate(c: Candidate) {
    const choice = importGame[c.rel_path] ?? 'new';
    if (choice === 'new' && !(importTitle[c.rel_path] ?? '').trim()) {
      error = `Enter a title for the new game for ${c.rel_path}.`;
      return;
    }
    matches = null;
    selectedId = '';
    importing = c.rel_path;
    error = '';
    try {
      await api.importCandidate(sourceId, {
        rel_path: c.rel_path,
        kind: c.kind,
        ...(choice === 'new'
          ? { title: importTitle[c.rel_path]!.trim() }
          : { game_id: choice })
      });
      items = items.map((x) =>
        x.rel_path === c.rel_path ? { ...x, already_associated: true } : x
      );
      notice = `Associated ${c.rel_path}. Multiple copies and editions are kept.`;
      onImported?.();
      onRefresh?.();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Import failed';
    } finally {
      importing = '';
    }
  }

  async function compare(c: Candidate) {
    comparing = c.rel_path;
    compareError = '';
    error = '';
    notice = '';
    matches = null;
    selectedId = '';
    try {
      const rows = await api.compareSource(sourceId, c.rel_path);
      matches = { relPath: c.rel_path, rows };
      if (rows.length === 0)
        compareError =
          'No sampled matches in other locations. This does not prove the file is new or moved.';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Compare failed';
    } finally {
      comparing = '';
    }
  }

  function openConfirm() {
    if (!selectedRow) return;
    confirmFocus =
      typeof document !== 'undefined'
        ? (document.activeElement as HTMLElement | null)
        : null;
    confirmOpen = true;
  }

  async function relink() {
    if (!matches || !selectedRow) return;
    relinking = true;
    compareError = '';
    try {
      await api.relinkSource(sourceId, {
        rel_path: matches.relPath,
        distribution_id: selectedRow.id,
        updated_at: selectedRow.updated_at
      });
      items = items.map((x) =>
        x.rel_path === matches!.relPath ? { ...x, already_associated: true } : x
      );
      matches = null;
      selectedId = '';
      confirmOpen = false;
      stale = true;
      notice =
        'Catalog entry relinked. Both files are unchanged. Scan again to refresh associations.';
      onImported?.();
      onRefresh?.();
    } catch (e) {
      compareError = e instanceof Error ? e.message : 'Relink failed';
      confirmOpen = false;
    } finally {
      relinking = false;
    }
  }
</script>

<section aria-labelledby="scan-h">
  <h4 id="scan-h">
    Scan results{sourceName ? ` · ${sourceName}` : ''}
  </h4>
  <p class="muted">
    Import to keep another edition. Compare checks small samples for possible
    matches.
  </p>
  {#if topLevel}<p class="muted">
      Showing files and folders directly inside this source. Import a folder to
      estimate its size. Run a full scan to refresh availability.
    </p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if notice}<p role="status">{notice}</p>{/if}
  {#if loading && !started}<p role="status">Scanning…</p>{/if}
  {#if started && items.length === 0 && !loading && !error}
    <p class="muted">No candidates found.</p>
  {/if}
  {#if !stale}<ul class="scan-list">
      {#each items.slice(start, start + pageSize) as c (c.rel_path)}
        <li>
          <div class="scan-head">
            <code>{c.rel_path}</code>
            <span class="badge">{kindLabel(c.kind)}</span>
            {#if c.already_associated}<span class="badge">
                already in catalog
              </span>{/if}
          </div>
          <p class="muted">
            {c.is_dir ? 'Directory' : 'File'} · {formatObservedSize(
              c.size_bytes,
              c.partial_bytes
            )}
          </p>
          {#if !c.already_associated}
            <div class="scan-actions">
              <label>
                Associate with
                <select
                  value={importGame[c.rel_path] ?? 'new'}
                  onchange={(e) =>
                    (importGame[c.rel_path] = e.currentTarget.value)}
                  aria-label="Game for {c.rel_path}"
                >
                  <option value="new">New game…</option>
                  {#each games as g (g.id)}<option value={g.id}>
                      {g.title}
                    </option>{/each}
                </select>
              </label>
              {#if (importGame[c.rel_path] ?? 'new') === 'new'}<label>
                  New game title
                  <input
                    value={importTitle[c.rel_path] ?? ''}
                    oninput={(e) =>
                      (importTitle[c.rel_path] = e.currentTarget.value)}
                    placeholder="New game title"
                    aria-label="New game title for {c.rel_path}"
                  />
                </label>{/if}
              <button
                type="button"
                onclick={() => void importCandidate(c)}
                disabled={!!importing || !!comparing}
              >
                {importing === c.rel_path ? 'Importing…' : 'Import'}
              </button>
              {#if !c.is_dir}<button
                  type="button"
                  onclick={() => void compare(c)}
                  disabled={!!comparing || !!importing}
                  aria-label="Compare {c.rel_path} with other locations"
                >
                  {comparing === c.rel_path ? 'Comparing…' : 'Compare'}
                </button>{/if}
            </div>
          {/if}
          {#if matches?.relPath === c.rel_path}
            <div class="compare-box">
              {#if compareError}<p class="error" role="alert">{compareError}</p>
              {:else if matches.rows.length === 0}<p class="muted">
                  No matches.
                </p>
              {:else}
                <p>
                  <strong>Possible matches</strong> — sampled content only. This may
                  be a copy or a move. Select an entry to review it.
                </p>
                <fieldset>
                  <legend>Choose a catalog entry</legend>
                  {#each matches.rows as row (row.id)}
                    <label class="check">
                      <input
                        type="radio"
                        name="compare-{c.rel_path}"
                        value={row.id}
                        checked={selectedId === row.id}
                        onchange={() => (selectedId = row.id)}
                      />
                      <span>
                        <strong>{row.game_title}</strong> — {#if row.label !== row.rel_path}{row.label}
                          ·{/if}
                        <code>{row.rel_path}</code> · {row.source_name ??
                          row.source_id ??
                          'Unknown source'} · {availabilityLabel(
                          row.availability
                        )} · {row.status} · {formatObservedSize(
                          row.size_bytes,
                          row.partial_bytes
                        )}
                      </span>
                    </label>
                  {/each}
                </fieldset>
                <div class="actions">
                  <button
                    type="button"
                    class="primary"
                    onclick={openConfirm}
                    disabled={!selectedRow}
                  >
                    Review relink…
                  </button>
                  <button
                    type="button"
                    onclick={() => {
                      matches = null;
                      selectedId = '';
                    }}
                  >
                    Cancel
                  </button>
                </div>
              {/if}
            </div>
          {/if}
        </li>
      {/each}
    </ul>
    {#if start > 0}<button
        type="button"
        disabled={loading}
        onclick={() => {
          matches = null;
          start = Math.max(0, start - pageSize);
        }}
      >
        Previous results
      </button>{/if}
    {#if start + pageSize < items.length}<button
        type="button"
        disabled={loading}
        onclick={() => {
          matches = null;
          start += pageSize;
        }}
      >
        Next results
      </button>
    {:else if started && !done}
      <button
        type="button"
        onclick={() => void fetchPage(cursor)}
        disabled={loading}
      >
        {loading ? 'Loading…' : 'Load next page'}
      </button>
    {:else if started && done && items.length > 0}
      <p role="status">Scan complete.</p>
    {/if}
  {/if}
</section>

{#if confirmOpen && selectedRow && compareCandidate}
  <Modal
    bind:open={confirmOpen}
    title="Confirm relink"
    returnFocus={confirmFocus ?? undefined}
  >
    <p>
      <strong>{selectedRow.game_title}</strong> · {selectedRow.label}
    </p>
    <dl class="preview-fields">
      <dt>Old location</dt>
      <dd>
        <code>{selectedRow.rel_path}</code> · {selectedRow.source_name ??
          selectedRow.source_id ??
          'Unknown source'} · {availabilityLabel(selectedRow.availability)} ·
        {formatObservedSize(selectedRow.size_bytes, selectedRow.partial_bytes)}
      </dd>
      <dt>New location</dt>
      <dd>
        <code>{compareCandidate.rel_path}</code> · {sourceName ?? sourceId} · {formatObservedSize(
          compareCandidate.size_bytes,
          compareCandidate.partial_bytes
        )}
      </dd>
    </dl>
    <p>
      Anyone with access to this edition will be able to download the new file.
      Samples can match different files. Verify your choice before relinking.
      Both files stay in place.
    </p>
    {#if compareError}<p class="error" role="alert">{compareError}</p>{/if}
    <div class="actions">
      <button
        type="button"
        class="primary"
        onclick={() => void relink()}
        disabled={relinking}
      >
        {relinking ? 'Relinking…' : 'Relink catalog entry'}
      </button>
      <button type="button" onclick={() => (confirmOpen = false)}>
        Cancel
      </button>
    </div>
  </Modal>
{/if}

<style>
  .scan-list {
    list-style: none;
    padding: 0;
    display: grid;
    gap: 0.75rem;
  }
  .scan-list li {
    border: 1px solid var(--ts-border, #ccc);
    border-radius: 11px;
    padding: 0.75rem;
    display: grid;
    gap: 0.5rem;
    min-width: 0;
  }
  .scan-head {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
  }
  .scan-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: end;
  }
  .scan-actions label {
    flex: 1 1 12rem;
    min-width: 0;
  }
  .compare-box {
    border-top: 1px solid var(--ts-border, #ccc);
    padding-top: 0.5rem;
    display: grid;
    gap: 0.5rem;
  }
  .scan-list,
  .scan-actions select,
  .compare-box,
  .compare-box fieldset,
  .scan-actions input {
    min-width: 0;
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .scan-list p {
    margin: 0;
  }
  .compare-box fieldset {
    display: grid;
    gap: 0.5rem;
  }
</style>
