<script lang="ts">
  import { Modal } from '@tendstead/ui';
  import { api } from '../lib/api';
  import { isSafeArtworkURL, type Game } from '../lib/types';
  let {
    game,
    isAdmin,
    refresh
  }: { game: Game; isAdmin: boolean; refresh: () => Promise<void> } = $props();
  const slots = ['cover', 'banner', 'screen1', 'screen2', 'screen3', 'screen4'];
  const label = (slot: string) =>
    slot.startsWith('screen')
      ? 'Screenshot ' + slot.slice(-1)
      : slot === 'cover'
        ? 'Cover'
        : 'Banner';
  let manage = $state(false);
  let preview = $state(false);
  let selected = $state('');
  let busy = $state(false);
  let error = $state('');
  const images = $derived(
    slots.filter((slot) => isSafeArtworkURL(game.artwork?.[slot] ?? ''))
  );
  const screens = $derived(images.filter((slot) => slot.startsWith('screen')));
  async function update(slot: string, file?: File) {
    if (busy) return;
    error = '';
    if (file && file.size > 8 * 1024 * 1024) {
      error = 'Choose a file up to 8 MiB.';
      return;
    }
    busy = true;
    try {
      await api.setArtwork(game.id, slot, file);
      await refresh();
    } catch (e) {
      error = e instanceof Error ? e.message : 'Artwork update failed.';
    } finally {
      busy = false;
    }
  }
</script>

{#if screens.length || isAdmin}
  <section aria-label="Artwork">
    <div class="art-head">
      {#if screens.length}<h3>Screenshots</h3>{/if}
      {#if isAdmin}<button type="button" onclick={() => (manage = true)}>
          Manage artwork
        </button>{/if}
    </div>
    <div class="gallery">
      {#each screens as slot (slot)}
        <button
          type="button"
          onclick={() => {
            selected = slot;
            preview = true;
          }}
        >
          <img src={game.artwork?.[slot]} alt={label(slot)} loading="lazy" />
        </button>
      {/each}
    </div>
  </section>
{/if}
{#if isAdmin}
  <Modal bind:open={manage} title="Manage artwork">
    <p class="muted">
      Choose a PNG or JPEG up to 8 MiB and 12 megapixels. Each change syncs
      immediately.
    </p>
    {#if error}<p role="alert" class="error">{error}</p>{/if}
    {#each slots as slot (slot)}
      <div class="entry">
        {#if images.includes(slot)}<img
            src={game.artwork?.[slot]}
            alt=""
          />{/if}
        <label>
          {label(slot)}
          <input
            type="file"
            accept="image/png,image/jpeg"
            disabled={busy}
            onchange={(e) => {
              const f = e.currentTarget.files?.[0];
              if (f) void update(slot, f);
              e.currentTarget.value = '';
            }}
          />
        </label>
        {#if images.includes(slot)}<button
            type="button"
            aria-label={'Remove ' + label(slot)}
            disabled={busy}
            onclick={() => update(slot)}
          >
            Remove
          </button>{/if}
      </div>
    {/each}
  </Modal>
{/if}
<Modal bind:open={preview} title={game.title + ' · ' + label(selected)}>
  {#if images.includes(selected)}<img
      class="full"
      src={game.artwork?.[selected]}
      alt={label(selected)}
    />{/if}
</Modal>

<style>
  .art-head,
  .entry {
    display: flex;
    align-items: center;
    gap: 0.7rem;
    justify-content: space-between;
    flex-wrap: wrap;
    margin: 0.8rem 0;
  }
  .entry label {
    flex: 1;
    min-width: 9rem;
  }
  .entry input {
    width: 100%;
    margin-top: 0.25rem;
  }
  .entry img {
    width: 3.5rem;
    height: 4rem;
    object-fit: contain;
  }
  .gallery {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(13rem, 100%), 1fr));
    gap: 0.8rem;
  }
  .gallery button {
    padding: 0;
    overflow: hidden;
  }
  .gallery img {
    display: block;
    width: 100%;
    aspect-ratio: 16/9;
    object-fit: cover;
  }
  .full {
    width: 100%;
    max-height: 70vh;
    object-fit: contain;
  }
</style>
