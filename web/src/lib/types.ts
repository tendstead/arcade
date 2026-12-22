export interface Game {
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

export interface Distribution {
  id: string;
  game_id: string;
  label: string;
  kind: string;
  rel_path: string;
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

export interface WebBuild {
  id: string;
  name: string;
}

export interface InventoryRow extends Distribution {
  game_title: string;
  status: string;
  report_count: number;
}

export interface Report {
  id: string;
  distribution_id: string;
  platform: string;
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

export const PLATFORMS = ['wine', 'proton', 'lutris', 'windows'] as const; // runners, not OS platforms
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
      wine: 'Wine',
      proton: 'Proton',
      lutris: 'Lutris'
    }[p] ?? p
  );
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

/** Only internal same-origin artwork under /art/*.svg is ever rendered. */
export function isSafeArtworkURL(u: string): boolean {
  return /^\/art\/[A-Za-z0-9._-]+\.svg$/.test(u) && !u.includes('..');
}
