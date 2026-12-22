import { describe, expect, it } from 'vitest';
import { fillMissingPreview, missingFields } from './metadata';
import type { Game } from './types';

const current: Game = {
  id: '1',
  title: 'Manual',
  developer: 'Manual Dev',
  genre: 'Manual Genre',
  created_at: '',
  updated_at: ''
};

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
