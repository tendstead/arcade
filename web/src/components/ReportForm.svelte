<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { api } from '../lib/api';
  import { PLATFORMS, RESULTS, platformLabel, type Report } from '../lib/types';
  let {
    distId,
    distLabel,
    onclose,
    oncreated
  }: {
    distId: string;
    distLabel: string;
    onclose: () => void;
    oncreated: (r: Report) => void;
  } = $props();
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
  let platform = $state('wine');
  let runtime = $state('');
  let result = $state('untested');
  let notes = $state('');
  let error = $state('');
  let submitting = $state(false);
  $effect(() => {
    if (open)
      requestAnimationFrame(() =>
        (document.querySelector('dialog select') as HTMLElement | null)?.focus()
      );
  });
  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (submitting) return;
    submitting = true;
    error = '';
    try {
      const r = await api.addReport(distId, {
        platform,
        runtime,
        result,
        notes,
        tested_on: new Date().toISOString()
      });
      oncreated(r);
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
  title="Add compatibility report"
  returnFocus={returnFocus ?? undefined}
>
  <p class="muted">
    Record how you tested {distLabel}.
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <form onsubmit={create}>
    <label>
      Runner <select bind:value={platform}>
        {#each PLATFORMS as p (p)}<option value={p}>
            {platformLabel(p)}
          </option>{/each}
      </select>
    </label>
    <label>
      Runtime / version <input bind:value={runtime} placeholder="Wine 9.0" />
    </label>
    <label>
      Result <select bind:value={result}>
        {#each RESULTS as r (r)}<option value={r}>{r}</option>{/each}
      </select>
    </label>
    <label>Notes <textarea rows="3" bind:value={notes}></textarea></label>
    <div class="actions">
      <button type="submit" class="primary" disabled={submitting}>
        {submitting ? 'Adding…' : 'Add report'}
      </button>
      <button type="button" onclick={() => (open = false)}>Cancel</button>
    </div>
  </form>
</Modal>
