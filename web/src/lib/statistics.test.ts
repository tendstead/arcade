import { describe, expect, it } from 'vitest';
import {
  barPercent,
  canViewGlobal,
  chronologicalMonths,
  coveragePercent,
  formatAverageRating,
  platformPlayablePercent,
  resolveStatisticsScope,
  sortedCounts
} from './statistics';

describe('statistics helpers', () => {
  it('sorts counts descending with alphabetical ties and applies limits', () => {
    expect(
      sortedCounts({ Rock: 2, Jazz: 2, Pop: 5, Empty: 0, Bad: Number.NaN })
    ).toEqual([
      { label: 'Pop', value: 5 },
      { label: 'Jazz', value: 2 },
      { label: 'Rock', value: 2 }
    ]);
    expect(sortedCounts({ a: 1, b: 3, c: 2 }, 2)).toEqual([
      { label: 'b', value: 3 },
      { label: 'c', value: 2 }
    ]);
    expect(sortedCounts(undefined)).toEqual([]);
  });

  it('orders months chronologically and keeps the most recent', () => {
    expect(
      chronologicalMonths(
        { '2026-02': 1, '2025-12': 4, '2026-01': 2, '2026-03': 0 },
        2
      )
    ).toEqual([
      { label: '2026-01', value: 2 },
      { label: '2026-02', value: 1 }
    ]);
  });

  it('scales bars against the maximum and guards empty scales', () => {
    expect(barPercent(5, 10)).toBe(50);
    expect(barPercent(20, 10)).toBe(100);
    expect(barPercent(1, 0)).toBe(0);
    expect(barPercent(Number.NaN, 10)).toBe(0);
  });

  it('computes coverage and playable percentages safely', () => {
    expect(coveragePercent(1, 4)).toBe(25);
    expect(coveragePercent(9, 4)).toBe(100);
    expect(coveragePercent(1, 0)).toBe(0);
    expect(platformPlayablePercent({ tested: 4, playable: 3 })).toBe(75);
    expect(platformPlayablePercent({ tested: 0, playable: 0 })).toBe(0);
  });

  it('formats average ratings out of 10 and hides absent ratings', () => {
    expect(formatAverageRating(7.25)).toBe('7.3 / 10');
    expect(formatAverageRating(0)).toBeNull();
    expect(formatAverageRating(undefined)).toBeNull();
  });

  it('never lets non-admins resolve to the global scope', () => {
    expect(canViewGlobal('admin')).toBe(true);
    expect(canViewGlobal('member')).toBe(false);
    expect(canViewGlobal(undefined)).toBe(false);
    expect(resolveStatisticsScope('global', 'member')).toBe('personal');
    expect(resolveStatisticsScope('global', 'admin')).toBe('global');
    expect(resolveStatisticsScope('personal', 'admin')).toBe('personal');
  });
});
