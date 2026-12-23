import { test, expect } from '@playwright/test';
import { readFile } from 'node:fs/promises';
import { randomBytes } from 'node:crypto';
import { signIn } from './auth';
test('opt-in publishing isolates standalone builds and keeps links separate', async ({
  request,
  page
}) => {
  await signIn(request);
  const route = '/api/web-games';
  const original = await (await request.get('/api/settings')).json();
  const toggle = async (enabled: boolean) => {
    const settings = await (await request.get('/api/settings')).json();
    expect(
      (
        await request.put('/api/settings', {
          data: { ...settings, web_games_enabled: enabled }
        })
      ).ok()
    ).toBeTruthy();
  };
  const password = randomBytes(18).toString('hex');
  const member = await (
    await request.post('/api/accounts', {
      data: { username: 'player', role: 'member', password }
    })
  ).json();
  await signIn(page.request, 'player', password);
  const group = await (
    await request.post('/api/collections', {
      data: { name: 'Players', game_ids: [], grants: { [member.id]: 'allow' } }
    })
  ).json();
  const direct = 'http://arcade-test.localhost:8081/';
  expect(original.web_games_enabled).toBeFalsy();
  expect((await request.get(route)).status()).toBe(404);
  await page.goto('/');
  await expect(page.getByRole('link', { name: 'Web Games' })).toHaveCount(0);
  try {
    await toggle(true);
    const create = async (title: string, url: string, build_id: string) => {
      const response = await request.post(route, {
        data: {
          title,
          url,
          build_id,
          published: true,
          collections: [group.id],
          ...(build_id
            ? {
                legacy_runtime: 'ruffle',
                compatibility_notes: 'Synthetic frame only',
                save_limitations: 'No persistence tested'
              }
            : {})
        }
      });
      expect(response.status()).toBe(201);
      const entry = await response.json();
      expect(entry.published).toBe(false);
      return entry;
    };
    const host = await create('Test canvas', '', 'canvas');
    for (const invalid of [
      { legacy_runtime: 'unknown' },
      { save_limitations: 'x'.repeat(501) }
    ]) {
      expect(
        (
          await request.put(route + '/' + host.id, {
            data: { ...host, ...invalid }
          })
        ).status()
      ).toBe(400);
    }
    const link = await create(
      'External example',
      'https://example.invalid/',
      ''
    );
    expect(await (await page.request.get(route)).json()).toEqual([]);
    expect(
      (await page.request.post(route + '/' + host.id + '/play')).status()
    ).toBe(404);
    expect((await page.request.post(route, { data: link })).status()).toBe(403);
    const probe = await page.context().newPage();
    expect((await probe.goto(direct))?.status()).toBe(404);
    await probe.close();
    for (const entry of [host, link]) {
      const response = await request.put(route + '/' + entry.id, {
        data: { ...entry, published: true }
      });
      expect((await response.json()).published).toBe(true);
    }
    await page.reload();
    await page.getByRole('link', { name: 'Web Games' }).click();
    await expect(
      page.getByText('Test canvas', { exact: true }).first()
    ).toBeVisible();
    const entries = await (await page.request.get(route)).json();
    expect(entries).toHaveLength(2);
    expect(
      entries.find((entry: { id: string }) => entry.id === host.id)
    ).toMatchObject({
      legacy_runtime: 'ruffle',
      compatibility_notes: 'Synthetic frame only',
      save_limitations: 'No persistence tested'
    });
    expect(entries[0].collections).toEqual([]);
    expect(
      (await page.request.post(route + '/' + link.id + '/play')).status()
    ).toBe(409);
    const { url } = await (
      await page.request.post(route + '/' + host.id + '/play')
    ).json();
    const isolated = await page.context().newPage();
    await isolated.goto(url);
    await expect(isolated).toHaveTitle('Canvas ready');
    expect((await page.context().cookies(direct)).map((c) => c.name)).toEqual([
      'arcade_play'
    ]);
    const asset = (url: string) =>
      isolated.evaluate(async (path) => (await fetch(path)).status, url);
    expect(await asset('/api/games')).toBe(404);
    const checkRuntime = async () => {
      const probe = await isolated.evaluate(async () => {
        const canvas = document.createElement('canvas');
        const gl = canvas.getContext('webgl2');
        const pixel = new Uint8Array(4);
        if (gl) {
          gl.clearColor(0, 1, 0, 1);
          gl.clear(gl.COLOR_BUFFER_BIT);
          gl.readPixels(0, 0, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, pixel);
        }
        for (const suffix of ['', '.gz', '.br']) {
          const response = await fetch('/runtime.wasm' + suffix);
          await WebAssembly.instantiateStreaming(response);
        }
        const thread = await new Promise<string>((resolve, reject) => {
          const worker = new Worker('/worker.js');
          worker.onmessage = (e) => {
            worker.terminate();
            resolve(e.data);
          };
          worker.onerror = () => reject(new Error('Worker unavailable'));
        });
        return {
          pixel: Array.from(pixel),
          isolated: crossOriginIsolated,
          thread,
          pack: await (await fetch('/runtime.pck')).text(),
          data: await (await fetch('/runtime.data.br')).text()
        };
      });
      expect(probe).toEqual({
        pixel: [0, 255, 0, 255],
        isolated: true,
        thread: 'function',
        pack: 'pack',
        data: 'data'
      });
    };
    await checkRuntime();
    await isolated.setViewportSize({ width: 390, height: 844 });
    await isolated.reload();
    await checkRuntime();
    expect(await asset('/play.js')).toBe(200);
    expect((await request.delete(route + '/' + host.id)).status()).toBe(204);
    expect(await asset('/play.js')).toBe(404);
    expect((await request.delete(route + '/' + link.id)).status()).toBe(204);
    await isolated.close();
  } finally {
    await toggle(false);
  }
  expect((await page.request.get(route)).status()).toBe(404);
});

test('game-supported save file round trip and account separation in one browser profile', async ({
  page,
  browser,
  baseURL,
  request
}) => {
  await signIn(request);
  const route = '/api/web-games';
  const toggle = async (enabled: boolean) => {
    const settings = await (await request.get('/api/settings')).json();
    expect(
      (
        await request.put('/api/settings', {
          data: { ...settings, web_games_enabled: enabled }
        })
      ).ok()
    ).toBeTruthy();
  };
  const password = randomBytes(18).toString('hex');
  const member = await (
    await request.post('/api/accounts', {
      data: { username: 'saver', role: 'member', password }
    })
  ).json();
  await signIn(page.request, 'saver', password);
  const group = await (
    await request.post('/api/collections', {
      data: {
        name: 'Save testers',
        game_ids: [],
        grants: { [member.id]: 'allow' }
      }
    })
  ).json();
  await toggle(true);
  try {
    const game = await (
      await request.post(route, {
        data: {
          title: 'Save test',
          build_id: 'signal',
          saves: 'localStorage',
          collections: [group.id]
        }
      })
    ).json();
    const link = route + '/' + game.id;
    expect(
      (await request.put(link, { data: { ...game, published: true } })).ok()
    ).toBeTruthy();
    const open = async (admin: boolean, manage = false) => {
      const res = await (admin ? request : page.request).post(
        link + '/play' + (manage ? '?manage=1' : '')
      );
      expect(res.status()).toBe(200);
      const { url } = await res.json();
      await page.goto(url);
      await expect(page).toHaveTitle('Signal Catch');
      return new URL(url).origin;
    };
    const origin = await open(false);
    const click = async (name: string) =>
      page.getByRole('button', { name, exact: true }).click();
    const status = page.getByRole('status');
    await click('Catch pulse');
    await expect(status).toContainText('Turns 1');
    await page.reload();
    await expect(status).toContainText('Turns 1');
    await click('Manage saves');
    const pending = page.waitForEvent('download');
    await click('Export save');
    const exported = await pending;
    await click('Back to game');
    await click('Catch pulse');
    await expect(status).toContainText('Turns 2');
    await click('Manage saves');
    const input = page.locator('input[type=file]');
    await input.setInputFiles({
      name: 'invalid.json',
      mimeType: 'application/json',
      buffer: Buffer.from('{}')
    });
    await expect(page.getByText(/Invalid Signal Catch/)).toBeVisible();
    await expect(status).toContainText('Turns 2');
    page.once('dialog', (d) => d.accept());
    await input.setInputFiles(await exported.path());
    await expect(status).toContainText('Turns 1');
    const endpoint = link + '/backups';
    const second = await browser.newContext({
      baseURL,
      extraHTTPHeaders: { 'X-Arcade': '1' }
    });
    try {
      await signIn(second.request, 'saver', password);
      const save = JSON.parse(await readFile(await exported.path(), 'utf8'));
      const upload = { consent: true, revision: '', device: 'Tablet', save };
      const first = await Promise.all(
        [page.request, second.request].map((client) =>
          client.post(endpoint, { data: upload })
        )
      );
      expect(first.map((r) => r.status()).sort()).toEqual([200, 409]);
      const list = await (await second.request.get(endpoint)).json();
      expect(list.items).toHaveLength(1);
      expect(list.items[0].data).toBeUndefined();
      const backup = endpoint + '/' + list.items[0].id;
      expect((await request.get(backup)).status()).toBe(404);
      const newer = await page.request.post(endpoint, {
        data: {
          ...upload,
          revision: list.revision,
          save: { ...save, turns: 2 }
        }
      });
      expect(newer.ok()).toBeTruthy();
      const current = await newer.json();
      expect(current.items).toHaveLength(2);
      expect(
        (
          await second.request.delete(backup + '?revision=' + list.revision)
        ).status()
      ).toBe(409);
      const copy = await second.request.get(backup);
      expect(copy.headers()['content-disposition']).toContain('attachment');
      expect(await copy.json()).toEqual(save);
      const other = await second.newPage();
      await other.goto(
        (await (await second.request.post(link + '/play?manage=1')).json()).url
      );
      await expect(other.getByRole('dialog')).toBeVisible();
      await expect(other.getByRole('status')).toContainText('Turns 0');
      other.once('dialog', (d) => d.accept());
      await other.locator('input[type=file]').setInputFiles({
        name: 'restored.json',
        mimeType: 'application/json',
        buffer: await copy.body()
      });
      await expect(other.getByRole('status')).toContainText('Turns 1');
      await other.getByRole('button', { name: 'Back to game' }).click();
      await other.getByRole('button', { name: 'Catch pulse' }).click();
      await expect(other.getByRole('status')).toContainText('Turns 2');
      await toggle(false);
      expect((await second.request.get(backup)).status()).toBe(404);
      await toggle(true);
      expect(
        (
          await second.request.delete(backup + '?revision=' + current.revision)
        ).status()
      ).toBe(200);
      expect((await page.request.get(backup)).status()).toBe(404);
    } finally {
      await second.close();
    }
    await exported.delete();
    page.once('dialog', (d) => d.accept());
    await click('Restore previous save');
    await expect(status).toContainText('Turns 2');
    expect(await open(true)).not.toBe(origin);
    await expect(status).toContainText('Turns 0');
    expect(await open(false, true)).toBe(origin);
    await expect(page.getByRole('dialog')).toBeVisible();
    await expect(status).toContainText('Turns 2');
    expect((await request.delete(link)).status()).toBe(204);
  } finally {
    await toggle(false);
  }
});
