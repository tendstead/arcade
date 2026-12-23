import { describe, expect, it } from 'vitest';
import {
  buildDownloadLimits,
  isValidSlots,
  isValidSpeed,
  transferPercent,
  transferStateLabel
} from './downloads';
import type { Transfer } from './types';

const base: Transfer = {
  id: 't1',
  distribution_id: 'd1',
  game_id: 'g1',
  title: 'Synthetic Game',
  filename: 'synthetic.zip',
  size: 1000,
  served: 900,
  covered: 250,
  state: 'active',
  updated_at: '2026-12-23T00:00:00Z'
};

describe('transfer progress', () => {
  it('uses covered bytes, not served bytes', () => {
    expect(transferPercent(base)).toBe(25);
    expect(transferPercent({ size: 1000, covered: 1000 })).toBe(100);
  });
  it('clamps and handles unknown sizes', () => {
    expect(transferPercent({ ...base, covered: 1200 })).toBe(100);
    expect(transferPercent({ ...base, covered: -5 })).toBe(0);
    expect(transferPercent({ ...base, size: 0 })).toBe(0);
  });
  it('labels states', () => {
    expect(transferStateLabel('interrupted')).toBe('Interrupted');
    expect(transferStateLabel('completed')).toBe('Completed');
  });
});

describe('download limit validation', () => {
  it('accepts integer speeds 1..1024 and slots 1..64', () => {
    expect(isValidSpeed(1)).toBe(true);
    expect(isValidSpeed(1024)).toBe(true);
    expect(isValidSpeed(0)).toBe(false);
    expect(isValidSpeed(1025)).toBe(false);
    expect(isValidSpeed(1.5)).toBe(false);
    expect(isValidSlots(64)).toBe(true);
    expect(isValidSlots(65)).toBe(false);
  });
  it('omits blank per-account entries so they inherit the aggregate', () => {
    const result = buildDownloadLimits(50, 8, {
      'acct-a': 20,
      'acct-b': '',
      'acct-c': undefined
    });
    expect(result).toEqual({
      ok: true,
      value: { global_mib: 50, slots: 8, limits: { 'acct-a': 20 } }
    });
  });
  it('rejects out-of-range values', () => {
    expect(buildDownloadLimits(0, 8, {}).ok).toBe(false);
    expect(buildDownloadLimits(50, 0, {}).ok).toBe(false);
    expect(buildDownloadLimits(50, 8, { 'acct-a': 2000 }).ok).toBe(false);
    expect(buildDownloadLimits(50, 8, { 'acct-a': 2.5 }).ok).toBe(false);
  });
});
