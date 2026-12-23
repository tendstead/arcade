import type { Game, MetadataCandidate, MetadataJobState } from './types';

/** Only queued/searching jobs are polled, and only while the modal is open. */
export function isPollableState(state: MetadataJobState): boolean {
  return state === 'queued' || state === 'searching';
}

/** Backoff for local status checks: 1, 2, 4, 8, then 15 seconds capped. */
export function pollDelayMs(attempt: number): number {
  const delays = [1000, 2000, 4000, 8000, 15000];
  return delays[Math.min(Math.max(attempt, 0), delays.length - 1)];
}

export function metadataStateLabel(state: MetadataJobState): string {
  return (
    {
      idle: 'Idle',
      queued: 'Queued',
      searching: 'Searching',
      review: 'Review available',
      matched: 'Matched',
      no_match: 'No match',
      retry: 'Retry scheduled',
      attention: 'Needs attention',
      ignored: 'Ignored'
    } as Record<MetadataJobState, string>
  )[state];
}

export function formatRetryAt(retryAt?: string): string | null {
  if (!retryAt) return null;
  const d = new Date(retryAt);
  return Number.isNaN(d.getTime()) ? retryAt : d.toLocaleString();
}

export const METADATA_FIELDS = [
  'title',
  'year',
  'developer',
  'publisher',
  'genre',
  'description',
  'tags'
] as const;
export type MetadataField = (typeof METADATA_FIELDS)[number];

export function fieldValue(
  c: MetadataCandidate | Game,
  f: MetadataField
): string {
  const v = c[f];
  if (v === undefined || v === null) return '';
  return Array.isArray(v) ? v.join(', ') : String(v);
}

/** Preview of a confirmed match: fill only missing values, never overwrite. */
export function fillMissingPreview(
  current: Game,
  candidate: MetadataCandidate
): Game {
  const next: Game = { ...current };
  if (next.year === undefined && candidate.year !== undefined)
    next.year = candidate.year;
  if (!next.developer && candidate.developer)
    next.developer = candidate.developer;
  if (!next.publisher && candidate.publisher)
    next.publisher = candidate.publisher;
  if (!next.genre && candidate.genre) next.genre = candidate.genre;
  if (!next.description && candidate.description)
    next.description = candidate.description;
  if (!next.tags?.length && candidate.tags?.length) next.tags = candidate.tags;
  if (!next.cover_url && candidate.cover_url)
    next.cover_url = candidate.cover_url;
  if (next.rating === undefined && candidate.rating !== undefined)
    next.rating = candidate.rating;
  if (next.vote_count === undefined && candidate.vote_count !== undefined)
    next.vote_count = candidate.vote_count;
  return next;
}

/** Fields a confirmed match would fill (missing on current, present on candidate). */
export function missingFields(
  current: Game,
  candidate: MetadataCandidate
): string[] {
  const preview = fillMissingPreview(current, candidate);
  const out: string[] = [];
  for (const f of METADATA_FIELDS) {
    if (current[f] !== preview[f]) out.push(f);
  }
  if (current.cover_url !== preview.cover_url) out.push('cover_url');
  if (current.rating !== preview.rating) out.push('rating');
  if (current.vote_count !== preview.vote_count) out.push('vote_count');
  return out;
}
