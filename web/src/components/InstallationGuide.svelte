<script lang="ts">
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import {
    allMethods,
    formatObservedSize,
    isSafeGuideURL,
    kindLabel,
    methodSteps,
    normalizeKnownIssues,
    roleLabel,
    type Distribution,
    type GuideMethod
  } from '../lib/types';
  import type { Syncer } from '../lib/sync';

  let {
    distributions,
    syncer,
    onProgress,
    onAddReport
  }: {
    distributions: Distribution[];
    syncer: Syncer;
    onProgress: (id: string, method: string, done: boolean[]) => void;
    onAddReport?: (distId: string, methodId?: string) => void;
  } = $props();

  interface ProgressPayload {
    method_id: string;
    guide_revision: string;
    done: boolean[];
  }

  let selectedDistId = $state(untrack(() => distributions[0]?.id ?? ''));
  let selectedMethodId = $state('default');
  let done = $state<boolean[]>([]);
  let loadedKey = '';

  const dist = $derived(
    distributions.find((d) => d.id === selectedDistId) ?? distributions[0]
  );
  const methods = $derived<GuideMethod[]>(dist ? allMethods(dist) : []);
  const method = $derived(
    methods.find((m) => m.id === selectedMethodId) ?? methods[0]
  );
  const installSteps = $derived(method?.checklist ?? []);
  const runSteps = $derived(method?.run_steps ?? []);
  const steps = $derived(method ? methodSteps(method) : []);
  const doneCount = $derived(done.filter(Boolean).length);
  const percent = $derived(
    steps.length ? Math.round((doneCount / steps.length) * 100) : 0
  );
  const issues = $derived(normalizeKnownIssues(method?.known_issues));

  function loadDone() {
    if (!dist || !method) return;
    const key = `progress:${dist.id}:${method.id}`;
    const draft = syncer.restoreDraft<ProgressPayload>(key);
    const base =
      (draft?.guide_revision === dist.guide_revision
        ? draft?.done
        : undefined) ??
      dist.progress?.[method.id] ??
      [];
    done = steps.map((_, i) => !!base[i]);
    loadedKey = key;
  }
  $effect(() => {
    void selectedDistId;
    void selectedMethodId;
    void dist;
    void method;
    const key = dist && method ? `progress:${dist.id}:${method.id}` : '';
    if (key && key !== loadedKey) loadDone();
  });
  function onDistChange(id: string) {
    selectedDistId = id;
    selectedMethodId = 'default';
  }
  function toggle(index: number) {
    if (!dist || !method) return;
    const next = steps.map((_, i) => !!done[i]);
    next[index] = !next[index];
    persist(next);
  }
  function persist(next: boolean[]) {
    if (!dist || !method) return;
    const id = dist.id;
    onProgress(id, method.id, next);
    done = next;
    syncer.schedule(
      `progress:${dist.id}:${method.id}`,
      {
        method_id: method.id,
        guide_revision: dist.guide_revision ?? '',
        done: next
      } satisfies ProgressPayload,
      (p) => api.saveProgress(id, p as ProgressPayload)
    );
  }
  function resetProgress() {
    if (!dist || !method) return;
    const next = steps.map(() => false);
    persist(next);
  }
</script>

{#if !dist}
  <div class="empty"><p>No distributions yet.</p></div>
{:else}
  <div class="guide-layout">
    <div class="guide-selectors">
      <label>
        Distribution
        <select
          aria-label="Distribution"
          value={dist.id}
          onchange={(e) => onDistChange(e.currentTarget.value)}
        >
          {#each distributions as d (d.id)}<option value={d.id}>
              {d.label}
            </option>{/each}
        </select>
      </label>
      <label>
        Method
        <select aria-label="Installation method" bind:value={selectedMethodId}>
          {#each methods as m (m.id)}<option value={m.id}>
              {m.name}
            </option>{/each}
        </select>
      </label>
    </div>

    <section class="panel guide-panel" aria-label={`Guide for ${dist.label}`}>
      <h3>
        {dist.label}
        <span class="badge">{kindLabel(dist.kind)}</span>
        <span class="badge">{roleLabel(dist.role)}</span>
      </h3>
      <p class="muted">
        <code>{dist.rel_path}</code> · {formatObservedSize(
          dist.size_bytes,
          dist.partial_bytes
        )}{dist.version ? ` · v${dist.version}` : ''}{(method?.runtime ??
        dist.runtime)
          ? ` · ${method?.runtime ?? dist.runtime}`
          : ''}
      </p>
      {#if steps.length}
        <div class="progress-row">
          <progress
            value={doneCount}
            max={steps.length}
            aria-label="Guide progress"
          ></progress>
          <span>{doneCount} of {steps.length} done ({percent}%)</span>
          <button type="button" onclick={resetProgress}>
            Reset my progress
          </button>
        </div>
      {/if}
      {#if installSteps.length}
        <fieldset class="guide">
          <legend>Install steps</legend>
          <ol class="guide-steps">
            {#each installSteps as step, i (i)}<li>
                <label class="check">
                  <input
                    type="checkbox"
                    checked={!!done[i]}
                    onchange={() => toggle(i)}
                  />
                  <span>{step}</span>
                </label>
              </li>{/each}
          </ol>
        </fieldset>
      {/if}
      {#if runSteps.length}
        <fieldset class="guide">
          <legend>Run steps</legend>
          <ol class="guide-steps" start={installSteps.length + 1}>
            {#each runSteps as step, j (j)}<li>
                <label class="check">
                  <input
                    type="checkbox"
                    checked={!!done[installSteps.length + j]}
                    onchange={() => toggle(installSteps.length + j)}
                  />
                  <span>{step}</span>
                </label>
              </li>{/each}
          </ol>
        </fieldset>
      {/if}
      {#if !steps.length}<p class="muted">
          No steps recorded for this method yet.
        </p>{/if}
      {#if issues.length}<div>
          <strong>Known issues</strong>
          <ul>
            {#each issues as issue, i (i)}<li>{issue}</li>{/each}
          </ul>
        </div>{/if}
      {#if dist.compatibility_notes}<p>
          <strong>Compatibility:</strong>
          {dist.compatibility_notes}
        </p>{/if}
      {#if dist.patch_notes}<p>
          <strong>Patch:</strong>
          {dist.patch_notes}
        </p>{/if}
      {#if dist.mod_notes}<p><strong>Mods:</strong> {dist.mod_notes}</p>{/if}
      {#if dist.links?.length}<ul class="links">
          {#each dist.links as l, i (i)}{#if isSafeGuideURL(l.url)}<li>
                <a href={l.url} target="_blank" rel="noopener noreferrer">
                  {l.label} ↗
                </a>
              </li>{/if}{/each}
        </ul>{/if}
      {#if dist.notes}<p>{dist.notes}</p>{/if}
      <div class="actions">
        <a
          class="btn"
          href={api.guideUrl(dist.id, method?.id ?? 'default')}
          download
        >
          Download plain-text guide
        </a>
        {#if onAddReport}<button
            type="button"
            onclick={() => onAddReport(dist.id, method?.id)}
          >
            Add compatibility report
          </button>{/if}
      </div>
      <p class="muted small">
        Progress is personal to your account. The plain-text guide is for
        reading only — never run downloaded files automatically.
      </p>
    </section>
  </div>
{/if}
