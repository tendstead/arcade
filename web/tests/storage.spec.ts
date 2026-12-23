import { test, expect } from '@playwright/test';
import { signIn } from './auth';

test('admin creates a local source and pins an SSH profile without dialing', async ({
  page
}) => {
  await signIn(page.request);
  const probes: string[] = [];
  page.on('request', (req) => {
    if (/\/(test|scan|review|compare|relink)$/.test(req.url()))
      probes.push(req.url());
  });
  await page.goto('/#/settings');
  await page.getByRole('button', { name: 'Storage', exact: true }).click();
  const form = page.getByRole('form', { name: 'Add source' });
  await form.getByPlaceholder('e.g. Main library').fill('Fixture');
  await form.getByPlaceholder('Library', { exact: true }).fill('Library');
  await form.getByRole('button', { name: 'Add source' }).click();
  const actions = page.getByRole('navigation', { name: 'Actions for Fixture' });
  const probe = actions.getByRole('button', { name: 'Test connection' });
  await expect(probe).toBeEnabled();
  expect(probes).toHaveLength(0);
  await probe.click();
  await expect(page.getByText(/Connection test succeeded for/)).toBeVisible();
  await actions.getByRole('button', { name: 'Disable' }).click();
  await expect(probe).toBeDisabled();
  await page.getByRole('button', { name: 'Add SFTP profile' }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByPlaceholder('e.g. Home NAS').fill('Archive');
  await dialog.getByPlaceholder('nas.example.test').fill('example.invalid');
  await dialog.getByPlaceholder('arcade-readonly').fill('reader');
  await dialog.getByPlaceholder('/games').fill('/archive');
  await dialog.getByPlaceholder('SHA256:…').fill('SHA256:' + 'A'.repeat(43));
  await dialog.getByRole('button', { name: 'Create profile' }).click();
  await expect(
    dialog.getByLabel('Generated public key', { exact: true })
  ).toHaveValue(/^ssh-ed25519 /);
  await dialog.getByRole('button', { name: 'Done' }).click();
  await expect(dialog).toHaveCount(0);
  expect(probes).toHaveLength(1);
});

test('Inbox compares a copy and only switches the stored path after confirmation', async ({
  page
}) => {
  await signIn(page.request);
  const [root] = await (await page.request.get('/api/sources/roots')).json();
  const src = await (
    await page.request.post('/api/sources', {
      data: {
        name: 'Review fixtures',
        kind: 'local',
        root_id: root.id,
        subpath: 'Library',
        enabled: true
      }
    })
  ).json();
  await page.goto('/#/inventory');
  await page.getByLabel('Source to scan').selectOption(src.id);
  await page.getByRole('button', { name: 'Top level only' }).click();
  await expect(
    page.getByLabel('New game title for Installed', { exact: true })
  ).toBeVisible();
  await expect(
    page.getByLabel('New game title for Installed/content.dat')
  ).toHaveCount(0);
  await page.getByRole('button', { name: 'Scan for games' }).click();
  await expect(
    page.getByLabel('New game title for Installed/content.dat')
  ).toBeVisible();
  await page
    .getByLabel('New game title for original.txt')
    .fill('Review archive');
  const item = page
    .locator('li')
    .filter({ has: page.getByLabel('New game title for original.txt') })
    .last();
  await item.getByRole('button', { name: 'Import', exact: true }).click();
  await expect(page.getByLabel('New game title for original.txt')).toHaveCount(
    0
  );
  await page.reload();
  await page.getByLabel('Source to scan').selectOption(src.id);
  await page.getByRole('button', { name: 'Scan for games' }).click();
  await page.getByRole('button', { name: /Compare copy.txt/ }).click();
  await page.getByRole('radio').first().check();
  await page.getByRole('button', { name: /Review relink/ }).click();
  const saved = async () =>
    (await (await page.request.get('/api/inventory')).json()).find(
      (r: { source_id: string }) => r.source_id === src.id
    );
  const before = await saved();
  expect(before.rel_path).toBe('original.txt');
  expect(before.size_bytes).toBe(7);
  expect(before.sample).toBeUndefined();
  await page
    .getByRole('dialog')
    .getByRole('button', { name: 'Relink catalog entry' })
    .click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(await saved()).toMatchObject({
    id: before.id,
    game_id: before.game_id,
    rel_path: 'copy.txt',
    availability: 'available'
  });
});
