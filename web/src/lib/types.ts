export interface Personal {
  favourite: boolean;
  rating: number;
  acquired: string;
}
export interface Game {
  personal?: Personal;
  completed?: number;
  artwork?: Record<string, string>;
  compatibility?: string;
  id: string;
  title: string;
  year?: number;
  developer?: string;
  publisher?: string;
  genre?: string;
  description?: string;
  tags?: string[];
  cover_url?: string;
  rating?: number;
  vote_count?: number;
  created_at: string;
  updated_at: string;
}

export interface GuideLink {
  label: string;
  url: string;
}

export type Availability =
  'available' | 'missing' | 'unavailable' | 'changed' | 'unknown';

export interface GuideMethod {
  id: string;
  name: string;
  runtime?: string;
  checklist?: string[];
  run_steps?: string[];
  known_issues?: string[] | string;
}

export type DistributionRole = 'base' | 'expansion' | 'patch' | 'mod';

export interface Distribution {
  id: string;
  game_id: string;
  label: string;
  kind: string;
  rel_path: string;
  role?: DistributionRole;
  method_name?: string;
  run_steps?: string[];
  methods?: GuideMethod[];
  guide_revision?: string;
  /** Personal progress keyed by method id; array is install steps then run steps. */
  progress?: Record<string, boolean[]>;
  size_bytes?: number;
  /** Lower bound only, present when size_bytes is absent (partial scan). */
  partial_bytes?: number;
  availability?: Availability;
  source_name?: string;
  version?: string;
  patch_notes?: string;
  mod_notes?: string;
  checklist?: string[];
  checklist_done?: boolean[];
  runtime?: string;
  known_issues?: string;
  compatibility_notes?: string;
  links?: GuideLink[];
  notes?: string;
  source_id?: string;
  web_url?: string;
  web_build_id?: string;
  created_at: string;
  updated_at: string;
}

export interface Source {
  id: string;
  name: string;
  kind: 'local' | 'sftp';
  root_id?: string;
  profile_id?: string;
  subpath?: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface Root {
  id: string;
  path: string;
}
// Non-secret SSH profile metadata only; private keys and known_hosts paths
// never leave the server. Managed profiles are created in the UI with a
// server-generated key; legacy profiles are operator-configured and read-only.
export interface SshProfile {
  id: string;
  name: string;
  host: string;
  port: number;
  user: string;
  base_path: string;
  managed?: boolean;
  public_key?: string;
  fingerprint?: string;
}

export interface SourceCapabilities {
  managed_ssh: boolean;
  demo: boolean;
}

/** OpenSSH SHA256 fingerprints use unpadded base64. */
export function isPlausibleSha256Fingerprint(value: string): boolean {
  return /^SHA256:[A-Za-z0-9+/]{42}[AEIMQUYcgkosw048]$/.test(value.trim());
}

export interface Candidate {
  rel_path: string;
  name: string;
  is_dir: boolean;
  kind: string;
  size_bytes?: number;
  /** Lower bound only, present when size_bytes is absent (partial scan). */
  partial_bytes?: number;
  already_associated?: boolean;
}

export interface ReviewPage {
  items: Candidate[];
  /** Absent when the scan is complete. */
  cursor?: string;
}

export interface BrowseEntry {
  name: string;
  is_dir: boolean;
  size_bytes?: number;
}

export type Role = 'admin' | 'curator' | 'member';
export type ThemePref = 'system' | 'light' | 'dark';
export type LanguagePref = 'en' | 'de';

export interface Profile {
  display_name: string;
  theme: ThemePref;
  language: LanguagePref;
  preferred_platforms: string[];
  default_platform: string;
  show_untested_first: boolean;
}

export interface Account {
  updated_at?: string;
  id: string;
  username: string;
  role: Role;
  disabled: boolean;
  profile: Profile;
}

export interface Collection {
  updated_at?: string;
  id: string;
  name: string;
  game_ids: string[];
  grants: Record<string, 'allow' | 'deny'>;
}

export interface Session {
  account: Account | null;
  demo: boolean;
}

export interface AccessData {
  accounts: Account[];
  collections: Collection[];
}

export interface Settings {
  updated_at?: string;
  preferred_platforms: string[];
  default_platform?: string;
  show_untested_first: boolean;
  metadata_enabled?: boolean;
  metadata_provider?: string;
  metadata_auto?: boolean;
  web_games_enabled?: boolean;
  /** Server-computed, read-only: a non-admin has at least one granted published entry. */
  web_games_available?: boolean;
  theme?: ThemePref;
  language?: LanguagePref;
  display_name?: string;
}

export type MetadataJobState =
  | 'idle'
  | 'queued'
  | 'searching'
  | 'review'
  | 'matched'
  | 'no_match'
  | 'retry'
  | 'attention'
  | 'ignored';

export interface MetadataJob {
  game_id: string;
  query: string;
  revision: string;
  state: MetadataJobState;
  candidates?: MetadataCandidate[];
  preview?: Game;
  message?: string;
  retry_at?: string;
  cached?: boolean;
  selected?: MetadataCandidate;
}

export interface MetadataOverview {
  demo: boolean;
  igdb: boolean;
  jobs: MetadataJob[];
}

export interface MetadataCandidate {
  source: string;
  external_id?: string;
  title?: string;
  year?: number;
  developer?: string;
  publisher?: string;
  genre?: string;
  description?: string;
  tags?: string[];
  cover_url?: string;
  rating?: number;
  vote_count?: number;
}

export type WebBuildRuntime = 'html' | 'webgl' | 'wasm' | 'unity' | 'godot';

export type WebBuildCompression = 'gzip' | 'br';

/**
 * A configured hosted build. The optional fields are server-reported
 * declarations/detections for the packaging; their absence means the
 * server did not report them, not that the build lacks the feature.
 */
export interface WebBuild {
  id: string;
  name: string;
  runtime?: WebBuildRuntime;
  /** Whether the build declares worker threads (needs cross-origin isolation). */
  threads?: boolean;
  compression?: WebBuildCompression[];
  has_wasm?: boolean;
  /** Server-reported packaging warnings; not a compatibility verdict. */
  warnings?: string[];
  /** Server-computed only, never user-defined: build supports manual save export/import. */
  manual_saves?: boolean;
  /** Server-computed only, never user-defined: a separate hostname per account. */
  account_origins?: boolean;
}

/** Legacy runtime declared for a hosted build only; '' means none. */
export type LegacyRuntime = '' | 'ruffle' | 'dosbox';

export interface WebGame {
  id: string;
  title: string;
  description: string;
  controls: string;
  /** Empty string means save behaviour is unknown. */
  saves: string;
  checks: Record<string, boolean>;
  /** Exactly one of build_id and url is populated. */
  build_id: string;
  url: string;
  /** Empty means private (no collections). */
  collections: string[];
  /** Server-computed only, never user-defined: hosted build supports manual save export/import. */
  manual_saves?: boolean;
  /** Server-computed only, never user-defined: a separate hostname per account. */
  account_origins?: boolean;
  /** Server-computed only, never user-defined: supported builds only. */
  server_backups?: boolean;
  /** Hosted builds only; '' or absent means no legacy runtime declared. */
  legacy_runtime?: LegacyRuntime;
  /** Hosted legacy builds only; max 500 characters. */
  compatibility_notes?: string;
  /** Hosted legacy builds only; max 500 characters. */
  save_limitations?: string;
  published: boolean;
  updated_at: string;
}

export interface ServerBackupItem {
  id: string;
  device: string;
  created_at: string;
  size: number;
}

export interface ServerBackups {
  revision: string;
  /** Latest first. */
  items: ServerBackupItem[];
}

export interface InventoryRow extends Distribution {
  game_title: string;
  status: string;
  report_count: number;
}

export interface Report {
  id: string;
  distribution_id: string;
  /** Operating system: linux, windows, macos, android, web (legacy: unknown). */
  platform: string;
  method_id?: string;
  method_name?: string;
  runner?: string;
  /** Game version at the time of the report. */
  version?: string;
  runtime?: string;
  result: string;
  tested_on: string;
  notes?: string;
  created_at: string;
}

export interface GameDetail {
  game: Game;
  distributions: Distribution[];
  reports: Report[];
}

export type TransferState = 'active' | 'interrupted' | 'completed';

export interface Transfer {
  id: string;
  distribution_id: string;
  game_id: string;
  title: string;
  filename: string;
  size: number;
  /** Actual bytes served by the server, including bytes re-sent on resume. */
  served: number;
  /** Bytes confirmed stored on the client; drives the progress percent. */
  covered: number;
  state: TransferState;
  updated_at: string;
}

export interface DownloadsData {
  items: Transfer[];
  limit_mib: number;
  global_mib: number;
  slots: number;
  /** Admin only, keyed by account id. Omitted accounts inherit the aggregate. */
  limits?: Record<string, number>;
}

export interface DownloadLimits {
  global_mib: number;
  slots: number;
  limits: Record<string, number>;
}

export type StatisticsScope = 'personal' | 'global';

export interface PlatformStatistics {
  tested: number;
  playable: number;
}

/**
 * GET /api/statistics?scope=personal|global. Counts are scoped server-side:
 * personal covers accessible games plus the caller's own activity; global
 * (admin only) covers all games and all users' activity. Provider counters
 * are present only for admin global views, since service start.
 */
export interface Statistics {
  scope: StatisticsScope;
  games: number;
  editions: number;
  resources: number;
  /** Sum of all known linked edition sizes (associations counted repeatedly). */
  logical_bytes: number;
  /** Each linked source/path counted once; not disk usage. */
  unique_bytes: number;
  /** Unique paths with unknown size. */
  unknown_sizes: number;
  unlinked: number;
  /** Extra paths matching a sample and size; not guaranteed duplicates. */
  possible_duplicates: number;
  descriptions: number;
  covers: number;
  favourites: number;
  ratings: number;
  /** Out of 10; 0 when there are no ratings. */
  average_rating: number;
  acquired: number;
  completed: number;
  served: number;
  covered: number;
  active: number;
  interrupted: number;
  provider_calls?: number;
  cache_hits?: number;
  years: Record<string, number>;
  genres: Record<string, number>;
  publishers: Record<string, number>;
  availability: Record<string, number>;
  kinds: Record<string, number>;
  platforms: Record<string, PlatformStatistics>;
  /** YYYY-MM (UTC) catalog additions. */
  catalog_months: Record<string, number>;
  /** YYYY-MM (UTC) completed transfers. */
  download_months: Record<string, number>;
}

export interface Summary {
  games: number;
  distributions: number;
  known_size_bytes: number;
  unknown_size_count: number;
  untested_count: number;
  report_count: number;
  playable_count: number;
}

export const KINDS = [
  ['installer', 'Run installer'],
  ['archive', 'Extract and play'],
  ['image', 'Mount image'],
  ['installed', 'Existing installation'],
  ['executable', 'Standalone executable'],
  ['directory', 'Directory'],
  ['unknown', 'Unknown']
] as const;

export const RUNNERS = [
  'native',
  'wine',
  'proton',
  'lutris',
  'dosbox',
  'other'
] as const;
/** @deprecated Use RUNNERS for runners and OS_PLATFORMS for operating systems. */
export const PLATFORMS = RUNNERS;
export const OS_PLATFORMS = [
  'linux',
  'windows',
  'android',
  'web',
  'macos'
] as const;
export function platformLabel(p: string): string {
  return (
    {
      linux: 'Linux',
      windows: 'Windows',
      android: 'Android',
      web: 'Web',
      macos: 'macOS',
      unknown: 'Unknown OS',
      native: 'Native',
      wine: 'Wine',
      proton: 'Proton',
      lutris: 'Lutris',
      dosbox: 'DOSBox',
      other: 'Other'
    }[p] ?? p
  );
}
export function runnerLabel(r?: string): string {
  return r ? platformLabel(r) : 'Unknown runner';
}
export function roleLabel(role?: string): string {
  return (
    { base: 'Base game', expansion: 'Expansion', patch: 'Patch', mod: 'Mod' }[
      role ?? ''
    ] ?? 'Base game'
  );
}
/** Primary (default) method plus any alternative methods, in order. */
export function allMethods(d: Distribution): GuideMethod[] {
  const primary: GuideMethod = {
    id: 'default',
    name: d.method_name?.trim() || 'Default method',
    runtime: d.runtime,
    checklist: d.checklist,
    run_steps: d.run_steps,
    known_issues: d.known_issues
  };
  return [primary, ...(d.methods ?? [])];
}
export function methodSteps(m: GuideMethod): string[] {
  return [...(m.checklist ?? []), ...(m.run_steps ?? [])];
}
export function normalizeKnownIssues(issues?: string[] | string): string[] {
  if (!issues) return [];
  if (Array.isArray(issues)) return issues.filter(Boolean);
  return issues
    .split('\n')
    .map((s) => s.trim())
    .filter(Boolean);
}
export function isSafeWebURL(u: string): boolean {
  try {
    const parsed = new URL(u);
    return parsed.protocol === 'https:' && !parsed.username && !parsed.password;
  } catch {
    return false;
  }
}
export function isSafeGuideURL(u: string): boolean {
  try {
    const parsed = new URL(u);
    return (
      (parsed.protocol === 'http:' || parsed.protocol === 'https:') &&
      !parsed.username &&
      !parsed.password
    );
  } catch {
    return false;
  }
}
export const RESULTS = [
  'untested',
  'failed',
  'launches',
  'playable',
  'verified'
] as const;

export function kindLabel(kind: string): string {
  return KINDS.find(([k]) => k === kind)?.[1] ?? 'Unknown';
}

export function availabilityLabel(a?: Availability | string): string {
  return (
    (
      {
        available: 'Available',
        offline: 'Offline',
        unlinked: 'Unlinked',
        missing: 'Missing',
        unavailable: 'Unavailable',
        changed: 'Changed',
        unknown: 'Unknown'
      } as Record<string, string>
    )[a ?? 'unknown'] ?? 'Unknown'
  );
}

/** Observed size: exact when known, otherwise a partial lower bound. */
export function formatObservedSize(
  sizeBytes?: number,
  partialBytes?: number
): string {
  if (sizeBytes !== undefined && sizeBytes !== null)
    return formatSize(sizeBytes);
  if (partialBytes !== undefined && partialBytes !== null)
    return `≥ ${formatSize(partialBytes)} (partial)`;
  return 'Size unknown';
}

export function formatSize(bytes?: number): string {
  if (bytes === undefined || bytes === null) return 'Size unknown';
  if (bytes < 1024) return `${bytes} B`;
  const units = ['KB', 'MB', 'GB', 'TB'];
  let v = bytes / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 10 ? 0 : 1)} ${units[i]}`;
}

export function isSafeRelPath(p: string): boolean {
  if (!p || p.startsWith('/') || p.includes('\\') || p.includes('\0'))
    return false;
  if (/^[A-Za-z]:/.test(p)) return false;
  return p.split('/').every((seg) => seg !== '' && seg !== '.' && seg !== '..');
}

/** Only bundled artwork and authenticated image routes are rendered. */
export function isSafeArtworkURL(u: string): boolean {
  return (
    /^\/api\/games\/[A-Za-z0-9_-]+\/artwork\/(cover|banner|screen[1-4])\?v=[a-f0-9]+$/.test(
      u
    ) ||
    (/^\/art\/[A-Za-z0-9._-]+\.svg$/.test(u) && !u.includes('..'))
  );
}
