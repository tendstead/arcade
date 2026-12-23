// Autosync for edits: debounced, serialized per key, durable pending drafts.
// New entries never use this — they require an explicit Create/Add action.
export type SyncStatus = 'synced' | 'saving' | 'offline' | 'attention';

export interface Syncer {
  schedule(
    key: string,
    payload: unknown,
    save: (payload: unknown) => Promise<unknown>
  ): void;
  flush(key: string): Promise<void>;
  status: SyncStatus;
  lastError: string;
  restoreDraft<T>(key: string): T | null;
  clearDraft(key: string): void;
  resume(
    save: (key: string, payload: unknown) => Promise<unknown>
  ): Promise<void>;
  discardFailed(): void;
  retryAll(): Promise<void>;
  subscribe(fn: () => void): () => void;
}

const DRAFT_PREFIX = 'arcade:draft:';
const isOffline = () => navigator.onLine === false;

export function createSyncer(
  opts: {
    accountId?: string;
    debounceMs?: number;
    storage?: Storage | null;
  } = {}
): Syncer {
  const debounceMs = opts.debounceMs ?? 600;
  const storage =
    opts.storage === undefined
      ? typeof localStorage !== 'undefined'
        ? localStorage
        : null
      : opts.storage;
  const prefix = DRAFT_PREFIX + (opts.accountId ? opts.accountId + ':' : '');
  const failed = new Set<string>();
  const revisions = new Map<string, Map<string, string>>();
  function revision(value: unknown): string | undefined {
    if (
      value &&
      typeof value === 'object' &&
      'updated_at' in value &&
      typeof value.updated_at === 'string'
    )
      return value.updated_at;
  }
  // An editor can still hold its original version after several acknowledged writes.
  function rebase(key: string, payload: unknown) {
    const base = revision(payload);
    const latest = base && revisions.get(key)?.get(base);
    if (!latest) return payload;
    return { ...(payload as object), updated_at: latest };
  }
  let status: SyncStatus = 'synced';
  let lastError = '';
  const timers = new Map<string, ReturnType<typeof setTimeout>>();
  const pending = new Map<
    string,
    { payload: unknown; save: (p: unknown) => Promise<unknown> }
  >();
  const running = new Map<string, Promise<void>>();
  const listeners = new Set<() => void>();
  const emit = () => listeners.forEach((fn) => fn());

  function setStatus(s: SyncStatus) {
    if (status !== s) {
      status = s;
      emit();
    }
  }
  function persistDraft(key: string, payload: unknown) {
    try {
      // Administrative mutations should never replay silently after a new login.
      if (key.startsWith('account:') || key.startsWith('collection:')) return;
      storage?.setItem(prefix + key, JSON.stringify(payload));
    } catch {
      /* storage full/blocked: keep in-memory pending */
    }
  }
  // A modal can close while an older edit is still in flight. Join its
  // drain and only clear a draft when the acknowledged version is current.
  function run(key: string): Promise<void> {
    const active = running.get(key);
    if (active) return active;
    if (!pending.has(key)) return Promise.resolve();
    const task = Promise.resolve().then(() => drain(key));
    running.set(key, task);
    return task;
  }
  async function drain(key: string) {
    try {
      for (;;) {
        const entry = pending.get(key);
        if (!entry) return;
        clearTimeout(timers.get(key));
        timers.delete(key);
        if (isOffline()) {
          setStatus('offline');
          return;
        }
        setStatus('saving');
        try {
          const sent = rebase(key, entry.payload);
          const result = await entry.save(sent);
          const before = revision(sent),
            after = revision(result);
          if (before && after) {
            const versions = revisions.get(key) ?? new Map<string, string>();
            for (const [base, latest] of versions)
              if (latest === before) versions.set(base, after);
            versions.set(before, after);
            revisions.set(key, versions);
            const newer = pending.get(key);
            if (newer && newer !== entry) {
              newer.payload = rebase(key, newer.payload);
              persistDraft(key, newer.payload);
            }
          }
          failed.delete(key);
        } catch (e) {
          if (pending.get(key) !== entry) continue;
          failed.add(key);
          lastError = e instanceof Error ? e.message : 'Save failed';
          setStatus(isOffline() ? 'offline' : 'attention');
          return;
        }
        if (pending.get(key) !== entry) continue;
        pending.delete(key);
        clearDraft(key);
        if (!pending.size) {
          lastError = '';
          setStatus(isOffline() ? 'offline' : 'synced');
        } else if (failed.size) {
          setStatus('attention');
        }
        return;
      }
    } finally {
      running.delete(key);
    }
  }
  function clearDraft(key: string) {
    try {
      storage?.removeItem(prefix + key);
    } catch {
      /* ignore */
    }
  }
  return {
    get status() {
      return status;
    },
    get lastError() {
      return lastError;
    },
    schedule(key, payload, save) {
      failed.delete(key);
      payload = rebase(key, payload);
      pending.set(key, { payload, save });
      persistDraft(key, payload);
      if (isOffline()) {
        setStatus('offline');
        return;
      }
      setStatus('saving');
      clearTimeout(timers.get(key));
      timers.set(
        key,
        setTimeout(() => void run(key), debounceMs)
      );
    },
    async flush(key) {
      clearTimeout(timers.get(key));
      await run(key);
    },
    restoreDraft<T>(key: string): T | null {
      try {
        const raw = storage?.getItem(prefix + key);
        return raw ? (JSON.parse(raw) as T) : null;
      } catch {
        return null;
      }
    },
    clearDraft,
    async resume(save) {
      if (!storage || !opts.accountId) return;
      const keys: string[] = [];
      for (let i = 0; i < storage.length; i++) {
        const name = storage.key(i);
        if (name?.startsWith(prefix)) keys.push(name.slice(prefix.length));
      }
      for (const key of keys) {
        if (
          !/^(settings|(game|dist|personal):[a-zA-Z0-9_-]+|progress:[a-zA-Z0-9_-]+:[a-zA-Z0-9_-]+)$/.test(
            key
          ) ||
          pending.has(key)
        )
          continue;
        const payload = this.restoreDraft(key);
        if (payload)
          pending.set(key, { payload, save: (value) => save(key, value) });
      }
      await this.retryAll();
    },
    discardFailed() {
      for (const key of failed) {
        pending.delete(key);
        clearDraft(key);
      }
      failed.clear();
      lastError = '';
      if (!pending.size) setStatus('synced');
    },
    async retryAll() {
      for (const key of [...pending.keys()]) {
        clearTimeout(timers.get(key));
        await run(key);
      }
    },
    subscribe(fn: () => void) {
      listeners.add(fn);
      return () => listeners.delete(fn);
    }
  };
}
