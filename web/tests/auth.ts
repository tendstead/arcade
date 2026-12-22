import { expect, type APIRequestContext } from '@playwright/test';

export async function signIn(
  request: APIRequestContext,
  username = 'admin',
  password = process.env.ARCADE_INITIAL_PASSWORD
) {
  const response = await request.post('/api/login', {
    headers: { 'X-Arcade': '1' },
    data: { username, password }
  });
  expect(response.status()).toBe(200);
  return (await response.json()).account;
}
