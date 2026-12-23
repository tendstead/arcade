<script lang="ts">
  import { isSafeArtworkURL } from '../lib/types';

  let {
    title,
    year,
    coverUrl,
    rating,
    voteCount,
    status,
    downloaded,
    favourite,
    onclick,
    ariaLabel
  }: {
    title: string;
    year?: number;
    coverUrl?: string;
    rating?: number;
    voteCount?: number;
    status?: string;
    downloaded?: number;
    favourite?: boolean;
    onclick?: () => void;
    ariaLabel?: string;
  } = $props();
  let failed = $state<string>();
  const safeCover = $derived(
    !!coverUrl && failed !== coverUrl && isSafeArtworkURL(coverUrl)
  );
  const statusLabel = $derived(
    status
      ? `All reports: ${status}`
      : downloaded
        ? 'Downloaded'
        : favourite
          ? 'Favourite'
          : ''
  );
</script>

<button
  type="button"
  class="game-card"
  {onclick}
  aria-label={[
    ariaLabel ?? `Open ${title}`,
    statusLabel,
    downloaded ? `Completed downloads: ${downloaded}` : '',
    favourite ? 'Favourite' : '',
    rating != null ? `Rated ${rating} out of 10` : '',
    voteCount != null ? `${voteCount} votes` : ''
  ]
    .filter(Boolean)
    .join(', ')}
>
  <span class="cover" aria-hidden="true">
    {#if safeCover}
      <img
        src={coverUrl}
        alt=""
        loading="lazy"
        onerror={() => (failed = coverUrl)}
      />
    {:else}
      <span class="cover-fallback">{title.slice(0, 1).toUpperCase()}</span>
    {/if}
    {#if status || downloaded || favourite}
      <span class="cover-icons">
        {#if status}<span
            class="cover-icon"
            title={statusLabel}
            aria-label={statusLabel}
            role="img"
          >
            {status === 'verified' || status === 'playable'
              ? '✓'
              : status === 'failed'
                ? '✕'
                : status === 'untested'
                  ? '?'
                  : status === 'mixed'
                    ? '±'
                    : '▶'}
          </span>{/if}
        {#if downloaded}<span
            class="cover-icon"
            title={`Completed downloads: ${downloaded}`}
            aria-label="Downloaded"
            role="img"
          >
            ↓
          </span>{/if}
        {#if favourite}<span
            class="cover-icon"
            title="Favourite"
            aria-label="Favourite"
            role="img"
          >
            ★
          </span>{/if}
      </span>
    {/if}
    {#if rating !== undefined && rating !== null}
      <span
        class="rating-overlay"
        aria-label={`Rated ${rating} out of 10${voteCount !== undefined ? ` from ${voteCount} votes` : ''}`}
      >
        ★ {rating.toFixed(1)}{#if voteCount !== undefined}<span class="votes">
            ({voteCount})
          </span>{/if}
      </span>
    {/if}
  </span>
  <span class="card-meta">
    <span class="card-title">{title}</span>
    <span class="card-year">{year ?? 'Year unknown'}</span>
  </span>
</button>
