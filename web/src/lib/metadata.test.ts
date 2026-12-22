import { describe, expect, it } from 'vitest';
import {
  fillMissingPreview,
  isPollableState,
  metadataStateLabel,
  missingFields,
  pollDelayMs
} from './metadata';
import type { Game } from './types';

const current: Game = {
  id: '1',
  title: 'Manual',
  developer: 'Manual Dev',
  genre: 'Manual Genre',
  created_at: '',
  updated_at: ''
};

describe('metadata job polling', () => {
  it('polls only queued and searching', () => {
    expect(isPollableState('queued')).toBe(true);
    expect(isPollableState('searching')).toBe(true);
    for (const s of [
      'idle',
      'review',
      'matched',
      'no_match',
      'retry',
      'attention',
      'ignored'
    ] as const)
      expect(isPollableState(s)).toBe(false);
  });
  it('backs off 1, 2, 4, 8, 15 seconds capped', () => {
    expect([0, 1, 2, 3, 4, 5, 99].map(pollDelayMs)).toEqual([
      1000, 2000, 4000, 8000, 15000, 15000, 15000
    ]);
  });
  it('labels states', () => {
    expect(metadataStateLabel('no_match')).toBe('No match');
    expect(metadataStateLabel('attention')).toBe('Needs attention');
  });
});

describe('metadata fill-missing-only', () => {
  it('fills missing values and preserves manual ones', () => {
    const merged = fillMissingPreview(current, {
      source: 'wikidata',
      title: 'Other',
      genre: 'Strategy',
      developer: 'Other Dev',
      publisher: 'Pub',
      year: 2001
    });
    expect(merged.genre).toBe('Manual Genre');
    expect(merged.developer).toBe('Manual Dev');
    expect(merged.title).toBe('Manual');
    expect(merged.publisher).toBe('Pub');
    expect(merged.year).toBe(2001);
  });
  it('reports only fields that would be filled', () => {
    expect(
      missingFields(current, {
        source: 'wikidata',
        title: 'Other',
        genre: 'Strategy',
        publisher: 'Pub'
      })
    ).toEqual(['publisher']);
  });
});
