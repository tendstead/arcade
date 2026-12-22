import { expect, test } from '@playwright/test';
import { signIn } from './auth';
import { randomBytes } from 'node:crypto';

test('private by default, account-specific visibility, reports and immediate revocation', async ({
  page,
  request
}) => {
  await page.goto('/');
  await expect(page.getByLabel('Username')).toBeVisible();
  expect((await request.get('/api/games')).status()).toBe(401);
  await signIn(request);
  const password = randomBytes(18).toString('hex');
  const member = await (
    await request.post('/api/accounts', {
      data: { username: 'reader', role: 'member', password }
    })
  ).json();
  expect(member.id).toBeTruthy();
  const game = await (
    await request.post('/api/games', { data: { title: 'Family exclusive' } })
  ).json();
  const dist = await (
    await request.post('/api/games/' + game.id + '/distributions', {
      data: { label: 'Disc', kind: 'image', rel_path: 'family.iso' }
    })
  ).json();
  await page.getByLabel('Username').fill('reader');
  await page.getByLabel('Password').fill(password);
  await page.getByRole('button', { name: 'Sign in', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Library' })).toBeVisible();
  await expect(page.getByRole('button', { name: 'Add game' })).toHaveCount(0);
  await expect(page.locator('.game-card')).toHaveCount(0);
  const collection = await (
    await request.post('/api/collections', {
      data: {
        name: 'Family',
        game_ids: [game.id],
        grants: { [member.id]: 'allow' }
      }
    })
  ).json();
  expect(collection.id).toBeTruthy();
  await page.reload();
  await page.getByRole('button', { name: /Open Family exclusive/ }).click();
  await expect(page.getByRole('button', { name: 'Edit game' })).toHaveCount(0);
  const report = await page.request.post(
    '/api/distributions/' + dist.id + '/reports',
    {
      data: {
        platform: 'wine',
        result: 'verified',
        tested_on: new Date().toISOString()
      }
    }
  );
  expect(report.status()).toBe(201);
  expect((await report.json()).author_id).toBe(member.id);
  expect(
    (await page.request.put('/api/games/' + game.id, { data: game })).status()
  ).toBe(403);
  expect(
    (
      await request.put('/api/collections/' + collection.id, {
        data: { ...collection, grants: {} }
      })
    ).ok()
  ).toBe(true);
  expect((await page.request.get('/api/games/' + game.id)).status()).toBe(404);
  expect(
    (
      await page.request.get('/api/distributions/' + dist.id + '/download')
    ).status()
  ).toBe(404);
  await page.getByRole('button', { name: 'Sign out' }).first().click();
  await expect(page.getByLabel('Username')).toBeVisible();
});

test('edit offline, reconnect and preserve a draft on conflict', async ({
  page,
  context
}) => {
  await signIn(page.request);
  const game = await (
    await page.request.post('/api/games', {
      data: { title: 'Offline original' }
    })
  ).json();
  await page.goto('/#/games/' + game.id);
  const edit = page.getByRole('button', { name: 'Edit game' });
  await edit.click();
  const title = page.getByRole('dialog').getByLabel('Title');
  await context.setOffline(true);
  await title.fill('Offline draft');
  await page.keyboard.press('Escape');
  await expect(page.locator('.sync-status')).toContainText('Offline');
  await context.setOffline(false);
  await expect(
    page.getByRole('heading', { name: 'Offline draft' }).last()
  ).toBeVisible();
  await page.reload();
  await edit.click();
  const latest = await (await page.request.get('/api/games/' + game.id)).json();
  const changed = await page.request.put('/api/games/' + game.id, {
    data: { ...latest.game, title: 'Different browser' }
  });
  expect(changed.ok()).toBe(true);
  await title.fill('Unsent change');
  await page.keyboard.press('Escape');
  await expect(page.locator('.sync-status')).toContainText('Needs attention');
  await page.reload();
  await expect(
    page.getByRole('heading', { name: 'Different browser' }).last()
  ).toBeVisible();
  await edit.click();
  await expect(title).toHaveValue('Unsent change');
});

test('manage a collection and profile from Settings, then sign in as the member', async ({
  page
}) => {
  await signIn(page.request);
  const pw = randomBytes(20).toString('hex');
  const title = 'Shared preview';
  const game = await (
    await page.request.post('/api/games', {
      data: { title, cover_url: '/art/pine.svg' }
    })
  ).json();
  await page.goto('/settings');
  const button = (name: string) =>
    page.getByRole('button', { name, exact: true });
  await button('Access').click();
  await button('Add account').click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('Username').fill('friend');
  await dialog.getByLabel('Password').fill(pw);
  await button('Create account').click();
  await expect(dialog).toBeHidden();
  await page
    .getByRole('listitem')
    .filter({ hasText: '@friend' })
    .getByRole('button')
    .click();
  await dialog.getByLabel('Display name').fill('Friendly player');
  await page.keyboard.press('Escape');
  await expect(page.locator('.sync-status')).toContainText('Synced');
  await button('Add collection').click();
  await dialog.getByLabel('Name').fill('Shared preview collection');
  await button('Create collection').click();
  await page
    .getByRole('listitem')
    .filter({ hasText: 'Shared preview collection' })
    .getByRole('button')
    .click();
  await dialog.getByLabel(title).check();
  await dialog.getByLabel('Grant for friend').selectOption('allow');
  await page.keyboard.press('Escape');
  await expect(page.locator('.sync-status')).toContainText('Synced');
  await button('Sign out').click();
  await expect(page.getByLabel('Username')).toBeVisible();
  expect((await page.request.get('/art/pine.svg')).status()).toBe(404);
  const member = await signIn(page.request, 'friend', pw);
  expect(member.profile.display_name).toBe('Friendly player');
  expect((await page.request.get('/art/pine.svg')).status()).toBe(200);
  expect((await page.request.get('/art/dune.svg')).status()).toBe(404);
  expect((await page.request.get('/api/games/' + game.id)).status()).toBe(200);
  await page.goto('/settings');
  await expect(button('Access')).toHaveCount(0);
  await page.getByLabel('Display name').fill('My profile');
  await expect(page.locator('.sync-status')).toContainText('Synced');
  await page.reload();
  await expect(page.getByLabel('Display name')).toHaveValue('My profile');
});
