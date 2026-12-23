<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import { type Game } from '../lib/types';
  import type { Syncer } from '../lib/sync';

  let {
    game,
    syncer,
    onclose,
    oncreated
  }: {
    game: Game | null;
    syncer: Syncer;
    onclose: () => void;
    oncreated: (g: Game) => void;
  } = $props();
  const initial = untrack(() => {
    if (!game) return null;
    const draft = syncer.restoreDraft<Partial<Game>>('game:' + game.id);
    return draft ? { ...game, ...draft } : game;
  });
  const isEdit = !!initial;
  const returnFocus =
    typeof document !== 'undefined'
      ? (document.activeElement as HTMLElement | null)
      : null;
  let open = $state(true);
  let wasOpen = true;
  $effect(() => {
    if (!open && wasOpen) {
      wasOpen = false;
      onclose();
    }
  });
  let title = $state(initial?.title ?? '');
  let year = $state(initial?.year?.toString() ?? '');
  let developer = $state(initial?.developer ?? '');
  let publisher = $state(initial?.publisher ?? '');
  let genre = $state(initial?.genre ?? '');
  let description = $state(initial?.description ?? '');
  let tags = $state((initial?.tags ?? []).join(', '));
  let error = $state('');
  let submitting = $state(false);
  $effect(() => {
    if (open)
      requestAnimationFrame(() =>
        document.querySelector<HTMLInputElement>('dialog[open] input')?.focus()
      );
  });
  function payload() {
    return {
      updated_at: initial?.updated_at,
      title,
      developer,
      publisher,
      genre,
      description,
      tags: tags
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
      year: year ? Number(year) : undefined,
      cover_url: initial?.cover_url,
      rating: initial?.rating,
      vote_count: initial?.vote_count
    };
  }
  function schedule() {
    if (!isEdit) return;
    error = '';
    syncer.schedule(`game:${initial!.id}`, payload(), (p) =>
      api.updateGame(initial!.id, p as Partial<Game>)
    );
  }
  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (isEdit) return;
    if (submitting) return;
    submitting = true;
    error = '';
    try {
      const created = await api.createGame(payload());
      oncreated(created);
      open = false;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Create failed';
    } finally {
      submitting = false;
    }
  }
</script>

<Modal
  bind:open
  title={isEdit ? 'Edit game' : 'Add game'}
  returnFocus={returnFocus ?? undefined}
>
  {#if isEdit}<p class="muted">Changes sync automatically.</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <form class="editor" onsubmit={create} oninput={schedule}>
    <label>Title * <input required bind:value={title} /></label>
    <label>
      Year <input type="number" min="1950" max="2100" bind:value={year} />
    </label>
    <label>Developer <input bind:value={developer} /></label>
    <label>Publisher <input bind:value={publisher} /></label>
    <label>Genre <input bind:value={genre} /></label>
    <label>
      Description <textarea rows="3" bind:value={description}></textarea>
    </label>
    <label>Tags (comma-separated) <input bind:value={tags} /></label>
    <div class="actions">
      {#if isEdit}<button type="button" onclick={() => (open = false)}>
          Done
        </button>
      {:else}<button type="submit" class="primary" disabled={submitting}>
          {submitting ? 'Creating…' : 'Create game'}
        </button>
        <button type="button" onclick={() => (open = false)}>
          Cancel
        </button>{/if}
    </div>
  </form>
</Modal>
