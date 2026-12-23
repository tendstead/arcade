import type { PlatformStatistics, StatisticsScope } from './types';

export type CountEntry = { label: string; value: number };

/** Highest counts first; ties break alphabetically so order is stable. */
export function sortedCounts(
  counts: Record<string, number> | undefined,
  limit?: number
): CountEntry[] {
  const entries = Object.entries(counts ?? {})
    .filter(([, value]) => Number.isFinite(value) && value > 0)
    .map(([label, value]) => ({ label, value }))
    .sort((a, b) => b.value - a.value || a.label.localeCompare(b.label));
  return limit === undefined ? entries : entries.slice(0, limit);
}

/** Months ascending (YYYY-MM sorts chronologically); keep the last `limit`. */
export function chronologicalMonths(
  counts: Record<string, number> | undefined,
  limit?: number
): CountEntry[] {
  const entries = Object.entries(counts ?? {})
    .filter(([, value]) => Number.isFinite(value) && value > 0)
    .map(([label, value]) => ({ label, value }))
    .sort((a, b) => a.label.localeCompare(b.label));
  return limit === undefined ? entries : entries.slice(-limit);
}

export function maxValue(entries: CountEntry[]): number {
  return entries.reduce((max, entry) => Math.max(max, entry.value), 0);
}

/** Bar width as a percentage of the largest value; 0 when there is no scale. */
export function barPercent(value: number, max: number): number {
  if (
    !Number.isFinite(value) ||
    !Number.isFinite(max) ||
    max <= 0 ||
    value <= 0
  )
    return 0;
  return Math.min(100, Math.max(0, (value / max) * 100));
}

export function coveragePercent(part: number, whole: number): number {
  if (!Number.isFinite(part) || !Number.isFinite(whole) || whole <= 0) return 0;
  return Math.min(100, Math.max(0, Math.round((part / whole) * 100)));
}

/** Ratings are out of 10. Returns null when no rating should be shown. */
export function formatAverageRating(value: number | undefined): string | null {
  if (value === undefined || !Number.isFinite(value) || value <= 0) return null;
  return `${value.toFixed(1)} / 10`;
}

export function platformPlayablePercent(p: PlatformStatistics): number {
  return coveragePercent(p.playable, p.tested);
}

/** Only admins may request the global scope; members always stay personal. */
export function canViewGlobal(role: string | undefined): boolean {
  return role === 'admin';
}

export function resolveStatisticsScope(
  requested: StatisticsScope,
  role: string | undefined
): StatisticsScope {
  return requested === 'global' && !canViewGlobal(role)
    ? 'personal'
    : requested;
}

export function scopeLabel(scope: StatisticsScope): string {
  return scope === 'global' ? 'Global' : 'Personal';
}
