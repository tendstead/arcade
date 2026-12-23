import { describe, expect, it } from 'vitest';
import {
  atBackupLimit,
  canUseServerBackups,
  isBackupConflict,
  isValidDeviceLabel,
  normalizeDeviceLabel,
  parseExportedSave,
  serverBackupDeleteUrl,
  serverBackupDownloadUrl
} from './serverbackups';

describe('server backups helpers', () => {
  it('gates on hosted builds with server_backups true only', () => {
    expect(canUseServerBackups({ build_id: 'b', server_backups: true })).toBe(
      true
    );
    expect(canUseServerBackups({ build_id: 'b', server_backups: false })).toBe(
      false
    );
    expect(canUseServerBackups({ build_id: 'b' })).toBe(false);
    expect(canUseServerBackups({ build_id: '', server_backups: true })).toBe(
      false
    );
  });
  it('builds encoded download and delete URLs', () => {
    expect(serverBackupDownloadUrl('wg 1', 'it/1')).toBe(
      '/api/web-games/wg%201/backups/it%2F1'
    );
    expect(serverBackupDeleteUrl('wg1', 'it1', 'rev 1')).toBe(
      '/api/web-games/wg1/backups/it1?revision=rev%201'
    );
  });
  it('accepts JSON objects within 4096 bytes', () => {
    expect(parseExportedSave('{"level":2}')).toEqual({
      ok: true,
      save: { level: 2 }
    });
    expect(parseExportedSave('[]').ok).toBe(false);
    expect(parseExportedSave('null').ok).toBe(false);
    expect(parseExportedSave('not json').ok).toBe(false);
    expect(parseExportedSave('{"x":"' + 'a'.repeat(4096) + '"}').ok).toBe(
      false
    );
  });
  it('trims and caps device labels at 40 characters', () => {
    expect(normalizeDeviceLabel('  Phone  ')).toBe('Phone');
    expect(normalizeDeviceLabel('a'.repeat(50))).toHaveLength(40);
    expect(isValidDeviceLabel('a'.repeat(40))).toBe(true);
    expect(isValidDeviceLabel('a'.repeat(41))).toBe(false);
  });
  it('detects revision conflicts', () => {
    expect(isBackupConflict(new Error('revision conflict'))).toBe(true);
    expect(isBackupConflict(new Error('stale revision'))).toBe(true);
    expect(isBackupConflict(new Error('network error'))).toBe(false);
  });
  it('enforces the ten-backup limit', () => {
    expect(atBackupLimit(9)).toBe(false);
    expect(atBackupLimit(10)).toBe(true);
  });
});
