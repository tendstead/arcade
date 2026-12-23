<script lang="ts">
  import { untrack } from 'svelte';
  import type { Game, Personal } from '../lib/types';
  import type { Syncer } from '../lib/sync';
  import { api } from '../lib/api';
  let {
    game,
    syncer,
    onchange
  }: { game: Game; syncer: Syncer; onchange: (p: Personal) => void } = $props();
  const id = untrack(() => game.id);
  const key = 'personal:' + id;
  let value = $state<Personal>(
    untrack(() => ({
      ...(syncer.restoreDraft<Personal>(key) ??
        game.personal ?? { favourite: false, rating: 0, acquired: '' })
    }))
  );
  function update(changes: Partial<Personal>) {
    value = { ...value, ...changes };
    const snapshot = $state.snapshot(value);
    onchange(snapshot);
    syncer.schedule(key, snapshot, (p) =>
      api.updatePersonal(id, p as Personal)
    );
  }
</script>

<div class="personal" role="group" aria-label="My collection">
  <button
    type="button"
    aria-pressed={value.favourite}
    aria-label="Favourite"
    onclick={() => update({ favourite: !value.favourite })}
  >
    {value.favourite ? '★' : '☆'} Favourite
  </button>
  <label>
    My rating<select
      value={value.rating}
      onchange={(e) => update({ rating: Number(e.currentTarget.value) })}
    >
      <option value={0}>Unrated</option>
      {#each Array.from({ length: 10 }, (_, i) => 10 - i) as n (n)}<option
          value={n}
        >
          {n} / 10
        </option>{/each}
    </select>
  </label>
  <label>
    Acquired on<input
      type="date"
      value={value.acquired}
      onchange={(e) => update({ acquired: e.currentTarget.value })}
    />
  </label>
  {#if game.completed}<span class="muted">
      ↓ {game.completed} completed
    </span>{/if}
</div>

<style>
  .personal {
    display: flex;
    align-items: end;
    gap: 0.8rem;
    flex-wrap: wrap;
    margin: 1rem 0;
  }
  .personal label {
    display: grid;
    gap: 0.25rem;
    font-size: 0.85rem;
  }
  .personal button[aria-pressed='true'] {
    background: var(--ts-primary, #6750a4);
    color: white;
  }
  .personal span {
    align-self: center;
  }
</style>
