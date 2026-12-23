import { expect, test } from '@playwright/test';
import { randomBytes } from 'node:crypto';
import { signIn } from './auth';

test('private guide progress, edition reports and authorized artwork', async ({
  page,
  request
}) => {
  await signIn(request);
  const password = randomBytes(18).toString('hex');
  const member = await (
    await request.post('/api/accounts', {
      data: { username: 'tester', role: 'member', password }
    })
  ).json();
  const game = await (
    await request.post('/api/games', { data: { title: 'Copper Comet' } })
  ).json();
  const url = '/api/games/' + game.id;
  const add = async (label: string, kind: string, role = 'base') => {
    const res = await request.post(url + '/distributions', {
      data: {
        label,
        kind,
        role,
        rel_path: label + '.zip',
        version: '1.0',
        checklist: ['Extract files'],
        run_steps: ['Start COMET.EXE'],
        methods: [
          { id: 'dos', name: 'DOSBox', checklist: ['Mount the folder'] }
        ]
      }
    });
    expect(res.status()).toBe(201);
    return res.json();
  };
  const dist = await add('Classic', 'archive');
  await add('Expansion', 'installer', 'expansion');
  await add('Mirror', 'installer');
  await add('Unidentified', 'unknown');
  const collection = await (
    await request.post('/api/collections', {
      data: {
        name: 'Test pilots',
        game_ids: [game.id],
        grants: { [member.id]: 'allow' }
      }
    })
  ).json();
  await signIn(page.request, 'tester', password);
  const base = '/api/distributions/' + dist.id;
  const info = async (admin = false) =>
    (await (admin ? request : page.request).get(url)).json();
  const copy = async (admin = false) =>
    (await info(admin)).distributions.find(
      (d: { id: string }) => d.id === dist.id
    );
  const original = await copy();
  const guide = base + '/guide?method=dos';
  expect(await (await page.request.get(guide)).text()).toContain(
    'Mount the folder'
  );
  await page.goto('/');
  await page.getByRole('button', { name: /Open Copper Comet/ }).click();
  await expect(page.locator('.banner-fallback')).toBeVisible();
  await page.getByRole('tab', { name: 'Installation' }).click();
  const saved = page.waitForResponse((r) =>
    r.url().endsWith(base + '/progress')
  );
  await page.getByRole('checkbox').first().check();
  await page
    .getByLabel('Distribution', { exact: true })
    .selectOption({ label: 'Expansion' });
  expect((await saved).status()).toBe(204);
  await page.getByLabel('Distribution', { exact: true }).selectOption(dist.id);
  await expect(page.getByRole('checkbox').first()).toBeChecked();
  expect((await copy()).progress.default).toEqual([true, false]);
  expect((await copy(true)).progress).toBeFalsy();
  const data = {
    method_id: 'dos',
    guide_revision: original.guide_revision,
    done: [true]
  };
  expect((await page.request.put(base + '/progress', { data })).status()).toBe(
    204
  );
  await page.getByLabel('Installation method').selectOption('dos');
  await page.getByRole('button', { name: 'Add compatibility report' }).click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByLabel('Method', { exact: true })).toHaveValue('dos');
  await dialog.getByLabel('Runner').selectOption('dosbox');
  await dialog.getByLabel('Runtime version').fill('0.74');
  await dialog.getByLabel('Result').selectOption('playable');
  await dialog.getByRole('button', { name: 'Add report' }).click();
  await expect(dialog).toBeHidden();
  const report = await page.request.post(base + '/reports', {
    data: {
      method_id: 'default',
      platform: 'windows',
      runner: 'native',
      result: 'failed',
      tested_on: new Date().toISOString()
    }
  });
  expect(report.status()).toBe(201);
  await page.reload();
  await page.getByRole('tab', { name: 'Compatibility' }).click();
  await expect(page.getByText('Mixed results')).toBeVisible();
  await page.getByLabel('Filter by method').selectOption('DOSBox');
  await expect(page.getByText('Mixed results')).toHaveCount(0);
  await expect(page.locator('.report-card')).toContainText('0.74');
  expect((await info()).reports).toEqual(
    expect.arrayContaining([
      expect.objectContaining({
        method_name: 'DOSBox',
        runtime: '0.74',
        version: '1.0',
        author_id: member.id
      })
    ])
  );
  expect(await (await request.get('/api/inventory')).json()).toEqual(
    expect.arrayContaining([
      expect.objectContaining({ id: dist.id, status: 'mixed' })
    ])
  );
  expect(
    (
      await request.put(base, {
        data: { ...original, checklist: ['Use the new installer'] }
      })
    ).ok()
  ).toBeTruthy();
  expect((await copy()).progress).toEqual({ dos: [true] });
  expect((await page.request.put(base + '/progress', { data })).status()).toBe(
    409
  );
  const art = url + '/artwork/cover';
  const png = Buffer.from(
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
    'base64'
  );
  expect((await page.request.put(art, { data: png })).status()).toBe(403);
  expect((await request.put(art, { data: '<svg/>' })).status()).toBe(400);
  expect((await request.put(art, { data: png })).status()).toBe(204);
  const src = (await info()).game.artwork.cover;
  expect((await page.request.get(src)).headers()['content-type']).toBe(
    'image/png'
  );
  await page.reload();
  await expect(page.locator('.banner-cover')).toHaveAttribute('src', src);
  expect(
    (
      await request.put('/api/collections/' + collection.id, {
        data: { ...collection, grants: {} }
      })
    ).ok()
  ).toBeTruthy();
  for (const path of [src, guide])
    expect((await page.request.get(path)).status()).toBe(404);
  expect((await page.request.put(base + '/progress', { data })).status()).toBe(
    404
  );
  expect((await request.delete(art)).status()).toBe(204);
  expect((await request.get(src)).status()).toBe(404);
});
