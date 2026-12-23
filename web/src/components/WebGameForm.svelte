<script lang="ts">
  import { SvelteSet } from 'svelte/reactivity';
  import { Modal } from '@tendstead/ui';
  import { untrack } from 'svelte';
  import { api } from '../lib/api';
  import {
    isSafeWebURL,
    type Collection,
    type WebBuild,
    type WebGame
  } from '../lib/types';
  import {
    accountOriginsNote,
    BROWSER_STORAGE_WARNING,
    EXTERNAL_SAVES_NOTE,
    hostnameOf,
    LEGACY_COMPATIBILITY_NOTE,
    LEGACY_NOTE_MAX_LENGTH,
    LEGACY_RUNTIME_OPTIONS,
    manualSavesNote,
    normalizeChecks,
    openPlayTab,
    resolveLegacyFields,
    SAVE_OPTIONS,
    validateWebGameDraft,
    WEB_GAME_CHECK_LABELS,
    WEB_GAME_CHECKS,
    type PlayTab
  } from '../lib/webgames';
  import { hostingRequirementRows, webBuildWarnings } from '../lib/webbuild';

  let {
    entry,
    builds,
    collections,
    initialKind = 'external',
    onclose,
    onSaved
  }: {
    entry: WebGame | null;
    builds: WebBuild[];
    collections: Collection[];
    initialKind?: 'build' | 'external';
    onclose: () => void;
    onSaved: (g: WebGame) => void;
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
  const isEdit = $derived(!!entry);
  let kind = $state<'build' | 'external'>(
    untrack(() => (entry?.build_id ? 'build' : initialKind))
  );
  let title = $state(untrack(() => entry?.title ?? ''));
  let description = $state(untrack(() => entry?.description ?? ''));
  let controls = $state(untrack(() => entry?.controls ?? ''));
  let saves = $state(untrack(() => entry?.saves ?? ''));
  let buildId = $state(untrack(() => entry?.build_id ?? ''));
  let url = $state(untrack(() => entry?.url ?? ''));
  let selectedCollections = $state<Set<string>>(
    untrack(() => new SvelteSet(entry?.collections ?? []))
  );
  let checks = $state<Record<string, boolean>>(
    untrack(() => ({ ...(entry?.checks ?? {}) }))
  );
  let legacyRuntime = $state(untrack(() => entry?.legacy_runtime ?? ''));
  let compatibilityNotes = $state(
    untrack(() => entry?.compatibility_notes ?? '')
  );
  let saveLimitations = $state(untrack(() => entry?.save_limitations ?? ''));
  const selectedBuild = $derived(builds.find((b) => b.id === buildId) ?? null);
  let error = $state('');
  let submitting = $state(false);
  let previewing = $state(false);

  function toggleCollection(id: string, on: boolean) {
    const next = new SvelteSet(selectedCollections);
    if (on) next.add(id);
    else next.delete(id);
    selectedCollections = next;
  }
  // manual_saves / account_origins are server-computed and never sent by the form.
  // Legacy fields are resolved on submit: switching away from a hosted
  // legacy build (external link or no runtime) clears all three.
  function draft(): WebGame {
    const legacy = resolveLegacyFields({
      build_id: kind === 'build' ? buildId : '',
      url: kind === 'external' ? url.trim() : '',
      legacy_runtime: legacyRuntime,
      compatibility_notes: compatibilityNotes,
      save_limitations: saveLimitations
    });
    return {
      id: entry?.id ?? '',
      title: title.trim(),
      description: description.trim(),
      controls: controls.trim(),
      saves,
      checks: normalizeChecks(checks),
      build_id: kind === 'build' ? buildId : '',
      url: kind === 'external' ? url.trim() : '',
      collections: [...selectedCollections],
      ...legacy,
      published: entry?.published ?? false,
      updated_at: entry?.updated_at ?? ''
    };
  }
  async function submit(ev: SubmitEvent) {
    ev.preventDefault();
    if (submitting) return;
    const invalid = validateWebGameDraft(draft());
    if (invalid) {
      error = invalid;
      return;
    }
    submitting = true;
    error = '';
    try {
      const saved = isEdit
        ? await api.updateWebGame(entry!.id, draft())
        : await api.createWebGame(draft());
      onSaved(saved);
      open = false;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Save failed';
    } finally {
      submitting = false;
    }
  }
  async function previewBuild() {
    if (!entry || !entry.build_id) return;
    previewing = true;
    const res = await openPlayTab({
      openWindow: () =>
        window.open('about:blank', '_blank') as unknown as PlayTab | null,
      play: () => api.playWebGame(entry!.id)
    });
    if (!res.ok) error = res.error;
    previewing = false;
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
  title={isEdit ? 'Edit web game' : 'Add web game'}
  returnFocus={returnFocus ?? undefined}
>
  <p class="muted">
    {isEdit
      ? 'Draft editor. Apply changes to save; publication is a separate action on the Web Games list. Editing a published entry returns it to draft.'
      : 'New entries are always drafts. Publish them separately from the Web Games list.'}
  </p>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <form class="editor" onsubmit={submit}>
    <fieldset>
      <legend>Kind</legend>
      <label class="check">
        <input
          type="radio"
          name="webgame-kind"
          value="build"
          bind:group={kind}
        />
        Standalone hosted game (build from a dedicated read-only source)
      </label>
      <label class="check">
        <input
          type="radio"
          name="webgame-kind"
          value="external"
          bind:group={kind}
        />
        External website (direct HTTPS link only, never embedded)
      </label>
    </fieldset>
    <label>
      Title * <input required bind:value={title} aria-label="Title" />
    </label>
    {#if kind === 'build'}
      <label>
        Hosted build
        <select bind:value={buildId} aria-label="Hosted build">
          <option value="">Choose a build…</option>
          {#each builds as b (b.id)}<option value={b.id}>
              {b.name}
            </option>{/each}
        </select>
      </label>
      {#if builds.length === 0}<p class="muted">
          No hosted builds are configured on this server yet.
        </p>{/if}
      {#if selectedBuild}
        <section class="panel" aria-label="Hosting requirements">
          <h3>Hosting requirements</h3>
          <dl class="preview-fields">
            {#each hostingRequirementRows(selectedBuild) as row (row.label)}
              <dt>{row.label}</dt>
              <dd>{row.value}</dd>
            {/each}
          </dl>
          {#if webBuildWarnings(selectedBuild).length > 0}
            <h4>Server-reported packaging warnings</h4>
            <ul>
              {#each webBuildWarnings(selectedBuild) as warning (warning)}
                <li>{warning}</li>
              {/each}
            </ul>
          {/if}
          <p class="muted">
            These checks inspect filenames. Preview the game on each target
            device before marking features as tested.
          </p>
        </section>
      {/if}
    {:else}
      <label>
        External HTTPS URL <input
          bind:value={url}
          placeholder="https://example.test/game"
          aria-label="External HTTPS URL"
        />
      </label>
      {#if url && isSafeWebURL(url)}<p class="muted">
          Destination: {hostnameOf(url)} — opened in a new tab from the details page
          only.
        </p>{/if}
    {/if}
    <label>
      Description <textarea rows="3" bind:value={description}></textarea>
    </label>
    <label>
      Controls and notes <textarea
        rows="3"
        bind:value={controls}
        placeholder="Keyboard, mouse, touch…"></textarea>
    </label>
    <label>
      Browser save behaviour
      <select bind:value={saves} aria-label="Browser save behaviour">
        {#each SAVE_OPTIONS as o (o.value)}<option value={o.value}>
            {o.label}
          </option>{/each}
      </select>
    </label>
    <p class="muted">
      Static hosting does not back up browser data. State where progress is kept
      before publishing.
    </p>
    {#if kind === 'build'}
      <details class="panel" aria-label="Legacy compatibility">
        <summary>Legacy compatibility (optional)</summary>
        <p class="muted">{LEGACY_COMPATIBILITY_NOTE}</p>
        <label>
          Legacy runtime
          <select bind:value={legacyRuntime} aria-label="Legacy runtime">
            {#each LEGACY_RUNTIME_OPTIONS as o (o.value)}<option
                value={o.value}
              >
                {o.label}
              </option>{/each}
          </select>
        </label>
        <label>
          Compatibility notes
          <textarea
            rows="2"
            maxlength={LEGACY_NOTE_MAX_LENGTH}
            bind:value={compatibilityNotes}
            aria-label="Compatibility notes"
            placeholder="What was tested, and what is known not to work…"
          ></textarea>
        </label>
        <p class="muted">
          {compatibilityNotes.length} / {LEGACY_NOTE_MAX_LENGTH} characters
        </p>
        <label>
          Save limitations
          <textarea
            rows="2"
            maxlength={LEGACY_NOTE_MAX_LENGTH}
            bind:value={saveLimitations}
            aria-label="Save limitations"
            placeholder="How saves behave, or that they do not survive…"
          ></textarea>
        </label>
        <p class="muted">
          {saveLimitations.length} / {LEGACY_NOTE_MAX_LENGTH} characters
        </p>
        <p class="muted">
          Notes are only sent for a hosted build with a legacy runtime selected.
          Switching to an external link or clearing the runtime clears them on
          submit.
        </p>
      </details>
    {/if}
    {#if kind === 'build' && selectedBuild}
      <section class="panel" aria-label="Server-reported save behaviour">
        <h3>Server-reported save behaviour</h3>
        <p class="muted">{manualSavesNote(selectedBuild.manual_saves)}</p>
        <p class="muted">
          {accountOriginsNote(selectedBuild.account_origins)}
        </p>
        <p class="muted">{BROWSER_STORAGE_WARNING}</p>
        <p class="muted">
          These values are computed by the server and cannot be edited here.
        </p>
      </section>
    {:else if kind === 'external'}
      <p class="muted">{EXTERNAL_SAVES_NOTE}</p>
    {/if}
    <fieldset>
      <legend>Allowed collections</legend>
      {#if collections.length === 0}<p class="muted">
          No collections yet. With none selected this entry stays private.
        </p>{:else}
        {#each collections as c (c.id)}
          <label class="check">
            <input
              type="checkbox"
              checked={selectedCollections.has(c.id)}
              onchange={(e) => toggleCollection(c.id, e.currentTarget.checked)}
            />
            {c.name}
          </label>
        {/each}
      {/if}
      <p class="muted">
        No collection selected means private. Administrators always see drafts
        and published entries.
      </p>
    </fieldset>
    <fieldset>
      <legend>Compatibility checklist</legend>
      {#each WEB_GAME_CHECKS as key (key)}
        <label class="check">
          <input
            type="checkbox"
            bind:checked={checks[key]}
            aria-label={WEB_GAME_CHECK_LABELS[key]}
          />
          {WEB_GAME_CHECK_LABELS[key]}
        </label>
      {/each}
      <p class="muted">
        Leave untested items unchecked — they stay unknown, not failed.
      </p>
    </fieldset>
    <section class="panel" aria-label="Draft preview">
      <h3>Preview</h3>
      <p><strong>{title || 'Untitled'}</strong></p>
      <p class="muted">
        {kind === 'build'
          ? 'Hosted build'
          : url && isSafeWebURL(url)
            ? `External website · ${hostnameOf(url)}`
            : 'External website'}
        · {selectedCollections.size === 0
          ? 'Private'
          : `${selectedCollections.size} collection(s)`}
        · {Object.values(checks).filter(Boolean).length} check(s) passed
      </p>
      {#if description}<p>{description}</p>{/if}
      {#if controls}<p>{controls}</p>{/if}
      {#if isEdit && kind === 'build' && entry?.build_id}
        <button type="button" onclick={previewBuild} disabled={previewing}>
          {previewing ? 'Opening…' : 'Preview in new tab'}
        </button>
        <p class="muted">
          Preview opens the hosted build in a new tab via the server. Unsaved
          edits are not previewed.
        </p>
      {/if}
    </section>
    <div class="actions">
      {#if isEdit}<button type="submit" class="primary" disabled={submitting}>
          {submitting ? 'Applying…' : 'Apply changes'}
        </button>
      {:else}<button type="submit" class="primary" disabled={submitting}>
          {submitting ? 'Creating…' : 'Create draft'}
        </button>{/if}
      <button type="button" onclick={() => (open = false)}>Cancel</button>
    </div>
  </form>
</Modal>
