import { randomBytes } from 'node:crypto';
process.env.ARCADE_INITIAL_PASSWORD ??= randomBytes(24).toString('hex');
import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: './tests',
  workers: 1,
  use: {
    extraHTTPHeaders: { 'X-Arcade': '1' },
    baseURL: 'http://127.0.0.1:8080'
  },
  webServer: {
    command: './arcade',
    cwd: '..',
    url: 'http://127.0.0.1:8080/api/health',
    reuseExistingServer: false
  }
});
