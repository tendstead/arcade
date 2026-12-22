import { expect, test } from '@playwright/test';
import { signIn } from './auth';
test.beforeEach(async ({ page, request }) => {
  await signIn(page.request);
  await signIn(request);
});

test('a distribution survives reload and appears in Inventory', async ({
  page,
  request
}) => {
  const title = 'Synthetic archive';
  await page.goto('/');
  await page.getByRole('button', { name: 'Add game', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByLabel('Title').fill(title);
  await dialog.getByRole('button', { name: 'Create game' }).click();
  await expect(page.getByRole('heading', { name: title }).last()).toBeVisible();
  const games = await (await request.get('/api/games')).json();
  const id = games.find((game: { title: string }) => game.title === title).id;
  const response = await request.post(`/api/games/${id}/distributions`, {
    data: { label: 'Test disc', kind: 'image', rel_path: 'Test/disc.iso' }
  });
  expect(response.status()).toBe(201);
  await page.reload();
  // Detail opens on Overview; the Files tab must show the path after reload.
  await page.getByRole('tab', { name: 'Files' }).click();
  await expect(page.getByText('Test/disc.iso')).toBeVisible();
  await page.getByRole('link', { name: 'Inventory' }).click();
  await expect(page.getByText('Test disc', { exact: true })).toBeVisible();
});

test('mobile: cover grid, Add game dialog, Escape closes and returns focus', async ({
  page
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/');
  await expect(page.locator('.cover-grid')).toBeVisible();
  const add = page.getByRole('button', { name: 'Add game', exact: true });
  await add.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog).toBeVisible();
  await expect(dialog.getByLabel('Title')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(add).toBeFocused();
});

for (const width of [390, 1366]) {
  test(`edit, reload and follow inventory links at ${width}px`, async ({
    page,
    request
  }) => {
    const title = 'Archive ' + width;
    const game = await (
      await request.post('/api/games', {
        data: { title, cover_url: '/art/alpine.svg', rating: 8.1 }
      })
    ).json();
    const label = 'Copy ' + width;
    const d = await (
      await request.post('/api/games/' + game.id + '/distributions', {
        data: { label, kind: 'archive', rel_path: 'Copies/' + width + '.zip' }
      })
    ).json();
    await page.setViewportSize({ width, height: 820 });
    await page.goto('/');
    await page.getByRole('button', { name: 'Open ' + title }).click();
    const edit = page.getByRole('button', { name: 'Edit game' });
    await edit.click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByLabel('Title')).toBeFocused();
    await dialog.getByLabel('Title').fill(title + 'X');
    await page.keyboard.press('Escape');
    await expect(edit).toBeFocused();
    await expect(
      page.getByRole('heading', { name: title + 'X' }).last()
    ).toBeVisible();
    await page.reload();
    await expect(
      page.getByRole('heading', { name: title + 'X' }).last()
    ).toBeVisible();
    await expect(page.locator('.banner-cover')).toHaveAttribute(
      'src',
      '/art/alpine.svg'
    );
    await page.getByRole('button', { name: 'Find metadata' }).click();
    await expect(dialog).toContainText('Metadata lookup is off');
    await page.keyboard.press('Escape');
    await page.getByRole('link', { name: 'Inventory' }).click();
    await expect(page.getByRole('link', { name: 'Inventory' })).toHaveAttribute(
      'aria-current',
      'page'
    );
    await page.getByRole('button', { name: label }).click();
    await expect(page.locator('.highlight')).toHaveId('dist-' + d.id);
    await page.reload();
    await expect(page.getByRole('tab', { name: 'Files' })).toHaveAttribute(
      'aria-selected',
      'true'
    );
    await page.getByRole('button', { name: /Edit distribution/ }).click();
    await expect(dialog.getByLabel(/Relative path/)).toHaveAttribute(
      'readonly',
      ''
    );
    await expect(dialog).not.toContainText('Web link');
    await dialog.getByLabel(/Label \*/).fill(label + 'X');
    await page.keyboard.press('Escape');
    await expect(page.locator('.highlight')).toContainText(label + 'X');
    await page.goBack();
    await expect(page.getByRole('button', { name: label + 'X' })).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth
      )
    ).toBe(true);
  });
}

test('one explicit lookup, preview, confirm and keep manual values', async ({
  page,
  request
}) => {
  const created = await request.post('/api/games', {
    data: { title: 'Hand labelled', developer: 'Manual studio' }
  });
  const game = await created.json();
  const original = await (await request.get('/api/settings')).json();
  let lookups = 0;
  const config = await (await request.get('/api/metadata')).json();
  expect(config.demo).toBe(true);
  page.on('request', (req) => {
    if (req.url().endsWith('/metadata/lookup')) lookups++;
  });
  try {
    await page.goto('/settings');
    await page.getByRole('button', { name: 'Metadata', exact: true }).click();
    const provider = page.getByLabel('Metadata provider');
    await expect(provider).toHaveValue('');
    const updated = page.waitForResponse(
      (r) => r.url().endsWith('/api/settings') && r.request().method() === 'PUT'
    );
    await provider.selectOption('combined');
    expect((await updated).ok()).toBe(true);
    await page.goto('/#/games/' + game.id);
    await page.getByRole('button', { name: 'Find metadata' }).click();
    const dialog = page.getByRole('dialog');
    await expect(dialog.getByLabel('Metadata search title')).toHaveValue(
      game.title
    );
    expect(lookups).toBe(0);
    await dialog.getByRole('button', { name: 'Search', exact: true }).click();
    await expect(dialog.getByRole('listitem')).toHaveCount(5);
    await page.keyboard.press('Escape');
    await page.reload();
    await page.getByRole('button', { name: 'Find metadata' }).click();
    await expect(dialog.getByRole('listitem')).toHaveCount(5);
    await dialog
      .getByRole('button', { name: /Preview match Hand labelled/ })
      .nth(3)
      .click();
    await expect(dialog).toContainText('Manual studio', { timeout: 15000 });
    await expect(dialog).toContainText('Example publisher');
    await expect(dialog).not.toContainText('Example studio');
    await expect(dialog.getByRole('checkbox')).toHaveCount(0);
    await dialog.getByRole('button', { name: 'Confirm match' }).click();
    await expect(dialog).toBeHidden();
    await page.reload();
    await expect(
      page.getByText('Synthetic catalog description for Hand labelled')
    ).toBeVisible();
    expect(lookups).toBe(1);
  } finally {
    const current = await (await request.get('/api/settings')).json();
    expect(
      (
        await request.put('/api/settings', {
          data: { ...original, updated_at: current.updated_at }
        })
      ).ok()
    ).toBe(true);
  }
});

test('one through five columns adapt to the available space', async ({
  page
}) => {
  await page.route('**/api/games', (r) =>
    r.fulfill({
      json: Array.from({ length: 8 }, (_, id) => ({
        title: 'Entry ' + id,
        id: String(id)
      }))
    })
  );
  await page.goto('/');
  const cards = page.locator('.game-card');
  await expect(cards).toHaveCount(8);
  for (const [width, columns] of [
    [300, 1],
    [375, 2],
    [520, 3],
    [1200, 4],
    [1550, 5]
  ]) {
    await page.setViewportSize({ width, height: 800 });
    await expect
      .poll(() =>
        cards.evaluateAll(
          (nodes) =>
            nodes.filter(
              (n) =>
                n.getBoundingClientRect().top ===
                nodes[0].getBoundingClientRect().top
            ).length
        )
      )
      .toBe(columns);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth
      )
    ).toBe(true);
  }
});

test('Arcade has a product mark and a secondary tendstead label', async ({
  page
}) => {
  await page.goto('/');
  const brand = page.locator('.ts-brand');
  await expect(brand.locator('strong')).toHaveText('Arcade');
  await expect(brand.locator('.ts-app-label')).toHaveText('tendstead');
  await expect(brand.locator('.ts-brand-mark')).toHaveCSS(
    'background-image',
    /arcade\.svg/
  );
  await expect(page.locator('link[rel="icon"]')).toHaveAttribute(
    'href',
    '/arcade.svg'
  );
  const icon = await page.request.get('/arcade.svg');
  expect(icon.headers()['content-type']).toContain('image/svg+xml');
});
