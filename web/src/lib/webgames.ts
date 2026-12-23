import { isSafeWebURL, type LegacyRuntime, type WebGame } from './types';

export type WebGameKind = 'build' | 'external';

export const WEB_GAME_CHECKS = [
  'loads-assets',
  'lan-offline',
  'audio',
  'keyboard-mouse',
  'touch',
  'controller',
  'progress-survives-reopen',
  'manual-save-export',
  'cloud-sync'
] as const;

export const WEB_GAME_CHECK_LABELS: Record<string, string> = {
  'loads-assets': 'Starts and loads all assets from the configured source',
  'lan-offline':
    'Works with internet disconnected and the host reachable over the LAN',
  audio: 'Audio works',
  'keyboard-mouse': 'Keyboard and mouse work',
  touch: 'Touch controls work',
  controller: 'Controller works',
  'progress-survives-reopen':
    'Progress survives closing and reopening the browser',
  'manual-save-export': 'Manual save export and restore work',
  'cloud-sync': 'Cloud synchronization works for this build and account'
};

export const SAVE_OPTIONS: { value: string; label: string }[] = [
  { value: '', label: 'Unknown' },
  { value: 'volatile', label: 'Volatile — lost when the tab closes' },
  { value: 'session', label: 'Session storage — this browser session only' },
  { value: 'localStorage', label: 'localStorage — this browser and device' },
  { value: 'IndexedDB', label: 'IndexedDB — this browser and device' },
  { value: 'browser filesystem', label: 'Browser filesystem — this device' },
  { value: 'exported file', label: 'Exported file — player downloads it' },
  { value: 'server-managed', label: 'Server-managed' }
];

/** Browser storage is device-local and can be cleared; Arcade never backs it up. */
export const BROWSER_STORAGE_WARNING =
  'Browser storage can be lost when site data is cleared. Arcade does not back up browser saves automatically.';

export const EXTERNAL_SAVES_NOTE =
  'External sites handle their own saves. Arcade does not manage them.';

/** Only a hosted game the server reports as manual-save capable gets Manage saves. */
export function canManageSaves(
  g: Pick<WebGame, 'build_id' | 'manual_saves'>
): boolean {
  return !!g.build_id && g.manual_saves === true;
}

/** Server-reported manual-save support for a build; unreported stays unknown. */
export function manualSavesNote(manualSaves?: boolean): string {
  if (manualSaves === true)
    return 'Server reports this build supports manual save export and import. The game itself handles exporting and importing saves.';
  if (manualSaves === false)
    return 'Server reports no manual save export or import for this build.';
  return 'Whether this build supports manual save export and import is not reported.';
}

/** Per-account hostnames isolate saves; otherwise advise separate browser profiles. */
export function accountOriginsNote(accountOrigins?: boolean): string {
  if (accountOrigins === true)
    return 'This game uses its own hostname for each account, so browser saves stay separate per account.';
  if (accountOrigins === false)
    return 'This game shares one hostname for all accounts. On a shared device, use a separate browser profile for each person so saves do not mix.';
  return 'Whether this game uses its own hostname per account is not reported. On a shared device, use a separate browser profile for each person to be safe.';
}

export function webGameKind(g: Pick<WebGame, 'build_id' | 'url'>): WebGameKind {
  return g.build_id ? 'build' : 'external';
}

export function savesLabel(saves: string): string {
  if (!saves) return 'Save behaviour unknown';
  return (
    SAVE_OPTIONS.find((o) => o.value === saves)?.label ??
    `Saves: ${saves} (this browser and device unless stated otherwise)`
  );
}

export function checksPassed(g: Pick<WebGame, 'checks'>): number {
  return Object.values(g.checks ?? {}).filter(Boolean).length;
}

export function checksTotal(g: Pick<WebGame, 'checks'>): number {
  return Object.keys(g.checks ?? {}).length;
}

/** Keep only checked items; preserve unknown keys that are true. */
export function normalizeChecks(
  checks: Record<string, boolean>
): Record<string, boolean> {
  const out: Record<string, boolean> = {};
  for (const [k, v] of Object.entries(checks ?? {})) if (v) out[k] = true;
  return out;
}

export const LEGACY_NOTE_MAX_LENGTH = 500;

export const LEGACY_RUNTIME_OPTIONS: {
  value: LegacyRuntime;
  label: string;
}[] = [
  { value: '', label: 'None' },
  { value: 'ruffle', label: 'Ruffle (Flash)' },
  { value: 'dosbox', label: 'DOSBox (DOS)' }
];

export const LEGACY_RUNTIME_LABELS: Record<LegacyRuntime, string> = {
  '': 'No legacy runtime',
  ruffle: 'Ruffle (Flash)',
  dosbox: 'DOSBox (DOS)'
};

/**
 * Legacy support is only a declaration about an operator-prepared,
 * self-contained web export. Arcade installs no emulator and accepts no
 * uploads for it, and a declaration is not a compatibility verdict.
 */
export const LEGACY_COMPATIBILITY_NOTE =
  'Legacy support is unverified. It describes an operator-prepared, self-contained web export only: Arcade installs no emulator and accepts no uploads. Preview the hosted build before publishing.';

export function isLegacyRuntime(value: unknown): value is LegacyRuntime {
  return value === '' || value === 'ruffle' || value === 'dosbox';
}

export function legacyRuntimeLabel(runtime?: string): string {
  return isLegacyRuntime(runtime)
    ? LEGACY_RUNTIME_LABELS[runtime]
    : 'Unknown legacy runtime';
}

/** Legacy fields apply only to a hosted build with a declared runtime. */
export function isHostedLegacy(
  g: Pick<WebGame, 'build_id' | 'legacy_runtime'>
): boolean {
  return (
    !!g.build_id && isLegacyRuntime(g.legacy_runtime) && !!g.legacy_runtime
  );
}

export interface LegacyDraftFields {
  legacy_runtime?: LegacyRuntime;
  compatibility_notes?: string;
  save_limitations?: string;
}

/**
 * Resolve legacy fields for submission: hosted builds with a declared
 * runtime keep trimmed notes; anything else (external link, no runtime,
 * invalid runtime) clears all three so stale notes never leak across kinds.
 */
export function resolveLegacyFields(
  d: Pick<WebGame, 'build_id' | 'url'> & LegacyDraftFields
): Required<LegacyDraftFields> {
  if (
    !d.build_id ||
    d.url ||
    !isLegacyRuntime(d.legacy_runtime) ||
    !d.legacy_runtime
  ) {
    return {
      legacy_runtime: '',
      compatibility_notes: '',
      save_limitations: ''
    };
  }
  return {
    legacy_runtime: d.legacy_runtime,
    compatibility_notes: (d.compatibility_notes ?? '').trim(),
    save_limitations: (d.save_limitations ?? '').trim()
  };
}

export function validateWebGameDraft(
  d: {
    title: string;
    build_id: string;
    url: string;
  } & LegacyDraftFields
): string | null {
  if (!d.title.trim()) return 'Title is required.';
  if (!!d.build_id === !!d.url)
    return 'Choose exactly one: a hosted build or an external HTTPS link.';
  if (d.url && !isSafeWebURL(d.url))
    return 'External links must be https URLs without credentials.';
  if (d.legacy_runtime !== undefined && !isLegacyRuntime(d.legacy_runtime))
    return 'Legacy runtime must be none, Ruffle, or DOSBox.';
  if (d.legacy_runtime && !d.build_id)
    return 'Legacy runtime applies to hosted builds only.';
  if ((d.compatibility_notes?.length ?? 0) > LEGACY_NOTE_MAX_LENGTH)
    return `Compatibility notes must be at most ${LEGACY_NOTE_MAX_LENGTH} characters.`;
  if ((d.save_limitations?.length ?? 0) > LEGACY_NOTE_MAX_LENGTH)
    return `Save limitations must be at most ${LEGACY_NOTE_MAX_LENGTH} characters.`;
  return null;
}

export function hostnameOf(url: string): string {
  try {
    return new URL(url).hostname;
  } catch {
    return '';
  }
}

/** Full-object PUT payload for a publication toggle only. */
export function publicationPayload(g: WebGame, published: boolean): WebGame {
  return {
    ...g,
    published,
    collections: [...g.collections],
    checks: { ...g.checks }
  };
}

export interface PlayTab {
  location: { replace: (url: string) => void };
  close: () => void;
  opener: unknown;
}

export interface PlayDeps {
  openWindow: () => PlayTab | null;
  play: () => Promise<{ url: string }>;
}

/**
 * Open synchronously about:blank, detach the opener, then replace the tab
 * location with the server-returned URL. Close the tab on any error.
 * Never constructs a host address locally.
 */
export async function openPlayTab(
  deps: PlayDeps
): Promise<{ ok: true } | { ok: false; error: string }> {
  const tab = deps.openWindow();
  if (!tab) return { ok: false, error: 'The browser blocked the new tab.' };
  tab.opener = null;
  try {
    const { url } = await deps.play();
    let parsed: URL;
    try {
      parsed = new URL(url);
    } catch {
      throw new Error('bad url');
    }
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:')
      throw new Error('bad protocol');
    tab.location.replace(url);
    return { ok: true };
  } catch {
    tab.close();
    return { ok: false, error: 'Could not open this game. Try again.' };
  }
}
