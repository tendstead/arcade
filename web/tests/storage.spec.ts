import { test, expect } from '@playwright/test';
import { signIn } from './auth';

test('admin creates a local source and pins an SSH profile without dialing', async ({
  page
}) => {
  await signIn(page.request);
  const probes: string[] = [];
  page.on('request', (req) => {
    if (/\/(test|scan)$/.test(req.url())) probes.push(req.url());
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
