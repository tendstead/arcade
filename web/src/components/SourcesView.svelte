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
    type SshProfile
  } from '../lib/types';

  let { onImported }: { onImported?: () => void } = $props();
  let roots = $state<Root[]>([]);
  let profiles = $state<SshProfile[]>([]);
  let sources = $state<Source[]>([]);
  let games = $state<Game[]>([]);
  let error = $state('');
  let name = $state('');
  let kind = $state<'local' | 'sftp'>('local');
  let rootId = $state('');
  let profileId = $state('');
  let subpath = $state('');
  let submitting = $state(false);
  let scanning = $state('');
  let candidates = $state<{ sourceId: string; items: Candidate[] } | null>(
    null
  );
  let importGame = $state<Record<string, string>>({}); // rel_path -> game id or 'new'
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
      if (!profileId && profiles[0]) profileId = profiles[0].id;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Failed to load storage';
    }
  }
  $effect(() => {
    void load();
  });

  async function create(ev: SubmitEvent) {
    ev.preventDefault();
    if (submitting) return;
    if (subpath && !isSafeRelPath(subpath)) {
      error =
        'Subpath must be a safe relative path (no .., absolute paths, or backslashes).';
      return;
    }
    submitting = true;
    error = '';
    try {
      await api.createSource({
        name,
        kind,
        root_id: kind === 'local' ? rootId : undefined,
        profile_id: kind === 'sftp' ? profileId : undefined,
        subpath: subpath || undefined,
        enabled: true
      });
      name = '';
      subpath = '';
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
      await load();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Update failed';
    }
  }
  async function remove(src: Source) {
    if (
      !confirm(
        `Remove source “${src.name}”? Catalog entries keep their paths; no files are touched.`
      )
    )
      return;
    await api.deleteSource(src.id);
    await load();
  }
  async function scan(src: Source) {
    scanning = src.id;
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
    const choice = importGame[c.rel_path] ?? 'new';
    try {
      await api.importCandidate(candidates!.sourceId, {
        rel_path: c.rel_path,
        kind: c.kind,
        ...(choice === 'new'
          ? { title: importTitle[c.rel_path] ?? '' }
          : { game_id: choice })
      });
      candidates = {
        ...candidates!,
        items: candidates!.items.map((x) =>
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
<p class="muted">
  Roots and SSH profiles are configured by the server operator (allowlist, key
  files, pinned known_hosts). You add named subfolders inside them. Scanning is
  read-only and only runs when you press Scan. No passwords or keys are entered
  here.
</p>

<section aria-labelledby="roots-h">
  <h4 id="roots-h">Allowlisted local roots (operator)</h4>
  {#if roots.length === 0}<p class="muted">
      No local roots configured. Set <code>ARCADE_ALLOWED_ROOTS</code> on the server.
    </p>
  {:else}<ul>
      {#each roots as r (r.id)}<li><code>{r.path}</code></li>{/each}
    </ul>{/if}
  <h4>SSH profiles (operator)</h4>
  {#if profiles.length === 0}<p class="muted">
      No SSH profiles configured. Set <code>ARCADE_SSH_PROFILES</code> on the server.
    </p>
  {:else}<ul>
      {#each profiles as p (p.id)}<li>
          {p.name} — {p.user}@{p.host}:{p.port}, base <code>{p.base_path}</code>
        </li>{/each}
    </ul>{/if}
</section>

<form onsubmit={create} aria-label="Add source">
  <label>
    Name * <input required bind:value={name} placeholder="e.g. Main library" />
  </label>
  <label>
    Kind <select bind:value={kind} aria-label="Source kind">
      <option value="local">Local directory</option><option value="sftp">
        SFTP over SSH
      </option>
    </select>
  </label>
  {#if kind === 'local'}
    <label>
      Root <select
        bind:value={rootId}
        aria-label="Allowlisted root"
        disabled={roots.length === 0}
      >
        {#each roots as r (r.id)}<option value={r.id}>{r.path}</option>{/each}
      </select>
    </label>
  {:else}
    <label>
      Profile <select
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
    Subfolder (relative, blank = root/base itself) <input
      bind:value={subpath}
      placeholder="Library"
    />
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
            onclick={() => scan(src)}
            disabled={scanning === src.id || !src.enabled}
          >
            {scanning === src.id ? 'Scanning…' : 'Scan for games'}
          </button>
          <button type="button" onclick={() => toggle(src)}>
            {src.enabled ? 'Disable' : 'Enable'}
          </button>
          <button type="button" class="danger" onclick={() => remove(src)}>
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
