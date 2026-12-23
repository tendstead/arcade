import type {
  Account,
  Personal,
  AccessData,
  BrowseEntry,
  Collection,
  Distribution,
  DownloadLimits,
  DownloadsData,
  Game,
  GameDetail,
  InventoryRow,
  MetadataJob,
  MetadataOverview,
  Report,
  Root,
  Session,
  SourceCapabilities,
  Settings,
  Source,
  Statistics,
  StatisticsScope,
  SshProfile,
  ReviewPage,
  Summary,
  ServerBackups,
  WebBuild,
  WebGame
} from './types';

let expectedAccount = '';
export function bindAccount(id: string) {
  expectedAccount = id;
}
async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const method = (init?.method ?? 'GET').toUpperCase();
  const isMutation = method !== 'GET' && method !== 'HEAD';
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(expectedAccount ? { 'X-Arcade-Account': expectedAccount } : {}),
    ...(isMutation ? { 'X-Arcade': '1' } : {})
  };
  const res = await fetch(path, {
    ...init,
    headers: {
      ...headers,
      ...((init?.headers as Record<string, string>) ?? {})
    }
  });
  if (res.status === 401 && path !== '/api/login' && path !== '/api/session') {
    // Expired session: drop the stale app and return to sign-in.
    location.reload();
  }
  if (!res.ok) {
    let msg = `Request failed (${res.status})`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body.error) msg = body.error;
    } catch {
      /* keep default */
    }
    throw new Error(msg);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  updatePersonal: (id: string, data: Personal) =>
    req<void>(`/api/games/${id}/personal`, {
      method: 'PUT',
      body: JSON.stringify(data)
    }),
  setArtwork: (id: string, slot: string, file?: File) =>
    req<void>(
      `/api/games/${id}/artwork/${slot}`,
      file
        ? { method: 'PUT', body: file, headers: { 'Content-Type': file.type } }
        : { method: 'DELETE' }
    ),
  getSession: () => req<Session>('/api/session'),
  login: (username: string, password: string) =>
    req<Session>('/api/login', {
      method: 'POST',
      body: JSON.stringify({ username, password })
    }),
  logout: () =>
    req<void>('/api/logout', { method: 'POST', body: JSON.stringify({}) }),
  getAccess: () => req<AccessData>('/api/access'),
  createAccount: (body: {
    username: string;
    password: string;
    role: Account['role'];
  }) =>
    req<Account>('/api/accounts', {
      method: 'POST',
      body: JSON.stringify(body)
    }),
  updateAccount: (id: string, body: Account & { password?: string }) =>
    req<Account>(`/api/accounts/${id}`, {
      method: 'PUT',
      body: JSON.stringify(body)
    }),
  createCollection: (body: { name: string }) =>
    req<Collection>('/api/collections', {
      method: 'POST',
      body: JSON.stringify(body)
    }),
  updateCollection: (id: string, body: Collection) =>
    req<Collection>(`/api/collections/${id}`, {
      method: 'PUT',
      body: JSON.stringify(body)
    }),
  listGames: (q = '') =>
    req<Game[]>(`/api/games${q ? `?q=${encodeURIComponent(q)}` : ''}`),
  getGame: (id: string) => req<GameDetail>(`/api/games/${id}`),
  createGame: (g: Partial<Game>) =>
    req<Game>('/api/games', { method: 'POST', body: JSON.stringify(g) }),
  updateGame: (id: string, g: Partial<Game>) =>
    req<Game>(`/api/games/${id}`, { method: 'PUT', body: JSON.stringify(g) }),
  deleteGame: (id: string) =>
    req<void>(`/api/games/${id}`, { method: 'DELETE' }),
  addDistribution: (gameId: string, d: Partial<Distribution>) =>
    req<Distribution>(`/api/games/${gameId}/distributions`, {
      method: 'POST',
      body: JSON.stringify(d)
    }),
  updateDistribution: (id: string, d: Partial<Distribution>) =>
    req<Distribution>(`/api/distributions/${id}`, {
      method: 'PUT',
      body: JSON.stringify(d)
    }),
  deleteDistribution: (id: string) =>
    req<void>(`/api/distributions/${id}`, { method: 'DELETE' }),
  saveProgress: (
    distId: string,
    body: { method_id: string; guide_revision: string; done: boolean[] }
  ) =>
    req<void>(`/api/distributions/${distId}/progress`, {
      method: 'PUT',
      body: JSON.stringify(body)
    }),
  guideUrl: (distId: string, methodId = 'default') =>
    `/api/distributions/${distId}/guide?method=${encodeURIComponent(methodId)}`,
  addReport: (distId: string, r: Partial<Report>) =>
    req<Report>(`/api/distributions/${distId}/reports`, {
      method: 'POST',
      body: JSON.stringify(r)
    }),
  getDownloads: () => req<DownloadsData>('/api/downloads'),
  updateDownloadLimits: (body: DownloadLimits) =>
    req<void>('/api/downloads/limits', {
      method: 'PUT',
      body: JSON.stringify(body)
    }),
  summary: () => req<Summary>('/api/summary'),
  getStatistics: (scope: StatisticsScope) =>
    req<Statistics>(`/api/statistics?scope=${encodeURIComponent(scope)}`),
  inventory: () => req<InventoryRow[]>('/api/inventory'),
  getSettings: () => req<Settings>('/api/settings'),
  updateSettings: (s: Settings) =>
    req<Settings>('/api/settings', { method: 'PUT', body: JSON.stringify(s) }),
  listRoots: () => req<Root[]>('/api/sources/roots'),
  getSourceCapabilities: () =>
    req<SourceCapabilities>('/api/sources/capabilities'),
  listProfiles: () => req<SshProfile[]>('/api/sources/profiles'),
  createProfile: (body: {
    name: string;
    host: string;
    port: number;
    user: string;
    base_path: string;
    fingerprint: string;
  }) =>
    req<SshProfile>('/api/sources/profiles', {
      method: 'POST',
      body: JSON.stringify(body)
    }),
  updateProfile: (id: string, body: { name: string; fingerprint: string }) =>
    req<SshProfile>(`/api/sources/profiles/${id}`, {
      method: 'PUT',
      body: JSON.stringify(body)
    }),
  deleteProfile: (id: string) =>
    req<void>(`/api/sources/profiles/${id}`, { method: 'DELETE' }),
  testProfile: (id: string) =>
    req<void>(`/api/sources/profiles/${id}/test`, { method: 'POST' }),
  testSource: (id: string) =>
    req<void>(`/api/sources/${id}/test`, { method: 'POST' }),
  listSources: () => req<Source[]>('/api/sources'),
  createSource: (s: Partial<Source>) =>
    req<Source>('/api/sources', { method: 'POST', body: JSON.stringify(s) }),
  updateSource: (id: string, s: Partial<Source>) =>
    req<Source>(`/api/sources/${id}`, {
      method: 'PUT',
      body: JSON.stringify(s)
    }),
  deleteSource: (id: string) =>
    req<void>(`/api/sources/${id}`, { method: 'DELETE' }),
  reviewSource: (id: string, cursor?: string, topLevel = false) =>
    req<ReviewPage>(`/api/sources/${id}/review`, {
      method: 'POST',
      body: JSON.stringify({
        ...(cursor ? { cursor } : {}),
        ...(topLevel ? { top_level: true } : {})
      })
    }),
  compareSource: (id: string, relPath: string) =>
    req<InventoryRow[]>(`/api/sources/${id}/compare`, {
      method: 'POST',
      body: JSON.stringify({ rel_path: relPath })
    }),
  relinkSource: (
    id: string,
    body: { rel_path: string; distribution_id: string; updated_at: string }
  ) =>
    req<Distribution>(`/api/sources/${id}/relink`, {
      method: 'POST',
      body: JSON.stringify(body)
    }),
  importCandidate: (
    id: string,
    body: {
      rel_path: string;
      label?: string;
      kind: string;
      game_id?: string;
      title?: string;
    }
  ) =>
    req<Distribution>(`/api/sources/${id}/import`, {
      method: 'POST',
      body: JSON.stringify(body)
    }),
  browseDistribution: (id: string, path = '') =>
    req<BrowseEntry[]>(
      `/api/distributions/${id}/browse${path ? `?path=${encodeURIComponent(path)}` : ''}`
    ),
  downloadUrl: (id: string) => `/api/distributions/${id}/download`,
  browseDownloadUrl: (id: string, path: string) =>
    `/api/distributions/${id}/browse/download?path=${encodeURIComponent(path)}`,
  listWebBuilds: () => req<WebBuild[]>('/api/web-builds'),
  listWebGames: () => req<WebGame[]>('/api/web-games'),
  createWebGame: (g: WebGame) =>
    req<WebGame>('/api/web-games', {
      method: 'POST',
      body: JSON.stringify({ ...g, updated_at: undefined })
    }),
  updateWebGame: (id: string, g: WebGame) =>
    req<WebGame>(`/api/web-games/${id}`, {
      method: 'PUT',
      body: JSON.stringify(g)
    }),
  deleteWebGame: (id: string) =>
    req<void>(`/api/web-games/${id}`, { method: 'DELETE' }),
  listServerBackups: (id: string) =>
    req<ServerBackups>(`/api/web-games/${encodeURIComponent(id)}/backups`),
  uploadServerBackup: (
    id: string,
    body: {
      revision: string;
      consent: true;
      device?: string;
      save: Record<string, unknown>;
    }
  ) =>
    req<ServerBackups>(`/api/web-games/${encodeURIComponent(id)}/backups`, {
      method: 'POST',
      body: JSON.stringify(body)
    }),
  deleteServerBackup: (id: string, itemId: string, revision: string) =>
    req<ServerBackups>(
      `/api/web-games/${encodeURIComponent(id)}/backups/${encodeURIComponent(itemId)}?revision=${encodeURIComponent(revision)}`,
      { method: 'DELETE' }
    ),
  serverBackupDownloadUrl: (id: string, itemId: string) =>
    `/api/web-games/${encodeURIComponent(id)}/backups/${encodeURIComponent(itemId)}`,
  playWebGame: (id: string, manage = false) =>
    req<{ url: string }>(
      `/api/web-games/${id}/play${manage ? '?manage=1' : ''}`,
      {
        method: 'POST',
        body: JSON.stringify({})
      }
    ),
  metadataOverview: () => req<MetadataOverview>('/api/metadata'),
  metadataJob: (gameId: string) =>
    req<MetadataJob>(`/api/games/${gameId}/metadata`),
  metadataLookup: (gameId: string, query: string) =>
    req<MetadataJob>(`/api/games/${gameId}/metadata/lookup`, {
      method: 'POST',
      body: JSON.stringify({ query })
    }),
  metadataPreview: (gameId: string, revision: string, index: number) =>
    req<MetadataJob>(`/api/games/${gameId}/metadata/preview`, {
      method: 'POST',
      body: JSON.stringify({ revision, index })
    }),
  metadataIgnore: (gameId: string, revision: string) =>
    req<MetadataJob>(`/api/games/${gameId}/metadata/ignore`, {
      method: 'POST',
      body: JSON.stringify({ revision })
    }),
  metadataApply: (gameId: string, revision: string) =>
    req<Game>(`/api/games/${gameId}/metadata/apply`, {
      method: 'POST',
      body: JSON.stringify({ revision })
    })
};
