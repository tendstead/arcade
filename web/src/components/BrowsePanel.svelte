<script lang="ts">
  import { api } from '../lib/api';
  import { formatSize, type BrowseEntry } from '../lib/types';

  let { distId }: { distId: string } = $props();
  let path = $state('');
  let entries = $state<BrowseEntry[] | null>(null);
  let error = $state('');
  let loading = $state(false);

  async function load(p: string) {
    loading = true;
    error = '';
    try {
      entries = await api.browseDistribution(distId, p);
      path = p;
    } catch (e) {
      error = e instanceof Error ? e.message : 'Browse failed';
      entries = null;
    } finally {
      loading = false;
    }
  }
  function parent(p: string) {
    const i = p.lastIndexOf('/');
    return i < 0 ? '' : p.slice(0, i);
  }
  $effect(() => {
    void load('');
  });
</script>

<div class="panel" aria-label="Browse distribution files">
  <h4>Browse files</h4>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if loading}<p class="muted">Loading…</p>{/if}
  {#if entries}
    {#if path}<button type="button" onclick={() => load(parent(path))}>
        ← Up one level
      </button>{/if}
    {#if entries.length === 0}<p class="muted">Empty directory.</p>{/if}
    <ul>
      {#each entries as e (e.name)}
        <li>
          {#if e.is_dir}<button
              type="button"
              class="linklike"
              onclick={() => load(path ? `${path}/${e.name}` : e.name)}
            >
              📁 {e.name}
            </button>
          {:else}<a
              href={api.browseDownloadUrl(
                distId,
                path ? `${path}/${e.name}` : e.name
              )}
              download
            >
              {e.name}
            </a> <span class="muted">{formatSize(e.size_bytes)}</span>{/if}
        </li>
      {/each}
    </ul>
  {/if}
</div>
