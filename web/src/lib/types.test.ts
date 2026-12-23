import { describe, expect, it } from 'vitest';
import {
  availabilityLabel,
  formatObservedSize,
  formatSize,
  isPlausibleSha256Fingerprint,
  isSafeRelPath,
  kindLabel
} from './types';

describe('helpers', () => {
  it('formats sizes honestly', () => {
    expect(formatSize(undefined)).toBe('Size unknown');
    expect(formatSize(4_500_000_000)).toContain('GB');
  });
  it('validates relative paths', () => {
    expect(isSafeRelPath('Library/Game/setup.exe')).toBe(true);
    expect(isSafeRelPath('../escape')).toBe(false);
    expect(isSafeRelPath('/abs')).toBe(false);
    expect(isSafeRelPath('a\\b')).toBe(false);
  });
  it('accepts OpenSSH SHA256 fingerprints', () => {
    const bare = 'AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';
    expect(isPlausibleSha256Fingerprint(bare)).toBe(false);
    expect(isPlausibleSha256Fingerprint(`SHA256:${bare}`)).toBe(true);
    expect(isPlausibleSha256Fingerprint('md5:abc')).toBe(false);
    expect(isPlausibleSha256Fingerprint('')).toBe(false);
  });
  it('shows partial sizes as lower bounds and exact sizes first', () => {
    expect(formatObservedSize(undefined, 2048)).toBe('≥ 2.0 KB (partial)');
    expect(formatObservedSize(1024, 512)).toBe('1.0 KB');
    expect(formatObservedSize(undefined, undefined)).toBe('Size unknown');
  });
  it('labels availability honestly', () => {
    expect(availabilityLabel('available')).toBe('Available');
    expect(availabilityLabel('changed')).toBe('Changed');
    expect(availabilityLabel(undefined)).toBe('Unknown');
    expect(availabilityLabel('bogus')).toBe('Unknown');
  });
  it('labels kinds', () => {
    expect(kindLabel('image')).toBe('Mount image');
    expect(kindLabel('nope')).toBe('Unknown');
  });
});
import { isSafeGuideURL, platformLabel } from './types';
describe('guide urls', () => {
  it('allows only credential-free http(s)', () => {
    expect(isSafeGuideURL('https://example.test/x')).toBe(true);
    expect(isSafeGuideURL('javascript:alert(1)')).toBe(false);
    expect(isSafeGuideURL('https://user:pass@example.test/')).toBe(false);
  });
  it('labels platforms', () => {
    expect(platformLabel('linux')).toBe('Linux');
    expect(platformLabel('proton')).toBe('Proton');
  });
});

import {
  allMethods,
  methodSteps,
  normalizeKnownIssues,
  roleLabel,
  runnerLabel,
  type Distribution
} from './types';
describe('guide methods', () => {
  const base = {
    id: 'd1',
    game_id: 'g1',
    label: 'Copy',
    kind: 'installer',
    rel_path: 'x/setup.exe',
    checklist: ['Install'],
    run_steps: ['Launch'],
    runtime: 'Wine 9.0',
    methods: [
      {
        id: 'm1',
        name: 'DOSBox',
        checklist: ['Mount'],
        run_steps: ['Run'],
        known_issues: 'Slow audio'
      }
    ],
    created_at: '',
    updated_at: ''
  } as Distribution;
  it('puts the primary method first with id default', () => {
    const methods = allMethods(base);
    expect(methods[0]).toMatchObject({ id: 'default', name: 'Default method' });
    expect(methods[1].id).toBe('m1');
    expect(methodSteps(methods[0])).toEqual(['Install', 'Launch']);
  });
  it('normalizes known issues from string or array', () => {
    expect(normalizeKnownIssues('a\n\nb')).toEqual(['a', 'b']);
    expect(normalizeKnownIssues(['a', ''])).toEqual(['a']);
    expect(normalizeKnownIssues(undefined)).toEqual([]);
  });
  it('labels roles and runners', () => {
    expect(roleLabel('expansion')).toBe('Expansion');
    expect(runnerLabel('dosbox')).toBe('DOSBox');
    expect(runnerLabel(undefined)).toBe('Unknown runner');
  });
});
