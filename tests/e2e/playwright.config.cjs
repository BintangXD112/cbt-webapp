const { defineConfig, devices } = require('@playwright/test');
const path = require('node:path');

const root = path.resolve(__dirname, '../..');
const web = 'http://127.0.0.1:13000';
const api = 'http://127.0.0.1:18080';

module.exports = defineConfig({
  testDir: './specs',
  outputDir: '../../.cache/playwright-results',
  workers: 1,
  retries: 0,
  timeout: 60_000,
  use: { ...devices['Desktop Chrome'], baseURL: web },
  webServer: [
    {
      command: 'go run ./cmd/test-fixture',
      cwd: path.join(root, 'apps/api'),
      url: api + '/readyz',
      timeout: 120_000,
      gracefulShutdown: { signal: 'SIGINT', timeout: 5_000 },
    },
    {
      command: 'npm run dev -- --hostname 127.0.0.1 --port 13000',
      cwd: path.join(root, 'apps/web'),
      env: { NEXT_PUBLIC_API_URL: api + '/api/v1' },
      url: web + '/login',
      timeout: 120_000,
    },
  ],
});
