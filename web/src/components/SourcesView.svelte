<script lang="ts">
  import { api } from '../lib/api';
  import {
    formatSize,
    isSafeRelPath,
    kindLabel,
    type Candidate,
    type Game,
    type Root,
    type Source,
    type SourceCapabilities,
    type SshProfile
  } from '../lib/types';
  import SshProfiles from './SshProfiles.svelte';

  let { onImported }: { onImported?: () => void } = $props();
  let roots = $state<Root[]>([]);
  let profiles = $state<SshProfile[]>([]);
  let sources = $state<Source[]>([]);
  let games = $state<Game[]>([]);
  let capabilities = $state<SourceCapabilities | null>(null);
  let error = $state('');
  let notice = $state('');
  let name = $state('');
  let kind = $state<'local' | 'sftp'>('local');
  let rootId = $state('');
  let profileId = $state('');
  let subpath = $state('');
  let submitting = $state(false);
  let scanning = $state('');
  let testingId = $state('');
  let candidates = $state<{ sourceId: string; items: Candidate[] } | null>(
    null
  );
  let importGame = $state<Record<string, string>>({});
  let importTitle = $state<Record<string, string>>({});

  async function load() {
    try {
      const [r, p, s, g] = await Promise.all([
        api.listRoots(),
        api.listProfiles(),
        api.listSources(),
        api.listGames()
      ]);
      roots = r ?? [];
      profiles = p ?? [];
      sources = s ?? [];
      games = g ?? [];
      if (!rootId && roots[0]) rootId = roots[0].id;
      if (!profiles.some((p) => p.id === profileId))
        profileId = profiles[0]?.id ?? '';
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load storage';
    }
  }
  async function loadCapabilities() {
    try {
      capabilities = await api.getSourceCapabilities();
    } catch {
      // Capabilities are advisory here; profile/source loading still reports
      // its own errors. Treat unknown as unmanaged so creation stays hidden.
      capabilities = { managed_ssh: false, demo: false };
    }
  }
  $effect(() => {
    void Promise.all([load(), loadCapabilities()]);
  });

  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (submitting) return;
    if (kind === 'local' && !rootId) {
      error = 'Choose an allowlisted local root.';
      return;
    }
    if (kind === 'sftp' && !profileId) {
      error = 'Choose an SFTP profile.';
      return;
    }
    if (subpath && !isSafeRelPath(subpath)) {
      error =
        'Subpath must be a safe relative path (no .., absolute paths, or backslashes).';
      return;
    }
    submitting = true;
    error = '';
    notice = '';
    try {
      await api.createSource({
        name: name.trim(),
        kind,
        root_id: kind === 'local' ? rootId : undefined,
        profile_id: kind === 'sftp' ? profileId : undefined,
        subpath: subpath || undefined,
        enabled: true
      });
      name = '';
      subpath = '';
      notice = 'Source added. Test it explicitly before scanning.';
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Create failed';
    } finally {
      submitting = false;
    }
  }
  async function toggle(src: Source) {
    try {
      await api.updateSource(src.id, { ...src, enabled: !src.enabled });
      if (candidates?.sourceId === src.id) candidates = null;
      notice = '';
      error = '';
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Update failed';
    }
  }
  async function remove(src: Source) {
    if (
      !confirm(
        `Remove source “${src.name}”? Catalog entries keep their paths. Files stay untouched.`
      )
    )
      return;
    try {
      await api.deleteSource(src.id);
      if (candidates?.sourceId === src.id) candidates = null;
      notice = `Removed source “${src.name}”.`;
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Remove failed';
    }
  }
  async function testSource(src: Source) {
    testingId = src.id;
    error = '';
    notice = '';
    try {
      await api.testSource(src.id);
      notice = `Connection test succeeded for “${src.name}”.`;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Connection test failed';
    } finally {
      testingId = '';
    }
  }
  async function scan(src: Source) {
    scanning = src.id;
    candidates = null;
    importGame = {};
    importTitle = {};
    notice = '';
    error = '';
    try {
      candidates = { sourceId: src.id, items: await api.scanSource(src.id) };
    } catch (e) {
      error = e instanceof Error ? e.message : 'Scan failed';
    } finally {
      scanning = '';
    }
  }
  async function importCandidate(c: Candidate) {
    const current = candidates;
    if (!current) return;
    const choice = importGame[c.rel_path] ?? 'new';
    try {
      await api.importCandidate(current.sourceId, {
        rel_path: c.rel_path,
        kind: c.kind,
        ...(choice === 'new'
          ? { title: importTitle[c.rel_path] ?? '' }
          : { game_id: choice })
      });
      if (candidates?.sourceId !== current.sourceId) return;
      candidates = {
        ...candidates,
        items: candidates.items.map((x) =>
          x.rel_path === c.rel_path ? { ...x, already_associated: true } : x
        )
      };
      onImported?.();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Import failed';
    }
  }
</script>

{#if error}<p class="error" role="alert">{error}</p>{/if}
{#if notice}<p role="status">{notice}</p>{/if}
<p class="muted">
  Scans are read-only. You choose when to scan and which files to import.
</p>
{#if capabilities?.demo}
  <p class="notice-box">
    Demo · Try the Library subfolder with sample files. Remote connections are
    disabled.
  </p>
{:else if capabilities && !capabilities.managed_ssh}
  <details>
    <summary>How to enable managed SFTP profiles</summary>
    <p>
      Set <code>ARCADE_SSH_DIR</code> to a private directory on the server. Existing
      operator profiles remain available.
    </p>
  </details>
{/if}
{#if !roots.length}
  <p class="muted">
    Set <code>ARCADE_ALLOWED_ROOTS</code> on the server to allow local directories.
  </p>
{/if}
<h4>Add a storage source</h4>
<form onsubmit={create} aria-label="Add source">
  <label>
    Name * <input required bind:value={name} placeholder="e.g. Main library" />
  </label>
  <label>
    Kind <select bind:value={kind} aria-label="Source kind">
      <option value="local">Local directory</option><option
        value="sftp"
        disabled={capabilities?.demo}
      >
        SFTP over SSH
      </option>
    </select>
  </label>
  {#if kind === 'local'}
    <label>
      Approved root <select
        bind:value={rootId}
        aria-label="Allowlisted root"
        disabled={roots.length === 0}
      >
        {#each roots as r (r.id)}<option value={r.id}>{r.path}</option>{/each}
      </select>
    </label>
  {:else}
    <label>
      SFTP profile <select
        bind:value={profileId}
        aria-label="SSH profile"
        disabled={profiles.length === 0}
      >
        {#each profiles as p (p.id)}<option value={p.id}>
            {p.name} ({p.user}@{p.host})
          </option>{/each}
      </select>
    </label>
  {/if}
  <label>
    Subfolder (optional) <input bind:value={subpath} placeholder="Library" />
  </label>
  <button
    type="submit"
    class="primary"
    disabled={submitting ||
      (kind === 'local' ? roots.length === 0 : profiles.length === 0)}
  >
    {submitting ? 'Adding…' : 'Add source'}
  </button>
</form>

{#if sources.length}
  <h4>Your sources</h4>
  <ul class="source-list">
    {#each sources as src (src.id)}
      <li>
        <strong>{src.name}</strong> <span class="badge">{src.kind}</span>
        {#if src.subpath}<code>{src.subpath}</code>{/if}
        <span class="muted">{src.enabled ? 'enabled' : 'disabled'}</span>
        <nav class="action-group" aria-label="Actions for {src.name}">
          <button
            type="button"
            onclick={() => testSource(src)}
            disabled={testingId === src.id || !src.enabled}
          >
            {testingId === src.id ? 'Testing…' : 'Test connection'}
          </button>
          <button
            type="button"
            onclick={() => scan(src)}
            disabled={!!scanning || !src.enabled}
          >
            {scanning === src.id ? 'Scanning…' : 'Scan for games'}
          </button>
          <button
            type="button"
            disabled={scanning === src.id}
            onclick={() => toggle(src)}
          >
            {src.enabled ? 'Disable' : 'Enable'}
          </button>
          <button
            type="button"
            class="danger"
            disabled={scanning === src.id}
            onclick={() => remove(src)}
          >
            Remove source
          </button>
        </nav>
      </li>
    {/each}
  </ul>
{/if}

{#if candidates}
  <section aria-labelledby="cand-h">
    <h4 id="cand-h">
      Scan results — preview only, nothing is imported until you choose
    </h4>
    {#if candidates.items.length === 0}<p class="muted">No candidates found.</p>
    {:else}
      <table class="inventory">
        <thead>
          <tr>
            <th>Path</th><th>Kind</th><th>Size</th><th>Associate with</th><th
            ></th>
          </tr>
        </thead>
        <tbody>
          {#each candidates.items as c (c.rel_path)}
            <tr>
              <td>
                <code>{c.rel_path}</code>{#if c.already_associated}
                  <span class="badge">already in catalog</span>{/if}
              </td>
              <td>{kindLabel(c.kind)}</td>
              <td>{c.is_dir ? '—' : formatSize(c.size_bytes)}</td>
              <td>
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
                {#if (importGame[c.rel_path] ?? 'new') === 'new'}<input
                    value={importTitle[c.rel_path] ?? ''}
                    oninput={(e) =>
                      (importTitle[c.rel_path] = e.currentTarget.value)}
                    placeholder="New game title"
                    aria-label="New game title for {c.rel_path}"
                  />{/if}
              </td>
              <td>
                <button type="button" onclick={() => importCandidate(c)}>
                  Import
                </button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    {/if}
  </section>
{/if}

{#if capabilities?.managed_ssh || profiles.length}
  <SshProfiles
    {profiles}
    canManage={capabilities?.managed_ssh ?? false}
    onchanged={load}
  />
{/if}

<style>
  form {
    max-width: none;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 15rem), 1fr));
    align-items: end;
  }
  label,
  select,
  input {
    min-width: 0;
    max-width: 100%;
  }
  .action-group {
    display: flex;
    flex-wrap: wrap;
    gap: 0.45rem;
    margin-top: 0.5rem;
  }
  .source-list li {
    overflow-wrap: anywhere;
  }

  .notice-box {
    border: 1px solid var(--ts-border, #ccc);
    border-radius: 8px;
    padding: 0.75rem;
    display: grid;
    gap: 0.4rem;
  }
</style>
