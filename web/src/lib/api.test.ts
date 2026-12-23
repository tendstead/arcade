import { afterEach, describe, expect, it, vi } from 'vitest';
import { api } from './api';

describe('playWebGame', () => {
  afterEach(() => vi.unstubAllGlobals());

  function stubFetch() {
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => ({ url: 'https://games.example.test/b1/' })
    });
    vi.stubGlobal('fetch', fetchMock);
    return fetchMock;
  }

  it('posts to play without a manage flag by default', async () => {
    const fetchMock = stubFetch();
    await api.playWebGame('wg1');
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/web-games/wg1/play',
      expect.objectContaining({ method: 'POST' })
    );
  });

  it('lists, uploads and deletes server backups with revision', async () => {
    const fetchMock = stubFetch();
    await api.listServerBackups('wg1');
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/web-games/wg1/backups',
      expect.anything()
    );
    await api.uploadServerBackup('wg1', {
      revision: '',
      consent: true,
      device: 'Phone',
      save: { level: 1 }
    });
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/web-games/wg1/backups',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({
          revision: '',
          consent: true,
          device: 'Phone',
          save: { level: 1 }
        })
      })
    );
    await api.deleteServerBackup('wg1', 'it1', 'rev1');
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/web-games/wg1/backups/it1?revision=rev1',
      expect.objectContaining({ method: 'DELETE' })
    );
    expect(api.serverBackupDownloadUrl('wg1', 'it1')).toBe(
      '/api/web-games/wg1/backups/it1'
    );
  });

  it('posts review pages without top_level for a full scan', async () => {
    const fetchMock = stubFetch();
    await api.reviewSource('src1');
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/sources/src1/review',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({})
      })
    );
    await api.reviewSource('src1', 'cursor1');
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/sources/src1/review',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ cursor: 'cursor1' })
      })
    );
  });

  it('sends top_level:true on every page of a top-level-only review', async () => {
    const fetchMock = stubFetch();
    await api.reviewSource('src1', undefined, true);
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/sources/src1/review',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ top_level: true })
      })
    );
    await api.reviewSource('src1', 'cursor1', true);
    expect(fetchMock).toHaveBeenLastCalledWith(
      '/api/sources/src1/review',
      expect.objectContaining({
        method: 'POST',
        body: JSON.stringify({ cursor: 'cursor1', top_level: true })
      })
    );
  });

  it('posts ?manage=1 for the Manage saves flow', async () => {
    const fetchMock = stubFetch();
    await api.playWebGame('wg1', true);
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/web-games/wg1/play?manage=1',
      expect.objectContaining({ method: 'POST' })
    );
  });
});
