import { test, expect } from '@playwright/test';
import { randomBytes } from 'node:crypto';
import { signIn } from './auth';
test('personal statistics respect grants, preferences and unique resources', async ({
  request,
  page
}) => {
  await signIn(request);
  const password = randomBytes(18).toString('hex');
  const member = await (
    await request.post('/api/accounts', {
      data: { username: 'collector', role: 'member', password }
    })
  ).json();
  await signIn(page.request, 'collector', password);
  const global = '/api/statistics?scope=global';
  const stats = async () => (await page.request.get('/api/statistics')).json();
  const totals = async () => (await request.get(global)).json();
  expect((await page.request.get(global)).status()).toBe(403);
  const before = await totals();
  const [root] = await (await request.get('/api/sources/roots')).json();
  const src = await (
    await request.post('/api/sources', {
      data: {
        name: 'Metrics',
        kind: 'local',
        root_id: root.id,
        subpath: 'Metrics',
        enabled: true
      }
    })
  ).json();
  const link = async (title: string) =>
    (
      await request.post('/api/sources/' + src.id + '/import', {
        data: { title, rel_path: 'test.bin' }
      })
    ).json();
  const d = await link('Counting Stars');
  await link('Second association');
  const overall = await totals();
  expect(overall.logical_bytes - before.logical_bytes).toBe(20);
  expect(overall.unique_bytes - before.unique_bytes).toBe(10);
  const grant = await (
    await request.post('/api/collections', {
      data: {
        name: 'Metrics',
        game_ids: [d.game_id],
        grants: { [member.id]: 'allow' }
      }
    })
  ).json();
  const game = '/api/games/' + d.game_id;
  const prefs = game + '/personal';
  expect(
    (await page.request.put(prefs, { data: { rating: 11 } })).status()
  ).toBe(400);
  await page.goto('/#/games/' + d.game_id);
  await page.getByRole('button', { name: 'Favourite', exact: true }).click();
  await page.getByLabel('My rating').selectOption('8');
  await page.getByLabel('Acquired on').fill('2001-02-03');
  await expect.poll(async () => (await stats()).acquired).toBe(1);
  expect(
    (await (await request.get(game)).json()).game.personal
  ).toBeUndefined();
  const file = '/api/distributions/' + d.id + '/download';
  for (const range of ['bytes=0-6', 'bytes=5-', 'bytes=5-']) {
    expect(
      (await page.request.get(file, { headers: { Range: range } })).status()
    ).toBe(206);
  }
  const result = await stats();
  expect(result).toMatchObject({
    scope: 'personal',
    games: 1,
    editions: 1,
    unique_bytes: 10,
    logical_bytes: 10,
    possible_duplicates: 0,
    completed: 1,
    covered: 10,
    served: 17,
    ratings: 1,
    average_rating: 8,
    favourites: 1,
    acquired: 1
  });
  expect(result.provider_calls).toBeUndefined();
  expect((await totals()).completed - before.completed).toBe(1);
  await page.getByRole('link', { name: 'Statistics' }).click();
  await expect(
    page.getByRole('heading', { name: 'Statistics' }).first()
  ).toBeVisible();
  expect(
    (
      await request.put('/api/collections/' + grant.id, {
        data: { ...grant, grants: {} }
      })
    ).ok()
  ).toBeTruthy();
  expect(await stats()).toMatchObject({
    games: 0,
    editions: 0,
    unique_bytes: 0,
    logical_bytes: 0,
    completed: 0,
    served: 0,
    ratings: 0,
    favourites: 0,
    download_months: {},
    catalog_months: {},
    platforms: {}
  });
  expect(
    (await page.request.put(prefs, { data: { rating: 5 } })).status()
  ).toBe(404);
});
