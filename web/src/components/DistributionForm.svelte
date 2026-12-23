<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import {
    formatObservedSize,
    isSafeGuideURL,
    isSafeRelPath,
    isSafeWebURL,
    KINDS,
    type Distribution,
    type DistributionRole,
    type GuideLink,
    type GuideMethod,
    type WebBuild
  } from '../lib/types';
  import type { Syncer } from '../lib/sync';

  let {
    dist,
    gameId,
    syncer,
    webGamesEnabled = false,
    onclose,
    oncreated
  }: {
    dist: Distribution | null;
    gameId: string;
    syncer: Syncer;
    webGamesEnabled?: boolean;
    onclose: () => void;
    oncreated: (d: Distribution) => void;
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
  // Initialize one editing draft per dialog without overwriting user input on refresh.
  const initial = untrack(() => {
    if (!dist) return null;
    const draft = syncer.restoreDraft<Partial<Distribution>>('dist:' + dist.id);
    return draft ? { ...dist, ...draft } : dist;
  });
  const isEdit = !!initial;
  let label = $state(initial?.label ?? '');
  let kind = $state(initial?.kind ?? 'unknown');
  let relPath = $state(initial?.rel_path ?? '');
  let version = $state(initial?.version ?? '');
  let patchNotes = $state(initial?.patch_notes ?? '');
  let modNotes = $state(initial?.mod_notes ?? '');
  let role = $state<DistributionRole>(initial?.role ?? 'base');
  let methodName = $state(initial?.method_name ?? '');
  let runSteps = $state((initial?.run_steps ?? []).join('\n'));
  let checklist = $state((initial?.checklist ?? []).join('\n'));
  let runtime = $state(initial?.runtime ?? '');
  interface MethodDraft extends GuideMethod {
    checklistText: string;
    runStepsText: string;
    knownIssuesText: string;
  }
  function toDraft(m: GuideMethod): MethodDraft {
    return {
      ...m,
      checklistText: (m.checklist ?? []).join('\n'),
      runStepsText: (m.run_steps ?? []).join('\n'),
      knownIssuesText: Array.isArray(m.known_issues)
        ? m.known_issues.join('\n')
        : (m.known_issues ?? '')
    };
  }
  let altMethods = $state<MethodDraft[]>((initial?.methods ?? []).map(toDraft));
  function newMethodId(): string {
    return typeof crypto !== 'undefined' && 'randomUUID' in crypto
      ? crypto.randomUUID()
      : `method-${Date.now()}-${Math.random().toString(36).slice(2)}`;
  }
  function addMethod() {
    altMethods = [
      ...altMethods,
      {
        id: newMethodId(),
        name: '',
        checklistText: '',
        runStepsText: '',
        knownIssuesText: ''
      }
    ];
  }
  function removeMethod(index: number) {
    altMethods = altMethods.filter((_, i) => i !== index);
    schedule();
  }
  function lines(text: string): string[] {
    return text
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean);
  }
  let knownIssues = $state(initial?.known_issues ?? '');
  let compatNotes = $state(initial?.compatibility_notes ?? '');
  let linksText = $state(
    (initial?.links ?? []).map((l) => `${l.label} | ${l.url}`).join('\n')
  );
  let notes = $state(initial?.notes ?? '');
  let webUrl = $state(initial?.web_url ?? '');
  let webBuildId = $state(initial?.web_build_id ?? '');
  let builds = $state<WebBuild[]>([]);
  $effect(() => {
    if (!webGamesEnabled) return;
    api
      .listWebBuilds()
      .then((b) => (builds = b))
      .catch(() => (builds = []));
  });
  let error = $state('');
  let submitting = $state(false);

  function parseLinks(): GuideLink[] {
    return linksText
      .split('\n')
      .map((s) => s.trim())
      .filter(Boolean)
      .map((line) => {
        const [l, u] = line.split('|').map((x) => x.trim());
        return { label: l ?? '', url: u ?? '' };
      });
  }
  function payload(): Partial<Distribution> {
    return {
      updated_at: initial?.updated_at,
      label,
      kind,
      rel_path: relPath,
      source_id: initial?.source_id,
      role,
      method_name: methodName || undefined,
      run_steps: lines(runSteps),
      methods: altMethods
        .filter(
          (m) =>
            m.name.trim() ||
            m.runtime?.trim() ||
            m.checklistText.trim() ||
            m.runStepsText.trim() ||
            m.knownIssuesText.trim()
        )
        .map((m) => ({
          id: m.id,
          name: m.name.trim(),
          runtime: m.runtime || undefined,
          checklist: lines(m.checklistText),
          run_steps: lines(m.runStepsText),
          known_issues: m.knownIssuesText.trim() || undefined
        })),
      version,
      patch_notes: patchNotes,
      mod_notes: modNotes,
      checklist: checklist
        .split('\n')
        .map((s) => s.trim())
        .filter(Boolean),
      runtime,
      known_issues: knownIssues,
      compatibility_notes: compatNotes,
      links: parseLinks(),
      notes,
      web_url: webGamesEnabled
        ? webUrl || undefined
        : initial?.web_url || undefined,
      web_build_id: webGamesEnabled
        ? webBuildId || undefined
        : initial?.web_build_id || undefined
      // Size is server-observed (including partial lower bounds) and is
      // never entered by hand, on creation or on edit.
    };
  }
  function validate(): boolean {
    if (!isSafeRelPath(relPath)) {
      error =
        'Path must be a safe relative path (no .., absolute paths, or backslashes).';
      return false;
    }
    for (const m of altMethods)
      if (
        (m.name.trim() ||
          m.runtime?.trim() ||
          m.checklistText.trim() ||
          m.runStepsText.trim() ||
          m.knownIssuesText.trim()) &&
        !m.name.trim()
      ) {
        error = 'Alternative methods need a name.';
        return false;
      }
    for (const l of parseLinks())
      if (!l.label || !isSafeGuideURL(l.url)) {
        error =
          'Guide links need a label and a safe http(s) URL (no credentials).';
        return false;
      }
    if (webUrl && !isSafeWebURL(webUrl)) {
      error = 'Web links must be https URLs without credentials.';
      return false;
    }
    return true;
  }
  function schedule() {
    if (!isEdit || !validate()) return;
    error = '';
    syncer.schedule(`dist:${initial!.id}`, payload(), (p) =>
      api.updateDistribution(initial!.id, p as Partial<Distribution>)
    );
  }
  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (isEdit) return;
    if (submitting || !validate()) return;
    submitting = true;
    error = '';
    try {
      const created = await api.addDistribution(gameId, payload());
      oncreated(created);
      open = false;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Create failed';
    } finally {
      submitting = false;
    }
  }
  $effect(() => {
    if (open)
      requestAnimationFrame(() =>
        document.querySelector<HTMLInputElement>('dialog[open] input')?.focus()
      );
  });
</script>

<Modal
  bind:open
  title={isEdit ? 'Edit distribution' : 'Add distribution'}
  returnFocus={returnFocus ?? undefined}
>
  {#if isEdit}<p class="muted">Guide edits sync automatically.</p>{/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <form class="editor" onsubmit={create} oninput={schedule}>
    <label>
      Label * <input required bind:value={label} />
    </label>
    <label>
      Kind <select bind:value={kind}>
        {#each KINDS as [v, l] (v)}<option value={v}>{l}</option>{/each}
      </select>
    </label>
    <label>
      Relative path * <input
        required
        readonly={isEdit}
        bind:value={relPath}
        placeholder="Library/Game/setup.exe"
      />
    </label>
    <p class="muted">
      {#if initial?.source_id}{formatObservedSize(
          initial.size_bytes,
          initial.partial_bytes
        )}{:else}Use Inventory to associate files and measure their size.{/if}
    </p>
    <label>
      Release role
      <select bind:value={role} aria-label="Release role">
        <option value="base">Base game</option>
        <option value="expansion">Expansion</option>
        <option value="patch">Patch</option>
        <option value="mod">Mod</option>
      </select>
    </label>
    <label>
      Version / patch <input bind:value={version} />
    </label>
    <label>
      Patch notes <textarea rows="2" bind:value={patchNotes}></textarea>
    </label>
    <label>
      Mod notes <textarea rows="2" bind:value={modNotes}></textarea>
    </label>
    <fieldset>
      <legend>Install / run guide</legend>
      <label>
        Default method name <input
          bind:value={methodName}
          placeholder="Default method"
        />
      </label>
      <label>
        Install steps (one per line, in order) <textarea
          rows="4"
          bind:value={checklist}></textarea>
      </label>
      <label>
        Run steps (one per line, in order) <textarea
          rows="3"
          bind:value={runSteps}></textarea>
      </label>
      <label>
        Runtime <input bind:value={runtime} placeholder="Wine 9.0" />
      </label>
      <label>
        Known issues <textarea rows="2" bind:value={knownIssues}></textarea>
      </label>
      <label>
        Compatibility notes <textarea rows="2" bind:value={compatNotes}
        ></textarea>
      </label>
      <label>
        Links (one per line: Label | https://…) <textarea
          rows="2"
          bind:value={linksText}></textarea>
      </label>
    </fieldset>
    <fieldset>
      <legend>Alternative methods</legend>
      {#each altMethods as m, i (m.id)}
        <div class="method-editor">
          <label>
            Method name <input bind:value={m.name} placeholder="e.g. DOSBox" />
          </label>
          <label>
            Runtime <input bind:value={m.runtime} placeholder="DOSBox 0.74" />
          </label>
          <label>
            Install steps (one per line) <textarea
              rows="3"
              bind:value={m.checklistText}></textarea>
          </label>
          <label>
            Run steps (one per line) <textarea
              rows="3"
              bind:value={m.runStepsText}></textarea>
          </label>
          <label>
            Known issues (one per line) <textarea
              rows="2"
              bind:value={m.knownIssuesText}></textarea>
          </label>
          <button type="button" onclick={() => removeMethod(i)}>
            Remove method
          </button>
        </div>
      {/each}
      <button type="button" onclick={addMethod}>Add alternative method</button>
    </fieldset>
    {#if webGamesEnabled}<fieldset>
        <legend>Web platform</legend>
        <label>
          External HTTPS game link (opens in a new tab; not local/offline) <input
            bind:value={webUrl}
            placeholder="https://example.test/game"
          />
        </label>
        <label>
          Local web build (operator-configured only) <select
            bind:value={webBuildId}
            aria-label="Local web build"
          >
            <option value="">None</option>
            {#each builds as b (b.id)}<option value={b.id}>
                {b.name}
              </option>{/each}
          </select>
        </label>
        {#if builds.length === 0}<p class="muted">
            No local web builds are configured on this server.
          </p>{/if}
      </fieldset>{/if}
    <label>
      Notes <textarea rows="2" bind:value={notes}></textarea>
    </label>
    <div class="actions">
      {#if isEdit}<button type="button" onclick={() => (open = false)}>
          Done
        </button>
      {:else}<button type="submit" class="primary" disabled={submitting}>
          {submitting ? 'Adding…' : 'Add distribution'}
        </button><button type="button" onclick={() => (open = false)}>
          Cancel
        </button>{/if}
    </div>
  </form>
</Modal>
