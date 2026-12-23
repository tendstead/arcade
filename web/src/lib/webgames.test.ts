import { describe, expect, it, vi } from 'vitest';
import {
  accountOriginsNote,
  BROWSER_STORAGE_WARNING,
  canManageSaves,
  checksPassed,
  EXTERNAL_SAVES_NOTE,
  hostnameOf,
  isHostedLegacy,
  isLegacyRuntime,
  LEGACY_COMPATIBILITY_NOTE,
  LEGACY_NOTE_MAX_LENGTH,
  legacyRuntimeLabel,
  manualSavesNote,
  normalizeChecks,
  openPlayTab,
  publicationPayload,
  resolveLegacyFields,
  savesLabel,
  validateWebGameDraft,
  webGameKind,
  type PlayTab
} from './webgames';
import type { WebGame } from './types';

const entry: WebGame = {
  id: 'wg1',
  title: 'Synthetic Build',
  description: '',
  controls: '',
  saves: '',
  checks: { audio: true, touch: false },
  build_id: 'build-1',
  url: '',
  collections: ['c1'],
  published: true,
  updated_at: '2026-01-01T00:00:00Z'
};

describe('web games helpers', () => {
  it('distinguishes builds from external links', () => {
    expect(webGameKind(entry)).toBe('build');
    expect(webGameKind({ build_id: '', url: 'https://example.test/' })).toBe(
      'external'
    );
  });
  it('labels unknown saves honestly', () => {
    expect(savesLabel('')).toBe('Save behaviour unknown');
    expect(savesLabel('localStorage')).toContain('localStorage');
  });
  it('counts only passed checks and normalizes to true entries', () => {
    expect(checksPassed(entry)).toBe(1);
    expect(normalizeChecks(entry.checks)).toEqual({ audio: true });
  });
  it('requires exactly one source and a safe https external URL', () => {
    expect(
      validateWebGameDraft({ title: 'x', build_id: 'b', url: '' })
    ).toBeNull();
    expect(
      validateWebGameDraft({ title: 'x', build_id: 'b', url: 'https://e.test' })
    ).toContain('exactly one');
    expect(
      validateWebGameDraft({ title: 'x', build_id: '', url: '' })
    ).toContain('exactly one');
    expect(
      validateWebGameDraft({ title: 'x', build_id: '', url: 'http://e.test' })
    ).toContain('https');
    expect(
      validateWebGameDraft({ title: ' ', build_id: 'b', url: '' })
    ).toContain('Title');
  });
  it('extracts hostnames without leaking paths', () => {
    expect(hostnameOf('https://example.test/a?b=1')).toBe('example.test');
    expect(hostnameOf('not a url')).toBe('');
  });
  it('shows Manage saves only for hosted games with manual_saves', () => {
    expect(canManageSaves({ build_id: 'b', manual_saves: true })).toBe(true);
    expect(canManageSaves({ build_id: 'b', manual_saves: false })).toBe(false);
    expect(canManageSaves({ build_id: 'b' })).toBe(false);
    expect(canManageSaves({ build_id: '', manual_saves: true })).toBe(false);
  });
  it('describes per-account origins and falls back to separate profiles', () => {
    expect(accountOriginsNote(true)).toContain('own hostname for each account');
    expect(accountOriginsNote(false)).toContain('separate browser profile');
    expect(accountOriginsNote(undefined)).toContain('not reported');
    expect(accountOriginsNote(undefined)).toContain('separate browser profile');
  });
  it('reports manual-save support without inventing it', () => {
    expect(manualSavesNote(true)).toContain('game itself');
    expect(manualSavesNote(false)).toContain('no manual save');
    expect(manualSavesNote(undefined)).toContain('not reported');
  });
  it('warns browser storage can be lost and external sites own their saves', () => {
    expect(BROWSER_STORAGE_WARNING).toContain('site data is cleared');
    expect(BROWSER_STORAGE_WARNING).toContain('does not back up');
    expect(EXTERNAL_SAVES_NOTE).toContain(
      'External sites handle their own saves'
    );
  });
  it('publication toggle preserves server-computed save flags', () => {
    const p = publicationPayload(
      { ...entry, manual_saves: true, account_origins: false },
      false
    );
    expect(p.manual_saves).toBe(true);
    expect(p.account_origins).toBe(false);
  });
  it('recognizes only hosted legacy builds', () => {
    expect(isHostedLegacy({ build_id: 'b', legacy_runtime: 'ruffle' })).toBe(
      true
    );
    expect(isHostedLegacy({ build_id: 'b', legacy_runtime: 'dosbox' })).toBe(
      true
    );
    expect(isHostedLegacy({ build_id: 'b', legacy_runtime: '' })).toBe(false);
    expect(isHostedLegacy({ build_id: 'b' })).toBe(false);
    expect(isHostedLegacy({ build_id: '', legacy_runtime: 'ruffle' })).toBe(
      false
    );
    expect(
      isHostedLegacy({ build_id: 'b', legacy_runtime: 'bogus' as never })
    ).toBe(false);
    expect(isLegacyRuntime('ruffle')).toBe(true);
    expect(isLegacyRuntime('dosbox')).toBe(true);
    expect(isLegacyRuntime('')).toBe(true);
    expect(isLegacyRuntime('wine')).toBe(false);
    expect(legacyRuntimeLabel('ruffle')).toBe('Ruffle (Flash)');
    expect(legacyRuntimeLabel('dosbox')).toBe('DOSBox (DOS)');
    expect(legacyRuntimeLabel('bogus')).toBe('Unknown legacy runtime');
  });
  it('keeps trimmed legacy notes for hosted legacy builds', () => {
    expect(
      resolveLegacyFields({
        build_id: 'b',
        url: '',
        legacy_runtime: 'ruffle',
        compatibility_notes: '  Synthetic probe only.  ',
        save_limitations: ' Saves do not survive. '
      })
    ).toEqual({
      legacy_runtime: 'ruffle',
      compatibility_notes: 'Synthetic probe only.',
      save_limitations: 'Saves do not survive.'
    });
  });
  it('clears legacy fields when switching away from hosted legacy', () => {
    const cleared = {
      legacy_runtime: '',
      compatibility_notes: '',
      save_limitations: ''
    };
    expect(
      resolveLegacyFields({
        build_id: '',
        url: 'https://example.test/',
        legacy_runtime: 'ruffle',
        compatibility_notes: 'stale',
        save_limitations: 'stale'
      })
    ).toEqual(cleared);
    expect(
      resolveLegacyFields({
        build_id: 'b',
        url: '',
        legacy_runtime: '',
        compatibility_notes: 'stale',
        save_limitations: 'stale'
      })
    ).toEqual(cleared);
    expect(
      resolveLegacyFields({
        build_id: 'b',
        url: '',
        legacy_runtime: 'bogus' as never,
        compatibility_notes: 'stale',
        save_limitations: 'stale'
      })
    ).toEqual(cleared);
  });
  it('validates legacy runtime scope and 500-character notes', () => {
    expect(
      validateWebGameDraft({
        title: 'x',
        build_id: 'b',
        url: '',
        legacy_runtime: 'dosbox',
        compatibility_notes: 'ok',
        save_limitations: 'ok'
      })
    ).toBeNull();
    expect(
      validateWebGameDraft({
        title: 'x',
        build_id: '',
        url: 'https://e.test',
        legacy_runtime: 'ruffle'
      })
    ).toContain('hosted builds only');
    expect(
      validateWebGameDraft({
        title: 'x',
        build_id: 'b',
        url: '',
        legacy_runtime: 'wine' as never
      })
    ).toContain('Legacy runtime');
    expect(
      validateWebGameDraft({
        title: 'x',
        build_id: 'b',
        url: '',
        legacy_runtime: 'ruffle',
        compatibility_notes: 'x'.repeat(LEGACY_NOTE_MAX_LENGTH + 1)
      })
    ).toContain('500');
    expect(
      validateWebGameDraft({
        title: 'x',
        build_id: 'b',
        url: '',
        legacy_runtime: 'ruffle',
        save_limitations: 'x'.repeat(LEGACY_NOTE_MAX_LENGTH + 1)
      })
    ).toContain('500');
    expect(
      validateWebGameDraft({
        title: 'x',
        build_id: 'b',
        url: '',
        legacy_runtime: 'ruffle',
        compatibility_notes: 'x'.repeat(LEGACY_NOTE_MAX_LENGTH)
      })
    ).toBeNull();
  });
  it('states legacy support is unverified and operator-prepared only', () => {
    expect(LEGACY_COMPATIBILITY_NOTE).toContain('unverified');
    expect(LEGACY_COMPATIBILITY_NOTE).toContain('operator-prepared');
    expect(LEGACY_COMPATIBILITY_NOTE).toContain('self-contained');
    expect(LEGACY_COMPATIBILITY_NOTE).toContain('no emulator');
    expect(LEGACY_COMPATIBILITY_NOTE).toContain('no uploads');
  });
  it('publication toggle preserves legacy fields', () => {
    const p = publicationPayload(
      {
        ...entry,
        legacy_runtime: 'dosbox',
        compatibility_notes: 'Synthetic probe.',
        save_limitations: 'No saves.'
      },
      false
    );
    expect(p.legacy_runtime).toBe('dosbox');
    expect(p.compatibility_notes).toBe('Synthetic probe.');
    expect(p.save_limitations).toBe('No saves.');
  });
  it('publication toggle preserves content and updated_at', () => {
    const p = publicationPayload(entry, false);
    expect(p.published).toBe(false);
    expect(p.updated_at).toBe(entry.updated_at);
    expect(p.build_id).toBe('build-1');
  });
});

describe('openPlayTab', () => {
  function fakeTab(): PlayTab & { replaced: string[]; closed: boolean } {
    const t = {
      replaced: [] as string[],
      closed: false,
      opener: {} as unknown,
      location: { replace: (u: string) => void t.replaced.push(u) },
      close: () => {
        t.closed = true;
      }
    };
    return t;
  }
  it('opens about:blank synchronously, detaches opener, then replaces location', async () => {
    const tab = fakeTab();
    const play = vi
      .fn()
      .mockResolvedValue({ url: 'https://games.example.test/b1/' });
    const res = await openPlayTab({ openWindow: () => tab, play });
    expect(res).toEqual({ ok: true });
    expect(tab.opener).toBeNull();
    expect(tab.replaced).toEqual(['https://games.example.test/b1/']);
    expect(tab.closed).toBe(false);
  });
  it('closes the tab on play failure', async () => {
    const tab = fakeTab();
    const res = await openPlayTab({
      openWindow: () => tab,
      play: () => Promise.reject(new Error('denied'))
    });
    expect(res.ok).toBe(false);
    expect(tab.closed).toBe(true);
    expect(tab.replaced).toEqual([]);
  });
  it('closes the tab on an unsafe returned URL', async () => {
    const tab = fakeTab();
    const res = await openPlayTab({
      openWindow: () => tab,
      play: () => Promise.resolve({ url: 'javascript:alert(1)' })
    });
    expect(res.ok).toBe(false);
    expect(tab.closed).toBe(true);
  });
  it('reports a blocked popup without calling play', async () => {
    const play = vi.fn();
    const res = await openPlayTab({ openWindow: () => null, play });
    expect(res.ok).toBe(false);
    expect(play).not.toHaveBeenCalled();
  });
});
