import { test, expect } from '@playwright/test';
import { signIn } from './auth';
import { randomBytes } from 'node:crypto';
test('native resume, shared limits and private transfer history', async ({
  page,
  request
}) => {
  await signIn(request);
  const [root] = await (await request.get('/api/sources/roots')).json();
  const src = await (
    await request.post('/api/sources', {
      data: {
        name: 'Downloads fixture',
        kind: 'local',
        root_id: root.id,
        subpath: 'Transfers',
        enabled: true
      }
    })
  ).json();
  const dist = await (
    await request.post('/api/sources/' + src.id + '/import', {
      data: { title: 'Transfer fixture', rel_path: 'test.bin' }
    })
  ).json();
  const url = '/api/distributions/' + dist.id + '/download';
  const password = randomBytes(18).toString('hex');
  const member = await (
    await request.post('/api/accounts', {
      data: { username: 'downloader', role: 'member', password }
    })
  ).json();
  const grant = await (
    await request.post('/api/collections', {
      data: {
        name: 'Transfers',
        game_ids: [dist.game_id],
        grants: { [member.id]: 'allow' }
      }
    })
  ).json();
  await signIn(page.request, 'downloader', password);
  const limits = '/api/downloads/limits';
  const data = { global_mib: 50, slots: 8, limits: { [member.id]: 5 } };
  expect((await page.request.put(limits, { data })).status()).toBe(403);
  expect((await request.put(limits, { data })).status()).toBe(204);
  const part = await page.request.get(url, { headers: { Range: 'bytes=0-4' } });
  expect(part.status()).toBe(206);
  expect(await part.text()).toBe('12345');
  const resume = await page.request.get(url, {
    headers: { Range: 'bytes=3-', 'If-Range': part.headers().etag }
  });
  expect(await resume.text()).toBe('4567890');
  const history = async () => (await page.request.get('/api/downloads')).json();
  await expect
    .poll(async () => (await history()).items)
    .toEqual([
      expect.objectContaining({ state: 'completed', served: 12, covered: 10 })
    ]);
  expect((await history()).limits).toBeUndefined();
  expect((await history()).limit_mib).toBe(5);
  expect(
    (await (await request.get('/api/downloads')).json()).items
  ).toHaveLength(0);
  await page.goto('/#/downloads');
  await expect(
    page.getByRole('button', { name: 'Transfer fixture' })
  ).toBeVisible();
  await expect(page.getByLabel('Simultaneous transfers')).toHaveCount(0);
  expect(
    (
      await request.put('/api/collections/' + grant.id, {
        data: { ...grant, grants: {} }
      })
    ).ok()
  ).toBeTruthy();
  expect((await history()).items).toHaveLength(0);
  expect(
    (await page.request.get(url, { headers: { Range: 'bytes=1-' } })).status()
  ).toBe(404);
});
