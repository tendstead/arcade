import { describe, expect, it, vi } from 'vitest';
import { createSyncer } from './sync';

function fakeStorage() {
  const m = new Map<string, string>();
  return {
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, v),
    removeItem: (k: string) => void m.delete(k)
  } as Storage;
}

describe('syncer', () => {
  it('debounces and serializes saves, clearing the draft', async () => {
    vi.useFakeTimers();
    const save = vi.fn().mockResolvedValue(undefined);
    const s = createSyncer({ debounceMs: 100, storage: fakeStorage() });
    s.schedule('game:1', { title: 'A' }, save);
    s.schedule('game:1', { title: 'B' }, save);
    expect(save).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(150);
    expect(save).toHaveBeenCalledTimes(1);
    expect(save).toHaveBeenCalledWith({ title: 'B' });
    expect(s.restoreDraft('game:1')).toBeNull();
    vi.useRealTimers();
  });
  it('keeps a durable draft on failure and reports attention', async () => {
    vi.useFakeTimers();
    const s = createSyncer({ debounceMs: 10, storage: fakeStorage() });
    s.schedule(
      'game:2',
      { title: 'X' },
      vi.fn().mockRejectedValue(new Error('boom'))
    );
    await vi.advanceTimersByTimeAsync(50);
    expect(s.status).toBe('attention');
    expect(s.restoreDraft('game:2')).toEqual({ title: 'X' });
    vi.useRealTimers();
  });
});

it('flush waits for the newest edit when a previous request is still in flight', async () => {
  const s = createSyncer({ storage: fakeStorage() });
  let release!: () => void;
  const first = new Promise<void>((resolve) => (release = resolve));
  const save = vi.fn().mockReturnValueOnce(first).mockResolvedValue(undefined);
  s.schedule('game:1', 'A', save);
  const started = s.flush('game:1');
  await Promise.resolve();
  s.schedule('game:1', 'AB', save);
  const closing = s.flush('game:1');
  expect(save).toHaveBeenCalledTimes(1);
  expect(s.restoreDraft('game:1')).toBe('AB');
  release();
  await Promise.all([started, closing]);
  expect(save.mock.calls).toEqual([['A'], ['AB']]);
  expect(s.restoreDraft('game:1')).toBeNull();
  expect(s.status).toBe('synced');
});

it('resumes only the signed-in account after a reload', async () => {
  const data = new Map<string, string>();
  const storage = {
    get length() {
      return data.size;
    },
    key: (i: number) => [...data.keys()][i],
    setItem: (k: string, v: string) => data.set(k, v),
    getItem: (k: string) => data.get(k) ?? null,
    removeItem: (k: string) => data.delete(k)
  } as unknown as Storage;
  const original = createSyncer({ storage, accountId: 'one' });
  original.schedule('game:a', { title: 'Mine' }, async () => {
    throw new Error('offline');
  });
  await original.flush('game:a');
  const save = vi.fn().mockResolvedValue({});
  await createSyncer({ storage, accountId: 'two' }).resume(save);
  expect(save).not.toHaveBeenCalled();
  await createSyncer({ storage, accountId: 'one' }).resume(save);
  expect(save).toHaveBeenCalledWith('game:a', { title: 'Mine' });
  expect(data.size).toBe(0);
});

it('advances acknowledged revisions without overwriting an outside edit', async () => {
  const s = createSyncer({ storage: fakeStorage() });
  const save = vi
    .fn()
    .mockResolvedValueOnce({ updated_at: 'b' })
    .mockRejectedValueOnce(new Error('changed elsewhere'));
  s.schedule('game:1', { updated_at: 'a' }, save);
  await s.flush('game:1');
  s.schedule('game:1', { updated_at: 'a' }, save);
  await s.flush('game:1');
  expect(save).toHaveBeenLastCalledWith({ updated_at: 'b' });
  expect(s.status).toBe('attention');
  expect(s.restoreDraft('game:1')).toEqual({ updated_at: 'b' });
  s.discardFailed();
  expect(s.restoreDraft('game:1')).toBeNull();
});
