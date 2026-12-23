import { formatSize, type WebGame } from './types';

export const SERVER_BACKUP_MAX_ITEMS = 10;
export const SERVER_BACKUP_MAX_BYTES = 4096;
export const SERVER_BACKUP_MAX_DEVICE_CHARS = 40;

export const SERVER_BACKUPS_NOTE =
  'Server backups are manual and per account. No automatic sync. Demo data is temporary. Stored only on this server.';

/** Only hosted builds the server reports as supporting server backups. */
export function canUseServerBackups(
  g: Pick<WebGame, 'build_id' | 'server_backups'>
): boolean {
  return !!g.build_id && g.server_backups === true;
}

export function serverBackupDownloadUrl(
  gameId: string,
  itemId: string
): string {
  return `/api/web-games/${encodeURIComponent(gameId)}/backups/${encodeURIComponent(itemId)}`;
}

export function serverBackupDeleteUrl(
  gameId: string,
  itemId: string,
  revision: string
): string {
  return `${serverBackupDownloadUrl(gameId, itemId)}?revision=${encodeURIComponent(revision)}`;
}

export function normalizeDeviceLabel(value: string): string {
  return value.trim().slice(0, SERVER_BACKUP_MAX_DEVICE_CHARS);
}

export function isValidDeviceLabel(value: string): boolean {
  return value.trim().length <= SERVER_BACKUP_MAX_DEVICE_CHARS;
}

export type ParsedSave =
  { ok: true; save: Record<string, unknown> } | { ok: false; error: string };

/** An exported save must be a JSON object of at most 4096 UTF-8 bytes. */
export function parseExportedSave(text: string): ParsedSave {
  if (new TextEncoder().encode(text).byteLength > SERVER_BACKUP_MAX_BYTES)
    return { ok: false, error: 'Save file is larger than 4096 bytes.' };
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    return { ok: false, error: 'Save file is not valid JSON.' };
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed))
    return { ok: false, error: 'Save file must contain a JSON object.' };
  return { ok: true, save: parsed as Record<string, unknown> };
}

export function isBackupConflict(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error ?? '');
  return /backups changed|conflict|stale|revision/i.test(message);
}

export function formatBackupDate(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
}

export function formatBackupSize(size: number): string {
  return formatSize(size);
}

export function atBackupLimit(count: number): boolean {
  return count >= SERVER_BACKUP_MAX_ITEMS;
}
