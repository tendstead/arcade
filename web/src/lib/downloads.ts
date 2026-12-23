import type { DownloadLimits, Transfer } from './types';

/** Progress percent is based on covered bytes, never on bytes served. */
export function transferPercent(t: Pick<Transfer, 'size' | 'covered'>): number {
  if (!Number.isFinite(t.size) || t.size <= 0) return 0;
  const pct = (t.covered / t.size) * 100;
  if (!Number.isFinite(pct)) return 0;
  return Math.min(100, Math.max(0, Math.round(pct)));
}

export function transferStateLabel(state: Transfer['state']): string {
  return (
    { active: 'Active', interrupted: 'Interrupted', completed: 'Completed' }[
      state
    ] ?? 'Unknown'
  );
}

export function isValidSpeed(value: unknown): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= 1 &&
    value <= 1024
  );
}

export function isValidSlots(value: unknown): value is number {
  return (
    typeof value === 'number' &&
    Number.isInteger(value) &&
    value >= 1 &&
    value <= 64
  );
}

/**
 * Build a PUT /api/downloads/limits payload from admin form values.
 * Per-account entries that are empty, null or undefined inherit the
 * aggregate limit and are omitted. Returns errors instead of a payload
 * when any supplied value is out of range.
 */
export function buildDownloadLimits(
  globalMib: unknown,
  slots: unknown,
  perAccount: Record<string, unknown>
): { ok: true; value: DownloadLimits } | { ok: false; errors: string[] } {
  const errors: string[] = [];
  if (!isValidSpeed(globalMib))
    errors.push('Global speed must be a whole number from 1 to 1024 MiB/s.');
  if (!isValidSlots(slots))
    errors.push('Global slots must be a whole number from 1 to 64.');
  const limits: Record<string, number> = {};
  for (const [accountId, raw] of Object.entries(perAccount)) {
    if (raw === '' || raw === null || raw === undefined) continue;
    if (!isValidSpeed(raw)) {
      errors.push(
        `Speed for account ${accountId} must be a whole number from 1 to 1024 MiB/s, or left blank to inherit the aggregate.`
      );
      continue;
    }
    limits[accountId] = raw;
  }
  if (errors.length) return { ok: false, errors };
  return {
    ok: true,
    value: { global_mib: globalMib as number, slots: slots as number, limits }
  };
}
