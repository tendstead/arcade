<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import {
    OS_PLATFORMS,
    RESULTS,
    RUNNERS,
    platformLabel,
    type GuideMethod,
    type Report
  } from '../lib/types';
  let {
    distId,
    distLabel,
    methods = [],
    methodId,
    onclose,
    oncreated
  }: {
    distId: string;
    distLabel: string;
    methods?: GuideMethod[];
    methodId?: string;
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
  let selectedMethod = $state(
    untrack(() => methodId ?? methods[0]?.id ?? 'default')
  );
  let os = $state('linux');
  let runner = $state('native');
  let version = $state('');
  let result = $state('untested');
  let testedOn = $state(new Date().toISOString().slice(0, 10));
  let notes = $state('');
  let error = $state('');
  let submitting = $state(false);
  $effect(() => {
    if (open)
      requestAnimationFrame(() =>
        (
          document.querySelector('dialog[open] select') as HTMLElement | null
        )?.focus()
      );
  });
  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (submitting) return;
    submitting = true;
    error = '';
    try {
      const r = await api.addReport(distId, {
        method_id: selectedMethod,
        platform: os,
        runner,
        runtime: version,
        result,
        notes,
        tested_on: testedOn
          ? new Date(`${testedOn}T12:00:00`).toISOString()
          : new Date().toISOString()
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
  <p class="muted">Record how you tested {distLabel}.</p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <form onsubmit={create}>
    {#if methods.length}
      <label>
        Method
        <select aria-label="Method" bind:value={selectedMethod}>
          {#each methods as m (m.id)}<option value={m.id}>
              {m.name}
            </option>{/each}
        </select>
      </label>
    {/if}
    <label>
      Operating system
      <select aria-label="Operating system" bind:value={os}>
        {#each OS_PLATFORMS as p (p)}<option value={p}>
            {platformLabel(p)}
          </option>{/each}
      </select>
    </label>
    <label>
      Runner
      <select aria-label="Runner" bind:value={runner}>
        {#each RUNNERS as r (r)}<option value={r}>
            {platformLabel(r)}
          </option>{/each}
      </select>
    </label>
    <label>
      Runtime version <input
        bind:value={version}
        placeholder="Wine 9.0"
        aria-label="Runtime version"
      />
    </label>
    <label>
      Result
      <select aria-label="Result" bind:value={result}>
        {#each RESULTS as r (r)}<option value={r}>{r}</option>{/each}
      </select>
    </label>
    <label>
      Test date <input
        type="date"
        bind:value={testedOn}
        aria-label="Test date"
      />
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
